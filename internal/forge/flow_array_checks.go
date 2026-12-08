package forge

import "slices"

// coalesceArrayChecks runs on verified, block-local SSA. A reused check
// certifies exactly the same fixed array or unchanged slice descriptor and value. Two loads of private storage
// can also name the same value, but only within one write-free interval.
// Incoming and address-taken cells are deliberately excluded.
func coalesceArrayChecks(b Block, addressed [64]bool) (Block, [256]bool) {
	var omitted [256]bool
	count := 0
	for _, v := range b.Values {
		if v.Op == CheckIndex || v.Op == CheckSliceIndex {
			count++
		}
	}
	if count < 2 {
		return b, omitted
	}
	type key struct {
		check Op // fixed and dynamic descriptors use disjoint ID spaces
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
		case AllocSlice, SplitText, EpochEnd, InitSliceView, RebindSliceView, InitEmptySlice:
			// A site can allocate fresh backing storage on a later epoch
			// activation. Never transfer an index proof across this boundary.
			for k := range checks {
				if k.check == CheckSliceIndex {
					delete(checks, k)
				}
			}
		case Call:
			call := b.Calls[i]
			for k := range checks {
				if k.check == CheckSliceIndex && (len(call.Slices) != 0 || int(k.array)+1 == call.SliceOut || int(k.array)+1 == call.SliceOut2 || int(k.array)+1 == call.SliceOut3 || int(k.array)+1 == call.SliceOut4) {
					delete(checks, k)
				}
			}
		case CheckIndex, CheckSliceIndex:
			word := v.A
			if first := equivalent[word]; first != 0 {
				word = first - 1
			}
			k := key{v.Op, v.Imm, word}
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
		case LoadElement, StoreElement, LoadSliceElement, StoreSliceElement, LoadTextElement, StoreTextElement, LoadTextSliceElement, StoreTextSliceElement:
			if first := replacement[v.A]; first != 0 {
				v.A = first - 1
				b.Values[i] = v
			}
		}
	}
	return b, omitted
}
