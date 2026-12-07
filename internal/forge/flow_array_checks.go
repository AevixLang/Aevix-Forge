package forge

import "slices"

// coalesceArrayChecks runs on verified, block-local SSA. A reused check
// certifies exactly the same array and value. Two loads of private storage
// can also name the same value, but only within one write-free interval.
// Incoming and address-taken cells are deliberately excluded.
func coalesceArrayChecks(b Block, addressed [64]bool) (Block, [256]bool) {
	var omitted [256]bool
	count := 0
	for _, v := range b.Values {
		if v.Op == CheckIndex {
			count++
		}
	}
	if count < 2 {
		return b, omitted
	}
	type key struct {
		array int64
		word  int
	}
	checks := make(map[key]int, count)
	var latestLoad [64]int // encoded as value ID plus one
	var equivalent, replacement [256]int
	copied := false
	for i, v := range b.Values {
		id := b.Params + i
		switch v.Op {
		case LoadCell, StoreCell:
			c := b.Memory[i]
			if c.Incoming || addressed[c.Index] {
				continue
			}
			if v.Op == StoreCell {
				latestLoad[c.Index] = 0
			} else if known := latestLoad[c.Index]; known != 0 {
				equivalent[id] = known
			} else {
				latestLoad[c.Index] = id + 1
			}
		case CheckIndex:
			word := v.A
			if first := equivalent[word]; first != 0 {
				word = first - 1
			}
			k := key{v.Imm, word}
			if first := checks[k]; first != 0 {
				if !copied {
					b.Values = slices.Clone(b.Values)
					copied = true
				}
				// Keep SSA numbering, but make this dead slot operand-free
				// before computing the live range of the first check.
				b.Values[i] = Inst{Op: Const}
				replacement[id], omitted[id] = first, true
			} else {
				checks[k] = id + 1
			}
		case LoadElement, StoreElement:
			if first := replacement[v.A]; first != 0 {
				v.A = first - 1
				b.Values[i] = v
			}
		}
	}
	return b, omitted
}
