package forge

import (
	"encoding/json"
	"fmt"
)

func i64SliceAllocation(n aevNode) (*aevNode, bool) {
	var v aevNode
	if n.VarType != "" && n.VarType != "i64[]" {
		return nil, false
	}
	if json.Unmarshal(n.Value, &v) != nil || v.Type != "New" || v.Base != "i64" || v.Size == nil {
		return nil, false
	}
	return v.Size, true
}

func (l *aevLower) isSlice(ref CellRef) bool {
	_, ok := l.sliceCells[ref.Index]
	return !ref.Incoming && ok
}

func (l *aevLower) sliceLengthOperand(c *aevCursor, n *aevNode) (int, bool) {
	if n.Type != "Call" || n.Callee != "len" || len(n.Args) != 1 || len(n.RefArgs) != 0 || n.Args[0].Type != "Variable" {
		return 0, false
	}
	var name string
	if json.Unmarshal(n.Args[0].Value, &name) != nil {
		return 0, false
	}
	ref, ok := c.cells[name]
	if !ok || !l.isSlice(ref) {
		return 0, false
	}
	return l.sliceCells[ref.Index], true
}

// Match the reference distinction between a directly invalid constant
// (compile error) and an invalid value obtained at runtime (trap).
func i64SliceLiteralLength(size *aevNode) (int64, bool, error) {
	node := size
	negative := size.Type == "Neg"
	var operand aevNode
	if negative {
		if json.Unmarshal(size.Value, &operand) != nil {
			return 0, false, nil
		}
		node = &operand
	}
	if node.Type != "Number" {
		return 0, false, nil
	}
	var unsigned uint64
	if len(node.Value) == 0 || string(node.Value) == "null" || json.Unmarshal(node.Value, &unsigned) != nil {
		return 0, true, fmt.Errorf("invalid integer literal for array size")
	}
	if negative || unsigned == 0 {
		return 0, true, fmt.Errorf("new requires an explicit positive array size, e.g. new int[16]")
	}
	if unsigned > maxI64SliceLength {
		return 0, true, fmt.Errorf("array size exceeds the allocation limit")
	}
	return int64(unsigned), true, nil
}

func (l *aevLower) declareSlice(c *aevCursor, name string, size *aevNode, depth int) error {
	owner := 0
	if len(c.frames) > 0 {
		owner = c.frames[len(c.frames)-1].epoch
	}
	if (depth != 0 && owner == 0) || l.flow.Slices >= 8 || l.flow.Cells >= 64 {
		return fmt.Errorf("slice allocation requires root or a direct epoch scope and an available descriptor")
	}
	literal, constant, err := i64SliceLiteralLength(size)
	if err != nil {
		return err
	}
	var length int
	switch {
	case constant:
		length, err = l.append(c, Inst{Op: Const, Imm: literal})
	case l.isI32Expr(c, size, 0):
		length, err = l.exprI32(c, size, 0)
	case l.isU32Expr(c, size, 0):
		length, err = l.exprU32(c, size, 0)
	default:
		// The checked source and i64 path rule out floats, logical values
		// and addresses. Keep all 64 bits until the runtime allocation check.
		length, err = l.expr(c, size, 0)
	}
	if err != nil {
		return err
	}
	id := l.flow.Slices
	l.flow.Slices++
	if owner != 0 {
		if l.flow.SliceOwners == nil {
			l.flow.SliceOwners = make(map[int]int)
		}
		l.flow.SliceOwners[id] = owner
	}
	if _, err := l.append(c, Inst{Op: AllocSlice, A: length, Imm: int64(id)}); err != nil {
		return err
	}
	slot := l.flow.Cells
	l.flow.Cells++
	if c.cells == nil {
		c.cells = make(map[string]CellRef)
	}
	if l.sliceCells == nil {
		l.sliceCells = make(map[int]int)
	}
	l.sliceCells[slot] = id
	c.cells[name] = CellRef{Index: slot}
	return nil
}
