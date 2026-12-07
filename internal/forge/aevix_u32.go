package forge

import (
	"encoding/json"
	"fmt"
)

// Only explicit u32 conversions and arithmetic entirely within this
// lane are accepted; other source widths must not silently become words.
func (l *aevLower) isU32Expr(c *aevCursor, n *aevNode, depth int) bool {
	if n == nil || depth > 32 {
		return false
	}
	switch n.Type {
	case "Index":
		return l.indexedSliceType(c, n) == "u32"
	case "MemberAccess":
		_, typ, err := l.structField(c, n)
		return err == nil && typ == "u32"
	case "Variable":
		var name string
		if json.Unmarshal(n.Value, &name) != nil {
			return false
		}
		ref, ok := c.cells[name]
		return ok && l.isU32(ref)
	case "Call":
		return l.isU32Call(n) || (n.Callee == "to_u32" && len(n.Args) == 1 && len(n.RefArgs) == 0)
	case "Add", "Sub", "Mul", "Div", "Mod":
		return l.isU32Expr(c, n.Left, depth+1) && l.isU32Expr(c, n.Right, depth+1)
	}
	return false
}

func (l *aevLower) exprU32(c *aevCursor, n *aevNode, depth int) (int, error) {
	if n == nil || depth > 32 {
		return 0, fmt.Errorf("unsigned u32 expression exceeds bridge limits")
	}
	if n.Type == "Index" {
		if l.indexedSliceType(c, n) != "u32" {
			return 0, fmt.Errorf("expected a u32 slice element")
		}
		return l.loadIndexed(c, n, depth+1)
	}
	if n.Type == "MemberAccess" {
		ref, typ, err := l.structField(c, n)
		if err != nil || typ != "u32" {
			return 0, fmt.Errorf("expected an unsigned u32 field")
		}
		return l.memory(c, LoadCell, ref, 0)
	}
	if n.Type == "Variable" {
		var name string
		if json.Unmarshal(n.Value, &name) != nil {
			return 0, fmt.Errorf("invalid unsigned u32 variable")
		}
		ref, ok := c.cells[name]
		if !ok || !l.isU32(ref) {
			return 0, fmt.Errorf("expected an unsigned u32 cell")
		}
		return l.memory(c, LoadCell, ref, 0)
	}
	if n.Type == "Call" {
		if l.isU32Call(n) {
			return l.lowerCall(c, n, depth, true)
		}
		if n.Callee == "to_u32" && len(n.Args) == 1 && len(n.RefArgs) == 0 {
			if width := l.floatExprWidth(c, &n.Args[0], depth+1); width != 0 {
				return l.floatToInt(c, &n.Args[0], depth+1, width, true)
			}
			v, source, err := l.integerCastInput(c, &n.Args[0], depth+1)
			if err != nil || source == "u32" {
				return v, err
			}
			return l.append(c, Inst{Op: CheckU32, A: v})
		}
		return 0, fmt.Errorf("unsupported unsigned u32 call %q", n.Callee)
	}
	a, err := l.exprU32(c, n.Left, depth+1)
	if err != nil {
		return 0, err
	}
	b, err := l.exprU32(c, n.Right, depth+1)
	if err != nil {
		return 0, err
	}
	var op Op
	switch n.Type {
	case "Add":
		op = Add
	case "Sub":
		op = Sub
	case "Mul":
		op = Mul
	case "Div":
		return l.append(c, Inst{Op: UDiv32, A: a, B: b})
	case "Mod":
		return l.append(c, Inst{Op: URem32, A: a, B: b})
	default:
		return 0, fmt.Errorf("unsupported unsigned u32 operator %q", n.Type)
	}
	v, err := l.append(c, Inst{Op: op, A: a, B: b})
	if err != nil {
		return 0, err
	}
	return l.append(c, Inst{Op: ZeroU32, A: v})
}

func (l *aevLower) isU32Call(n *aevNode) bool {
	id, ok := l.symbols[n.Callee]
	return ok && l.decls[id].ReturnType == "u32"
}

func (l *aevLower) isU32(ref CellRef) bool {
	return !ref.Incoming && l.u32Cells&(uint64(1)<<ref.Index) != 0
}

func (l *aevLower) unsigned32Literal(c *aevCursor, raw json.RawMessage) (int, error) {
	var v uint32
	if err := json.Unmarshal(raw, &v); err != nil || len(raw) == 0 || string(raw) == "null" {
		return 0, fmt.Errorf("literal outside the bridge's checked u32 range")
	}
	return l.append(c, Inst{Op: Const, Imm: int64(v)})
}

func (l *aevLower) assignedU32(c *aevCursor, data json.RawMessage) (int, error) {
	var n aevNode
	if err := json.Unmarshal(data, &n); err != nil {
		return 0, fmt.Errorf("expected a u32 expression")
	}
	if n.Type == "Number" {
		return l.unsigned32Literal(c, n.Value)
	}
	if !l.isU32Expr(c, &n, 0) {
		return 0, fmt.Errorf("unsupported unsigned u32 expression")
	}
	return l.exprU32(c, &n, 0)
}
