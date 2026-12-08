package forge

func (l *aevLower) floatToInt(c *aevCursor, source *aevNode, depth, width int, unsigned bool) (int, error) {
	value, err := l.exprFloat(c, source, depth, width)
	if err != nil {
		return 0, err
	}
	op := FloatToI32
	if unsigned {
		op = FloatToU32
	}
	return l.append(c, Inst{Op: op, A: value, Imm: int64(width)})
}

func floatConversionWidth(n *aevNode) int {
	if n.Type != "Call" || len(n.Args) != 1 || len(n.RefArgs) != 0 {
		return 0
	}
	switch n.Callee {
	case "to_f32":
		return 32
	case "to_f64":
		return 64
	}
	return 0
}

func (l *aevLower) toFloat(c *aevCursor, source *aevNode, depth, width int) (int, error) {
	if actual := l.floatExprWidth(c, source, depth); actual != 0 {
		value, err := l.exprFloat(c, source, depth, actual)
		if err != nil || actual == width {
			return value, err
		}
		op := WidenF32
		if width == 32 {
			op = NarrowF64
		}
		return l.append(c, Inst{Op: op, A: value})
	}

	lower, op := l.expr, SignedToF64
	if l.isI32Expr(c, source, depth) {
		lower = l.exprI32
	} else if l.isU32Expr(c, source, depth) {
		lower, op = l.exprU32, UnsignedToF64
	} else if l.isU64Expr(c, source, depth) {
		lower, op = l.exprU64, UnsignedToF64
	}
	value, err := lower(c, source, depth)
	if err != nil {
		return 0, err
	}
	if width == 32 {
		if op == UnsignedToF64 {
			op = UnsignedToF32
		} else {
			op = SignedToF32
		}
	}
	return l.append(c, Inst{Op: op, A: value})
}
