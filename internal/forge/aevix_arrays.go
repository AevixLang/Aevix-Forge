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

// Only resolve a plain local name. Other len operands may have effects
// or dynamically determined lengths and must not enter this constant path.
func (l *aevLower) fixedArrayLength(c *aevCursor, n *aevNode) (int, bool) {
	if n.Type != "Call" || n.Callee != "len" || len(n.Args) != 1 || len(n.RefArgs) != 0 || n.Args[0].Type != "Variable" {
		return 0, false
	}
	var name string
	if json.Unmarshal(n.Args[0].Value, &name) != nil {
		return 0, false
	}
	ref, ok := c.cells[name]
	if !ok || !l.isArray(ref) {
		return 0, false
	}
	return l.flow.Arrays[l.arrayCells[ref.Index]], true
}

func (l *aevLower) declareArray(c *aevCursor, name string, n int, raw json.RawMessage) error {
	if l.flow.Cells >= 64 || l.arrayWords+n > 64 {
		return fmt.Errorf("too many array elements or local bindings")
	}
	id := len(l.flow.Arrays)
	l.flow.Arrays = append(l.flow.Arrays, n)
	l.arrayWords += n
	if err := l.assignArray(c, id, raw); err != nil {
		return err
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
	l.arrayCells[slot] = id
	return nil
}

func (l *aevLower) assignArray(c *aevCursor, id int, raw json.RawMessage) error {
	var rhs aevNode
	if json.Unmarshal(raw, &rhs) != nil {
		return fmt.Errorf("invalid fixed i64 array value")
	}
	n := l.flow.Arrays[id]
	if rhs.Type == "Variable" {
		var name string
		if json.Unmarshal(rhs.Value, &name) != nil {
			return fmt.Errorf("invalid source array binding")
		}
		ref, ok := c.cells[name]
		if !ok || !l.isArray(ref) || l.flow.Arrays[l.arrayCells[ref.Index]] != n {
			return fmt.Errorf("fixed array copy needs a local array of the same element type and size")
		}
		_, err := l.append(c, Inst{Op: CopyArray, A: id, B: l.arrayCells[ref.Index]})
		return err
	}
	if rhs.Type != "ArrayLit" || len(rhs.Elements) != n {
		return fmt.Errorf("fixed i64 array needs a matching array or full literal")
	}
	// Evaluate every element before writing any destination slot. Literal
	// replacement may read the previous value of the destination array.
	var values [64]int
	for i := range rhs.Elements {
		el := &rhs.Elements[i]
		var err error
		if el.Type == "Number" {
			values[i], err = l.defaultIntegerLiteral(c, el.Value)
		} else {
			values[i], err = l.expr(c, el, 0)
		}
		if err != nil {
			return err
		}
	}
	for i, value := range values[:n] {
		index, err := l.append(c, Inst{Op: Const, Imm: int64(i)})
		if err != nil {
			return err
		}
		checked, err := l.append(c, Inst{Op: CheckIndex, A: index, Imm: int64(id)})
		if err != nil {
			return err
		}
		if _, err := l.append(c, Inst{Op: StoreElement, A: checked, B: value, Imm: int64(id)}); err != nil {
			return err
		}
	}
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
	var arithmetic Op
	switch op {
	case "=":
	case "+=":
		arithmetic = Add
	case "-=":
		arithmetic = Sub
	case "*=":
		arithmetic = Mul
	case "/=":
		arithmetic = SDiv
	default:
		return fmt.Errorf("unsupported fixed array element assignment %q", op)
	}
	checked, id, err := l.arrayIndex(c, node, 0)
	if err != nil {
		return err
	}
	// The bounds check and compound target read precede RHS effects.
	var old int
	if op != "=" {
		old, err = l.append(c, Inst{Op: LoadElement, A: checked, Imm: int64(id)})
		if err != nil {
			return err
		}
	}
	var rhs aevNode
	if json.Unmarshal(raw, &rhs) != nil {
		return fmt.Errorf("invalid array element value")
	}
	value, err := l.expr(c, &rhs, 0)
	if err != nil {
		return err
	}
	if op != "=" {
		value, err = l.append(c, Inst{Op: arithmetic, A: old, B: value})
		if err != nil {
			return err
		}
	}
	_, err = l.append(c, Inst{Op: StoreElement, A: checked, B: value, Imm: int64(id)})
	return err
}
