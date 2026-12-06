package forge

import (
	"fmt"
	"io"
	"strings"
)

// EmitDarwinARM64Flow emits a leaf function using parallel edge copies. The
// stack layout is reused for each block; no values survive an edge unless
// explicitly passed. x9-x16 are caller-saved scratch registers.
func EmitDarwinARM64Flow(w io.Writer, f Flow) error {
	if err := f.Verify(); err != nil {
		return err
	}
	slots := 0
	for _, b := range f.Blocks {
		slots = max(slots, b.Params+len(b.Values))
	}
	frame := (slots*8 + 15) &^ 15
	var out strings.Builder
	out.Grow(256 + slots*84)
	put := func(pattern string, args ...any) { fmt.Fprintf(&out, pattern, args...) }
	load := func(r, slot int) { put("\tldr x%d, [sp, #%d]\n", r, 8*slot) }
	store := func(r, slot int) { put("\tstr x%d, [sp, #%d]\n", r, 8*slot) }
	edge := func(e Edge) {
		// Read every input before writing any destination, including self-edges.
		for i, v := range e.Args {
			load(9+i, v)
		}
		for i := range e.Args {
			store(9+i, i)
		}
		put("\tb Lforge_block_%d\n", e.To)
	}
	put(".text\n.p2align 2\n.globl _aevix_forge_entry\n_aevix_forge_entry:\n")
	if frame != 0 {
		put("\tsub sp, sp, #%d\n", frame)
	}
	for i := 0; i < f.Blocks[0].Params; i++ {
		store(i, i)
	}
	for i, b := range f.Blocks {
		put("Lforge_block_%d:\n", i)
		for j, v := range b.Values {
			if v.Op == Const {
				val := uint64(v.Imm)
				put("\tmovz x9, #%d\n", uint16(val))
				for shift := 16; shift < 64; shift += 16 {
					if part := uint16(val >> shift); part != 0 {
						put("\tmovk x9, #%d, lsl #%d\n", part, shift)
					}
				}
			} else {
				load(9, v.A)
				load(10, v.B)
				switch v.Op {
				case Add:
					put("\tadd x9, x9, x10\n")
				case Sub:
					put("\tsub x9, x9, x10\n")
				case Mul:
					put("\tmul x9, x9, x10\n")
				case Eq, Ult, Slt:
					cond := "eq"
					if v.Op == Ult {
						cond = "lo"
					} else if v.Op == Slt {
						cond = "lt"
					}
					put("\tcmp x9, x10\n\tcset x9, %s\n", cond)
				}
			}
			store(9, b.Params+j)
		}
		switch b.End.Op {
		case Ret:
			load(0, b.End.Value)
			if frame != 0 {
				put("\tadd sp, sp, #%d\n", frame)
			}
			put("\tret\n")
		case Jump:
			edge(b.End.Yes)
		case Branch:
			load(9, b.End.Value)
			put("\tcbz x9, Lforge_else_%d\n", i)
			edge(b.End.Yes)
			put("Lforge_else_%d:\n", i)
			edge(b.End.No)
		}
	}
	put(".subsections_via_symbols\n")
	n, err := io.WriteString(w, out.String())
	if err == nil && n != out.Len() {
		return io.ErrShortWrite
	}
	return err
}
