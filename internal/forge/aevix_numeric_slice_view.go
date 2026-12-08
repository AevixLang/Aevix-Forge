package forge

import (
	"encoding/json"
	"fmt"
)

func (l *aevLower) ownsSliceRoot(id int) bool {
	return l.flow.SliceOwners[id] == 0 && !l.flow.isBorrowedSlice(id)
}

func (l *aevLower) recordBaseForView() int {
	if l.recordResult == "" {
		return -1
	}
	return l.recordBase
}

func (l *aevLower) snapshotSliceView(c *aevCursor, source int) (int, error) {
	if !l.ownsSliceRoot(source) && !l.flow.isSliceRef(source) {
		return 0, fmt.Errorf("slice view requires local root storage")
	}
	// The frame view owns no storage. An immutable local snapshot may refer to
	// root backing even when its lexical declaration executes in a loop.
	if l.flow.Slices >= 8 {
		return 0, fmt.Errorf("too many slice view descriptors")
	}
	id := l.flow.Slices
	l.flow.Slices++
	mask := uint8(1) << id
	l.flow.SliceViews |= mask
	if l.flow.isTextSlice(source) {
		l.flow.SliceText |= mask
	}
	if l.flow.SliceBool&(1<<source) != 0 {
		l.flow.SliceBool |= mask
	}
	if l.flow.SliceByte&(1<<source) != 0 {
		l.flow.SliceByte |= mask
	}
	if l.flow.SliceNarrow&(1<<source) != 0 {
		l.flow.SliceNarrow |= mask
	}
	if l.flow.SliceUnsigned&(1<<source) != 0 {
		l.flow.SliceUnsigned |= mask
	}
	_, err := l.append(c, Inst{Op: InitSliceView, A: source, Imm: int64(id)})
	return id, err
}

func (l *aevLower) rebindRecordSlice(c *aevCursor, dst *aevNode, op string, raw json.RawMessage) error {
	var rhs aevNode
	dest, ok := l.localSlice(c, dst)
	if !ok || op != "=" || !l.flow.canRebindSlice(dest) || json.Unmarshal(raw, &rhs) != nil {
		return fmt.Errorf("only owned root slice fields can be rebound")
	}
	source, ok := l.localSlice(c, &rhs)
	if !ok && rhs.Type == "New" && rhs.Size != nil && len(c.scopes) == 0 {
		element := rhs.Base
		if element == "int" {
			element = "i32"
		}
		if element != l.sliceType(dest) {
			return fmt.Errorf("field replacement needs matching element type")
		}
		var err error
		source, err = l.allocateSlice(c, element, rhs.Size, 0)
		if err != nil {
			return err
		}
		ok = true
	}
	if !ok || (!l.ownsSliceRoot(source) && !l.flow.isSliceRef(source)) || l.sliceType(source) != l.sliceType(dest) {
		return fmt.Errorf("field replacement needs a matching local root slice")
	}
	if source == dest {
		return nil
	}
	_, err := l.append(c, Inst{Op: RebindSliceView, A: source, Imm: int64(dest)})
	return err
}
