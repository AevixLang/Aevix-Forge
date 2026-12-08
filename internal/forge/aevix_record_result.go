package forge

import (
	"encoding/json"
	"fmt"
)

const maxPrivateRecordWords = 3

// Use the checked private reference ABI for return destinations. The caller
// only passes distinct unobservable cells, never addresses from source code.
// A replacement writes to a staging buffer before publishing the new record.
func (l *aevLower) assignRecordCall(c *aevCursor, dest int, typ string, call *aevNode, fresh bool) (*aevCursor, error) {
	count := l.structs[typ].scalarWords()
	if count == 0 || count > maxPrivateRecordWords {
		return nil, fmt.Errorf("private record return needs one to three scalar fields")
	}
	out := dest
	if !fresh {
		if l.flow.Cells+count > 64 {
			return nil, fmt.Errorf("no slots to stage private record result")
		}
		out = l.flow.Cells
		l.flow.Cells += count
	}
	textSliceOut := 0
	if l.structs[typ].hasTextSlice {
		if !fresh {
			return nil, fmt.Errorf("cannot replace a local text slice record")
		}
		id, err := l.reserveTextSliceResult(c)
		if err != nil {
			return nil, err
		}
		l.recordSliceField(dest, id)
		textSliceOut = id + 1
	}
	if _, err := l.lowerCallWithRecord(c, call, 0, false, typ, out, textSliceOut); err != nil {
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
	// scalar returns. No string, slice, pointer or aggregate alias escapes.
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
		if _, err := l.memory(tail, StoreCell, CellRef{Index: l.recordArgs + i, Incoming: true}, word); err != nil {
			return err
		}
	}
	valueID := -1
	if l.flow.TextSliceResult {
		var ok bool
		valueID, ok = l.structSliceFields[l.recordBase]
		if !ok || l.flow.SliceOwners[valueID] != 0 || l.flow.isBorrowedSlice(valueID) || len(c.scopes) != 0 {
			return fmt.Errorf("record result requires an owned root string slice")
		}
	}
	l.flow.Blocks[tail.block].End = Term{Op: Ret, Value: valueID}
	return nil
}
