package forge

import "fmt"

// Only explicit u32 conversions and arithmetic entirely within this
// lane are accepted; other source widths must not silently become words.
func aevIsU32Expr(n *aevNode, depth int) bool {
	if n == nil || depth > 32 {
		return false
	}
	switch n.Type {
	case "Call":
		return n.Callee == "to_u32" && len(n.Args) == 1 && len(n.RefArgs) == 0
	case "Add", "Sub", "Mul":
		return aevIsU32Expr(n.Left, depth+1) && aevIsU32Expr(n.Right, depth+1)
	}
	return false
}

func (l *aevLower) exprU32(c *aevCursor, n *aevNode, depth int) (int, error) {
	if n == nil || depth > 32 {
		return 0, fmt.Errorf("unsigned u32 expression exceeds bridge limits")
	}
	if n.Type == "Call" {
		v, err := l.expr(c, &n.Args[0], depth+1)
		if err != nil {
			return 0, err
		}
		return l.append(c, Inst{Op: CheckU32, A: v})
	}
	a, err := l.exprU32(c, n.Left, depth+1)
	if err != nil {
		return 0, err
	}
	b, err := l.exprU32(c, n.Right, depth+1)
	if err != nil {
		return 0, err
	}
	op := Add
	if n.Type == "Sub" {
		op = Sub
	} else if n.Type == "Mul" {
		op = Mul
	}
	v, err := l.append(c, Inst{Op: op, A: a, B: b})
	if err != nil {
		return 0, err
	}
	return l.append(c, Inst{Op: ZeroU32, A: v})
}
