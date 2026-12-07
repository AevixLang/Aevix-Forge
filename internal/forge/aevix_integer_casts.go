package forge

// The checked bridge can classify only widths it models. These helpers
// return canonical sign-/zero-extended small widths or full 64-bit bits.
func (l *aevLower) integerCastInput(c *aevCursor, n *aevNode, depth int) (int, string, error) {
	switch {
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
