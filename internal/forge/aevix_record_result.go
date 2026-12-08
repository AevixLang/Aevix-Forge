package forge

import (
	"encoding/json"
	"fmt"
)

const maxPrivateRecordWords = 5
const maxPrivateSliceResults = 4

// Keep the familiar per-cell ABI while it fits. Wider signatures get one
// hidden destination pointer to a verified contiguous frame span.
func privateRecordOutputLayout(arguments, fields int) (lanes, packed int) {
	if fields > 1 && arguments+fields > 8 {
		return 1, fields
	}
	return fields, 0
}

// Use the checked private reference ABI for return destinations. The caller
// only passes distinct unobservable cells, never addresses from source code.
// A replacement writes to a staging buffer before publishing the new record.
func (l *aevLower) assignRecordCall(c *aevCursor, dest int, typ string, call *aevNode, fresh bool) (*aevCursor, error) {
	count := l.structs[typ].scalarWords()
	if count > maxPrivateRecordWords {
		return nil, fmt.Errorf("private record return supports up to five scalar fields")
	}
	out := dest
	if !fresh {
		if l.flow.Cells+count > 64 {
			return nil, fmt.Errorf("no slots to stage private record result")
		}
		out = l.flow.Cells
		l.flow.Cells += count
	}
	var sliceOut [maxPrivateSliceResults]int
	if l.structs[typ].hasSlice {
		if !fresh {
			return nil, fmt.Errorf("cannot replace a local slice record")
		}
		for i, field := range l.structs[typ].sliceIndices {
			id, err := l.reserveSliceResult(c, aevSliceParamType(l.structs[typ].types[field]))
			if err != nil {
				return nil, err
			}
			if l.ownsSliceRoot(id) && dest != l.recordBaseForView() {
				l.flow.SliceViews |= 1 << id
			}
			l.recordSliceField(dest, field, id)
			sliceOut[i] = id + 1
		}
	}
	textOut := 0
	if l.structs[typ].textField != 0 {
		slot, err := l.recordTextSlot(c, dest)
		if err != nil {
			return nil, err
		}
		textOut = slot + 1
	}
	if _, err := l.lowerCallWithRecord(c, call, 0, false, typ, out, sliceOut, textOut); err != nil {
		return nil, err
	}
	if out != dest {
		for i := 0; i < count; i++ {
			word, err := l.memory(c, LoadCell, CellRef{Index: out + i}, 0)
			if err != nil {
				return nil, err
			}
			if _, err := l.memory(c, StoreCell, CellRef{Index: dest + i}, word); err != nil {
				return nil, err
			}
		}
	}
	return c, nil
}

func (l *aevLower) returnRecord(c *aevCursor, value json.RawMessage) error {
	// Capture every scalar before defer/epoch cleanup, just like by-value
	// scalar returns. Only verified root-owned string slice descriptors escape.
	if l.flow.TextResult && len(c.scopes) != 0 {
		return fmt.Errorf("cannot return a computed text record from inside a callee epoch")
	}
	tail, err := l.assignStruct(c, l.recordBase, l.recordResult, value, true)
	if err != nil {
		return err
	}
	if err := l.unwind(tail, 0); err != nil {
		return err
	}
	for i := 0; i < l.structs[l.recordResult].scalarWords(); i++ {
		word, err := l.memory(tail, LoadCell, CellRef{Index: l.recordBase + i}, 0)
		if err != nil {
			return err
		}
		destination := CellRef{Index: l.recordArgs + i, Incoming: true}
		if l.flow.PackedRecordWords != 0 {
			destination.Index, destination.Field = l.recordArgs, i
		}
		if _, err := l.memory(tail, StoreCell, destination, word); err != nil {
			return err
		}
	}
	end := Term{Op: Ret, Value: -1}
	if l.flow.TextResult {
		slot, ok := l.structTextFields[l.recordBase]
		if !ok {
			return fmt.Errorf("record result lacks its scalar string")
		}
		if l.flow.SliceResult != 0 {
			end.Text = slot + 1
		} else {
			end.Value = slot
		}
	}
	for i, field := range l.structs[l.recordResult].sliceIndices {
		id, ok := l.structSliceFields[[2]int{l.recordBase, field}]
		if !ok || l.flow.SliceOwners[id] != 0 || l.flow.isBorrowedSlice(id) || len(c.scopes) != 0 {
			return fmt.Errorf("record result requires an owned root slice")
		}
		if i == 0 {
			end.Value = id
		} else if i == 1 {
			end.Slice2 = id + 1
		} else if i == 2 {
			end.Slice3 = id + 1
		} else {
			end.Slice4 = id + 1
		}
	}
	l.flow.Blocks[tail.block].End = end
	return nil
}
