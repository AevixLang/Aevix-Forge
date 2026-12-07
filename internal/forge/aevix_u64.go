package forge

import (
	"encoding/json"
	"fmt"
)

func (l *aevLower) isU64(ref CellRef) bool {
	return !ref.Incoming && l.u64Cells&(uint64(1)<<ref.Index) != 0
}

func (l *aevLower) isU64Call(n *aevNode) bool {
	id, ok := l.symbols[n.Callee]
	return ok && l.decls[id].ReturnType == "u64"
}

func (l *aevLower) isU64Expr(c *aevCursor, n *aevNode, depth int) bool {
	if n == nil || depth > 32 {
		return false
	}
	switch n.Type {
	case "Call":
		return l.isU64Call(n) || isCastU64(n)
	case "Variable":
		var name string
		if json.Unmarshal(n.Value, &name) != nil {
			return false
		}
		ref, ok := c.cells[name]
		return ok && l.isU64(ref)
	case "Add", "Sub", "Mul", "Div":
		return l.isU64Expr(c, n.Left, depth+1) && l.isU64Expr(c, n.Right, depth+1)
	default:
		return false
	}
}

func isCastU64(n *aevNode) bool {
	return n.Type == "Call" && n.Callee == "to_u64" && len(n.Args) == 1 && len(n.RefArgs) == 0
}

func u64Arithmetic(op string) (Op, bool) {
	switch op {
	case "Add", "+=":
		return Add, true
	case "Sub", "-=":
		return Sub, true
	case "Mul", "*=":
		return Mul, true
	case "Div", "/=":
		return UDiv64, true
	default:
		return 0, false
	}
}

func (l *aevLower) exprU64(c *aevCursor, n *aevNode, depth int) (int, error) {
	if n == nil || depth > 32 {
		return 0, fmt.Errorf("unsigned u64 expression exceeds bridge limits")
	}
	if isCastU64(n) {
		v, source, err := l.integerCastInput(c, &n.Args[0], depth+1)
		if err != nil || source == "u32" || source == "u64" {
			return v, err
		}
		return l.append(c, Inst{Op: CheckNonnegative, A: v})
	}
	if n.Type == "Call" && l.isU64Call(n) {
		return l.lowerCall(c, n, depth, true)
	}
	if n.Type == "Variable" {
		var name string
		if json.Unmarshal(n.Value, &name) != nil {
			return 0, fmt.Errorf("invalid unsigned u64 variable")
		}
		ref, ok := c.cells[name]
		if !ok || !l.isU64(ref) {
			return 0, fmt.Errorf("expected an unsigned u64 cell")
		}
		return l.memory(c, LoadCell, ref, 0)
	}
	op, ok := u64Arithmetic(n.Type)
	if !ok {
		return 0, fmt.Errorf("unsupported unsigned u64 operator %q", n.Type)
	}
	a, err := l.exprU64(c, n.Left, depth+1)
	if err != nil {
		return 0, err
	}
	b, err := l.exprU64(c, n.Right, depth+1)
	if err != nil {
		return 0, err
	}
	return l.append(c, Inst{Op: op, A: a, B: b})
}

func (l *aevLower) assignedU64(c *aevCursor, data json.RawMessage) (int, error) {
	var n aevNode
	if json.Unmarshal(data, &n) != nil {
		return 0, fmt.Errorf("expected a u64 expression")
	}
	if n.Type != "Number" {
		return l.exprU64(c, &n, 0)
	}
	var bits uint64
	if json.Unmarshal(n.Value, &bits) != nil || len(n.Value) == 0 || string(n.Value) == "null" {
		return 0, fmt.Errorf("literal outside the bridge's checked u64 range")
	}
	// Const carries the machine word's bits, not its source signedness.
	return l.append(c, Inst{Op: Const, Imm: int64(bits)})
}

func (l *aevLower) storeU64(c *aevCursor, ref CellRef, op string, data json.RawMessage) error {
	var a int
	var arithmetic Op
	if op != "=" {
		var ok bool
		arithmetic, ok = u64Arithmetic(op)
		if !ok {
			return fmt.Errorf("unsupported unsigned u64 assignment %q", op)
		}
		var err error
		a, err = l.memory(c, LoadCell, ref, 0)
		if err != nil {
			return err
		}
	}
	v, err := l.assignedU64(c, data)
	if err != nil {
		return err
	}
	if op != "=" {
		v, err = l.append(c, Inst{Op: arithmetic, A: a, B: v})
		if err != nil {
			return err
		}
	}
	_, err = l.memory(c, StoreCell, ref, v)
	return err
}
