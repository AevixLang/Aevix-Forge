package forge

import (
	"encoding/json"
	"fmt"
)

func (l *aevLower) textSliceInitializer(n aevNode) *aevNode {
	if !l.allowPrint || (n.VarType != "" && n.VarType != "string[]") {
		return nil
	}
	var node aevNode
	if json.Unmarshal(n.Value, &node) != nil || node.Type != "Call" {
		return nil
	}
	id, ok := l.symbols[node.Callee]
	if !ok || l.decls[id].ReturnType != "string[]" {
		return nil
	}
	return &node
}

func (l *aevLower) bindTextSliceCall(c *aevCursor, name string, call *aevNode) error {
	id, err := l.reserveSliceResult(c, "string")
	if err != nil {
		return err
	}
	if _, err := l.lowerCallWithRecord(c, call, 0, true, "", 0, [maxPrivateSliceResults]int{id + 1}, 0); err != nil {
		return err
	}
	return l.bindLocalSlice(c, name, id)
}

func (l *aevLower) reserveSliceResult(c *aevCursor, element string) (int, error) {
	if l.flow.Slices >= 8 || l.flow.Cells >= 64 {
		return 0, fmt.Errorf("too many slice result descriptors")
	}
	id := l.flow.Slices
	l.flow.Slices++
	switch aevSliceElementKind(element) {
	case sliceString:
		l.flow.SliceText |= 1 << id
	case sliceI32:
		l.flow.SliceNarrow |= 1 << id
	case sliceU32:
		l.flow.SliceNarrow |= 1 << id
		l.flow.SliceUnsigned |= 1 << id
	case sliceBool:
		l.flow.SliceBool |= 1 << id
	case sliceU8:
		l.flow.SliceByte |= 1 << id
	case sliceI64:
	default:
		return 0, fmt.Errorf("unsupported slice result element type %q", element)
	}
	if len(c.scopes) > 0 {
		if l.flow.SliceOwners == nil {
			l.flow.SliceOwners = make(map[int]int)
		}
		l.flow.SliceOwners[id] = c.scopes[len(c.scopes)-1]
	}
	return id, nil
}

func (l *aevLower) returnTextSlice(c *aevCursor, raw json.RawMessage) error {
	var value aevNode
	if len(c.scopes) != 0 || json.Unmarshal(raw, &value) != nil {
		return fmt.Errorf("text slice returns require an owned slice outside a callee epoch")
	}
	id, ok := l.localSlice(c, &value)
	if !ok || !l.flow.isTextSlice(id) || l.flow.isBorrowedSlice(id) || l.flow.SliceOwners[id] != 0 {
		return fmt.Errorf("text slice returns require a named owned string slice")
	}
	if err := l.unwind(c, 0); err != nil {
		return err
	}
	l.flow.Blocks[c.block].End = Term{Op: Ret, Value: id}
	return nil
}
