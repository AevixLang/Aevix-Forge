package forge

import (
	"encoding/json"
	"fmt"
	"math"
)

func aevFloatWidth(typ string) int {
	switch typ {
	case "f32":
		return 32
	case "f64", "float":
		return 64
	}
	return 0
}

func floatUnaryBuiltin(n *aevNode) (Op, int64, bool) {
	if n.Type != "Call" || len(n.Args) != 1 || len(n.RefArgs) != 0 {
		return 0, 0, false
	}
	switch n.Callee {
	case "sqrt":
		return SqrtF64, 0, true
	case "floor":
		return FloorF64, 0, true
	case "ceil":
		return CeilF64, 0, true
	default:
		for i, name := range unaryMathSymbols {
			if n.Callee == name {
				return MathUnaryF64, int64(i), true
			}
		}
		return 0, 0, false
	}
}

func isFloatPow(n *aevNode) bool {
	return n.Type == "Call" && n.Callee == "pow" && len(n.Args) == 2 && len(n.RefArgs) == 0
}

func (l *aevLower) floatCallWidth(n *aevNode) int {
	if isFloatPow(n) {
		return 64
	}
	if _, _, ok := floatUnaryBuiltin(n); ok {
		return 64
	}
	if width := floatConversionWidth(n); width != 0 {
		return width
	}
	if id, ok := l.symbols[n.Callee]; ok {
		return aevFloatWidth(l.decls[id].ReturnType)
	}
	return 0
}

func (l *aevLower) floatCellWidth(ref CellRef) int {
	if !ref.Incoming {
		if l.flow.F32Cells&(1<<ref.Index) != 0 {
			return 32
		}
		if l.flow.F64Cells&(1<<ref.Index) != 0 {
			return 64
		}
	}
	return 0
}

func floatingOp(op Op, width int) Op {
	if width == 32 {
		return op + (F32Const - F64Const)
	}
	return op
}

func (l *aevLower) floatVariable(c *aevCursor, n *aevNode) (CellRef, int) {
	var name string
	if n.Type == "Variable" && json.Unmarshal(n.Value, &name) == nil {
		ref, ok := c.cells[name]
		if ok {
			return ref, l.floatCellWidth(ref)
		}
	}
	return CellRef{}, 0
}

func (l *aevLower) floatExprWidth(c *aevCursor, n *aevNode, depth int) int {
	if n == nil || depth > 32 {
		return 0
	}
	switch n.Type {
	case "Call":
		return l.floatCallWidth(n)
	case "Index":
		if l.indexedSliceType(c, n) == "f64" {
			return 64
		}
	case "Float":
		return 64
	case "Variable":
		_, width := l.floatVariable(c, n)
		return width
	case "Neg":
		var inner aevNode
		if json.Unmarshal(n.Value, &inner) == nil && l.floatExprWidth(c, &inner, depth+1) == 64 {
			return 64
		}
	case "Add", "Sub", "Mul", "Div":
		width := l.floatExprWidth(c, n.Left, depth+1)
		if width == l.floatExprWidth(c, n.Right, depth+1) {
			return width
		}
	}
	return 0
}

func (l *aevLower) exprFloat(c *aevCursor, n *aevNode, depth, width int) (int, error) {
	if n == nil || depth > 32 {
		return 0, fmt.Errorf("floating expression exceeds bridge limits")
	}
	switch n.Type {
	case "Call":
		if op, mode, ok := floatUnaryBuiltin(n); ok {
			if width != 64 || l.floatExprWidth(c, &n.Args[0], depth+1) == 0 {
				return 0, fmt.Errorf("%s requires a floating argument and returns f64", n.Callee)
			}
			value, err := l.toFloat(c, &n.Args[0], depth+1, 64)
			if err != nil {
				return 0, err
			}
			return l.append(c, Inst{Op: op, A: value, Imm: mode})
		}
		if isFloatPow(n) {
			if width != 64 || l.floatExprWidth(c, &n.Args[0], depth+1) == 0 || l.floatExprWidth(c, &n.Args[1], depth+1) == 0 {
				return 0, fmt.Errorf("pow requires two floating arguments and returns f64")
			}
			base, err := l.toFloat(c, &n.Args[0], depth+1, 64)
			if err != nil {
				return 0, err
			}
			exponent, err := l.toFloat(c, &n.Args[1], depth+1, 64)
			if err != nil {
				return 0, err
			}
			return l.append(c, Inst{Op: PowF64, A: base, B: exponent})
		}
		if wanted := floatConversionWidth(n); wanted != 0 {
			if wanted != width {
				return 0, fmt.Errorf("floating conversion result requires matching width")
			}
			return l.toFloat(c, &n.Args[0], depth+1, width)
		}
		if l.floatCallWidth(n) == width {
			return l.lowerCall(c, n, depth, true)
		}
	case "Index":
		if width == 64 && l.indexedSliceType(c, n) == "f64" {
			return l.loadIndexed(c, n, depth+1)
		}
	case "Float":
		var v float64
		if len(n.Value) == 0 || string(n.Value) == "null" || json.Unmarshal(n.Value, &v) != nil {
			return 0, fmt.Errorf("invalid floating literal")
		}
		if width == 32 {
			if depth != 0 {
				return 0, fmt.Errorf("f32 operators require matching-width operands")
			}
			return l.append(c, Inst{Op: F32Const, Imm: int64(math.Float32bits(float32(v)))})
		}
		return l.append(c, Inst{Op: F64Const, Imm: int64(math.Float64bits(v))})
	case "Variable":
		if ref, actual := l.floatVariable(c, n); actual == width {
			return l.append(c, Inst{Op: floatingOp(LoadF64, width), A: ref.Index})
		}
	case "Neg":
		if width == 32 {
			return 0, fmt.Errorf("f32 unary negation is not supported")
		}
		var inner aevNode
		if err := json.Unmarshal(n.Value, &inner); err != nil {
			return 0, fmt.Errorf("invalid f64 negation")
		}
		id, err := l.exprFloat(c, &inner, depth+1, width)
		if err != nil {
			return 0, err
		}
		return l.append(c, Inst{Op: NegF64, A: id})
	case "Add", "Sub", "Mul", "Div":
		op := map[string]Op{"Add": AddF64, "Sub": SubF64, "Mul": MulF64, "Div": DivF64}[n.Type]
		a, err := l.exprFloat(c, n.Left, depth+1, width)
		if err != nil {
			return 0, err
		}
		b, err := l.exprFloat(c, n.Right, depth+1, width)
		if err != nil {
			return 0, err
		}
		return l.append(c, Inst{Op: floatingOp(op, width), A: a, B: b})
	}
	return 0, fmt.Errorf("expected a supported floating expression with matching operand types")
}

func (l *aevLower) compareFloat(c *aevCursor, n *aevNode, width int) (int, error) {
	if width == 0 || l.floatExprWidth(c, n.Right, 0) != width {
		return 0, fmt.Errorf("floating comparison requires matching operand types")
	}
	pred, ok := map[string]int64{"==": fpEQ, "!=": fpNE, "<": fpLT, "<=": fpLE, ">": fpGT, ">=": fpGE}[n.Op]
	if !ok {
		return 0, fmt.Errorf("unsupported floating comparison")
	}
	a, err := l.exprFloat(c, n.Left, 0, width)
	if err != nil {
		return 0, err
	}
	b, err := l.exprFloat(c, n.Right, 0, width)
	if err != nil {
		return 0, err
	}
	return l.append(c, Inst{Op: floatingOp(CmpF64, width), A: a, B: b, Imm: pred})
}

func (l *aevLower) allocFloatCell(width int) CellRef {
	ref := CellRef{Index: l.flow.Cells}
	l.flow.Cells++
	if width == 32 {
		l.flow.F32Cells |= 1 << ref.Index
	} else {
		l.flow.F64Cells |= 1 << ref.Index
	}
	return ref
}

func (l *aevLower) bindFloat(c *aevCursor, name string, raw json.RawMessage, width int) error {
	ref := l.allocFloatCell(width)
	if err := l.assignFloat(c, ref, "=", raw, width); err != nil {
		return err
	}
	if c.cells == nil {
		c.cells = make(map[string]CellRef)
	}
	c.cells[name] = ref
	return nil
}

func (l *aevLower) assignFloat(c *aevCursor, ref CellRef, op string, raw json.RawMessage, width int) error {
	var rhs aevNode
	if json.Unmarshal(raw, &rhs) != nil {
		return fmt.Errorf("expected an initialized floating expression")
	}
	var old int
	var binary Op
	if op != "=" {
		binary = map[string]Op{"+=": AddF64, "-=": SubF64, "*=": MulF64, "/=": DivF64}[op]
		if binary == 0 {
			return fmt.Errorf("unsupported floating assignment %q", op)
		}
		var err error
		old, err = l.append(c, Inst{Op: floatingOp(LoadF64, width), A: ref.Index})
		if err != nil {
			return err
		}
	}
	id, err := l.exprFloat(c, &rhs, 0, width)
	if err != nil {
		return err
	}
	if binary != 0 {
		id, err = l.append(c, Inst{Op: floatingOp(binary, width), A: old, B: id})
		if err != nil {
			return err
		}
	}
	_, err = l.append(c, Inst{Op: floatingOp(StoreF64, width), A: ref.Index, B: id})
	return err
}
