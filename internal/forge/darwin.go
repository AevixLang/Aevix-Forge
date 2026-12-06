package forge

import (
	"fmt"
	"io"
	"strings"
)

// EmitDarwinARM64 emits a leaf function using only caller-saved scratch
// registers. Incoming arguments remain in x0 to x7 until the final return.
func EmitDarwinARM64(w io.Writer, p Program) error {
	if err := p.Verify(); err != nil {
		return err
	}
	var out strings.Builder
	frame := (8*len(p.Values) + 15) &^ 15
	fmt.Fprintf(&out, ".text\n.p2align 2\n.globl _aevix_forge_entry\n_aevix_forge_entry:\n\tsub sp, sp, #%d\n", frame)
	for i, v := range p.Values {
		switch v.Op {
		case Arg:
			fmt.Fprintf(&out, "\tmov x9, x%d\n", v.Imm)
		case Const:
			value := uint64(v.Imm)
			fmt.Fprintf(&out, "\tmovz x9, #%d\n", uint16(value))
			for shift := 16; shift < 64; shift += 16 {
				if part := uint16(value >> shift); part != 0 {
					fmt.Fprintf(&out, "\tmovk x9, #%d, lsl #%d\n", part, shift)
				}
			}
		case Add, Sub, Mul:
			fmt.Fprintf(&out, "\tldr x9, [sp, #%d]\n\tldr x10, [sp, #%d]\n", 8*v.A, 8*v.B)
			mnemonic := "add"
			if v.Op == Sub {
				mnemonic = "sub"
			} else if v.Op == Mul {
				mnemonic = "mul"
			}
			fmt.Fprintf(&out, "\t%s x9, x9, x10\n", mnemonic)
		}
		fmt.Fprintf(&out, "\tstr x9, [sp, #%d]\n", 8*i)
	}
	fmt.Fprintf(&out, "\tldr x0, [sp, #%d]\n\tadd sp, sp, #%d\n\tret\n.subsections_via_symbols\n", 8*p.Result, frame)
	_, err := io.WriteString(w, out.String())
	return err
}
