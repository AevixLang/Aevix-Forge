package forge

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func fixedI64ArrayLength(typ string) int {
	dim, ok := strings.CutPrefix(typ, "i64[")
	if !ok {
		return 0
	}
	dim, ok = strings.CutSuffix(dim, "]")
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(dim)
	if err != nil || n < 1 || n > 64 || strconv.Itoa(n) != dim {
		return 0
	}
	return n
}

func (l *aevLower) isArray(ref CellRef) bool {
	_, ok := l.arrayCells[ref.Index]
	return !ref.Incoming && ok
}

func (l *aevLower) declareArray(c *aevCursor, name string, n int, raw json.RawMessage) error {
	var literal aevNode
	if l.flow.Cells >= 64 || l.arrayWords+n > 64 {
		return fmt.Errorf("too many array elements or local bindings")
	}
	if json.Unmarshal(raw, &literal) != nil || literal.Type != "ArrayLit" || len(literal.Elements) != n {
		return fmt.Errorf("fixed i64 array expects a literal of its declared size")
	}
	id := int64(len(l.flow.Arrays))
	l.flow.Arrays = append(l.flow.Arrays, n)
	l.arrayWords += n
	for i := range literal.Elements {
		el := &literal.Elements[i]
		var value int
		var err error
		if el.Type == "Number" {
			value, err = l.defaultIntegerLiteral(c, el.Value)
		} else {
			value, err = l.expr(c, el, 0)
		}
		if err != nil {
			return err
		}
		index, err := l.append(c, Inst{Op: Const, Imm: int64(i)})
		if err != nil {
			return err
		}
		checked, err := l.append(c, Inst{Op: CheckIndex, A: index, Imm: id})
		if err != nil {
			return err
		}
		if _, err := l.append(c, Inst{Op: StoreElement, A: checked, B: value, Imm: id}); err != nil {
			return err
		}
	}
	if c.cells == nil {
		c.cells = make(map[string]CellRef)
	}
	if l.arrayCells == nil {
		l.arrayCells = make(map[int]int)
	}
	slot := l.flow.Cells
	l.flow.Cells++
	c.cells[name] = CellRef{Index: slot}
	l.arrayCells[slot] = int(id)
	return nil
}

func (l *aevLower) arrayIndex(c *aevCursor, node *aevNode, depth int) (checked, id int, err error) {
	if node.Object == nil || node.Object.Type != "Variable" || node.Index == nil || depth > 32 {
		return 0, 0, fmt.Errorf("indexing requires a local fixed i64 array")
	}
	var name string
	if json.Unmarshal(node.Object.Value, &name) != nil {
		return 0, 0, fmt.Errorf("invalid array binding")
	}
	ref, ok := c.cells[name]
	if !ok || !l.isArray(ref) {
		return 0, 0, fmt.Errorf("indexing requires a local fixed i64 array")
	}
	id = l.arrayCells[ref.Index]
	var index int
	if node.Index.Type == "Number" {
		index, err = l.defaultIntegerLiteral(c, node.Index.Value)
	} else if l.isI32Expr(c, node.Index, depth) {
		index, err = l.exprI32(c, node.Index, depth)
	} else {
		return 0, 0, fmt.Errorf("fixed array index requires i32 or a default integer literal")
	}
	if err != nil {
		return 0, 0, err
	}
	checked, err = l.append(c, Inst{Op: CheckIndex, A: index, Imm: int64(id)})
	return checked, id, err
}

func (l *aevLower) assignElement(c *aevCursor, node *aevNode, op string, raw json.RawMessage) error {
	if op != "=" {
		return fmt.Errorf("fixed array element assignment supports only =")
	}
	checked, id, err := l.arrayIndex(c, node, 0)
	if err != nil {
		return err
	}
	// The bounds error must precede any effects from evaluating the RHS.
	var rhs aevNode
	if json.Unmarshal(raw, &rhs) != nil {
		return fmt.Errorf("invalid array element value")
	}
	value, err := l.expr(c, &rhs, 0)
	if err != nil {
		return err
	}
	_, err = l.append(c, Inst{Op: StoreElement, A: checked, B: value, Imm: int64(id)})
	return err
}
