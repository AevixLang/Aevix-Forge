package forge

import "fmt"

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
