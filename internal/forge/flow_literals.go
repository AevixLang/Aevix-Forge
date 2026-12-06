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
			for _, ref := range call.Refs {
				if !ref.Incoming {
					addressed[ref.Index] = true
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
