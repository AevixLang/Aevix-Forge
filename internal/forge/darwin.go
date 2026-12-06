package forge

import (
	"io"
	"strconv"
)

// EmitDarwinARM64 emits a leaf function using only caller-saved scratch
// registers. Incoming arguments remain in x0 to x7 until the final return.
func EmitDarwinARM64(w io.Writer, p Program) error {
	if err := p.Verify(); err != nil {
		return err
	}
	// A bounded IR has a bounded assembly size. Emit in one buffer to avoid
	// formatter dispatch and temporary allocations for decimal operands.
	out := make([]byte, 0, 160+len(p.Values)*84)
	frame := (8*len(p.Values) + 15) &^ 15
	put := func(prefix string, n int, suffix string) {
		out = append(out, prefix...)
		out = strconv.AppendInt(out, int64(n), 10)
		out = append(out, suffix...)
	}
	put(".text\n.p2align 2\n.globl _aevix_forge_entry\n_aevix_forge_entry:\n\tsub sp, sp, #", frame, "\n")
	for i, v := range p.Values {
		switch v.Op {
		case Arg:
			put("\tmov x9, x", int(v.Imm), "\n")
		case Const:
			value := uint64(v.Imm)
			put("\tmovz x9, #", int(uint16(value)), "\n")
			for shift := 16; shift < 64; shift += 16 {
				if part := uint16(value >> shift); part != 0 {
					put("\tmovk x9, #", int(part), ", lsl #")
					put("", shift, "\n")
				}
			}
		case Add, Sub, Mul:
			put("\tldr x9, [sp, #", 8*v.A, "]\n")
			put("\tldr x10, [sp, #", 8*v.B, "]\n")
			switch v.Op {
			case Add:
				out = append(out, "\tadd x9, x9, x10\n"...)
			case Sub:
				out = append(out, "\tsub x9, x9, x10\n"...)
			case Mul:
				out = append(out, "\tmul x9, x9, x10\n"...)
			}
		}
		put("\tstr x9, [sp, #", 8*i, "]\n")
	}
	put("\tldr x0, [sp, #", 8*p.Result, "]\n")
	put("\tadd sp, sp, #", frame, "\n\tret\n.subsections_via_symbols\n")
	n, err := w.Write(out)
	if err == nil && n != len(out) {
		return io.ErrShortWrite
	}
	return err
}
