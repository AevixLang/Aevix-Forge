package forge

import "fmt"

// The checked AST does not annotate every node with its resolved type.
// Do not guess widths for variables or calls. Only an explicitly signed
// i32 leaf, or arithmetic built entirely from such leaves, enters this path.
func aevIsI32Expr(n *aevNode, depth int) bool {
	if n == nil || depth > 32 {
		return false
	}
	switch n.Type {
	case "Call":
		return n.Callee == "to_i32" && len(n.Args) == 1 && len(n.RefArgs) == 0
	case "Add", "Sub", "Mul":
		return aevIsI32Expr(n.Left, depth+1) && aevIsI32Expr(n.Right, depth+1)
	}
	return false
}

// exprI32 leaves a canonical sign-extended word. Widening then narrowing
// addition/subtraction/multiplication preserves exactly the low 32 bits.
// Width-specific division and remainder intentionally remain unsupported.
func (l *aevLower) exprI32(c *aevCursor, n *aevNode, depth int) (int, error) {
	if n == nil || depth > 32 {
		return 0, fmt.Errorf("signed i32 expression exceeds bridge limits")
	}
	var value int
	var err error
	if n.Type == "Call" {
		value, err = l.expr(c, &n.Args[0], depth+1)
		if err != nil {
			return 0, err
		}
		return l.append(c, Inst{Op: CheckI32, A: value})
	} else {
		left, e := l.exprI32(c, n.Left, depth+1)
		if e != nil {
			return 0, e
		}
		right, e := l.exprI32(c, n.Right, depth+1)
		if e != nil {
			return 0, e
		}
		op := Add
		if n.Type == "Sub" {
			op = Sub
		} else if n.Type == "Mul" {
			op = Mul
		}
		value, err = l.append(c, Inst{Op: op, A: left, B: right})
	}
	if err != nil {
		return 0, err
	}
	return l.append(c, Inst{Op: SignI32, A: value})
}
