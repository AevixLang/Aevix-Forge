package forge

import (
	"fmt"
	"io"
	"strings"
)

// DarwinOptions disables selected code generation optimizations for controlled
// comparisons. Its zero value is the normal optimized configuration.
type DarwinOptions struct {
	EnableBoolRanges          bool
	DisableBoolRanges         bool
	DisableByteOrdinalMatch   bool
	DisableByteEquality       bool
	DisableCellRegisters      bool
	EnableFloatCellRegisters  bool
	EnableFloatCellForwarding bool
	DisableWordTemps          bool
	DisableReciprocalI64      bool
	DisableReciprocalHoisting bool
}

// EmitDarwinARM64Flow emits a verified standalone function.
func EmitDarwinARM64Flow(w io.Writer, f Flow) error {
	if err := f.Verify(); err != nil {
		return err
	}
	return emitDarwinModule(w, Module{Functions: []Flow{f}}, DarwinOptions{})
}

// EmitDarwinARM64Module emits one C-exported entry and private, numeric
// labels for the remaining functions. A caller has a 16-byte aligned frame
// and keeps live operands in its stack slots across the call.
func EmitDarwinARM64Module(w io.Writer, m Module) error {
	return EmitDarwinARM64ModuleWithOptions(w, m, DarwinOptions{})
}

// EmitDarwinARM64ModuleWithOptions verifies and emits a module with selected
// optimizations disabled, without changing the source or its semantics.
func EmitDarwinARM64ModuleWithOptions(w io.Writer, m Module, opts DarwinOptions) error {
	if err := m.Verify(); err != nil {
		return err
	}
	return emitDarwinModule(w, m, opts)
}

func emitDarwinModule(w io.Writer, m Module, opts DarwinOptions) error {
	var out strings.Builder
	out.WriteString(".text\n")
	entryName := "_aevix_forge_entry"
	if m.Program {
		entryName = "_main"
	}
	fmt.Fprintf(&out, ".globl %s\n", entryName)

	allocating, recursiveReach := arenaEpochBarrier(m.Functions)
	hasArgs, hasArgText, hasBounds := false, false, false
	for _, f := range m.Functions {
		for _, b := range f.Blocks {
			for _, v := range b.Values {
				hasArgs = hasArgs || v.Op == ArgCount || v.Op == ArgText
				hasArgText = hasArgText || v.Op == ArgText
				hasBounds = hasBounds || v.Op == PrintTextIndex
			}
		}
	}
	for i, f := range m.Functions {
		if spec, ok := m.Native[i]; ok {
			emitDarwinNativeThunk(&out, i, spec)
			continue
		}
		emitDarwinFunction(&out, f, i, m.Entry, entryName, m.Functions, allocating, recursiveReach.has(i), hasArgs && i == m.Entry, hasArgText && i == m.Entry, opts)
		hasBounds = hasBounds || len(f.Arrays) != 0 || f.Slices != 0
	}
	if hasArgs {
		out.WriteString(".section __DATA,__data\n.p2align 2\nLforge_arg_count:\n.long 0\n")
	}
	if hasArgText {
		out.WriteString(".p2align 3\nLforge_argv:\n.quad 0\n")
	}
	if hasBounds {
		out.WriteString(".section __TEXT,__cstring,cstring_literals\nLforge_array_oob:\n.asciz \"array index %d out of bounds (size %d)\\n\"\n")
	}
	if m.Program {
		out.WriteString(".section __TEXT,__cstring,cstring_literals\nLforge_print_i64:\n.asciz \"%lld\"\nLforge_print_u64:\n.asciz \"%llu\"\nLforge_print_str:\n.asciz \"%s\"\nLforge_print_span:\n.asciz \"%.*s\"\n")
		out.WriteString("Lforge_print_f64:\n.asciz \"%f\"\n")
		out.WriteString(".section __TEXT,__const\nLforge_text_0:\n.byte 0\n")
		for index, f := range m.Functions {
			for i, t := range f.Texts {
				fmt.Fprintf(&out, "Lforge_text_%d_%d:\n", index, i)
				for j := 0; j < len(t); j += 16 {
					end := min(j+16, len(t))
					out.WriteString(".byte ")
					for k := j; k < end; k++ {
						if k > j {
							out.WriteByte(',')
						}
						fmt.Fprintf(&out, "%d", t[k])
					}
					out.WriteByte('\n')
				}
				out.WriteString(".byte 0\n")
			}
		}
	}

	// In a multi-function object private labels are not Mach-O symbol
	// boundaries. Keep the module in one linker atom: otherwise dead-strip
	// can remove a local helper before the first exported entry.
	if len(m.Functions) == 1 {
		out.WriteString(".subsections_via_symbols\n")
	}
	n, err := io.WriteString(w, out.String())
	if err == nil && n != out.Len() {
		return io.ErrShortWrite
	}
	return err
}

// Keep address-free word and floating cells in callee-saved registers. The verifier
// forbids pointer values outside direct call ref operands, so excluding all
// cells addressed by calls is enough to preserve aliasing.
func darwinCellRegisters(f Flow, nativeFloat bool) (regs, fpRegs [64]int, count, fpCount int) {
	addressed := flowAddressedCells(f)
	var uses [64]int
	for _, b := range f.Blocks {
		for _, ref := range b.Memory {
			if !ref.Incoming {
				uses[ref.Index]++
			}
		}
		for _, v := range b.Values {
			switch v.Op {
			case LoadF64, StoreF64, LoadF32, StoreF32:
				uses[v.A]++
			}
		}
	}
	if nativeFloat {
		floatCells := f.F32Cells | f.F64Cells
		// The low 64 bits of v8-v15 survive AAPCS64 calls. Block
		// temporaries use d2-d7; address-exposed cells stay in memory.
		for fpCount < 8 {
			best := -1
			for i := 0; i < f.Cells; i++ {
				if floatCells&(uint64(1)<<i) != 0 && !addressed[i] &&
					fpRegs[i] == 0 && uses[i] >= 2 && (best < 0 || uses[i] > uses[best]) {
					best = i
				}
			}
			if best < 0 {
				break
			}
			fpRegs[best] = 8 + fpCount
			fpCount++
		}
	}
	for count < 10 {
		best := -1
		for i := 0; i < f.Cells; i++ {
			if !addressed[i] && regs[i] == 0 && fpRegs[i] == 0 && uses[i] >= 2 &&
				f.TextCells&(uint64(1)<<i) == 0 && (best < 0 || uses[i] > uses[best]) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		regs[best] = 19 + count
		count++
	}
	return regs, fpRegs, count, fpCount
}

func emitDarwinFunction(out *strings.Builder, f Flow, index, entry int, entryName string, functions []Flow, allocating graphBits, recursiveDepth, captureArgs, captureArgv bool, opts DarwinOptions) {
	nonLeaf := false
	slots, textArgWords := 0, 0
	for _, b := range f.Blocks {
		slots = max(slots, b.Params+len(b.Values))
		for _, call := range b.Calls {
			if functions[call.Callee].packedTextArguments() {
				textArgWords = max(textArgWords, 2*len(call.Texts))
			}
		}
		nonLeaf = nonLeaf || len(b.Calls) > 0 || b.End.Op == Exit
		for _, v := range b.Values {
			nonLeaf = nonLeaf || v.Op == MathUnaryF64 || v.Op == PowF64 || v.Op == PrintTextIndex || v.Op == AllocSlice || v.Op == SplitText || v.Op == JoinText || v.Op == CheckSliceIndex || v.Op == CheckI32 || v.Op == CheckU32 || v.Op == CheckU8 || v.Op == CheckNonnegative || v.Op == FloatToI32 || v.Op == FloatToU32 || v.Op == SDiv || v.Op == SRem || v.Op == SDiv32 || v.Op == SRem32 || v.Op == UDiv32 || v.Op == UDiv64 || v.Op == URem32 || v.Op == CheckIndex || v.Op == PrintWord || v.Op == PrintU64 || v.Op == PrintF64 || v.Op == PrintF32 || v.Op == PrintText || v.Op == PrintTextCell || v.Op == EqText || v.Op == ConcatText || v.Op == ArgText || v.Op == ParseTextI32 || v.Op == StringHash || v.Op == FormatIntegerText || v.Op == SubstrText || v.Op == CharAtText || v.Op == BytesToText || v.Op == FileNext || v.Op == FileContents || v.Op == FileStdin || v.Op == DirNext || v.Op == DirOpen || v.Op == DirStatus || v.Op == DirClose || v.Op == FileOpen || v.Op == FileOpenChecked || v.Op == FileStatus || v.Op == FileClose || v.Op == FileReplace || v.Op == FileAtomicOpen || v.Op == FilePut || v.Op == FileAtomicCommit || v.Op == StartsText || v.Op == EndsText || v.Op == ContainsText || v.Op == StderrLine || v.Op == StdoutPut || v.Op == EpochBegin || v.Op == EpochEnd || v.Op == PrintSpace || v.Op == PrintLine
		}
	}
	textLenBase := slots + f.Cells
	refBase := textLenBase
	if f.TextCells != 0 {
		refBase += f.Cells
	}
	frameSlots := refBase
	if f.RefMask != 0 {
		frameSlots += f.Blocks[0].Params
	}
	epochBase := frameSlots
	frameSlots += f.Epochs
	arrayBase := frameSlots
	var arraySlots [64]int
	for i, length := range f.Arrays {
		arraySlots[i] = frameSlots
		frameSlots += length
	}
	sliceBase := frameSlots
	frameSlots += f.Slices * 2 // pointer, then element count
	textArgBase := frameSlots
	frameSlots += textArgWords
	// A direct small allocation in a proven local epoch never exports its
	// pointer. Give its site independent frame storage, initialized on each
	// activation instead of increasing the arena high-water mark.
	var sliceScratch [8]int
	scratchWords := 0
	for _, b := range f.Blocks {
		for _, v := range b.Values {
			if v.Op != AllocSlice || f.SliceOwners[int(v.Imm)] == 0 || v.A < b.Params {
				continue
			}
			size := b.Values[v.A-b.Params]
			width := f.sliceElementBytes(int(v.Imm))
			if size.Op != Const || size.Imm <= 0 || size.Imm > int64(32/width) {
				continue
			}
			words := (int(size.Imm)*width + 7) / 8
			if scratchWords+words > 32 || frameSlots+words+12 > 511 {
				continue
			}
			sliceScratch[v.Imm] = frameSlots + 1
			frameSlots += words
			scratchWords += words
		}
	}
	// The lifetime verifier still sees every epoch marker. Runtime marks
	// are unnecessary only when this function has no instruction that
	// could allocate in the arena, including through another function.
	needsRuntimeEpoch := recursiveDepth
	if f.Epochs != 0 && !needsRuntimeEpoch {
		for _, b := range f.Blocks {
			for j, v := range b.Values {
				if (v.Op == Call && allocating.has(b.Calls[j].Callee)) ||
					runtimeTextAllocates(v.Op) || (v.Op == AllocSlice && sliceScratch[v.Imm] == 0) {
					needsRuntimeEpoch = true
				}
			}
		}
	}
	var cellRegs, fpCellRegs [64]int
	savedRegs, savedFPRegs := 0, 0
	if !opts.DisableCellRegisters {
		cellRegs, fpCellRegs, savedRegs, savedFPRegs = darwinCellRegisters(f, opts.EnableFloatCellRegisters)
	}
	literalCells := flowLiteralCells(f)
	i32PositiveEntries := flowI32PositiveEntries(f, literalCells)
	var addressed [64]bool
	if len(f.Arrays) != 0 || f.Slices != 0 {
		addressed = flowAddressedCells(f)
	}
	var loopMultiplier uint64
	var hoistReciprocal bool
	if !opts.DisableReciprocalI64 && !opts.DisableReciprocalHoisting {
		loopMultiplier, hoistReciprocal = flowLoopReciprocal(f, literalCells)
	}
	reciprocalReg := 0
	if hoistReciprocal && savedRegs < 10 {
		reciprocalReg = 19 + savedRegs
		savedRegs++
	}
	savedBase := frameSlots
	frameSlots += savedRegs
	savedFPBase := frameSlots
	frameSlots += savedFPRegs
	frame := (frameSlots*8 + 15) &^ 15
	out.Grow(256 + slots*84)
	put := func(pattern string, args ...any) { fmt.Fprintf(out, pattern, args...) }
	load := func(r, slot int) { put("\tldr x%d, [sp, #%d]\n", r, 8*slot) }
	store := func(r, slot int) { put("\tstr x%d, [sp, #%d]\n", r, 8*slot) }
	addr := func(reg int, ref CellRef) {
		if ref.Incoming {
			load(reg, refBase+ref.Index)
			if ref.Field != 0 {
				put("\tadd x%d, x%d, #%d\n", reg, reg, 8*ref.Field)
			}
		} else {
			put("\tadd x%d, sp, #%d\n", reg, 8*(slots+ref.Index))
		}
	}
	edge := func(e Edge, read func(int, int), temps *[256]int) {
		// Parameters already in their target stack slots need no move.
		// Other inputs still move in parallel, including cyclic swaps.
		for i, v := range e.Args {
			if v != i || temps[v] != 0 {
				read(i, v)
			}
		}
		for i, v := range e.Args {
			if v != i || temps[v] != 0 {
				store(i, i)
			}
		}
		put("\tb Lforge_block_%d_%d\n", index, e.To)
	}
	put(".p2align 2\n")
	if index == entry {
		put("%s:\n", entryName)
	}
	put("Lforge_function_%d:\n", index)
	if captureArgs {
		// The language counts arguments after argv[0]. Private calls use
		// the captured count, not the incoming register at their call site.
		put("\tsub w9, w0, #1\n\tadrp x10, Lforge_arg_count@PAGE\n\tstr w9, [x10, Lforge_arg_count@PAGEOFF]\n")
	}
	if captureArgv {
		put("\tadrp x9, Lforge_argv@PAGE\n\tstr x1, [x9, Lforge_argv@PAGEOFF]\n")
	}
	if nonLeaf {
		put("\tstp x29, x30, [sp, #-16]!\n\tmov x29, sp\n")
	}
	adjustFrame := func(op string) {
		if frame == 0 {
			return
		}
		if frame > 4095 {
			put("\t%s sp, sp, #1, lsl #12\n", op)
		}
		if rem := frame & 4095; rem != 0 {
			put("\t%s sp, sp, #%d\n", op, rem)
		}
	}
	adjustFrame("sub")
	for i := 0; i < savedRegs; i++ {
		store(19+i, savedBase+i)
	}
	for i := 0; i < savedFPRegs; i++ {
		put("\tstr d%d, [sp, #%d]\n", 8+i, 8*(savedFPBase+i))
	}
	if reciprocalReg != 0 {
		emitDarwinWord(out, reciprocalReg, loopMultiplier)
	}
	// Save incoming slices before any register can be clobbered. Zero
	// local storage first; incoming descriptor pairs aren't local defaults.
	for i := arrayBase; i < savedBase; i++ {
		put("\tstr xzr, [sp, #%d]\n", 8*i)
	}
	sliceLane := func(reg, id, member int) {
		base := sliceBase + 2*id
		if f.isSliceRef(id) {
			load(reg, base)
			put("\tldr x%d, [x%d, #%d]\n", reg, reg, member*8)
		} else {
			load(reg, base+member)
		}
	}
	var incomingTexts uint64
	lane := 0
	for i := 0; i < f.Blocks[0].Params; i++ {
		if slot, ok := f.TextParams[i]; ok {
			if f.packedTextArguments() {
				put("\tldp x9, x10, [x%d]\n", lane)
				store(9, slots+slot)
				store(10, textLenBase+slot)
				lane++
			} else {
				store(lane, slots+slot)
				store(lane+1, textLenBase+slot)
				lane += 2
			}
			incomingTexts |= uint64(1) << slot
			continue
		}
		if id, ok := f.SliceParams[i]; ok {
			base := sliceBase + 2*id
			if f.isSliceRef(id) {
				store(lane, base)
			} else {
				put("\tldp x9, x10, [x%d]\n", lane)
				store(9, base)
				store(10, base+1)
			}
			lane++
			continue
		}
		if f.I32Args&(1<<i) != 0 {
			put("\tsxtw x%d, w%d\n", lane, lane)
		} else if f.U32Args&(1<<i) != 0 {
			put("\tmov w%d, w%d\n", lane, lane)
		}
		if f.RefMask&(1<<i) != 0 {
			store(lane, refBase+i)
		} else {
			store(lane, i)
		}
		lane++
	}
	for i := 0; i < f.Cells; i++ {
		if reg := fpCellRegs[i]; reg != 0 {
			put("\tfmov d%d, xzr\n", reg)
		} else if reg := cellRegs[i]; reg != 0 {
			put("\tmov x%d, xzr\n", reg)
		} else if f.TextCells&(uint64(1)<<i) != 0 {
			if incomingTexts&(uint64(1)<<i) != 0 {
				continue
			}
			put("\tadrp x9, Lforge_text_0@PAGE\n\tadd x9, x9, Lforge_text_0@PAGEOFF\n")
			store(9, slots+i)
			put("\tstr xzr, [sp, #%d]\n", 8*(textLenBase+i))
		} else {
			put("\tstr xzr, [sp, #%d]\n", 8*(slots+i))
		}
	}
	for i, b := range f.Blocks {
		var omitted [256]bool
		if len(f.Arrays) != 0 || f.Slices != 0 {
			b, omitted = coalesceArrayChecks(b, addressed)
		}
		literals := flowBlockLiterals(b, i == 0, literalCells)
		// Capabilities have no non-array uses. For a known-safe index the
		// matching accesses can use a direct frame offset instead.
		staticIndexes := [256]int{}
		var temps [256]int
		if !opts.DisableWordTemps {
			temps = darwinBlockTemps(b, f.Void || f.TextResult || f.SliceResult != 0)
		}
		var fpTemps [256]int
		if f.F32Cells|f.F64Cells != 0 {
			fpTemps = darwinFloatTemps(b, f.Void || f.TextResult || f.SliceResult != 0)
			if opts.EnableFloatCellForwarding && savedFPRegs > 0 {
				darwinForwardFloatLoads(b, &fpTemps, &fpCellRegs)
			}
		}
		i32Positives := flowI32PositiveLoads(b, i32PositiveEntries[i])
		read := func(reg, v int) {
			if source := temps[v]; source != 0 {
				if source != reg {
					put("\tmov x%d, x%d\n", reg, source)
				}
			} else {
				load(reg, v)
			}
		}
		operand := func(fallback, v int) int {
			if reg := temps[v]; reg != 0 {
				return reg
			}
			load(fallback, v)
			return fallback
		}
		write := func(reg, v int) {
			if dest := temps[v]; dest != 0 {
				if reg != dest {
					put("\tmov x%d, x%d\n", dest, reg)
				}
			} else {
				store(reg, v)
			}
		}
		fpOperand := func(v, scratch int, prefix string) int {
			if reg := fpTemps[v]; reg != 0 {
				return reg
			}
			put("\tldr %s%d, [sp, #%d]\n", prefix, scratch, 8*v)
			return scratch
		}
		put("Lforge_block_%d_%d:\n", index, i)
		for j, v := range b.Values {
			if omitted[b.Params+j] {
				continue
			}
			op, narrow := fpWidthOp(v.Op)
			switch op {
			case F64Const:
				emitDarwinWord(out, 9, uint64(v.Imm))
				if dest := fpTemps[b.Params+j]; dest != 0 {
					if narrow {
						put("\tfmov s%d, w9\n", dest)
					} else {
						put("\tfmov d%d, x9\n", dest)
					}
				} else {
					store(9, b.Params+j)
				}
				continue
			case LoadF64:
				if reg := fpCellRegs[v.A]; reg != 0 {
					id := b.Params + j
					if dest := fpTemps[id]; dest != 0 {
						if dest != reg {
							if narrow {
								put("\tfmov s%d, s%d\n", dest, reg)
							} else {
								put("\tfmov d%d, d%d\n", dest, reg)
							}
						}
					} else if narrow {
						put("\tfmov w9, s%d\n", reg)
						store(9, id)
					} else {
						put("\tstr d%d, [sp, #%d]\n", reg, 8*id)
					}
					continue
				}
				if dest := fpTemps[b.Params+j]; dest != 0 {
					if reg := cellRegs[v.A]; reg != 0 {
						if narrow {
							put("\tfmov s%d, w%d\n", dest, reg)
						} else {
							put("\tfmov d%d, x%d\n", dest, reg)
						}
					} else if narrow {
						put("\tldr s%d, [sp, #%d]\n", dest, 8*(slots+v.A))
					} else {
						put("\tldr d%d, [sp, #%d]\n", dest, 8*(slots+v.A))
					}
				} else if reg := cellRegs[v.A]; reg != 0 {
					store(reg, b.Params+j)
				} else {
					load(9, slots+v.A)
					store(9, b.Params+j)
				}
				continue
			case StoreF64:
				if dest := fpCellRegs[v.A]; dest != 0 {
					prefix := "d"
					if narrow {
						prefix = "s"
					}
					if src := fpTemps[v.B]; src != 0 {
						if src != dest {
							put("\tfmov %s%d, %s%d\n", prefix, dest, prefix, src)
						}
					} else {
						put("\tldr %s%d, [sp, #%d]\n", prefix, dest, 8*v.B)
					}
					continue
				}
				if src := fpTemps[v.B]; src != 0 {
					dest := cellRegs[v.A]
					if dest == 0 {
						dest = 9
					}
					if narrow {
						put("\tfmov w%d, s%d\n", dest, src)
					} else {
						put("\tfmov x%d, d%d\n", dest, src)
					}
					if dest == 9 {
						store(dest, slots+v.A)
					}
				} else if reg := cellRegs[v.A]; reg != 0 {
					load(reg, v.B)
				} else {
					load(9, v.B)
					store(9, slots+v.A)
				}
				continue
			case AddF64, SubF64, MulF64, DivF64, NegF64, SqrtF64, FloorF64, CeilF64, CmpF64:
				reg := "d"
				if narrow {
					reg = "s"
				}
				a, dest := fpOperand(v.A, 0, reg), fpTemps[b.Params+j]
				if op == NegF64 {
					put("\tfneg %s%d, %s%d\n", reg, dest, reg, a)
				} else if op == SqrtF64 || op == FloorF64 || op == CeilF64 {
					ins := "fsqrt"
					if op == FloorF64 {
						ins = "frintm"
					}
					if op == CeilF64 {
						ins = "frintp"
					}
					put("\t%s d%d, d%d\n", ins, dest, a)
				} else {
					rhs := fpOperand(v.B, 1, reg)
					if op == CmpF64 {
						put("\tfcmp %s%d, %s%d\n", reg, a, reg, rhs)
						cond := [...]string{"eq", "ne", "mi", "ls", "gt", "ge"}
						put("\tcset w9, %s\n", cond[v.Imm])
						if v.Imm == fpNE {
							put("\tcset w10, vc\n\tand w9, w9, w10\n")
						}
						store(9, b.Params+j)
						continue
					}
					mnemonics := [...]string{"fadd", "fsub", "fmul", "fdiv"}
					put("\t%s %s%d, %s%d, %s%d\n", mnemonics[op-AddF64], reg, dest, reg, a, reg, rhs)
				}
				if dest != 0 {
					continue
				}
				if narrow {
					put("\tfmov w9, s0\n")
					store(9, b.Params+j)
				} else {
					put("\tstr d0, [sp, #%d]\n", 8*(b.Params+j))
				}
				continue
			case MathUnaryF64:
				// Blocks with a libm call keep live values in stack homes.
				put("\tldr d0, [sp, #%d]\n\tbl _%s\n\tstr d0, [sp, #%d]\n", 8*v.A, unaryMathSymbols[v.Imm], 8*(b.Params+j))
				continue
			case PowF64:
				put("\tldr d0, [sp, #%d]\n\tldr d1, [sp, #%d]\n\tbl _pow\n\tstr d0, [sp, #%d]\n", 8*v.A, 8*v.B, 8*(b.Params+j))
				continue
			case WidenF32, NarrowF64:
				if op == WidenF32 {
					put("\tldr s0, [sp, #%d]\n\tfcvt d0, s0\n\tstr d0, [sp, #%d]\n", 8*v.A, 8*(b.Params+j))
				} else {
					put("\tldr d0, [sp, #%d]\n\tfcvt s0, d0\n\tfmov w9, s0\n", 8*v.A)
					store(9, b.Params+j)
				}
				continue
			case SignedToF32, SignedToF64, UnsignedToF32, UnsignedToF64:
				load(9, v.A)
				mnemonic, prefix := "scvtf", "d"
				if op == UnsignedToF32 || op == UnsignedToF64 {
					mnemonic = "ucvtf"
				}
				if op == SignedToF32 || op == UnsignedToF32 {
					prefix = "s"
				}
				put("\t%s %s0, x9\n", mnemonic, prefix)
				if prefix == "s" {
					put("\tfmov w9, s0\n")
					store(9, b.Params+j)
				} else {
					put("\tstr d0, [sp, #%d]\n", 8*(b.Params+j))
				}
				continue
			case FloatToI32, FloatToU32:
				prefix, wordPrefix := "d", "x"
				upper, sign := uint64(0x41e0000000000000), uint64(1)<<63
				if v.Imm == 32 {
					prefix, wordPrefix = "s", "w"
					upper, sign = 0x4f000000, 1<<31
				}
				conv := "fcvtzs"
				bad := fmt.Sprintf("Lforge_fp_cast_bad_%d_%d_%d", index, i, j)
				ok := fmt.Sprintf("Lforge_fp_cast_ok_%d_%d_%d", index, i, j)
				put("\tldr %s0, [sp, #%d]\n\tfrintz %s0, %s0\n", prefix, 8*v.A, prefix, prefix)
				if op == FloatToU32 {
					conv = "fcvtzu"
					if v.Imm == 32 {
						upper = 0x4f800000
					} else {
						upper = 0x41f0000000000000
					}
					put("\tfcmp %s0, #0.0\n", prefix)
				} else {
					emitDarwinWord(out, 9, upper|sign)
					put("\tfmov %s1, %s9\n\tfcmp %s0, %s1\n", prefix, wordPrefix, prefix, prefix)
				}
				put("\tb.vs %s\n\tb.mi %s\n", bad, bad)
				emitDarwinWord(out, 9, upper)
				put("\tfmov %s1, %s9\n\tfcmp %s0, %s1\n\tb.mi %s\n", prefix, wordPrefix, prefix, prefix, ok)
				put("%s:\n\tbl ___aevix_invalid_numeric_conversion\n\tbrk #0\n%s:\n\t%s x9, %s0\n", bad, ok, conv, prefix)
				store(9, b.Params+j)
				continue
			case PrintF64:
				if narrow {
					put("\tldr s0, [sp, #%d]\n\tfcvt d0, s0\n\tfmov x9, d0\n", 8*v.A)
				} else {
					load(9, v.A)
				}
				put("\tsub sp, sp, #16\n\tstr x9, [sp]\n\tadrp x0, Lforge_print_f64@PAGE\n\tadd x0, x0, Lforge_print_f64@PAGEOFF\n\tbl _printf\n\tadd sp, sp, #16\n")
				continue
			case InitEmptySlice:
				base := sliceBase + 2*int(v.Imm)
				put("\tstr xzr, [sp, #%d]\n\tstr xzr, [sp, #%d]\n", 8*base, 8*(base+1))
				continue
			case JoinText:
				load(0, slots+v.B)
				load(1, textLenBase+v.B)
				sliceLane(2, int(v.Imm), 0)
				sliceLane(3, int(v.Imm), 1)
				label := fmt.Sprintf("Lforge_join_%d_%d_%d", index, i, j)
				// Preflight the signed i32 allocation size used by the runtime.
				put("\tcbz x3, %s_call\n\tsub x9, x3, #1\n\tmul x9, x9, x1\n\tmov x10, x2\n\tmov x11, x3\n%s_sum:\n\tldr w12, [x10, #8]\n\tadd x9, x9, x12\n\tadd x10, x10, #16\n\tsubs x11, x11, #1\n\tb.ne %s_sum\n", label, label, label)
				emitDarwinWord(out, 12, 2147483647)
				put("\tcmp x9, x12\n")
				put("\tb.ls %s_call\n\tbl ___aevix_invalid_array_length\n\tbrk #0\n%s_call:\n", label, label)
				put("\tsub sp, sp, #16\n\tmov x4, sp\n\tadd x5, sp, #8\n\tbl ___aevix_join\n\tldr x9, [sp]\n\tldr w10, [sp, #8]\n\tadd sp, sp, #16\n")
				put("\tadrp x11, Lforge_text_0@PAGE\n\tadd x11, x11, Lforge_text_0@PAGEOFF\n\tcmp w10, #0\n\tcsel x9, x11, x9, eq\n")
				store(9, slots+v.A)
				store(10, textLenBase+v.A)
				continue
			case SplitText:
				base := sliceBase + 2*int(v.Imm)
				load(0, slots+v.A)
				load(1, textLenBase+v.A)
				load(2, slots+v.B)
				load(3, textLenBase+v.B)
				label := fmt.Sprintf("Lforge_split_%d_%d_%d", index, i, j)
				// At most len(source)+1 elements of 16 bytes each.
				put("\tmov x9, #%d\n\tcmp x1, x9\n\tb.ls %s\n\tbl ___aevix_invalid_array_length\n\tbrk #0\n%s:\n", maxSliceLength(16)-1, label, label)
				put("\tadd x4, sp, #%d\n\tadd x5, sp, #%d\n\tstr xzr, [x5]\n\tbl ___aevix_split\n", 8*base, 8*(base+1))
				continue
			case AllocSlice:
				base := sliceBase + 2*int(v.Imm)
				width := f.sliceElementBytes(int(v.Imm))
				shift := 3
				if width == 16 {
					shift = 4
				} else if width == 4 {
					shift = 2
				} else if width == 1 {
					shift = 0
				}
				limit := maxSliceLength(width)
				read(9, v.A)
				if lit := literals[v.A]; !lit.known || lit.value <= 0 || lit.value > int64(limit) {
					valid := fmt.Sprintf("Lforge_slice_%d_%d_%d_valid", index, i, j)
					invalid := fmt.Sprintf("Lforge_slice_%d_%d_%d_invalid", index, i, j)
					// Reject zero and any count that does not fit INT32_MAX bytes.
					// An unsigned comparison also rejects negative signed lengths.
					put("\tcbz x9, %s\n\tmov x10, #%d\n\tcmp x9, x10\n\tb.ls %s\n%s:\n", invalid, limit, valid, invalid)
					put("\tbl ___aevix_invalid_array_length\n\tbrk #0\n%s:\n", valid)
				}
				store(9, base+1)
				if slot := sliceScratch[v.Imm]; slot != 0 {
					put("\tadd x0, sp, #%d\n", (slot-1)*8)
				} else {
					put("\tlsl x0, x9, #%d\n\tbl ___aevix_alloc\n", shift)
				}
				store(0, base)
				if lit := literals[v.A]; lit.known && lit.value > 0 && lit.value <= int64(32/width) {
					// Write exactly the allocation span. The next arena object
					// need not have padding we are free to modify.
					bytes, at := int(lit.value)*width, 0
					for at+16 <= bytes {
						put("\tstp xzr, xzr, [x0, #%d]\n", at)
						at += 16
					}
					if at+8 <= bytes {
						put("\tstr xzr, [x0, #%d]\n", at)
						at += 8
					}
					if at+4 <= bytes {
						put("\tstr wzr, [x0, #%d]\n", at)
						at += 4
					}
					for ; at < bytes; at++ {
						put("\tstrb wzr, [x0, #%d]\n", at)
					}
				} else {
					load(2, base+1)
					put("\tlsl x2, x2, #%d\n\tmov w1, #0\n\tbl _memset\n", shift)
				}
				continue
			case InitSliceView, RebindSliceView:
				sliceLane(9, v.A, 0)
				sliceLane(10, v.A, 1)
				target := sliceBase + 2*int(v.Imm)
				if f.isSliceRef(int(v.Imm)) {
					load(11, target)
					put("\tstp x9, x10, [x11]\n")
				} else {
					store(9, target)
					store(10, target+1)
				}
				continue
			case LenSlice:
				sliceLane(9, int(v.Imm), 1)
				write(9, b.Params+j)
				continue
			case CheckSliceIndex:
				read(9, v.A)
				sliceLane(10, int(v.Imm), 1)
				label := fmt.Sprintf("Lforge_slice_%d_%d_%d_ok", index, i, j)
				put("\tcmp w9, w10\n\tb.lo %s\n", label)
				put("\tsub sp, sp, #16\n\tstr x9, [sp]\n\tstr x10, [sp, #8]\n")
				put("\tadrp x0, Lforge_array_oob@PAGE\n\tadd x0, x0, Lforge_array_oob@PAGEOFF\n\tbl _printf\n\tadd sp, sp, #16\n")
				put("\tmov w0, #1\n\tbl _exit\n\tbrk #0\n%s:\n\tmov w9, w9\n", label)
				write(9, b.Params+j)
				continue
			case LoadTextSliceElement, StoreTextSliceElement:
				read(9, v.A)
				sliceLane(10, int(v.Imm), 0)
				put("\tadd x10, x10, x9, lsl #4\n")
				if v.Op == LoadTextSliceElement {
					put("\tldr x9, [x10]\n\tldr w11, [x10, #8]\n\tadrp x12, Lforge_text_%d_0@PAGE\n\tadd x12, x12, Lforge_text_%d_0@PAGEOFF\n\tcmp x11, #0\n\tcsel x9, x9, x12, ne\n", index, index)
					store(9, slots+v.B)
					store(11, textLenBase+v.B)
				} else {
					load(9, slots+v.B)
					load(11, textLenBase+v.B)
					put("\tstp x9, x11, [x10]\n")
				}
				continue
			case LoadSliceElement, StoreSliceElement:
				read(9, v.A)
				sliceLane(10, int(v.Imm), 0)
				width := f.sliceElementBytes(int(v.Imm))
				if v.Op == LoadSliceElement {
					if width == 1 {
						put("\tldrb w11, [x10, x9]\n")
					} else if width == 8 {
						put("\tldr x11, [x10, x9, lsl #3]\n")
					} else if f.SliceUnsigned&(1<<v.Imm) != 0 {
						put("\tldr w11, [x10, x9, lsl #2]\n")
					} else {
						put("\tldrsw x11, [x10, x9, lsl #2]\n")
					}
					write(11, b.Params+j)
				} else {
					read(11, v.B)
					if width == 1 {
						if f.sliceKind(int(v.Imm)) == sliceBool {
							put("\tcmp x11, #0\n\tcset w11, ne\n")
						}
						put("\tstrb w11, [x10, x9]\n")
					} else if width == 8 {
						put("\tstr x11, [x10, x9, lsl #3]\n")
					} else {
						put("\tstr w11, [x10, x9, lsl #2]\n")
					}
				}
				continue
			case CheckIndex:
				length := f.Arrays[v.Imm]
				if lit := literals[v.A]; lit.known && uint32(lit.value) < uint32(length) {
					staticIndexes[b.Params+j] = int(uint32(lit.value)) + 1
					continue
				}
				read(9, v.A)
				// Signed i32 negatives compare above any valid size when unsigned.
				label := fmt.Sprintf("Lforge_array_%d_%d_%d_ok", index, i, j)
				put("\tcmp w9, #%d\n\tb.lo %s\n", length, label)
				put("\tsub sp, sp, #16\n\tstr x9, [sp]\n\tmov x10, #%d\n\tstr x10, [sp, #8]\n", length)
				put("\tadrp x0, Lforge_array_oob@PAGE\n\tadd x0, x0, Lforge_array_oob@PAGEOFF\n\tbl _printf\n\tadd sp, sp, #16\n")
				put("\tmov w0, #1\n\tbl _exit\n\tbrk #0\n%s:\n\tmov w9, w9\n", label)
				write(9, b.Params+j)
				continue
			case LoadTextElement, StoreTextElement:
				base := f.TextArrayBases[int(v.Imm)]
				offsets := [2]int{slots, textLenBase}
				for _, start := range offsets {
					if fixed := staticIndexes[v.A]; fixed != 0 {
						at := start + base + fixed - 1
						if v.Op == LoadTextElement {
							load(11, at)
							store(11, start+v.B)
						} else {
							load(11, start+v.B)
							store(11, at)
						}
						continue
					}
					read(9, v.A)
					put("\tadd x10, sp, #%d\n", 8*(start+base))
					if v.Op == LoadTextElement {
						put("\tldr x11, [x10, x9, lsl #3]\n")
						store(11, start+v.B)
					} else {
						load(11, start+v.B)
						put("\tstr x11, [x10, x9, lsl #3]\n")
					}
				}
				continue
			case LoadElement, StoreElement:
				if offset := staticIndexes[v.A]; offset != 0 {
					slot := arraySlots[v.Imm] + offset - 1
					if v.Op == LoadElement {
						load(11, slot)
						write(11, b.Params+j)
					} else {
						read(11, v.B)
						store(11, slot)
					}
					continue
				}
				read(9, v.A)
				put("\tadd x10, sp, #%d\n", 8*arraySlots[v.Imm])
				if v.Op == LoadElement {
					put("\tldr x11, [x10, x9, lsl #3]\n")
					write(11, b.Params+j)
				} else {
					read(11, v.B)
					put("\tstr x11, [x10, x9, lsl #3]\n")
				}
				continue
			case CopyFixedToSlice:
				put("\tadd x9, sp, #%d\n", 8*arraySlots[v.A])
				sliceLane(10, int(v.Imm), 0)
				put("\tmov x11, #%d\n", f.Arrays[v.A])
				label := fmt.Sprintf("Lforge_fixed_to_slice_%d_%d_%d", index, i, j)
				put("%s:\n\tldr x12, [x9], #8\n", label)
				if f.sliceElementBytes(int(v.Imm)) == 4 {
					put("\tstr w12, [x10], #4\n")
				} else {
					put("\tstr x12, [x10], #8\n")
				}
				put("\tsubs x11, x11, #1\n\tb.ne %s\n", label)
				continue
			case CopyArray:
				if v.A != v.B {
					put("\tadd x9, sp, #%d\n\tadd x10, sp, #%d\n", 8*arraySlots[v.A], 8*arraySlots[v.B])
					n := f.Arrays[v.A]
					for k := 0; k+1 < n; k += 2 {
						put("\tldp x11, x12, [x10, #%d]\n\tstp x11, x12, [x9, #%d]\n", k*8, k*8)
					}
					if n%2 != 0 {
						put("\tldr x11, [x10, #%d]\n\tstr x11, [x9, #%d]\n", (n-1)*8, (n-1)*8)
					}
				}
				continue
			case PrintWord, PrintU64:
				// Darwin places the unnamed printf argument in the stack argument area.
				load(9, v.A)
				label := "Lforge_print_i64"
				if v.Op == PrintU64 {
					label = "Lforge_print_u64"
				}
				put("\tsub sp, sp, #16\n\tstr x9, [sp]\n\tadrp x0, %s@PAGE\n\tadd x0, x0, %s@PAGEOFF\n\tbl _printf\n\tadd sp, sp, #16\n", label, label)
				continue
			case EpochBegin:
				if needsRuntimeEpoch {
					put("\tbl ___aevix_epoch_begin\n")
					store(0, epochBase+int(v.Imm)-1)
				}
				// An iteration reuses static frame slots. Clear prior pointers
				// owned by this site before any source operation can load them.
				for slot := 0; slot < f.Cells; slot++ {
					if f.TextOwners[slot] == int(v.Imm) {
						put("\tadrp x9, Lforge_text_0@PAGE\n\tadd x9, x9, Lforge_text_0@PAGEOFF\n")
						store(9, slots+slot)
						put("\tstr xzr, [sp, #%d]\n", 8*(textLenBase+slot))
					}
				}
				continue
			case EpochEnd:
				if !needsRuntimeEpoch {
					continue
				}
				load(0, epochBase+int(v.Imm)-1)
				put("\tbl ___aevix_epoch_end\n")
				continue
			case ConditionWord:
				read(9, v.A)
				if v.Imm != 0 {
					put("\teor x9, x9, #1\n")
				}
				write(9, b.Params+j)
				continue
			case FilePut:
				load(0, v.A)
				load(1, slots+v.B)
				load(2, textLenBase+v.B)
				put("\tbl _%s\n\tcmp w0, #0\n\tcset x9, ne\n", linuxRuntimeName(v.Op))
				store(9, b.Params+j)
				continue
			case FileReplace, StartsText, EndsText, ContainsText:
				load(0, slots+v.A)
				load(1, textLenBase+v.A)
				load(2, slots+v.B)
				load(3, textLenBase+v.B)
				put("\tbl _%s\n\tcmp w0, #0\n\tcset x9, ne\n", linuxRuntimeName(v.Op))
				store(9, b.Params+j)
				continue
			case FileOpen, FileOpenChecked, FileAtomicOpen, StderrLine, StdoutPut:
				load(0, slots+v.A)
				load(1, textLenBase+v.A)
				if v.Op == StderrLine || v.Op == StdoutPut {
					fn := "___aevix_stderr_line"
					if v.Op == StdoutPut {
						fn = "___aevix_stdout_put"
					}
					put("\tbl %s\n\tcmp w0, #0\n\tcset x9, ne\n", fn)
				} else {
					fn := "_" + linuxRuntimeName(v.Op)
					put("\tbl %s\n\tsxtw x9, w0\n", fn)
				}
				store(9, b.Params+j)
				continue
			case DirOpen:
				load(0, slots+v.A)
				load(1, textLenBase+v.A)
				load(2, v.B)
				put("\tbl ___aevix_dir_open\n\tsxtw x9, w0\n")
				store(9, b.Params+j)
				continue
			case FileStatus, FileClose, FileAtomicCommit, DirStatus, DirClose:
				load(0, v.A)
				fn := "_" + linuxRuntimeName(v.Op)
				if v.Op == FileStatus || v.Op == DirStatus {
					put("\tbl %s\n\tsxtw x9, w0\n", fn)
				} else {
					put("\tbl %s\n\tcmp w0, #0\n\tcset x9, ne\n", fn)
				}
				store(9, b.Params+j)
				continue
			case FileStdin:
				put("\tbl ___aevix_file_stdin\n\tsxtw x9, w0\n")
				store(9, b.Params+j)
				continue
			case FileNext, FileContents, DirNext:
				load(0, v.B)
				if v.Op != DirNext {
					load(1, int(v.Imm))
					put("\tsub sp, sp, #16\n\tmov x2, sp\n\tadd x3, sp, #8\n")
				} else {
					put("\tsub sp, sp, #16\n\tmov x1, sp\n\tadd x2, sp, #8\n")
				}
				// The runtime writes a pointer and a 32-bit length through distinct addresses.
				put("\tbl _%s\n\tldr x9, [sp]\n\tldr w10, [sp, #8]\n\tadd sp, sp, #16\n", linuxRuntimeName(v.Op))
				// Empty runtime results may use NULL; normalize before any string operation.
				put("\tadrp x11, Lforge_text_0@PAGE\n\tadd x11, x11, Lforge_text_0@PAGEOFF\n\tcmp w10, #0\n\tcsel x9, x11, x9, eq\n")
				store(9, slots+v.A)
				store(10, textLenBase+v.A)
				continue
			case ArgText:
				dst := v.A
				label := fmt.Sprintf("Lforge_arg_%d_%d_%d", index, i, j)
				argv := func(reg int) {
					load(9, v.B)
					put("\tsxtw x9, w9\n\tadd x9, x9, #1\n\tadrp x11, Lforge_argv@PAGE\n\tldr x11, [x11, Lforge_argv@PAGEOFF]\n\tldr x%d, [x11, x9, lsl #3]\n", reg)
				}
				load(9, v.B)
				put("\ttbnz w9, #31, %s_empty\n\tadrp x10, Lforge_arg_count@PAGE\n\tldr w10, [x10, Lforge_arg_count@PAGEOFF]\n\tcmp w9, w10\n\tb.ge %s_empty\n", label, label)
				argv(0)
				put("\tbl _strlen\n")
				// Process arguments are bounded by the OS, below the arena's i32 size limit.
				store(0, textLenBase+dst)
				put("\tbl ___aevix_alloc\n")
				store(0, slots+dst)
				argv(1)
				load(2, textLenBase+dst)
				put("\tbl _memcpy\n\tb %s_done\n%s_empty:\n\tadrp x9, Lforge_text_0@PAGE\n\tadd x9, x9, Lforge_text_0@PAGEOFF\n", label, label)
				store(9, slots+dst)
				put("\tstr xzr, [sp, #%d]\n%s_done:\n", 8*(textLenBase+dst), label)
				continue
			case SetText:
				put("\tadrp x9, Lforge_text_%d_%d@PAGE\n\tadd x9, x9, Lforge_text_%d_%d@PAGEOFF\n", index, v.Imm, index, v.Imm)
				store(9, slots+v.A)
				put("\tmov x9, #%d\n", len(f.Texts[v.Imm]))
				store(9, textLenBase+v.A)
				continue
			case SelectTextLiteral:
				table := f.TextChoiceTables[v.Imm]
				count := len(table)
				label := fmt.Sprintf("Lforge_text_choice_%d_%d_%d", index, i, j)
				read(9, v.B)
				for k := 0; k < count; k++ {
					put("\tcmp x9, #%d\n\tb.eq %s_%d\n", k, label, k)
				}
				for k := -1; k < count; k++ {
					literal := 0
					if k >= 0 {
						literal = table[k]
						put("%s_%d:\n", label, k)
					}
					put("\tadrp x9, Lforge_text_%d_%d@PAGE\n\tadd x9, x9, Lforge_text_%d_%d@PAGEOFF\n", index, literal, index, literal)
					store(9, slots+v.A)
					put("\tmov x9, #%d\n", len(f.Texts[literal]))
					store(9, textLenBase+v.A)
					if k != count-1 {
						put("\tb %s_done\n", label)
					}
				}
				put("%s_done:\n", label)
				continue
			case CopyText:
				load(9, slots+v.B)
				load(10, textLenBase+v.B)
				store(9, slots+v.A)
				store(10, textLenBase+v.A)
				continue
			case EqCharAtText:
				label := fmt.Sprintf("Lforge_eq_byte_%d_%d_%d", index, i, j)
				load(9, int(v.Imm))
				load(10, textLenBase+v.A)
				load(11, textLenBase+v.B)
				put("\tcmp w9, w10\n\tb.hs %s_empty\n\tcmp x11, #1\n\tb.ne %s_no\n", label, label)
				load(10, slots+v.A)
				load(12, slots+v.B)
				put("\tldrb w9, [x10, w9, uxtw]\n\tldrb w10, [x12]\n\tcmp w9, w10\n\tcset x9, eq\n\tb %s_done\n%s_empty:\n\tcmp x11, #0\n\tcset x9, eq\n\tb %s_done\n%s_no:\n\tmov x9, #0\n%s_done:\n", label, label, label, label, label)
				store(9, b.Params+j)
				continue
			case EqText:
				label := fmt.Sprintf("Lforge_eq_text_%d_%d_%d", index, i, j)
				load(2, textLenBase+v.A)
				load(9, textLenBase+v.B)
				put("\tcmp x2, x9\n\tb.ne %s_no\n", label)
				load(0, slots+v.A)
				load(1, slots+v.B)
				put("\tbl _memcmp\n\tcmp w0, #0\n\tcset x9, eq\n\tb %s_done\n%s_no:\n\tmov x9, #0\n%s_done:\n", label, label, label)
				store(9, b.Params+j)
				continue
			case ConcatText:
				left, right, dst := v.B, int(v.Imm), v.A
				label := fmt.Sprintf("Lforge_concat_%d_%d_%d", index, i, j)
				load(0, textLenBase+left)
				load(9, textLenBase+right)
				put("\tadd x0, x0, x9\n\tlsr x9, x0, #31\n\tcbz x9, %s_alloc\n", label)
				// The Aevix arena accepts only nonnegative signed i32 allocation sizes.
				// Send overflow to its normal allocation-failure path without truncating.
				put("\tmov w0, #-1\n\tbl ___aevix_alloc\n\tbrk #0\n%s_alloc:\n", label)
				store(0, textLenBase+dst)
				put("\tbl ___aevix_alloc\n")
				store(0, slots+dst)
				load(1, slots+left)
				load(2, textLenBase+left)
				put("\tbl _memcpy\n")
				load(0, slots+dst)
				load(9, textLenBase+left)
				put("\tadd x0, x0, x9\n")
				load(1, slots+right)
				load(2, textLenBase+right)
				put("\tbl _memcpy\n")
				continue
			case ByteAt:
				load(9, v.B)
				load(10, textLenBase+v.A)
				label := fmt.Sprintf("Lforge_byte_at_%d_%d_%d", index, i, j)
				// Unsigned bounds also exclude negative i32 indexes.
				put("\tcmp w9, w10\n\tb.hs %s_bad\n", label)
				load(11, slots+v.A)
				put("\tldrb w9, [x11, w9, uxtw]\n\tb %s_done\n%s_bad:\n\tmov x9, #-1\n%s_done:\n", label, label, label)
				store(9, b.Params+j)
				continue
			case PrintTextIndex:
				read(9, v.B)
				load(10, textLenBase+v.A)
				label := fmt.Sprintf("Lforge_text_index_%d_%d_%d_ok", index, i, j)
				put("\tcmp w9, w10\n\tb.lo %s\n", label)
				put("\tsub sp, sp, #16\n\tstr x9, [sp]\n\tstr x10, [sp, #8]\n")
				put("\tadrp x0, Lforge_array_oob@PAGE\n\tadd x0, x0, Lforge_array_oob@PAGEOFF\n\tbl _printf\n\tadd sp, sp, #16\n")
				put("\tmov w0, #1\n\tbl _exit\n\tbrk #0\n%s:\n", label)
				load(11, slots+v.A)
				put("\tldrb w0, [x11, w9, uxtw]\n\tbl _putchar\n")
				continue
			case FormatIntegerText:
				load(0, v.B)
				fn := "___aevix_int_to_str"
				if v.Imm == textSigned64 {
					fn = "___aevix_i64_to_str"
				} else if v.Imm == textUnsigned64 {
					fn = "___aevix_u64_to_str"
				}
				put("\tsub sp, sp, #16\n\tmov x1, sp\n\tadd x2, sp, #8\n\tbl %s\n\tldr x9, [sp]\n\tldr w10, [sp, #8]\n\tadd sp, sp, #16\n", fn)
				store(9, slots+v.A)
				store(10, textLenBase+v.A)
				continue
			case BytesToText:
				sliceLane(0, v.B, 0)
				sliceLane(1, v.B, 1)
				load(2, int(v.Imm))
				put("\tsub sp, sp, #16\n\tmov x3, sp\n\tadd x4, sp, #8\n\tbl ___aevix_string_from_bytes\n\tldr x9, [sp]\n\tldr w10, [sp, #8]\n\tadd sp, sp, #16\n")
				put("\tadrp x11, Lforge_text_%d_0@PAGE\n\tadd x11, x11, Lforge_text_%d_0@PAGEOFF\n\tcmp w10, #0\n\tcsel x9, x11, x9, eq\n", index, index)
				store(9, slots+v.A)
				store(10, textLenBase+v.A)
				continue
			case CharAtText:
				load(0, slots+v.B)
				load(1, textLenBase+v.B)
				load(2, int(v.Imm))
				put("\tsub sp, sp, #16\n\tmov x3, sp\n\tadd x4, sp, #8\n\tbl ___aevix_char_at\n\tldr x9, [sp]\n\tldr w10, [sp, #8]\n\tadd sp, sp, #16\n")
				put("\tadrp x11, Lforge_text_%d_0@PAGE\n\tadd x11, x11, Lforge_text_%d_0@PAGEOFF\n\tcmp w10, #0\n\tcsel x9, x11, x9, eq\n", index, index)
				store(9, slots+v.A)
				store(10, textLenBase+v.A)
				continue
			case SubstrText:
				start, count := textRangeOperands(v.Imm)
				load(0, slots+v.B)
				load(1, textLenBase+v.B)
				load(2, start)
				load(3, count)
				put("\tsub sp, sp, #16\n\tmov x4, sp\n\tadd x5, sp, #8\n\tbl ___aevix_substr\n\tldr x9, [sp]\n\tldr w10, [sp, #8]\n\tadd sp, sp, #16\n")
				put("\tadrp x11, Lforge_text_0@PAGE\n\tadd x11, x11, Lforge_text_0@PAGEOFF\n\tcmp w10, #0\n\tcsel x9, x11, x9, eq\n")
				store(9, slots+v.A)
				store(10, textLenBase+v.A)
				continue
			case ParseTextI32, StringHash:
				load(0, slots+v.A)
				load(1, textLenBase+v.A)
				put("\tbl _%s\n\tsxtw x9, w0\n", linuxRuntimeName(v.Op))
				store(9, b.Params+j)
				continue
			case LenText:
				load(9, textLenBase+v.A)
				store(9, b.Params+j)
				continue
			case PrintTextCell:
				load(9, slots+v.A)
				load(10, textLenBase+v.A)
				put("\tsub sp, sp, #16\n\tstr x10, [sp]\n\tstr x9, [sp, #8]\n\tadrp x0, Lforge_print_span@PAGE\n\tadd x0, x0, Lforge_print_span@PAGEOFF\n\tbl _printf\n\tadd sp, sp, #16\n")
				continue
			case PrintText:
				// The string is always data; embedded percent signs cannot become format directives.
				put("\tadrp x9, Lforge_text_%d_%d@PAGE\n\tadd x9, x9, Lforge_text_%d_%d@PAGEOFF\n", index, v.Imm, index, v.Imm)
				emitDarwinPrintString(out)
				continue
			case PrintSpace, PrintLine:
				ch := 32
				if v.Op == PrintLine {
					ch = 10
				}
				put("\tmov w0, #%d\n\tbl _putchar\n", ch)
				continue
			}
			if v.Op == Call {
				call := b.Calls[j]
				lane, textPair := 0, textArgBase
				packed := functions[call.Callee].packedTextArguments()
				for arg, value := range call.Args {
					if slot, ok := call.Texts[arg]; ok {
						if packed {
							load(9, slots+slot)
							load(10, textLenBase+slot)
							store(9, textPair)
							store(10, textPair+1)
							if offset := 8 * textPair; offset <= 4095 {
								put("\tadd x%d, sp, #%d\n", lane, offset)
							} else {
								emitDarwinWord(out, 11, uint64(offset))
								put("\tadd x%d, sp, x11\n", lane)
							}
							textPair += 2
							lane++
						} else {
							load(lane, slots+slot)
							load(lane+1, textLenBase+slot)
							lane += 2
						}
						continue
					}
					if id, ok := call.Slices[arg]; ok {
						base := sliceBase + 2*id
						if f.isSliceRef(id) {
							load(lane, base)
						} else {
							put("\tadd x%d, sp, #%d\n", lane, 8*base)
						}
						lane++
						continue
					}
					if ref, ok := call.Refs[arg]; ok {
						addr(lane, ref)
					} else {
						load(lane, value)
					}
					lane++
				}
				put("\tbl Lforge_function_%d\n", call.Callee)
				if call.TextOut != 0 {
					out := call.TextOut - 1
					if call.SliceOut != 0 {
						store(6, slots+out)
						store(7, textLenBase+out)
					} else {
						store(0, slots+out)
						store(1, textLenBase+out)
					}
				}
				if call.SliceOut != 0 {
					base := sliceBase + 2*(call.SliceOut-1)
					store(0, base)
					store(1, base+1)
					if call.SliceOut2 != 0 {
						second := sliceBase + 2*(call.SliceOut2-1)
						store(2, second)
						store(3, second+1)
					}
					if call.SliceOut3 != 0 {
						third := sliceBase + 2*(call.SliceOut3-1)
						store(4, third)
						store(5, third+1)
					}
					if call.SliceOut4 != 0 {
						fourth := sliceBase + 2*(call.SliceOut4-1)
						store(6, fourth)
						store(7, fourth+1)
					}
				} else if call.TextOut == 0 && !functions[call.Callee].Void {
					store(0, b.Params+j)
				}
				continue
			}
			if v.Op == LoadCell || v.Op == StoreCell {
				ref := b.Memory[j]
				if !ref.Incoming && cellRegs[ref.Index] != 0 {
					reg := cellRegs[ref.Index]
					if v.Op == LoadCell {
						write(reg, b.Params+j)
					} else {
						read(reg, v.A)
					}
					continue
				}
				addr(10, ref)
				if v.Op == LoadCell {
					dest := temps[b.Params+j]
					if dest == 0 {
						dest = 9
					}
					put("\tldr x%d, [x10]\n", dest)
					write(dest, b.Params+j)
				} else {
					reg := operand(9, v.A)
					put("\tstr x%d, [x10]\n", reg)
				}
				continue
			}
			dest := temps[b.Params+j]
			if dest == 0 {
				dest = 9
			}
			if v.Op == Const {
				emitDarwinWord(out, dest, uint64(v.Imm))
			} else {
				switch v.Op {
				case CheckNonnegative:
					src := operand(9, v.A)
					label := fmt.Sprintf("Lforge_nonnegative_%d_%d_%d", index, i, j)
					put("\ttbz x%d, #63, %s\n\tbl ___aevix_invalid_numeric_conversion\n\tbrk #0\n%s:\n", src, label, label)
					if dest != src {
						put("\tmov x%d, x%d\n", dest, src)
					}
				case CheckI32, CheckU32, CheckU8:
					src := operand(9, v.A)
					label := fmt.Sprintf("Lforge_i32_%d_%d_%d", index, i, j)
					if v.Op == CheckI32 {
						put("\tsxtw x10, w%d\n", src)
					} else if v.Op == CheckU8 {
						put("\tuxtb w10, w%d\n", src)
					} else {
						put("\tmov w10, w%d\n", src)
					}
					put("\tcmp x%d, x10\n\tb.eq %s\n", src, label)
					put("\tbl ___aevix_invalid_numeric_conversion\n\tbrk #0\n%s:\n\tmov x%d, x10\n", label, dest)
				case ZeroU32:
					src := operand(9, v.A)
					put("\tmov w%d, w%d\n", dest, src)
				case SignI32:
					src := operand(9, v.A)
					put("\tsxtw x%d, w%d\n", dest, src)
				case Add, Sub, Mul:
					a, b := operand(9, v.A), operand(10, v.B)
					op := "add"
					if v.Op == Sub {
						op = "sub"
					} else if v.Op == Mul {
						op = "mul"
					}
					put("\t%s x%d, x%d, x%d\n", op, dest, a, b)
				case ArgCount:
					put("\tadrp x9, Lforge_arg_count@PAGE\n\tldrsw x%d, [x9, Lforge_arg_count@PAGEOFF]\n", dest)
				case UDiv64:
					read(9, v.A)
					read(10, v.B)
					divisor := literals[v.B]
					if !divisor.known || divisor.value == 0 {
						label := fmt.Sprintf("Lforge_arith_%d_%d_%d_ok", index, i, j)
						put("\tcbnz x10, %s\n\tmov w0, #0\n\tbl ___aevix_invalid_integer_arithmetic\n\tbrk #0\n%s:\n", label, label)
					}
					put("\tudiv x%d, x9, x10\n", dest)
				case UDiv32, URem32:
					read(9, v.A)
					read(10, v.B)
					divisor := literals[v.B]
					if !divisor.known || uint32(divisor.value) == 0 {
						label := fmt.Sprintf("Lforge_arith_%d_%d_%d_ok", index, i, j)
						put("\tcbnz w10, %s\n\tmov w0, #0\n\tbl ___aevix_invalid_integer_arithmetic\n\tbrk #0\n%s:\n", label, label)
					}
					if v.Op == UDiv32 {
						put("\tudiv w%d, w9, w10\n", dest)
					} else {
						put("\tudiv w11, w9, w10\n\tmsub w%d, w11, w10, w9\n", dest)
					}
				case SDiv32, SRem32:
					read(9, v.A)
					read(10, v.B)
					literal := literals[v.B]
					divisor := int32(literal.value)
					if !i32Positives[v.B] && (!literal.known || divisor == 0 || divisor == -1) {
						label := fmt.Sprintf("Lforge_arith_%d_%d_%d", index, i, j)
						emitDarwinDivGuard(out, label, true)
					}
					if v.Op == SDiv32 {
						put("\tsdiv w11, w9, w10\n")
					} else {
						put("\tsdiv w11, w9, w10\n\tmsub w11, w11, w10, w9\n")
					}
					put("\tsxtw x%d, w11\n", dest)
				case SDiv, SRem:
					read(9, v.A)
					read(10, v.B)
					dest = 9
					divisor := literals[v.B]
					if !divisor.known || divisor.value == 0 || divisor.value == -1 {
						label := fmt.Sprintf("Lforge_arith_%d_%d_%d", index, i, j)
						emitDarwinDivGuard(out, label, false)
					}
					if multiplier, shift, ok := reciprocalI64(divisor.value); !opts.DisableReciprocalI64 && divisor.known && ok {
						// The unsigned reciprocal occupies all 64 bits. SMULH
						// treats it as negative, so restore the omitted x * 2^64
						// contribution before the shift. Finally round toward zero.
						magicReg := reciprocalReg
						if magicReg == 0 || multiplier != loopMultiplier {
							magicReg = 12
							emitDarwinWord(out, magicReg, multiplier)
						}
						put("\tsmulh x11, x9, x%d\n\tadd x11, x11, x9\n", magicReg)
						if shift != 0 {
							put("\tasr x11, x11, #%d\n", shift)
						}
						put("\tsub x11, x11, x9, asr #63\n")
						if v.Op == SDiv {
							put("\tmov x9, x11\n")
						} else {
							put("\tmsub x9, x11, x10, x9\n")
						}
					} else if v.Op == SDiv {
						put("\tsdiv x9, x9, x10\n")
					} else {
						put("\tsdiv x11, x9, x10\n\tmsub x9, x11, x10, x9\n")
					}
				case Eq, Ult, Slt, Slt32:
					cond := "eq"
					if v.Op == Ult {
						cond = "lo"
					} else if v.Op == Slt || v.Op == Slt32 {
						cond = "lt"
					}
					a, b := operand(9, v.A), operand(10, v.B)
					if v.Op == Slt32 {
						put("\tcmp w%d, w%d\n", a, b)
					} else {
						put("\tcmp x%d, x%d\n", a, b)
					}
					put("\tcset x%d, %s\n", dest, cond)
				}
			}
			write(dest, b.Params+j)
		}
		switch b.End.Op {
		case Exit:
			read(0, b.End.Value)
			put("\tbl _exit\n\tbrk #0\n")
		case Ret:
			if f.TextResult && f.SliceResult != 0 {
				load(6, slots+b.End.Text-1)
				load(7, textLenBase+b.End.Text-1)
			}
			if f.TextResult && f.SliceResult == 0 {
				load(0, slots+b.End.Value)
				load(1, textLenBase+b.End.Value)
			} else if f.SliceResult != 0 {
				base := sliceBase + 2*b.End.Value
				load(0, base)
				load(1, base+1)
				if f.SliceResult2 != 0 {
					second := sliceBase + 2*(b.End.Slice2-1)
					load(2, second)
					load(3, second+1)
				}
				if f.SliceResult3 != 0 {
					third := sliceBase + 2*(b.End.Slice3-1)
					load(4, third)
					load(5, third+1)
				}
				if f.SliceResult4 != 0 {
					fourth := sliceBase + 2*(b.End.Slice4-1)
					load(6, fourth)
					load(7, fourth+1)
				}
			} else if !f.Void {
				read(0, b.End.Value)
				if f.I32Result {
					put("\tsxtw x0, w0\n")
				} else if f.U32Result {
					put("\tmov w0, w0\n")
				}
			}
			for i := 0; i < savedRegs; i++ {
				load(19+i, savedBase+i)
			}
			for i := 0; i < savedFPRegs; i++ {
				put("\tldr d%d, [sp, #%d]\n", 8+i, 8*(savedFPBase+i))
			}
			adjustFrame("add")
			if nonLeaf {
				put("\tldp x29, x30, [sp], #16\n")
			}
			put("\tret\n")
		case Jump:
			edge(b.End.Yes, read, &temps)
		case Branch:
			read(9, b.End.Value)
			put("\tcbz x9, Lforge_else_%d_%d\n", index, i)
			edge(b.End.Yes, read, &temps)
			put("Lforge_else_%d_%d:\n", index, i)
			edge(b.End.No, read, &temps)
		}
	}
}

func emitDarwinPrintString(out *strings.Builder) {
	out.WriteString("\tsub sp, sp, #16\n\tstr x9, [sp]\n\tadrp x0, Lforge_print_str@PAGE\n\tadd x0, x0, Lforge_print_str@PAGEOFF\n\tbl _printf\n\tadd sp, sp, #16\n")
}

func emitDarwinWord(out *strings.Builder, reg int, value uint64) {
	fmt.Fprintf(out, "\tmovz x%d, #%d\n", reg, uint16(value))
	for shift := 16; shift < 64; shift += 16 {
		if part := uint16(value >> shift); part != 0 {
			fmt.Fprintf(out, "\tmovk x%d, #%d, lsl #%d\n", reg, part, shift)
		}
	}
}

func emitDarwinDivGuard(out *strings.Builder, label string, narrow bool) {
	// ARM defines zero and signed-overflow results; Aevix diagnoses them.
	reg, shift := "x", 48
	if narrow {
		reg, shift = "w", 16
	}
	fmt.Fprintf(out, "\tcbz %s10, %s_zero\n\tcmn %s10, #1\n\tb.ne %s_ok\n", reg, label, reg, label)
	fmt.Fprintf(out, "\tmovz %s11, #32768, lsl #%d\n\tcmp %s9, %s11\n\tb.ne %s_ok\n", reg, shift, reg, reg, label)
	fmt.Fprintf(out, "\tmov w0, #1\n\tb %s_fail\n%s_zero:\n\tmov w0, #0\n", label, label)
	fmt.Fprintf(out, "%s_fail:\n\tbl ___aevix_invalid_integer_arithmetic\n\tbrk #0\n%s_ok:\n", label, label)
}
