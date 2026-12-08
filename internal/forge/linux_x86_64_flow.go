package forge

import (
	"fmt"
	"io"
	"strings"
)

// EmitLinuxX8664Flow implements standalone scalar verified control flow.
func EmitLinuxX8664Flow(w io.Writer, f Flow) error {
	if err := f.Verify(); err != nil {
		return err
	}
	return EmitLinuxX8664Module(w, Module{Functions: []Flow{f}})
}

// EmitLinuxX8664Module emits checked scalar System V functions or numeric
// programs with selected runtime calls and verified local aggregate storage.
func EmitLinuxX8664Module(w io.Writer, m Module) error {
	if err := m.Verify(); err != nil {
		return err
	}
	hasArgCount, hasArgv := false, false
	for i, f := range m.Functions {
		if _, ok := m.Native[i]; ok {
			continue
		}
		if err := checkLinuxScalarFlow(f, m.Program, i == m.Entry); err != nil {
			return fmt.Errorf("function %d: %w", i, err)
		}
		for _, b := range f.Blocks {
			for _, c := range b.Calls {
				if m.Program && c.Callee == m.Entry {
					return fmt.Errorf("synthetic Linux program entry cannot be called")
				}
			}
			for _, v := range b.Values {
				hasArgCount = hasArgCount || v.Op == ArgCount || v.Op == ArgText
				hasArgv = hasArgv || v.Op == ArgText
			}
		}
	}
	var out strings.Builder
	out.WriteString(".text\n")
	for i, f := range m.Functions {
		if spec, ok := m.Native[i]; ok {
			emitLinuxNativeThunk(&out, i, spec)
			continue
		}
		emitLinuxScalarFlow(&out, f, i, m.Entry, len(m.Functions) > 1, m.Program, m.Functions, hasArgCount && i == m.Entry, hasArgv && i == m.Entry)
	}
	if m.Program {
		out.WriteString(".section .rodata\n.Lforge_linux_print_i64:\n.asciz \"%lld\"\n.Lforge_linux_print_u64:\n.asciz \"%llu\"\n.Lforge_linux_print_f64:\n.asciz \"%f\"\n.Lforge_linux_print_span:\n.asciz \"%.*s\"\n.Lforge_linux_text_empty:\n.byte 0\n.Lforge_linux_array_oob:\n.asciz \"array index %d out of bounds (size %d)\\n\"\n")
		for index, f := range m.Functions {
			for i, t := range f.Texts {
				fmt.Fprintf(&out, ".Lforge_linux_text_%d_%d:\n", index, i)
				for k := 0; k < len(t); k++ {
					fmt.Fprintf(&out, ".byte %d\n", t[k])
				}
				out.WriteString(".byte 0\n")
			}
		}
	}
	if hasArgCount {
		out.WriteString(".bss\n.p2align 2\n.Lforge_linux_arg_count:\n.zero 4\n")
	}
	if hasArgv {
		out.WriteString(".bss\n.p2align 3\n.Lforge_linux_argv:\n.zero 8\n")
	}
	out.WriteString(".section .note.GNU-stack,\"\",@progbits\n")
	n, err := io.WriteString(w, out.String())
	if err == nil && n != out.Len() {
		return io.ErrShortWrite
	}
	return err
}

func checkLinuxScalarFlow(f Flow, program, entry bool) error {
	textOK := program || len(f.Texts) == 0 && f.TextCells == 0

	if (f.Void && (!program || entry)) || ((!program || entry) && (f.F32Args|f.F64Args != 0 || f.FloatResult != 0)) || ((!program || entry) && f.RefMask != 0) ||
		(!program && (f.I32Args|f.U32Args|f.U64Args != 0 || f.I32Result || f.U32Result || f.U64Result)) ||
		(!program && (f.F32Cells|f.F64Cells != 0 || len(f.Arrays) != 0 || f.Epochs != 0 || f.Slices != 0)) || !textOK ||
		(!program && len(f.TextParams) != 0) || ((!program || entry) && len(f.SliceParams) != 0) {
		return fmt.Errorf("unsupported Linux x86-64 entry or private signature")
	}
	for _, b := range f.Blocks {
		for _, v := range b.Values {
			switch v.Op {
			case Const, Add, Sub, Mul, Eq, Ult, Slt, Slt32, ConditionWord, SignI32, ZeroU32, Call, LoadCell, StoreCell:
			case F64Const, LoadF64, StoreF64, AddF64, SubF64, MulF64, DivF64, NegF64, SqrtF64, FloorF64, CeilF64, MathUnaryF64, PowF64, CmpF64, PrintF64,
				F32Const, LoadF32, StoreF32, AddF32, SubF32, MulF32, DivF32, NegF32, CmpF32, PrintF32, WidenF32, NarrowF64, SignedToF32, SignedToF64, UnsignedToF32, UnsignedToF64, FloatToI32, FloatToU32:
				if !program {
					return fmt.Errorf("Linux floating operations require a standalone program")
				}
			case SDiv, SRem, SDiv32, SRem32, UDiv32, UDiv64, URem32, CheckI32, CheckU32, CheckU8, CheckNonnegative:
				if !program {
					return fmt.Errorf("checked Linux integer operations require a standalone program")
				}
			case CheckIndex, LoadElement, StoreElement, LoadTextElement, StoreTextElement, CopyArray, CopyFixedToSlice, AllocSlice, SplitText, JoinText, InitSliceView, RebindSliceView, InitEmptySlice, LenSlice, CheckSliceIndex, LoadSliceElement, StoreSliceElement, LoadTextSliceElement, StoreTextSliceElement:
				if !program {
					return fmt.Errorf("checked Linux arrays require a standalone program")
				}
			case ArgText:
				if !program {
					return fmt.Errorf("Linux argument text requires a standalone program")
				}
			case PrintWord, PrintU64, PrintSpace, PrintLine, ArgCount, SetText, SelectTextLiteral, CopyText, LenText, ByteAt, PrintTextIndex, PrintText, PrintTextCell, EqText, EqCharAtText, SubstrText, CharAtText, BytesToText, ParseTextI32, StringHash, FileOpen, FileOpenChecked, FileAtomicOpen, FileStatus, FileClose, FilePut, FileAtomicCommit, FileStdin, FileContents, FileNext, DirOpen, DirStatus, DirClose, DirNext, StderrLine, StdoutPut, EpochBegin, EpochEnd, ConcatText, FormatIntegerText, FileReplace, StartsText, EndsText, ContainsText:
				if !program {
					return fmt.Errorf("Linux process operations require a standalone program")
				}
			default:
				return fmt.Errorf("unsupported Linux x86-64 flow opcode %d", v.Op)
			}
		}
		switch b.End.Op {
		case Ret, Jump, Branch:
		case Exit:
			if !program {
				return fmt.Errorf("Linux exit requires a standalone program")
			}
		default:
			return fmt.Errorf("unsupported Linux x86-64 terminator %d", b.End.Op)
		}
	}
	return nil
}

func emitLinuxScalarFlow(out *strings.Builder, f Flow, index, entry int, module, program bool, functions []Flow, captureArgCount, captureArgv bool) {
	slots, scratch := 0, 0
	hasCall := false
	for _, b := range f.Blocks {
		slots = max(slots, b.Params+len(b.Values))
		scratch = max(scratch, b.Params)
		// A private Exit invokes libc even when the body contains no calls.
		hasCall = hasCall || len(b.Calls) != 0 || (index != entry && b.End.Op == Exit)
		for _, v := range b.Values {
			hasCall = hasCall || v.Op == MathUnaryF64 || v.Op == PowF64 || v.Op == PrintTextIndex || v.Op == FloorF64 || v.Op == CeilF64 || v.Op == CheckIndex || v.Op == CheckSliceIndex || v.Op == EqText || v.Op == PrintWord || v.Op == PrintU64 || v.Op == PrintF64 || v.Op == PrintF32 || v.Op == PrintSpace || v.Op == PrintLine || v.Op == PrintText || v.Op == PrintTextCell || v.Op == ArgText || linuxRuntimeName(v.Op) != ""
		}
	}
	put := func(format string, args ...any) { fmt.Fprintf(out, format, args...) }
	argSlots, textArgWords := 0, 0
	if hasCall {
		argSlots = 2 // preserve the usual frame size for existing layouts
		for _, b := range f.Blocks {
			for _, call := range b.Calls {
				lanes := len(call.Args)
				if functions[call.Callee].packedTextArguments() {
					textArgWords = max(textArgWords, 2*len(call.Texts))
				} else {
					lanes += len(call.Texts)
				}
				argSlots = max(argSlots, lanes-len(x8664ArgRegs))
			}
		}
	}
	textSlots := 0
	if f.TextCells != 0 {
		textSlots = f.Cells
	}
	arrayStart := argSlots + slots + scratch + f.Cells + textSlots + f.Epochs
	lastSlot := arrayStart
	var arrayOffsets [64]int
	for i, length := range f.Arrays {
		arrayOffsets[i] = 8 * lastSlot
		lastSlot += length
	}
	sliceStart := lastSlot
	lastSlot += 2 * f.Slices
	slicePtr := func(i int64) int { return 8 * (sliceStart + 2*int(i)) }
	sliceLen := func(i int64) int { return slicePtr(i) + 8 }
	loadSlice := func(reg string, id int64, member int) {
		if f.isSliceRef(int(id)) {
			put("\tmovq %d(%%rsp), %s\n\tmovq %d(%s), %s\n", slicePtr(id), reg, 8*member, reg, reg)
		} else {
			put("\tmovq %d(%%rsp), %s\n", slicePtr(id)+8*member, reg)
		}
	}
	// A block's SSA scratch slots are reused after each edge. Incoming
	// references must remain valid for the entire call, like locals.
	refStart := lastSlot
	if f.RefMask != 0 {
		lastSlot += f.Blocks[0].Params
	}
	refSlot := func(i int) int { return 8 * (refStart + i) }
	textArgBase := lastSlot
	lastSlot += textArgWords
	frame := (8*lastSlot + 15) &^ 15
	if hasCall {
		// SysV enters with rsp == 8 (mod 16); align before making a call.
		frame += 8
	}
	slot := func(i int) int { return 8 * (argSlots + i) }
	cell := func(i int) int { return slot(slots + scratch + i) }
	textLen := func(i int) int { return cell(f.Cells + i) }
	epoch := func(site int) int { return cell(f.Cells + textSlots + site - 1) }
	scope := ""
	if module {
		scope = fmt.Sprintf("%d_", index)
	}
	fn := fmt.Sprintf(".Lforge_linux_func_%d", index)
	symbol := fn
	if index == entry {
		symbol = "aevix_forge_entry"
		if program {
			symbol = "main"
		}
		put(".globl %s\n", symbol)
	}
	put(".p2align 4\n.type %s,@function\n", symbol)
	if index == entry {
		put("%s:\n", symbol)
	}
	put("%s:\n\tsubq $%d, %%rsp\n", fn, frame)
	if captureArgCount {
		// SysV main receives argc in edi; Aevix excludes argv[0].
		put("\tmovl %%edi, %%eax\n\tsubl $1, %%eax\n\tmovl %%eax, .Lforge_linux_arg_count(%%rip)\n")
	}
	if captureArgv {
		put("\tmovq %%rsi, .Lforge_linux_argv(%%rip)\n")
	}
	for i := 0; i < f.Cells; i++ {
		if f.TextCells&(uint64(1)<<i) != 0 {
			put("\tleaq .Lforge_linux_text_empty(%%rip), %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq $0, %d(%%rsp)\n", cell(i), textLen(i))
		} else {
			put("\tmovq $0, %d(%%rsp)\n", cell(i))
		}
	}
	for i := arrayStart; i < lastSlot; i++ {
		put("\tmovq $0, %d(%%rsp)\n", 8*i)
	}
	// Private by-value integer lanes use the same physical registers and
	// stack slots. Canonicalize low 32 bits independently of the caller.
	incoming := func(lane, dest int, mode Op) {
		var source string
		if lane < len(x8664ArgRegs) {
			if mode == SignI32 || mode == ZeroU32 {
				source = x8664ArgRegs32[lane]
			} else {
				put("\tmovq %s, %d(%%rsp)\n", x8664ArgRegs[lane], dest)
				return
			}
		} else {
			source = fmt.Sprintf("%d(%%rsp)", frame+8+8*(lane-len(x8664ArgRegs)))
		}
		switch mode {
		case SignI32:
			put("\tmovslq %s, %%rax\n", source)
		case ZeroU32:
			put("\tmovl %s, %%eax\n", source)
		default:
			put("\tmovq %s, %%rax\n", source)
		}
		put("\tmovq %%rax, %d(%%rsp)\n", dest)
	}
	// Private floating lanes use the independent SysV XMM bank;
	// they do not consume integer lanes or their stack spill positions.
	lane, floatingLane := 0, 0
	for i := 0; i < f.Blocks[0].Params; i++ {
		switch {
		case f.F32Args&(1<<i) != 0:
			put("\tmovd %%xmm%d, %%eax\n\tmovq %%rax, %d(%%rsp)\n", floatingLane, slot(i))
			floatingLane++
			continue
		case f.F64Args&(1<<i) != 0:
			put("\tmovq %%xmm%d, %d(%%rsp)\n", floatingLane, slot(i))
			floatingLane++
			continue
		}
		if x, ok := f.TextParams[i]; ok {
			incoming(lane, cell(x), LoadCell)
			if f.packedTextArguments() {
				put("\tmovq %d(%%rsp), %%rax\n\tmovq (%%rax), %%r10\n\tmovq 8(%%rax), %%r11\n\tmovq %%r10, %d(%%rsp)\n\tmovq %%r11, %d(%%rsp)\n", cell(x), cell(x), textLen(x))
				lane++
			} else {
				incoming(lane+1, textLen(x), LoadCell)
				lane += 2
			}
			continue
		}
		if id, ok := f.SliceParams[i]; ok {
			base := slicePtr(int64(id))
			incoming(lane, base, LoadCell)
			if !f.isSliceRef(id) {
				put("\tmovq %d(%%rsp), %%rax\n\tmovq (%%rax), %%r10\n\tmovq 8(%%rax), %%r11\n\tmovq %%r10, %d(%%rsp)\n\tmovq %%r11, %d(%%rsp)\n", base, base, base+8)
			}
			lane++
			continue
		}
		if f.RefMask&(1<<i) != 0 {
			incoming(lane, refSlot(i), LoadCell)
			lane++
			continue
		}
		mode := LoadCell
		if f.I32Args&(1<<i) != 0 {
			mode = SignI32
		} else if f.U32Args&(1<<i) != 0 {
			mode = ZeroU32
		}
		incoming(lane, slot(i), mode)
		lane++
	}
	edge := func(e Edge) {
		// First capture all incoming words. Updating the target slots may
		// otherwise overwrite an unread source during swaps or back edges.
		for i, arg := range e.Args {
			put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n", slot(arg), slot(slots+i))
		}
		for i := range e.Args {
			put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n", slot(slots+i), slot(i))
		}
		put("\tjmp .Lforge_linux_block_%s%d\n", scope, e.To)
	}
	for i, b := range f.Blocks {
		put(".Lforge_linux_block_%s%d:\n", scope, i)
		var floats linuxLocalFloatConstants
		for j, v := range b.Values {
			if folded := floats.track(v, b.Params+j); folded.known {
				put("\tmovabsq $0x%x, %%rax\n\tmovq %%rax, %d(%%rsp)\n", uint64(folded.value), slot(b.Params+j))
				continue
			}
			switch v.Op {
			case F64Const, LoadF64, StoreF64, AddF64, SubF64, MulF64, DivF64, NegF64, SqrtF64, FloorF64, CeilF64, MathUnaryF64, PowF64, CmpF64, PrintF64,
				F32Const, LoadF32, StoreF32, AddF32, SubF32, MulF32, DivF32, NegF32, CmpF32, PrintF32, WidenF32, NarrowF64, SignedToF32, SignedToF64, UnsignedToF32, UnsignedToF64, FloatToI32, FloatToU32:
				if !emitLinuxLocalFloat(out, v, slot, cell, fmt.Sprintf(".Lforge_linux_fp_%d_%d_%d", index, i, j)) {
					continue
				}
			case Const:
				put("\tmovabsq $0x%x, %%rax\n", uint64(v.Imm))
			case Add, Sub, Mul:
				mnemonic := "addq"
				if v.Op == Sub {
					mnemonic = "subq"
				} else if v.Op == Mul {
					mnemonic = "imulq"
				}
				put("\tmovq %d(%%rsp), %%rax\n\t%s %d(%%rsp), %%rax\n", slot(v.A), mnemonic, slot(v.B))
			case Eq, Ult, Slt:
				cond := "sete"
				if v.Op == Ult {
					cond = "setb"
				} else if v.Op == Slt {
					cond = "setl"
				}
				put("\tmovq %d(%%rsp), %%rax\n\tcmpq %d(%%rsp), %%rax\n\t%s %%al\n\tmovzbq %%al, %%rax\n", slot(v.A), slot(v.B), cond)
			case ArgCount:
				put("\tmovslq .Lforge_linux_arg_count(%%rip), %%rax\n")
			case ArgText:
				// Process arguments are immutable borrowed bytes for this
				// backend. No text can escape the current program lifetime.
				label := fmt.Sprintf(".Lforge_linux_arg_%d_%d_%d", index, i, j)
				put("\tmovl .Lforge_linux_arg_count(%%rip), %%ecx\n\ttestl %%ecx, %%ecx\n\tjle %s_bad\n", label)
				put("\tmovl %d(%%rsp), %%eax\n\tcmpl %%ecx, %%eax\n\tjae %s_bad\n", slot(v.B), label)
				put("\tmovq .Lforge_linux_argv(%%rip), %%rdx\n\tmovq 8(%%rdx,%%rax,8), %%rdi\n\tmovq %%rdi, %d(%%rsp)\n\tcall strlen@PLT\n", cell(v.A))
				put("\tcmpq $2147483647, %%rax\n\tja %s_bad\n\tmovq %%rax, %d(%%rsp)\n\tjmp %s_done\n", label, textLen(v.A), label)
				put("%s_bad:\n\tleaq .Lforge_linux_text_empty(%%rip), %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq $0, %d(%%rsp)\n%s_done:\n", label, cell(v.A), textLen(v.A), label)
				continue
			case SDiv, SRem, SDiv32, SRem32, UDiv32, UDiv64, URem32:
				label := fmt.Sprintf(".Lforge_linux_div_%d_%d_%d", index, i, j)
				emitLinuxCheckedDivision(out, v.Op, label, slot(v.A), slot(v.B))
			case CheckI32, CheckU32, CheckU8, CheckNonnegative:
				label := fmt.Sprintf(".Lforge_linux_convert_%d_%d_%d", index, i, j)
				put("\tmovq %d(%%rsp), %%rax\n", slot(v.A))
				if v.Op == CheckNonnegative {
					put("\ttestq %%rax, %%rax\n\tjns %s\n", label)
				} else {
					if v.Op == CheckI32 {
						put("\tmovslq %%eax, %%rcx\n")
					} else if v.Op == CheckU8 {
						put("\tmovzbq %%al, %%rcx\n")
					} else {
						put("\tmovl %%eax, %%ecx\n")
					}
					put("\tcmpq %%rcx, %%rax\n\tje %s\n", label)
				}
				put("\tcall %s@PLT\n\tud2\n%s:\n", linuxRuntimeName(v.Op), label)
			case Slt32:
				put("\tmovl %d(%%rsp), %%eax\n\tcmpl %d(%%rsp), %%eax\n\tsetl %%al\n\tmovzbq %%al, %%rax\n", slot(v.A), slot(v.B))
			case SignI32:
				put("\tmovslq %d(%%rsp), %%rax\n", slot(v.A))
			case ZeroU32:
				put("\tmovl %d(%%rsp), %%eax\n", slot(v.A))
			case InitEmptySlice:
				put("\tmovq $0, %d(%%rsp)\n\tmovq $0, %d(%%rsp)\n", slicePtr(v.Imm), sliceLen(v.Imm))
				continue
			case JoinText:
				put("\tmovq %d(%%rsp), %%rdi\n\tmovl %d(%%rsp), %%esi\n", cell(v.B), textLen(v.B))
				loadSlice("%rdx", v.Imm, 0)
				loadSlice("%rcx", v.Imm, 1)
				label := fmt.Sprintf(".Lforge_linux_join_%d_%d_%d", index, i, j)
				put("\ttestq %%rcx, %%rcx\n\tjz %s_call\n\tleaq -1(%%rcx), %%rax\n\timulq %%rsi, %%rax\n\tmovq %%rdx, %%r10\n\tmovq %%rcx, %%r11\n%s_sum:\n\tmovl 8(%%r10), %%r9d\n\taddq %%r9, %%rax\n\taddq $16, %%r10\n\tdecq %%r11\n\tjnz %s_sum\n", label, label, label)
				put("\tcmpq $2147483647, %%rax\n\tjbe %s_call\n\tcall __aevix_invalid_array_length@PLT\n\tud2\n%s_call:\n", label, label)
				put("\tsubq $16, %%rsp\n\tmovq %%rsp, %%r8\n\tleaq 8(%%rsp), %%r9\n\tcall __aevix_join@PLT\n")
				put("\tmovq (%%rsp), %%rax\n\tmovl 8(%%rsp), %%ecx\n\taddq $16, %%rsp\n\tleaq .Lforge_linux_text_empty(%%rip), %%rdx\n\ttestl %%ecx, %%ecx\n\tcmoveq %%rdx, %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq %%rcx, %d(%%rsp)\n", cell(v.A), textLen(v.A))
				continue
			case SplitText:
				label := fmt.Sprintf(".Lforge_linux_split_%d_%d_%d", index, i, j)
				put("\tcmpq $%d, %d(%%rsp)\n\tjbe %s\n\tcall __aevix_invalid_array_length@PLT\n\tud2\n%s:\n", maxSliceLength(16)-1, textLen(v.A), label, label)
				put("\tmovq %d(%%rsp), %%rdi\n\tmovl %d(%%rsp), %%esi\n\tmovq %d(%%rsp), %%rdx\n\tmovl %d(%%rsp), %%ecx\n", cell(v.A), textLen(v.A), cell(v.B), textLen(v.B))
				put("\tmovq $0, %d(%%rsp)\n\tleaq %d(%%rsp), %%r8\n\tleaq %d(%%rsp), %%r9\n\tcall __aevix_split@PLT\n", sliceLen(v.Imm), slicePtr(v.Imm), sliceLen(v.Imm))
				continue
			case AllocSlice:
				label := fmt.Sprintf(".Lforge_linux_slice_alloc_%d_%d_%d", index, i, j)
				width := f.sliceElementBytes(int(v.Imm))
				shift := 2
				if width == 16 {
					shift = 4
				} else if width == 8 {
					shift = 3
				} else if width == 1 {
					shift = 0
				}
				// Check the full word before narrowing the allocation size.
				put("\tmovq %d(%%rsp), %%rax\n\ttestq %%rax, %%rax\n\tjz %s_bad\n\tcmpq $%d, %%rax\n\tjbe %s_ok\n", slot(v.A), label, maxSliceLength(width), label)
				put("%s_bad:\n\tcall __aevix_invalid_array_length@PLT\n\tud2\n%s_ok:\n", label, label)
				if width == 16 {
					put("\tmovq %%rax, %d(%%rsp)\n\tmovq %%rax, %%rdi\n\tshlq $4, %%rdi\n\tcall %s@PLT\n", sliceLen(v.Imm), linuxRuntimeName(v.Op))
				} else {
					put("\tmovq %%rax, %d(%%rsp)\n\tleaq (,%%rax,%d), %%rdi\n\tcall %s@PLT\n", sliceLen(v.Imm), width, linuxRuntimeName(v.Op))
				}
				put("\tmovq %%rax, %d(%%rsp)\n\tmovq %%rax, %%rdi\n\tmovq %d(%%rsp), %%rdx\n\tshlq $%d, %%rdx\n\txorl %%esi, %%esi\n\tcall memset@PLT\n", slicePtr(v.Imm), sliceLen(v.Imm), shift)
				continue
			case InitSliceView, RebindSliceView:
				source := int64(v.A)
				loadSlice("%rax", source, 0)
				loadSlice("%rdx", source, 1)
				if f.isSliceRef(int(v.Imm)) {
					put("\tmovq %d(%%rsp), %%r11\n\tmovq %%rax, (%%r11)\n\tmovq %%rdx, 8(%%r11)\n", slicePtr(v.Imm))
				} else {
					put("\tmovq %%rax, %d(%%rsp)\n\tmovq %%rdx, %d(%%rsp)\n", slicePtr(v.Imm), sliceLen(v.Imm))
				}
				continue
			case LenSlice:
				loadSlice("%rax", v.Imm, 1)
			case CheckSliceIndex:
				label := fmt.Sprintf(".Lforge_linux_slice_index_%d_%d_%d", index, i, j)
				loadSlice("%rdx", v.Imm, 1)
				put("\tmovl %d(%%rsp), %%eax\n\tcmpl %%edx, %%eax\n\tjb %s\n", slot(v.A), label)
				put("\tmovl %%eax, %%esi\n\tleaq .Lforge_linux_array_oob(%%rip), %%rdi\n\txorl %%eax, %%eax\n\tcall printf@PLT\n\tmovl $1, %%edi\n\tcall exit@PLT\n\tud2\n%s:\n", label)
			case LoadTextSliceElement, StoreTextSliceElement:
				loadSlice("%rcx", v.Imm, 0)
				put("\tmovq %d(%%rsp), %%rax\n\tshlq $4, %%rax\n\taddq %%rax, %%rcx\n", slot(v.A))
				if v.Op == LoadTextSliceElement {
					put("\tmovq (%%rcx), %%rax\n\tmovl 8(%%rcx), %%edx\n\tleaq .Lforge_linux_text_%d_0(%%rip), %%rsi\n\ttestq %%rdx, %%rdx\n\tcmovzq %%rsi, %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq %%rdx, %d(%%rsp)\n", index, cell(v.B), textLen(v.B))
				} else {
					put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, (%%rcx)\n\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, 8(%%rcx)\n", cell(v.B), textLen(v.B))
				}
				continue
			case LoadSliceElement, StoreSliceElement:
				put("\tmovq %d(%%rsp), %%rcx\n", slot(v.A))
				loadSlice("%rdx", v.Imm, 0)
				width := f.sliceElementBytes(int(v.Imm))
				if v.Op == LoadSliceElement {
					switch {
					case width == 1:
						put("\tmovzbq (%%rdx,%%rcx), %%rax\n")
					case width == 8:
						put("\tmovq (%%rdx,%%rcx,8), %%rax\n")
					case f.SliceUnsigned&(1<<v.Imm) != 0:
						put("\tmovl (%%rdx,%%rcx,4), %%eax\n")
					default:
						put("\tmovslq (%%rdx,%%rcx,4), %%rax\n")
					}
				} else {
					if width == 1 {
						put("\tmovq %d(%%rsp), %%rax\n", slot(v.B))
						if f.sliceKind(int(v.Imm)) == sliceBool {
							put("\ttestq %%rax, %%rax\n\tsetne %%al\n")
						}
						put("\tmovb %%al, (%%rdx,%%rcx)\n")
					} else if width == 8 {
						put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, (%%rdx,%%rcx,8)\n", slot(v.B))
					} else {
						put("\tmovl %d(%%rsp), %%eax\n\tmovl %%eax, (%%rdx,%%rcx,4)\n", slot(v.B))
					}
					continue
				}
			case CheckIndex:
				length := f.Arrays[v.Imm]
				label := fmt.Sprintf(".Lforge_linux_array_%d_%d_%d_ok", index, i, j)
				// The i32-width comparison also rejects negative indices.
				put("\tmovl %d(%%rsp), %%eax\n\tcmpl $%d, %%eax\n\tjb %s\n", slot(v.A), length, label)
				put("\tmovl %%eax, %%esi\n\tmovl $%d, %%edx\n\tleaq .Lforge_linux_array_oob(%%rip), %%rdi\n\txorl %%eax, %%eax\n\tcall printf@PLT\n", length)
				put("\tmovl $1, %%edi\n\tcall exit@PLT\n\tud2\n%s:\n", label)
			case LoadTextElement, StoreTextElement:
				base := f.TextArrayBases[int(v.Imm)]
				put("\tmovq %d(%%rsp), %%rcx\n", slot(v.A))
				for _, offset := range []func(int) int{cell, textLen} {
					if v.Op == LoadTextElement {
						put("\tmovq %d(%%rsp,%%rcx,8), %%rax\n\tmovq %%rax, %d(%%rsp)\n", offset(base), offset(v.B))
					} else {
						put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp,%%rcx,8)\n", offset(v.B), offset(base))
					}
				}
				continue
			case LoadElement:
				put("\tmovq %d(%%rsp), %%rcx\n\tmovq %d(%%rsp,%%rcx,8), %%rax\n", slot(v.A), arrayOffsets[v.Imm])
			case StoreElement:
				put("\tmovq %d(%%rsp), %%rcx\n\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp,%%rcx,8)\n", slot(v.A), slot(v.B), arrayOffsets[v.Imm])
				continue
			case CopyFixedToSlice:
				loadSlice("%rdi", v.Imm, 0)
				put("\tleaq %d(%%rsp), %%rsi\n\tmovl $%d, %%ecx\n", arrayOffsets[v.A], f.Arrays[v.A])
				if f.sliceElementBytes(int(v.Imm)) == 4 {
					label := fmt.Sprintf(".Lforge_linux_fixed_to_slice_%d_%d_%d", index, i, j)
					put("%s:\n\tmovl (%%rsi), %%eax\n\tmovl %%eax, (%%rdi)\n\taddq $8, %%rsi\n\taddq $4, %%rdi\n\tdecl %%ecx\n\tjne %s\n", label, label)
				} else {
					put("\trep movsq\n")
				}
				continue
			case CopyArray:
				if v.A != v.B {
					// Distinct verified arrays never overlap; the SysV ABI
					// guarantees the direction flag is clear.
					put("\tleaq %d(%%rsp), %%rsi\n\tleaq %d(%%rsp), %%rdi\n\tmovl $%d, %%ecx\n\trep movsq\n", arrayOffsets[v.B], arrayOffsets[v.A], f.Arrays[v.A])
				}
				continue
			case LoadCell, StoreCell:
				ref := b.Memory[j]
				location := fmt.Sprintf("%d(%%rsp)", cell(ref.Index))
				if ref.Incoming {
					put("\tmovq %d(%%rsp), %%rdx\n", refSlot(ref.Index))
					location = "(%rdx)"
					if ref.Field != 0 {
						location = fmt.Sprintf("%d(%%rdx)", 8*ref.Field)
					}
				}
				if v.Op == LoadCell {
					put("\tmovq %s, %%rax\n", location)
				} else {
					put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %s\n", slot(v.A), location)
					continue
				}
			case SetText:
				put("\tleaq .Lforge_linux_text_%d_%d(%%rip), %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq $%d, %d(%%rsp)\n", index, v.Imm, cell(v.A), len(f.Texts[v.Imm]), textLen(v.A))
				continue
			case SelectTextLiteral:
				table := f.TextChoiceTables[v.Imm]
				count := len(table)
				label := fmt.Sprintf(".Lforge_linux_text_choice_%d_%d_%d", index, i, j)
				put("\tmovq %d(%%rsp), %%rax\n", slot(v.B))
				for k := 0; k < count; k++ {
					put("\tcmpq $%d, %%rax\n\tje %s_%d\n", k, label, k)
				}
				for k := -1; k < count; k++ {
					literal := 0
					if k >= 0 {
						literal = table[k]
						put("%s_%d:\n", label, k)
					}
					put("\tleaq .Lforge_linux_text_%d_%d(%%rip), %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq $%d, %d(%%rsp)\n", index, literal, cell(v.A), len(f.Texts[literal]), textLen(v.A))
					if k != count-1 {
						put("\tjmp %s_done\n", label)
					}
				}
				put("%s_done:\n", label)
				continue
			case CopyText:
				put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n", cell(v.B), cell(v.A), textLen(v.B), textLen(v.A))
				continue
			case EqCharAtText:
				label := fmt.Sprintf(".Lforge_linux_eq_byte_%d_%d_%d", index, i, j)
				put("\tmovl %d(%%rsp), %%ecx\n\tcmpl %d(%%rsp), %%ecx\n\tjae %s_empty\n\tcmpq $1, %d(%%rsp)\n\tjne %s_no\n", slot(int(v.Imm)), textLen(v.A), label, textLen(v.B), label)
				put("\tmovq %d(%%rsp), %%rdx\n\tmovzbl (%%rdx,%%rcx), %%eax\n\tmovq %d(%%rsp), %%rdx\n\tcmpb (%%rdx), %%al\n\tsete %%al\n\tmovzbq %%al, %%rax\n\tjmp %s_done\n", cell(v.A), cell(v.B), label)
				put("%s_empty:\n\tcmpq $0, %d(%%rsp)\n\tsete %%al\n\tmovzbq %%al, %%rax\n\tjmp %s_done\n%s_no:\n\txorl %%eax, %%eax\n%s_done:\n", label, textLen(v.B), label, label, label)
			case EqText:
				label := fmt.Sprintf(".Lforge_linux_text_eq_%d_%d_%d", index, i, j)
				put("\tmovq %d(%%rsp), %%rdx\n\tcmpq %d(%%rsp), %%rdx\n\tjne %s_differ\n", textLen(v.A), textLen(v.B), label)
				put("\tmovq %d(%%rsp), %%rdi\n\tmovq %d(%%rsp), %%rsi\n\tcall memcmp@PLT\n", cell(v.A), cell(v.B))
				put("\ttestl %%eax, %%eax\n\tsete %%al\n\tmovzbq %%al, %%rax\n\tjmp %s_done\n%s_differ:\n\txorl %%eax, %%eax\n%s_done:\n", label, label, label)
			case LenText:
				put("\tmovq %d(%%rsp), %%rax\n", textLen(v.A))
			case ByteAt:
				label := fmt.Sprintf(".Lforge_linux_byte_%d_%d_%d", index, i, j)
				put("\tmovl %d(%%rsp), %%eax\n\tcmpl %d(%%rsp), %%eax\n\tjae %s_bad\n\tmovq %d(%%rsp), %%rdx\n\tmovzbl (%%rdx,%%rax), %%eax\n\tjmp %s_done\n%s_bad:\n\tmovq $-1, %%rax\n%s_done:\n", slot(v.B), textLen(v.A), label, cell(v.A), label, label, label)
			case PrintTextIndex:
				label := fmt.Sprintf(".Lforge_linux_text_index_%d_%d_%d_ok", index, i, j)
				put("\tmovl %d(%%rsp), %%eax\n\tmovl %d(%%rsp), %%edx\n\tcmpl %%edx, %%eax\n\tjb %s\n", slot(v.B), textLen(v.A), label)
				put("\tmovl %%eax, %%esi\n\tleaq .Lforge_linux_array_oob(%%rip), %%rdi\n\txorl %%eax, %%eax\n\tcall printf@PLT\n\tmovl $1, %%edi\n\tcall exit@PLT\n\tud2\n%s:\n", label)
				put("\tmovq %d(%%rsp), %%rdx\n\tmovzbl (%%rdx,%%rax), %%edi\n\tcall putchar@PLT\n", cell(v.A))
				continue
			case EpochBegin:
				put("\tcall %s@PLT\n\tmovl %%eax, %d(%%rsp)\n", linuxRuntimeName(v.Op), epoch(int(v.Imm)))
				for x := 0; x < f.Slices; x++ {
					if f.SliceOwners[x] == int(v.Imm) {
						put("\tmovq $0, %d(%%rsp)\n\tmovq $0, %d(%%rsp)\n", slicePtr(int64(x)), sliceLen(int64(x)))
					}
				}
				for x := 0; x < f.Cells; x++ {
					if f.TextOwners[x] == int(v.Imm) {
						put("\tleaq .Lforge_linux_text_empty(%%rip), %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq $0, %d(%%rsp)\n", cell(x), textLen(x))
					}
				}
				continue
			case EpochEnd:
				put("\tmovl %d(%%rsp), %%edi\n\tcall %s@PLT\n", epoch(int(v.Imm)), linuxRuntimeName(v.Op))
				continue
			case FileOpen, FileOpenChecked, FileAtomicOpen, StderrLine, StdoutPut:
				put("\tmovq %d(%%rsp), %%rdi\n\tmovl %d(%%rsp), %%esi\n\tcall %s@PLT\n", cell(v.A), textLen(v.A), linuxRuntimeName(v.Op))
				if v.Op == FileOpen || v.Op == FileOpenChecked || v.Op == FileAtomicOpen {
					put("\tmovslq %%eax, %%rax\n")
				} else {
					put("\ttestl %%eax, %%eax\n\tsetne %%al\n\tmovzbq %%al, %%rax\n")
				}
			case DirOpen:
				put("\tmovq %d(%%rsp), %%rdi\n\tmovl %d(%%rsp), %%esi\n\tmovl %d(%%rsp), %%edx\n\tcall %s@PLT\n\tmovslq %%eax, %%rax\n", cell(v.A), textLen(v.A), slot(v.B), linuxRuntimeName(v.Op))
			case FileStatus, FileClose, FileAtomicCommit, DirStatus, DirClose:
				put("\tmovl %d(%%rsp), %%edi\n\tcall %s@PLT\n", slot(v.A), linuxRuntimeName(v.Op))
				if v.Op == FileStatus || v.Op == DirStatus {
					put("\tmovslq %%eax, %%rax\n")
				} else {
					put("\ttestl %%eax, %%eax\n\tsetne %%al\n\tmovzbq %%al, %%rax\n")
				}
			case FileStdin:
				put("\tcall %s@PLT\n\tmovslq %%eax, %%rax\n", linuxRuntimeName(v.Op))
			case FileNext, FileContents, DirNext:
				put("\tmovl %d(%%rsp), %%edi\n", slot(v.B))
				if v.Op != DirNext {
					put("\tmovl %d(%%rsp), %%esi\n\tsubq $16, %%rsp\n\tmovq %%rsp, %%rdx\n\tleaq 8(%%rsp), %%rcx\n", slot(int(v.Imm)))
				} else {
					put("\tsubq $16, %%rsp\n\tmovq %%rsp, %%rsi\n\tleaq 8(%%rsp), %%rdx\n")
				}
				put("\tcall %s@PLT\n", linuxRuntimeName(v.Op))
				put("\tmovq (%%rsp), %%rax\n\tmovl 8(%%rsp), %%ecx\n\taddq $16, %%rsp\n\tleaq .Lforge_linux_text_empty(%%rip), %%rdx\n\ttestl %%ecx, %%ecx\n\tcmoveq %%rdx, %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq %%rcx, %d(%%rsp)\n", cell(v.A), textLen(v.A))
				continue
			case ConcatText:
				left, right, dest := v.B, int(v.Imm), v.A
				valid := fmt.Sprintf(".Lforge_linux_concat_%d_%d_%d", index, i, j)
				put("\tmovq %d(%%rsp), %%rdi\n\taddq %d(%%rsp), %%rdi\n\tcmpq $2147483647, %%rdi\n\tjbe %s\n", textLen(left), textLen(right), valid)
				// Do not truncate an oversized length before calling the runtime.
				put("\tmovl $-1, %%edi\n\tcall %s@PLT\n\tud2\n%s:\n", linuxRuntimeName(v.Op), valid)
				put("\tmovq %%rdi, %d(%%rsp)\n\tcall %s@PLT\n\tmovq %%rax, %d(%%rsp)\n", textLen(dest), linuxRuntimeName(v.Op), cell(dest))
				put("\tmovq %%rax, %%rdi\n\tmovq %d(%%rsp), %%rsi\n\tmovq %d(%%rsp), %%rdx\n\tcall memcpy@PLT\n", cell(left), textLen(left))
				put("\tmovq %d(%%rsp), %%rdi\n\taddq %d(%%rsp), %%rdi\n\tmovq %d(%%rsp), %%rsi\n\tmovq %d(%%rsp), %%rdx\n\tcall memcpy@PLT\n", cell(dest), textLen(left), cell(right), textLen(right))
				continue
			case ConditionWord:
				put("\tmovq %d(%%rsp), %%rax\n", slot(v.A))
				if v.Imm != 0 {
					put("\txorq $1, %%rax\n")
				}
			case FilePut:
				put("\tmovl %d(%%rsp), %%edi\n\tmovq %d(%%rsp), %%rsi\n\tmovl %d(%%rsp), %%edx\n\tcall %s@PLT\n", slot(v.A), cell(v.B), textLen(v.B), linuxRuntimeName(v.Op))
				put("\ttestl %%eax, %%eax\n\tsetne %%al\n\tmovzbq %%al, %%rax\n")
			case FileReplace, StartsText, EndsText, ContainsText:
				put("\tmovq %d(%%rsp), %%rdi\n\tmovl %d(%%rsp), %%esi\n\tmovq %d(%%rsp), %%rdx\n\tmovl %d(%%rsp), %%ecx\n\tcall %s@PLT\n", cell(v.A), textLen(v.A), cell(v.B), textLen(v.B), linuxRuntimeName(v.Op))
				put("\ttestl %%eax, %%eax\n\tsetne %%al\n\tmovzbq %%al, %%rax\n")
			case FormatIntegerText:
				name := linuxRuntimeName(v.Op)
				switch v.Imm {
				case textSigned64:
					name = "__aevix_i64_to_str"
				case textUnsigned64:
					name = "__aevix_u64_to_str"
				}
				put("\tmovq %d(%%rsp), %%rdi\n\tsubq $16, %%rsp\n\tmovq %%rsp, %%rsi\n\tleaq 8(%%rsp), %%rdx\n\tcall %s@PLT\n", slot(v.B), name)
				put("\tmovq (%%rsp), %%rax\n\tmovl 8(%%rsp), %%ecx\n\taddq $16, %%rsp\n\tmovq %%rax, %d(%%rsp)\n\tmovq %%rcx, %d(%%rsp)\n", cell(v.A), textLen(v.A))
				continue
			case BytesToText:
				loadSlice("%rdi", int64(v.B), 0)
				loadSlice("%rsi", int64(v.B), 1)
				put("\tmovl %d(%%rsp), %%edx\n", slot(int(v.Imm)))
				put("\tsubq $16, %%rsp\n\tmovq %%rsp, %%rcx\n\tleaq 8(%%rsp), %%r8\n\tcall %s@PLT\n", linuxRuntimeName(v.Op))
				put("\tmovq (%%rsp), %%rax\n\tmovl 8(%%rsp), %%ecx\n\taddq $16, %%rsp\n\tleaq .Lforge_linux_text_empty(%%rip), %%rdx\n\ttestl %%ecx, %%ecx\n\tcmoveq %%rdx, %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq %%rcx, %d(%%rsp)\n", cell(v.A), textLen(v.A))
				continue
			case CharAtText:
				put("\tmovq %d(%%rsp), %%rdi\n\tmovl %d(%%rsp), %%esi\n\tmovl %d(%%rsp), %%edx\n", cell(v.B), textLen(v.B), slot(int(v.Imm)))
				put("\tsubq $16, %%rsp\n\tmovq %%rsp, %%rcx\n\tleaq 8(%%rsp), %%r8\n\tcall %s@PLT\n", linuxRuntimeName(v.Op))
				put("\tmovq (%%rsp), %%rax\n\tmovl 8(%%rsp), %%ecx\n\taddq $16, %%rsp\n\tleaq .Lforge_linux_text_empty(%%rip), %%rdx\n\ttestl %%ecx, %%ecx\n\tcmoveq %%rdx, %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq %%rcx, %d(%%rsp)\n", cell(v.A), textLen(v.A))
				continue
			case SubstrText:
				start, count := textRangeOperands(v.Imm)
				put("\tmovq %d(%%rsp), %%rdi\n\tmovl %d(%%rsp), %%esi\n\tmovl %d(%%rsp), %%edx\n\tmovl %d(%%rsp), %%ecx\n", cell(v.B), textLen(v.B), slot(start), slot(count))
				put("\tsubq $16, %%rsp\n\tmovq %%rsp, %%r8\n\tleaq 8(%%rsp), %%r9\n\tcall %s@PLT\n", linuxRuntimeName(v.Op))
				put("\tmovq (%%rsp), %%rax\n\tmovl 8(%%rsp), %%ecx\n\taddq $16, %%rsp\n\tleaq .Lforge_linux_text_empty(%%rip), %%rdx\n\ttestl %%ecx, %%ecx\n\tcmoveq %%rdx, %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq %%rcx, %d(%%rsp)\n", cell(v.A), textLen(v.A))
				continue
			case ParseTextI32, StringHash:
				put("\tmovq %d(%%rsp), %%rdi\n\tmovl %d(%%rsp), %%esi\n\tcall %s@PLT\n\tmovslq %%eax, %%rax\n", cell(v.A), textLen(v.A), linuxRuntimeName(v.Op))
			case PrintText, PrintTextCell:
				if v.Op == PrintText {
					put("\tmovl $%d, %%esi\n\tleaq .Lforge_linux_text_%d_%d(%%rip), %%rdx\n", len(f.Texts[v.Imm]), index, v.Imm)
				} else {
					put("\tmovl %d(%%rsp), %%esi\n\tmovq %d(%%rsp), %%rdx\n", textLen(v.A), cell(v.A))
				}
				put("\tleaq .Lforge_linux_print_span(%%rip), %%rdi\n\txorl %%eax, %%eax\n\tcall printf@PLT\n")
				continue
			case PrintWord, PrintU64:
				format := ".Lforge_linux_print_i64"
				if v.Op == PrintU64 {
					format = ".Lforge_linux_print_u64"
				}
				put("\tleaq %s(%%rip), %%rdi\n\tmovq %d(%%rsp), %%rsi\n\txorl %%eax, %%eax\n\tcall printf@PLT\n", format, slot(v.A))
				continue
			case PrintSpace, PrintLine:
				ch := 32
				if v.Op == PrintLine {
					ch = 10
				}
				put("\tmovl $%d, %%edi\n\tcall putchar@PLT\n", ch)
				continue
			case Call:
				call := b.Calls[j]
				lane, floatingLane, textPair := 0, 0, 8*textArgBase
				callee := functions[call.Callee]
				packed := callee.packedTextArguments()
				outgoing := func(src int, address bool) {
					op := "movq"
					if address {
						op = "leaq"
					}
					if lane < len(x8664ArgRegs) {
						put("\t%s %d(%%rsp), %s\n", op, src, x8664ArgRegs[lane])
					} else {
						put("\t%s %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n", op, src, 8*(lane-len(x8664ArgRegs)))
					}
					lane++
				}
				for i, arg := range call.Args {
					if x, ok := call.Texts[i]; ok {
						if packed {
							put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n", cell(x), textPair, textLen(x), textPair+8)
							outgoing(textPair, true)
							textPair += 16
						} else {
							outgoing(cell(x), false)
							outgoing(textLen(x), false)
						}
					} else if id, ok := call.Slices[i]; ok {
						outgoing(slicePtr(int64(id)), !f.isSliceRef(id))
					} else if ref, ok := call.Refs[i]; ok {
						if ref.Incoming {
							outgoing(refSlot(ref.Index), false)
						} else {
							outgoing(cell(ref.Index), true)
						}
					} else if callee.F32Args&(1<<i) != 0 {
						put("\tmovss %d(%%rsp), %%xmm%d\n", slot(arg), floatingLane)
						floatingLane++
					} else if callee.F64Args&(1<<i) != 0 {
						put("\tmovsd %d(%%rsp), %%xmm%d\n", slot(arg), floatingLane)
						floatingLane++
					} else {
						outgoing(slot(arg), false)
					}
				}
				put("\tcall .Lforge_linux_func_%d\n", call.Callee)
				if callee.FloatResult == 32 {
					put("\tmovd %%xmm0, %%eax\n")
				} else if callee.FloatResult == 64 {
					put("\tmovq %%xmm0, %%rax\n")
				}
				if call.TextOut != 0 {
					out := call.TextOut - 1
					if call.SliceOut != 0 {
						put("\tmovq %%rsi, %d(%%rsp)\n\tmovq %%rdi, %d(%%rsp)\n", cell(out), textLen(out))
					} else {
						put("\tmovq %%rax, %d(%%rsp)\n\tmovq %%rdx, %d(%%rsp)\n", cell(out), textLen(out))
						continue
					}
				}
				if call.SliceOut != 0 {
					id := int64(call.SliceOut - 1)
					put("\tmovq %%rax, %d(%%rsp)\n\tmovq %%rdx, %d(%%rsp)\n", slicePtr(id), sliceLen(id))
					if call.SliceOut2 != 0 {
						second := int64(call.SliceOut2 - 1)
						put("\tmovq %%r8, %d(%%rsp)\n\tmovq %%r9, %d(%%rsp)\n", slicePtr(second), sliceLen(second))
					}
					if call.SliceOut3 != 0 {
						third := int64(call.SliceOut3 - 1)
						put("\tmovq %%r10, %d(%%rsp)\n\tmovq %%r11, %d(%%rsp)\n", slicePtr(third), sliceLen(third))
					}
					if call.SliceOut4 != 0 {
						fourth := int64(call.SliceOut4 - 1)
						put("\tmovq %%rsi, %d(%%rsp)\n\tmovq %%rdi, %d(%%rsp)\n", slicePtr(fourth), sliceLen(fourth))
					}
					continue
				}
				if functions[call.Callee].Void {
					continue
				}
			}
			put("\tmovq %%rax, %d(%%rsp)\n", slot(b.Params+j))
		}
		switch b.End.Op {
		case Ret:
			if f.TextResult && f.SliceResult != 0 {
				put("\tmovq %d(%%rsp), %%rsi\n\tmovq %d(%%rsp), %%rdi\n", cell(b.End.Text-1), textLen(b.End.Text-1))
			}
			switch {
			case f.TextResult && f.SliceResult == 0:
				put("\tmovq %d(%%rsp), %%rax\n\tmovq %d(%%rsp), %%rdx\n", cell(b.End.Value), textLen(b.End.Value))
			case f.SliceResult != 0:
				id := int64(b.End.Value)
				put("\tmovq %d(%%rsp), %%rax\n\tmovq %d(%%rsp), %%rdx\n", slicePtr(id), sliceLen(id))
				if f.SliceResult2 != 0 {
					second := int64(b.End.Slice2 - 1)
					put("\tmovq %d(%%rsp), %%r8\n\tmovq %d(%%rsp), %%r9\n", slicePtr(second), sliceLen(second))
				}
				if f.SliceResult3 != 0 {
					third := int64(b.End.Slice3 - 1)
					put("\tmovq %d(%%rsp), %%r10\n\tmovq %d(%%rsp), %%r11\n", slicePtr(third), sliceLen(third))
				}
				if f.SliceResult4 != 0 {
					fourth := int64(b.End.Slice4 - 1)
					put("\tmovq %d(%%rsp), %%rsi\n\tmovq %d(%%rsp), %%rdi\n", slicePtr(fourth), sliceLen(fourth))
				}
			case f.FloatResult == 32:
				put("\tmovss %d(%%rsp), %%xmm0\n", slot(b.End.Value))
			case f.FloatResult == 64:
				put("\tmovsd %d(%%rsp), %%xmm0\n", slot(b.End.Value))
			case f.Void:
				// No result is read for a verified private void return.
			case f.I32Result:
				put("\tmovslq %d(%%rsp), %%rax\n", slot(b.End.Value))
			case f.U32Result:
				put("\tmovl %d(%%rsp), %%eax\n", slot(b.End.Value))
			default:
				put("\tmovq %d(%%rsp), %%rax\n", slot(b.End.Value))
			}
			put("\taddq $%d, %%rsp\n\tret\n", frame)
		case Exit:
			if index == entry {
				put("\tmovl %d(%%rsp), %%eax\n\taddq $%d, %%rsp\n\tret\n", slot(b.End.Value), frame)
			} else {
				put("\tmovl %d(%%rsp), %%edi\n\tcall exit@PLT\n\tud2\n", slot(b.End.Value))
			}
		case Jump:
			edge(b.End.Yes)
		case Branch:
			put("\tcmpq $0, %d(%%rsp)\n\tje .Lforge_linux_else_%s%d\n", slot(b.End.Value), scope, i)
			edge(b.End.Yes)
			put(".Lforge_linux_else_%s%d:\n", scope, i)
			edge(b.End.No)
		}
	}
	put(".size %s, .-%s\n", symbol, symbol)
}

// emitLinuxCheckedDivision mirrors Aevix traps rather than leaking SIGFPE.
// The trap paths never divide and return Aevix's failure status and diagnostic.
func emitLinuxCheckedDivision(out *strings.Builder, op Op, label string, lhs, rhs int) {
	narrow := op == SDiv32 || op == SRem32 || op == UDiv32 || op == URem32
	signed := op == SDiv || op == SRem || op == SDiv32 || op == SRem32
	remainder := op == SRem || op == SRem32 || op == URem32

	put := func(format string, args ...any) { fmt.Fprintf(out, format, args...) }
	w, lo, divisor, hi := "q", "%rax", "%rcx", "%rdx"
	if narrow {
		w, lo, divisor, hi = "l", "%eax", "%ecx", "%edx"
	}
	put("\tmov%s %d(%%rsp), %s\n\tmov%s %d(%%rsp), %s\n", w, lhs, lo, w, rhs, divisor)
	put("\ttest%s %s, %s\n\tjne %s_nonzero\n", w, divisor, divisor, label)
	put("\txorl %%edi, %%edi\n\tcall %s@PLT\n\tud2\n%s_nonzero:\n", linuxRuntimeName(op), label)
	if signed {
		put("\tcmp%s $-1, %s\n\tjne %s_safe\n", w, divisor, label)
		if narrow {
			put("\tcmpl $-2147483648, %%eax\n")
		} else {
			put("\tmovabsq $-9223372036854775808, %%rdx\n\tcmpq %%rdx, %%rax\n")
		}
		put("\tjne %s_safe\n\tmovl $1, %%edi\n\tcall %s@PLT\n\tud2\n%s_safe:\n", label, linuxRuntimeName(op), label)
		if narrow {
			put("\tcltd\n")
		} else {
			put("\tcqto\n")
		}
		put("\tidiv%s %s\n", w, divisor)
	} else {
		put("\txorl %%edx, %%edx\n\tdiv%s %s\n", w, divisor)
	}
	if narrow && signed {
		result := lo
		if remainder {
			result = hi
		}
		put("\tmovslq %s, %%rax\n", result)
	} else if remainder {
		put("\tmov%s %s, %s\n", w, hi, lo)
	}
}
