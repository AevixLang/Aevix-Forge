package forge

import (
	"fmt"
	"math"
	"strings"
)

// Flow slots hold raw IEEE bits. This keeps local floating operations
// independent of the integer-only private call convention. Return true
// when rax holds the SSA result for the caller's ordinary slot store.
func emitLinuxLocalFloat(out *strings.Builder, v Inst, slot, cell func(int) int, label string) bool {
	put := func(format string, args ...any) { fmt.Fprintf(out, format, args...) }
	op, narrow := fpWidthOp(v.Op)
	suffix, fromXMM := "sd", "movq %xmm0, %rax"
	if narrow {
		suffix, fromXMM = "ss", "movd %xmm0, %eax"
	}
	switch op {
	case F64Const:
		put("\tmovabsq $0x%x, %%rax\n", uint64(v.Imm))
	case LoadF64:
		put("\tmovq %d(%%rsp), %%rax\n", cell(v.A))
	case StoreF64:
		put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n", slot(v.B), cell(v.A))
		return false
	case AddF64, SubF64, MulF64, DivF64:
		ops := [...]string{"add", "sub", "mul", "div"}
		put("\tmov%s %d(%%rsp), %%xmm0\n\t%s%s %d(%%rsp), %%xmm0\n\t%s\n",
			suffix, slot(v.A), ops[op-AddF64], suffix, slot(v.B), fromXMM)
	case NegF64:
		if narrow {
			put("\tmovl %d(%%rsp), %%eax\n\txorl $0x80000000, %%eax\n", slot(v.A))
		} else {
			put("\tmovq %d(%%rsp), %%rax\n\tbtcq $63, %%rax\n", slot(v.A))
		}
	case SqrtF64:
		put("\tsqrtsd %d(%%rsp), %%xmm0\n\tmovq %%xmm0, %%rax\n", slot(v.A))
	case FloorF64, CeilF64:
		name := "floor"
		if op == CeilF64 {
			name = "ceil"
		}
		// Baseline Linux x86-64 does not require SSE4.1.
		put("\tmovsd %d(%%rsp), %%xmm0\n\tcall %s@PLT\n\tmovq %%xmm0, %%rax\n", slot(v.A), name)
	case MathUnaryF64:
		put("\tmovsd %d(%%rsp), %%xmm0\n\tcall %s@PLT\n\tmovq %%xmm0, %%rax\n", slot(v.A), unaryMathSymbols[v.Imm])
	case PowF64:
		put("\tmovsd %d(%%rsp), %%xmm0\n\tmovsd %d(%%rsp), %%xmm1\n\tcall pow@PLT\n\tmovq %%xmm0, %%rax\n", slot(v.A), slot(v.B))
	case CmpF64:
		// x86 reports unordered as ZF=PF=CF=1. Mask every predicate with
		// !PF so the language's ordered != is false for NaN too.
		conds := [...]string{"e", "ne", "b", "be", "a", "ae"}
		put("\tmov%s %d(%%rsp), %%xmm0\n\tucomi%s %d(%%rsp), %%xmm0\n\tset%s %%al\n\tsetnp %%dl\n\tandb %%dl, %%al\n\tmovzbq %%al, %%rax\n",
			suffix, slot(v.A), suffix, slot(v.B), conds[v.Imm])
	case WidenF32:
		put("\tcvtss2sd %d(%%rsp), %%xmm0\n\tmovq %%xmm0, %%rax\n", slot(v.A))
	case NarrowF64:
		put("\tcvtsd2ss %d(%%rsp), %%xmm0\n\tmovd %%xmm0, %%eax\n", slot(v.A))
	case SignedToF32, SignedToF64, UnsignedToF32, UnsignedToF64:
		to, move := "sd", "movq %xmm0, %rax"
		if op == SignedToF32 || op == UnsignedToF32 {
			to, move = "ss", "movd %xmm0, %eax"
		}
		put("\tmovq %d(%%rsp), %%rax\n", slot(v.A))
		if op == UnsignedToF32 || op == UnsignedToF64 {
			// A high unsigned bit needs a rounded half before the signed
			// SSE conversion; preserve discarded low-bit information.
			put("\ttestq %%rax, %%rax\n\tjns %s_small\n\tmovq %%rax, %%rdx\n\tandq $1, %%rdx\n\tshrq $1, %%rax\n\torq %%rdx, %%rax\n", label)
			put("\tcvtsi2%sq %%rax, %%xmm0\n\tadd%s %%xmm0, %%xmm0\n\tjmp %s_done\n%s_small:\n", to, to, label, label)
		}
		put("\tcvtsi2%sq %%rax, %%xmm0\n", to)
		if op == UnsignedToF32 || op == UnsignedToF64 {
			put("%s_done:\n", label)
		}
		put("\t%s\n", move)
	case FloatToI32, FloatToU32:
		from := "sd"
		if v.Imm == 32 {
			from = "ss"
		}
		// cvtt truncates before the range check. Invalid inputs return
		// INT64_MIN, which is outside either 32-bit target range.
		put("\tcvtt%s2siq %d(%%rsp), %%rax\n", from, slot(v.A))
		if op == FloatToI32 {
			put("\tmovslq %%eax, %%rcx\n")
		} else {
			put("\tmovl %%eax, %%ecx\n")
		}
		put("\tcmpq %%rcx, %%rax\n\tje %s_ok\n\tcall %s@PLT\n\tud2\n%s_ok:\n", label, linuxRuntimeName(v.Op), label)
	case PrintF64:
		if narrow {
			put("\tcvtss2sd %d(%%rsp), %%xmm0\n", slot(v.A))
		} else {
			put("\tmovsd %d(%%rsp), %%xmm0\n", slot(v.A))
		}
		// SysV variadic calls carry the vector-register count in al.
		put("\tleaq .Lforge_linux_print_f64(%%rip), %%rdi\n\tmovl $1, %%eax\n\tcall printf@PLT\n")
		return false
	}
	return true
}

// Within one basic block, fold verified constant expressions. In particular,
// IEEE arithmetic does not prescribe a NaN sign: the pinned LLVM toolchain
// emits canonical positive NaNs for constant invalid operations, while
// runtime SSE operations can produce negative NaNs. Do not mask dynamic bits.
type linuxLocalFloatConstants struct {
	values [256]flowLiteral
	cells  [64]flowLiteral
}

func (l *linuxLocalFloatConstants) track(v Inst, dest int) flowLiteral {
	op, narrow := fpWidthOp(v.Op)
	var r flowLiteral
	switch op {
	case Call:
		l.cells = [64]flowLiteral{}
	case F64Const:
		l.values[dest] = flowLiteral{known: true, value: v.Imm}
	case LoadF64:
		l.values[dest] = l.cells[v.A]
	case StoreF64:
		l.cells[v.A] = l.values[v.B]
	case NegF64:
		r = l.values[v.A]
		if narrow {
			r.value ^= 1 << 31
		} else {
			r.value ^= math.MinInt64
		}
	case AddF64, SubF64, MulF64, DivF64:
		x, y := l.values[v.A], l.values[v.B]
		if x.known && y.known {
			r = foldLinuxLocalFloat(op, narrow, x.value, y.value)
		}
	}
	if r.known {
		l.values[dest] = r
	}
	return r
}

func foldLinuxLocalFloat(op Op, narrow bool, x, y int64) flowLiteral {
	if narrow {
		a, b := math.Float32frombits(uint32(x)), math.Float32frombits(uint32(y))
		if a != a || b != b {
			return flowLiteral{}
		}
		var result float32
		switch op {
		case AddF64:
			result = a + b
		case SubF64:
			result = a - b
		case MulF64:
			result = a * b
		case DivF64:
			result = a / b
		}
		if result != result {
			return flowLiteral{known: true, value: 0x7fc00000}
		}
		return flowLiteral{known: true, value: int64(math.Float32bits(result))}
	}
	a, b := math.Float64frombits(uint64(x)), math.Float64frombits(uint64(y))
	if math.IsNaN(a) || math.IsNaN(b) {
		return flowLiteral{}
	}
	var result float64
	switch op {
	case AddF64:
		result = a + b
	case SubF64:
		result = a - b
	case MulF64:
		result = a * b
	case DivF64:
		result = a / b
	}
	if math.IsNaN(result) {
		return flowLiteral{known: true, value: 0x7ff8000000000000}
	}
	return flowLiteral{known: true, value: int64(math.Float64bits(result))}
}
