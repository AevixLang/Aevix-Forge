package forge

import (
	"fmt"
	"io"
	"strings"
)

// EmitLinuxX8664Flow implements scalar verified control flow on System V.
// Runtime operations and typed aggregate storage remain unsupported.
func EmitLinuxX8664Flow(w io.Writer, f Flow) error {
	if err := f.Verify(); err != nil {
		return err
	}
	if f.Cells != 0 || f.Slices != 0 || len(f.Arrays) != 0 || f.Epochs != 0 || len(f.Texts) != 0 {
		return fmt.Errorf("Linux x86-64 flow currently only supports scalar SSA")
	}
	slots, scratch := 0, 0
	for _, b := range f.Blocks {
		slots = max(slots, b.Params+len(b.Values))
		scratch = max(scratch, b.Params)
		for _, v := range b.Values {
			switch v.Op {
			case Const, Add, Sub, Mul, Eq, Ult, Slt:
			default:
				return fmt.Errorf("unsupported Linux x86-64 flow opcode %d", v.Op)
			}
		}
		switch b.End.Op {
		case Ret, Jump, Branch:
		default:
			return fmt.Errorf("unsupported Linux x86-64 terminator %d", b.End.Op)
		}
	}
	var out strings.Builder
	put := func(format string, args ...any) { fmt.Fprintf(&out, format, args...) }
	frame := (8*(slots+scratch) + 15) &^ 15
	put(".text\n.p2align 4\n.globl aevix_forge_entry\n.type aevix_forge_entry,@function\naevix_forge_entry:\n\tsubq $%d, %%rsp\n", frame)
	for i := 0; i < f.Blocks[0].Params; i++ {
		if i < len(x8664ArgRegs) {
			put("\tmovq %s, %d(%%rsp)\n", x8664ArgRegs[i], 8*i)
		} else {
			put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n", frame+8+8*(i-len(x8664ArgRegs)), 8*i)
		}
	}
	edge := func(e Edge) {
		// First capture all incoming words. Updating the target slots may
		// otherwise overwrite an unread source during swaps or back edges.
		for i, arg := range e.Args {
			put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n", 8*arg, 8*(slots+i))
		}
		for i := range e.Args {
			put("\tmovq %d(%%rsp), %%rax\n\tmovq %%rax, %d(%%rsp)\n", 8*(slots+i), 8*i)
		}
		put("\tjmp .Lforge_linux_block_%d\n", e.To)
	}
	for i, b := range f.Blocks {
		put(".Lforge_linux_block_%d:\n", i)
		for j, v := range b.Values {
			switch v.Op {
			case Const:
				put("\tmovabsq $0x%x, %%rax\n", uint64(v.Imm))
			case Add, Sub, Mul:
				mnemonic := "addq"
				if v.Op == Sub {
					mnemonic = "subq"
				} else if v.Op == Mul {
					mnemonic = "imulq"
				}
				put("\tmovq %d(%%rsp), %%rax\n\t%s %d(%%rsp), %%rax\n", 8*v.A, mnemonic, 8*v.B)
			case Eq, Ult, Slt:
				cond := "sete"
				if v.Op == Ult {
					cond = "setb"
				} else if v.Op == Slt {
					cond = "setl"
				}
				put("\tmovq %d(%%rsp), %%rax\n\tcmpq %d(%%rsp), %%rax\n\t%s %%al\n\tmovzbq %%al, %%rax\n", 8*v.A, 8*v.B, cond)
			}
			put("\tmovq %%rax, %d(%%rsp)\n", 8*(b.Params+j))
		}
		switch b.End.Op {
		case Ret:
			put("\tmovq %d(%%rsp), %%rax\n\taddq $%d, %%rsp\n\tret\n", 8*b.End.Value, frame)
		case Jump:
			edge(b.End.Yes)
		case Branch:
			put("\tcmpq $0, %d(%%rsp)\n\tje .Lforge_linux_else_%d\n", 8*b.End.Value, i)
			edge(b.End.Yes)
			put(".Lforge_linux_else_%d:\n", i)
			edge(b.End.No)
		}
	}
	put(".size aevix_forge_entry, .-aevix_forge_entry\n.section .note.GNU-stack,\"\",@progbits\n")
	n, err := io.WriteString(w, out.String())
	if err == nil && n != out.Len() {
		return io.ErrShortWrite
	}
	return err
}
