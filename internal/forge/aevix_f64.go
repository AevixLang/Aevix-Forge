package forge

import (
	"encoding/json"
	"fmt"
	"math"
)

func (l *aevLower) isF64Cell(ref CellRef) bool {
	return !ref.Incoming && l.flow.F64Cells&(1<<ref.Index) != 0
}

func (l *aevLower) f64Variable(c *aevCursor, n *aevNode) (CellRef, bool) {
	var name string
	if n.Type == "Variable" && json.Unmarshal(n.Value, &name) == nil {
		ref, ok := c.cells[name]
		return ref, ok && l.isF64Cell(ref)
	}
	return CellRef{}, false
}

func (l *aevLower) isF64Expr(c *aevCursor, n *aevNode, depth int) bool {
	if n == nil || depth > 32 {
		return false
	}
	switch n.Type {
	case "Float":
		return true
	case "Variable":
		_, ok := l.f64Variable(c, n)
		return ok
	case "Neg":
		var inner aevNode
		return json.Unmarshal(n.Value, &inner) == nil && l.isF64Expr(c, &inner, depth+1)
	case "Add", "Sub", "Mul", "Div":
		return l.isF64Expr(c, n.Left, depth+1) && l.isF64Expr(c, n.Right, depth+1)
	}
	return false
}

func (l *aevLower) exprF64(c *aevCursor, n *aevNode, depth int) (int, error) {
	if n == nil || depth > 32 {
		return 0, fmt.Errorf("f64 expression exceeds bridge limits")
	}
	switch n.Type {
	case "Float":
		var v float64
		if len(n.Value) == 0 || string(n.Value) == "null" || json.Unmarshal(n.Value, &v) != nil {
			return 0, fmt.Errorf("invalid f64 literal")
		}
		return l.append(c, Inst{Op: F64Const, Imm: int64(math.Float64bits(v))})
	case "Variable":
		if ref, ok := l.f64Variable(c, n); ok {
			return l.append(c, Inst{Op: LoadF64, A: ref.Index})
		}
	case "Neg":
		var inner aevNode
		if err := json.Unmarshal(n.Value, &inner); err != nil {
			return 0, fmt.Errorf("invalid f64 negation")
		}
		id, err := l.exprF64(c, &inner, depth+1)
		if err != nil {
			return 0, err
		}
		return l.append(c, Inst{Op: NegF64, A: id})
	case "Add", "Sub", "Mul", "Div":
		op := map[string]Op{"Add": AddF64, "Sub": SubF64, "Mul": MulF64, "Div": DivF64}[n.Type]
		a, err := l.exprF64(c, n.Left, depth+1)
		if err != nil {
			return 0, err
		}
		b, err := l.exprF64(c, n.Right, depth+1)
		if err != nil {
			return 0, err
		}
		return l.append(c, Inst{Op: op, A: a, B: b})
	}
	return 0, fmt.Errorf("expected a supported f64 expression with matching operand types")
}

func (l *aevLower) compareF64(c *aevCursor, n *aevNode) (int, error) {
	pred, ok := map[string]int64{"==": fpEQ, "!=": fpNE, "<": fpLT, "<=": fpLE, ">": fpGT, ">=": fpGE}[n.Op]
	if !ok {
		return 0, fmt.Errorf("unsupported f64 comparison")
	}
	a, err := l.exprF64(c, n.Left, 0)
	if err != nil {
		return 0, err
	}
	b, err := l.exprF64(c, n.Right, 0)
	if err != nil {
		return 0, err
	}
	return l.append(c, Inst{Op: CmpF64, A: a, B: b, Imm: pred})
}

func (l *aevLower) bindF64(c *aevCursor, name string, raw json.RawMessage) error {
	ref := CellRef{Index: l.flow.Cells}
	l.flow.Cells++
	l.flow.F64Cells |= 1 << ref.Index
	if err := l.assignF64(c, ref, "=", raw); err != nil {
		return err
	}
	if c.cells == nil {
		c.cells = make(map[string]CellRef)
	}
	c.cells[name] = ref
	return nil
}

func (l *aevLower) assignF64(c *aevCursor, ref CellRef, op string, raw json.RawMessage) error {
	var rhs aevNode
	if json.Unmarshal(raw, &rhs) != nil {
		return fmt.Errorf("expected an initialized f64 expression")
	}
	var old int
	var binary Op
	if op != "=" {
		binary = map[string]Op{"+=": AddF64, "-=": SubF64, "*=": MulF64, "/=": DivF64}[op]
		if binary == 0 {
			return fmt.Errorf("unsupported f64 assignment %q", op)
		}
		var err error
		old, err = l.append(c, Inst{Op: LoadF64, A: ref.Index})
		if err != nil {
			return err
		}
	}
	id, err := l.exprF64(c, &rhs, 0)
	if err != nil {
		return err
	}
	if binary != 0 {
		id, err = l.append(c, Inst{Op: binary, A: old, B: id})
		if err != nil {
			return err
		}
	}
	_, err = l.append(c, Inst{Op: StoreF64, A: ref.Index, B: id})
	return err
}
