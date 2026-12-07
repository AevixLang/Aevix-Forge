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

func (l *aevLower) declareSlice(c *aevCursor, name string, size *aevNode, depth int) error {
	if c.block != 0 || depth != 0 || l.flow.Slices >= 8 || l.flow.Cells >= 64 {
		return fmt.Errorf("slice allocation requires function entry and an available descriptor")
	}
	var length int
	var err error
	switch {
	case l.isI32Expr(c, size, 0):
		length, err = l.exprI32(c, size, 0)
	case l.isU32Expr(c, size, 0):
		length, err = l.exprU32(c, size, 0)
	default:
		// Literal-size and other width paths need the reference's separate
		// compile-time checks. This path accepts resolved runtime i32/u32.
		return fmt.Errorf("slice length requires a runtime i32 or u32 expression")
	}
	if err != nil {
		return err
	}
	id := l.flow.Slices
	l.flow.Slices++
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
