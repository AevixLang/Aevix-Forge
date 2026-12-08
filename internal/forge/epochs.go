package forge

import (
	"fmt"
	"slices"
)

// Verify structured lifetime against the complete CFG, independently of the
// source lowerer. Each join must agree on the active stack, and a text cell
// cannot outlive its owner, even when reused by a later iteration.
func (f Flow) verifyEpochs(signatures []callSig) error {
	for cell, owner := range f.TextOwners {
		if cell < 0 || cell >= f.Cells || f.TextCells&(uint64(1)<<cell) == 0 || owner < 1 || owner > f.Epochs {
			return fmt.Errorf("invalid text cell owner")
		}
	}
	var epochSlices [17]uint8
	for descriptor, owner := range f.SliceOwners {
		if descriptor < 0 || descriptor >= f.Slices || owner < 1 || owner > f.Epochs {
			return fmt.Errorf("invalid slice descriptor owner")
		}
		epochSlices[owner] |= 1 << descriptor
	}
	if f.Epochs == 0 {
		return nil
	}
	queue := []int{0}
	var seen [maxNativeBlocks]bool
	var entry [maxNativeBlocks][]int
	// Definite initialization is required to read. Possible initialization
	// excludes a second allocation along even one path of the activation.
	// Once discovered, entries can only lose definite or gain possible bits.
	var definite, possible [maxNativeBlocks]uint8
	var pending [maxNativeBlocks]bool
	seen[0] = true
	pending[0] = true
	for head := 0; head < len(queue); head++ {
		id := queue[head]
		b := f.Blocks[id]
		stack := slices.Clone(entry[id])
		pending[id] = false
		live, maybe := definite[id], possible[id]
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
		for j, ins := range b.Values {
			switch ins.Op {
			case AllocSlice, SplitText:
				if ins.Op == SplitText && (depth(ins.A) < 0 || depth(ins.B) < 0) {
					return fmt.Errorf("block %d: split string used outside its epoch", id)
				}
				owner := f.SliceOwners[int(ins.Imm)]
				active := 0
				if len(stack) != 0 {
					active = stack[len(stack)-1]
				}
				if owner != active {
					return fmt.Errorf("block %d: slice allocation does not match the active owner", id)
				}
				if owner != 0 {
					mask := uint8(1) << ins.Imm
					if maybe&mask != 0 {
						return fmt.Errorf("block %d: slice allocated twice in one epoch activation", id)
					}
					live |= mask
					maybe |= mask
				}
			case LenSlice, CheckSliceIndex, LoadSliceElement, StoreSliceElement:
				if owner := f.SliceOwners[int(ins.Imm)]; owner != 0 &&
					(live&(1<<ins.Imm) == 0 || !slices.Contains(stack, owner)) {
					return fmt.Errorf("block %d: slice used outside its initialized epoch activation", id)
				}
			case LoadTextSliceElement, StoreTextSliceElement:
				owner := f.SliceOwners[int(ins.Imm)]
				arrayDepth := 0
				if owner != 0 {
					i := slices.Index(stack, owner)
					if i < 0 || live&(1<<ins.Imm) == 0 {
						return fmt.Errorf("block %d: text slice outside its allocation", id)
					}
					arrayDepth = i + 1
				}
				other := depth(ins.B)
				if other < 0 || (ins.Op == LoadTextSliceElement && arrayDepth > other) || (ins.Op == StoreTextSliceElement && other > arrayDepth) {
					return fmt.Errorf("block %d: text slice access would outlive its owner", id)
				}
			case Call:
				if out := b.Calls[j].TextOut; out != 0 && depth(out-1) != len(stack) {
					return fmt.Errorf("block %d: private string result must belong to active epoch", id)
				}
				for _, output := range b.Calls[j].sliceOutputs() {
					if output == 0 {
						continue
					}
					descriptor := output - 1
					active := 0
					if len(stack) > 0 {
						active = stack[len(stack)-1]
					}
					if f.SliceOwners[descriptor] != active {
						return fmt.Errorf("block %d: slice result ownership differs from active epoch", id)
					}
					if active != 0 {
						mask := uint8(1) << descriptor
						if maybe&mask != 0 {
							return fmt.Errorf("block %d: slice result already initialized in this epoch", id)
						}
						live |= mask
						maybe |= mask
					}
				}
				for _, slot := range b.Calls[j].Texts {
					if depth(slot) < 0 {
						return fmt.Errorf("block %d: borrowed string used outside its epoch", id)
					}
				}
				call := b.Calls[j]
				for pos, descriptor := range call.Slices {
					owner := f.SliceOwners[descriptor]
					active := 0
					if len(stack) != 0 {
						active = stack[len(stack)-1]
					}
					if signatures[call.Callee].sliceRefs&(1<<pos) != 0 && active != 0 {
						return fmt.Errorf("block %d: descriptor reference requires the active root", id)
					}
					if signatures[call.Callee].mutableText&(1<<pos) != 0 && owner != active {
						return fmt.Errorf("block %d: writable text slice must belong to active epoch", id)
					}
					if owner != 0 && (live&(1<<descriptor) == 0 || !slices.Contains(stack, owner)) {
						return fmt.Errorf("block %d: borrowed slice used outside its initialized epoch activation", id)
					}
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
				live &^= epochSlices[ins.Imm]
				maybe &^= epochSlices[ins.Imm]
				stack = stack[:len(stack)-1]
			case SetText, SelectTextLiteral, LenText, ByteAt, PrintTextCell, FileOpen, FileOpenChecked, FileAtomicOpen, DirOpen, StderrLine, StdoutPut, ParseTextI32, StringHash:
				if depth(ins.A) < 0 {
					return fmt.Errorf("block %d: text cell used outside its epoch", id)
				}
			case FilePut:
				if depth(ins.B) < 0 {
					return fmt.Errorf("block %d: stream write uses a string outside its epoch", id)
				}
			case FileReplace:
				if depth(ins.A) < 0 || depth(ins.B) < 0 {
					return fmt.Errorf("block %d: atomic output uses a string outside its epoch", id)
				}
			case LoadTextElement, StoreTextElement:
				array, other := depth(f.TextArrayBases[int(ins.Imm)]), depth(ins.B)
				if array < 0 || other < 0 || (ins.Op == LoadTextElement && array > other) || (ins.Op == StoreTextElement && other > array) {
					return fmt.Errorf("block %d: text array access would outlive its owner", id)
				}
			case CopyText:
				dest, src := depth(ins.A), depth(ins.B)
				if dest < 0 || src < 0 || src > dest {
					return fmt.Errorf("block %d: epoch string would outlive its owner", id)
				}
			case EqText, EqCharAtText, StartsText, EndsText, ContainsText:
				if depth(ins.A) < 0 || depth(ins.B) < 0 {
					return fmt.Errorf("block %d: text comparison outside owner epoch", id)
				}
			case ArgText, FileNext, FileContents, DirNext, FormatIntegerText:
				if depth(ins.A) != len(stack) {
					return fmt.Errorf("block %d: new text result must belong to active epoch", id)
				}
			case BytesToText:
				owner := f.SliceOwners[ins.B]
				if depth(ins.A) != len(stack) || owner != 0 && (live&(1<<ins.B) == 0 || !slices.Contains(stack, owner)) {
					return fmt.Errorf("block %d: byte-to-text copy requires a live source and an active text owner", id)
				}
			case JoinText:
				owner := f.SliceOwners[int(ins.Imm)]
				if depth(ins.A) != len(stack) || depth(ins.B) < 0 ||
					owner != 0 && (live&(1<<ins.Imm) == 0 || !slices.Contains(stack, owner)) {
					return fmt.Errorf("block %d: join requires an active destination and live separator/slice", id)
				}
			case SubstrText, CharAtText:
				if depth(ins.A) != len(stack) || depth(ins.B) < 0 {
					return fmt.Errorf("block %d: substring requires a live source and an active owner", id)
				}
			case ConcatText:
				if depth(ins.A) != len(stack) || depth(ins.B) < 0 || depth(int(ins.Imm)) < 0 {
					return fmt.Errorf("block %d: concat result must belong to active epoch", id)
				}
			}
		}
		edge := func(to int) error {
			changed := false
			if seen[to] {
				if !slices.Equal(entry[to], stack) {
					return fmt.Errorf("block %d: inconsistent epoch stack at merge %d", id, to)
				}
				all, some := definite[to]&live, possible[to]|maybe
				changed = all != definite[to] || some != possible[to]
				definite[to], possible[to] = all, some
			} else {
				seen[to] = true
				entry[to] = slices.Clone(stack)
				definite[to], possible[to] = live, maybe
				changed = true
			}
			if changed && !pending[to] {
				queue = append(queue, to)
				pending[to] = true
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
