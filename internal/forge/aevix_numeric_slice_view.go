package forge

import (
	"encoding/json"
	"fmt"
)

func (l *aevLower) ownsNumericRoot(id int) bool {
	return !l.flow.isTextSlice(id) && l.flow.SliceOwners[id] == 0 && !l.flow.isBorrowedSlice(id)
}

func (l *aevLower) recordBaseForView() int {
	if l.recordResult == "" {
		return -1
	}
	return l.recordBase
}

func (l *aevLower) snapshotNumericView(c *aevCursor, source int) (int, error) {
	if !l.ownsNumericRoot(source) {
		return 0, fmt.Errorf("numeric slice view requires local root storage")
	}
	// The frame view owns no storage. An immutable local snapshot may refer to
	// root backing even when its lexical declaration executes in a loop.
	if l.flow.Slices >= 8 {
		return 0, fmt.Errorf("too many numeric slice view descriptors")
	}
	id := l.flow.Slices
	l.flow.Slices++
	mask := uint8(1) << id
	l.flow.SliceViews |= mask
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
	if !ok || op != "=" || l.flow.SliceViews&(1<<dest) == 0 || json.Unmarshal(raw, &rhs) != nil {
		return fmt.Errorf("only owned root numeric slice fields can be rebound")
	}
	source, ok := l.localSlice(c, &rhs)
	if !ok || !l.ownsNumericRoot(source) || l.sliceType(source) != l.sliceType(dest) {
		return fmt.Errorf("numeric field replacement needs a matching local root slice")
	}
	if source == dest {
		return nil
	}
	_, err := l.append(c, Inst{Op: RebindSliceView, A: source, Imm: int64(dest)})
	return err
}
