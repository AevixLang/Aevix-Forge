package forge

import (
	"encoding/json"
	"fmt"
)

// The checked bridge can classify only widths it models. These helpers
// return canonical sign-/zero-extended small widths or full 64-bit bits.
func (l *aevLower) integerCastInput(c *aevCursor, n *aevNode, depth int) (int, string, error) {
	switch {
	case l.isByteExpr(c, n):
		v, err := l.byteOperand(c, n, depth)
		return v, "u8", err
	case n.Type == "Number":
		v, err := l.defaultIntegerLiteral(c, n.Value)
		return v, "i32", err
	case l.isI32Expr(c, n, depth):
		v, err := l.exprI32(c, n, depth)
		return v, "i32", err
	case l.isU32Expr(c, n, depth):
		v, err := l.exprU32(c, n, depth)
		return v, "u32", err
	case l.isU64Expr(c, n, depth):
		v, err := l.exprU64(c, n, depth)
		return v, "u64", err
	default:
		v, err := l.expr(c, n, depth)
		return v, "i64", err
	}
}

func (l *aevLower) isByteExpr(c *aevCursor, n *aevNode) bool {
	return n.Type == "Index" && l.indexedSliceType(c, n) == "u8" ||
		n.Type == "Call" && n.Callee == "to_u8" && len(n.Args) == 1 && len(n.RefArgs) == 0
}

func (l *aevLower) byteOperand(c *aevCursor, n *aevNode, depth int) (int, error) {
	if depth > 32 {
		return 0, fmt.Errorf("byte expression exceeds bridge limits")
	}
	if n.Type == "Index" && l.indexedSliceType(c, n) == "u8" {
		return l.loadIndexed(c, n, depth+1)
	}
	var value int
	var err error
	if n.Type == "Number" {
		value, err = l.defaultIntegerLiteral(c, n.Value)
	} else if l.isByteExpr(c, n) {
		value, _, err = l.integerCastInput(c, &n.Args[0], depth+1)
	} else {
		return 0, fmt.Errorf("byte assignment requires a u8 slice element, literal, or explicit to_u8")
	}
	if err != nil {
		return 0, err
	}
	return l.append(c, Inst{Op: CheckU8, A: value})
}

func (l *aevLower) isLegacyNumericToInt(c *aevCursor, n *aevNode) bool {
	return n.Callee == "to_int" && len(n.Args) == 1 && len(n.RefArgs) == 0 &&
		!l.isTextExpr(c, &n.Args[0]) && l.floatExprWidth(c, &n.Args[0], 0) == 0
}

// Infer a binding only when the checked AST and the known signature give
// the width. Never infer i64 from an otherwise untyped integer literal.
func (l *aevLower) knownI64Initializer(c *aevCursor, n *aevNode) bool {
	if n == nil {
		return false
	}
	switch n.Type {
	case "Variable":
		var id string
		if json.Unmarshal(n.Value, &id) != nil {
			return false
		}
		if ref, found := c.cells[id]; found {
			return !l.isBool(ref) && !l.isText(ref) && !l.isI32(ref) && !l.isU32(ref) && !l.isU64(ref) &&
				!l.isArray(ref) && !l.isSlice(ref) && !l.isStruct(ref) && l.enumType(ref) == "" && l.floatCellWidth(ref) == 0
		}
		_, ok := c.values[id]
		return ok
	case "Call":
		if n.Callee == "to_i64" && len(n.Args) == 1 && len(n.RefArgs) == 0 {
			return true
		}
		id, ok := l.symbols[n.Callee]
		return ok && l.decls[id].ReturnType == "i64"
	case "Index":
		return l.indexedSliceType(c, n) == "i64"
	case "MemberAccess":
		_, typ, err := l.structField(c, n)
		return err == nil && typ == "i64"
	}
	return false
}

// The current Aevix backend generates bare comparison literals as signed
// i32 values before promotion. Preserve its low bits rather than treating
// the numeric token as if it were an explicitly typed i64 initializer.
func aevComparisonLiteral(n *aevNode) (int64, bool) {
	if n == nil {
		return 0, false
	}
	negative := n.Type == "Neg"
	if negative {
		var inner aevNode
		if json.Unmarshal(n.Value, &inner) != nil {
			return 0, false
		}
		n = &inner
	}
	if n.Type != "Number" {
		return 0, false
	}
	v, ok := negativeIntegerMagnitude(n.Value)
	if !ok {
		return 0, false
	}
	if negative {
		v = 0 - v
	}
	return int64(int32(v)), true
}
