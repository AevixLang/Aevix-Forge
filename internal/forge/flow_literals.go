package forge

type flowLiteral struct {
	value int64
	store int
	known bool
}

// Cell addresses are exclusive to verified direct call ref operands.
func flowAddressedCells(f Flow) (addressed [64]bool) {
	for _, b := range f.Blocks {
		for _, call := range b.Calls {
			for pos, ref := range call.Refs {
				if !ref.Incoming {
					words := 1
					if pos == len(call.Args)-1 && call.PackedRecordWords != 0 {
						words = call.PackedRecordWords
					}
					for i := 0; i < words; i++ {
						addressed[ref.Index+i] = true
					}
				}
			}
		}
	}
	return addressed
}

// A literal stored only once in the entry block is available on every
// other block: verification excludes edges to entry. Early reads in entry
// itself must still observe the zero-initialized cell, not the later store.
func flowLiteralCells(f Flow) (cells [64]flowLiteral) {
	var stores [64]int
	addressed := flowAddressedCells(f)
	entry := f.Blocks[0]
	for i, b := range f.Blocks {
		for j, ref := range b.Memory {
			v := b.Values[j]
			if ref.Incoming || addressed[ref.Index] || v.Op != StoreCell {
				continue
			}
			stores[ref.Index]++
			if i == 0 && v.A >= entry.Params {
				if src := entry.Values[v.A-entry.Params]; src.Op == Const {
					cells[ref.Index] = flowLiteral{value: src.Imm, store: j, known: true}
				}
			}
		}
	}
	for i, n := range stores {
		cells[i].known = cells[i].known && n == 1
	}
	return cells
}

func flowBlockLiterals(b Block, entry bool, cells [64]flowLiteral) (result [256]flowLiteral) {
	for j, v := range b.Values {
		switch v.Op {
		case Const:
			result[b.Params+j] = flowLiteral{value: v.Imm, known: true}
		case LoadCell:
			ref := b.Memory[j]
			if !ref.Incoming {
				lit := cells[ref.Index]
				if lit.known && (!entry || j > lit.store) {
					result[b.Params+j] = lit
				}
			}
		}
	}
	return result
}

// Find one reciprocal that would otherwise be rematerialized on a CFG cycle.
// One extra callee-saved register bounds pressure and entry/exit cost.
func flowLoopReciprocal(f Flow, cells [64]flowLiteral) (uint64, bool) {
	var reach [maxNativeBlocks]graphBits
	for i, b := range f.Blocks {
		if b.End.Op == Jump || b.End.Op == Branch {
			reach[i].add(b.End.Yes.To)
		}
		if b.End.Op == Branch {
			reach[i].add(b.End.No.To)
		}
	}
	closeGraph(reach[:len(f.Blocks)])
	for i, b := range f.Blocks {
		if !reach[i].has(i) {
			continue
		}
		literals := flowBlockLiterals(b, i == 0, cells)
		for _, v := range b.Values {
			if (v.Op == SDiv || v.Op == SRem) && literals[v.B].known {
				if multiplier, _, ok := reciprocalI64(literals[v.B].value); ok {
					return multiplier, true
				}
			}
		}
	}
	return 0, false
}
