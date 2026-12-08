package forge

import (
	"encoding/json"
	"fmt"
)

func (f Flow) isTextArray(id int) bool {
	_, ok := f.TextArrayBases[id]
	return ok
}

// This first string array lowering is for nonescaping local allocations
// with small constant capacity. Use the existing checked-index capability.
func localTextArraySize(n aevNode) int {
	var expr aevNode
	if json.Unmarshal(n.Value, &expr) != nil || expr.Type != "New" || expr.Base != "string" ||
		expr.Size == nil || expr.Size.Type != "Number" || (n.VarType != "" && n.VarType != "string[]") {
		return 0
	}
	var size int
	if json.Unmarshal(expr.Size.Value, &size) != nil || size < 1 || size > 16 {
		return 0
	}
	return size
}

func (l *aevLower) declareTextArray(c *aevCursor, name string, size int) error {
	if l.flow.Cells+size+1 > 64 || l.arrayWords+size > 64 {
		return fmt.Errorf("local text array exceeds Forge slot budget")
	}
	if l.flow.TextArrayBases == nil {
		l.flow.TextArrayBases = make(map[int]int)
	}
	if l.arrayCells == nil {
		l.arrayCells = make(map[int]int)
	}
	if c.cells == nil {
		c.cells = make(map[string]CellRef)
	}
	id := len(l.flow.Arrays)
	base := l.flow.Cells
	l.flow.Arrays = append(l.flow.Arrays, size)
	l.arrayWords += size
	l.flow.TextArrayBases[id] = base
	for i := 0; i < size; i++ {
		slot, err := l.newTextCell(c)
		if err != nil {
			return err
		}
		if _, err := l.append(c, Inst{Op: SetText, A: slot}); err != nil {
			return err
		}
	}
	slot := l.flow.Cells
	l.flow.Cells++
	c.cells[name] = CellRef{Index: slot}
	l.arrayCells[slot] = id
	return nil
}

func (l *aevLower) isTextArrayIndex(c *aevCursor, n *aevNode) bool {
	if n == nil || n.Type != "Index" || n.Object == nil {
		return false
	}
	if id, ok := l.localSlice(c, n.Object); ok {
		return l.flow.isTextSlice(id)
	}
	if n.Object.Type != "Variable" {
		return false
	}
	var id string
	if json.Unmarshal(n.Object.Value, &id) != nil {
		return false
	}
	ref, ok := c.cells[id]
	return ok && l.isArray(ref) && l.flow.isTextArray(l.arrayCells[ref.Index])
}
