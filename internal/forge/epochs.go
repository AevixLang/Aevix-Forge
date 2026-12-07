package forge

import (
	"fmt"
	"slices"
)

// Verify structured lifetime against the complete CFG, independently of the
// source lowerer. Each join must agree on the active stack, and a text cell
// cannot outlive its owner, even when reused by a later iteration.
func (f Flow) verifyEpochs() error {
	for cell, owner := range f.TextOwners {
		if cell < 0 || cell >= f.Cells || f.TextCells&(uint64(1)<<cell) == 0 || owner < 1 || owner > f.Epochs {
			return fmt.Errorf("invalid text cell owner")
		}
	}
	if f.Epochs == 0 {
		return nil
	}
	queue := []int{0}
	var seen [64]bool
	var entry [64][]int
	seen[0] = true
	for head := 0; head < len(queue); head++ {
		id := queue[head]
		b := f.Blocks[id]
		stack := slices.Clone(entry[id])
		depth := func(slot int) int {
			owner := f.TextOwners[slot]
			if owner == 0 {
				return 0
			}
			i := slices.Index(stack, owner)
			if i < 0 {
				return -1
			}
			return i + 1
		}
		for _, ins := range b.Values {
			switch ins.Op {
			case AllocSlice:
				// Slice descriptors are immutable and may be used in nested
				// epochs, but their allocation must never be rolled back by
				// ending a local epoch.
				if len(stack) != 0 {
					return fmt.Errorf("block %d: root slice allocated inside an epoch", id)
				}
			case EpochBegin:
				site := int(ins.Imm)
				if slices.Contains(stack, site) {
					return fmt.Errorf("block %d: epoch site already active", id)
				}
				stack = append(stack, site)
			case EpochEnd:
				if len(stack) == 0 || stack[len(stack)-1] != int(ins.Imm) {
					return fmt.Errorf("block %d: unbalanced epoch end", id)
				}
				stack = stack[:len(stack)-1]
			case SetText, LenText, PrintTextCell:
				if depth(ins.A) < 0 {
					return fmt.Errorf("block %d: text cell used outside its epoch", id)
				}
			case CopyText:
				dest, src := depth(ins.A), depth(ins.B)
				if dest < 0 || src < 0 || src > dest {
					return fmt.Errorf("block %d: epoch string would outlive its owner", id)
				}
			case EqText:
				if depth(ins.A) < 0 || depth(ins.B) < 0 {
					return fmt.Errorf("block %d: text comparison outside owner epoch", id)
				}
			case ConcatText:
				if depth(ins.A) != len(stack) || depth(ins.B) < 0 || depth(int(ins.Imm)) < 0 {
					return fmt.Errorf("block %d: concat result must belong to active epoch", id)
				}
			}
		}
		edge := func(to int) error {
			if seen[to] {
				if !slices.Equal(entry[to], stack) {
					return fmt.Errorf("block %d: inconsistent epoch stack at merge %d", id, to)
				}
			} else {
				seen[to] = true
				entry[to] = slices.Clone(stack)
				queue = append(queue, to)
			}
			return nil
		}
		switch b.End.Op {
		case Ret:
			if len(stack) != 0 {
				return fmt.Errorf("block %d: return with active epoch", id)
			}
		case Jump:
			if err := edge(b.End.Yes.To); err != nil {
				return err
			}
		case Branch:
			if err := edge(b.End.Yes.To); err != nil {
				return err
			}
			if err := edge(b.End.No.To); err != nil {
				return err
			}
		}
	}
	return nil
}
