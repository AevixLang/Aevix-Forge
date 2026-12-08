package forge

import (
	"encoding/json"
	"fmt"
	"math"
)

func (l *aevLower) lowerAssert(c *aevCursor, n *aevNode) (*aevCursor, error) {
	if !l.allowPrint {
		return nil, fmt.Errorf("assert requires an Aevix program")
	}
	if l.floatExprWidth(c, n, 0) != 0 {
		return nil, fmt.Errorf("assert() requires an integer or bool condition")
	}
	if constant, truth, err := assertConstant(n, 0); constant || err != nil {
		if err != nil {
			return nil, err
		}
		if !truth {
			return nil, fmt.Errorf("assertion failed at compile time")
		}
		return c, nil
	}
	pass, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	fail, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	if l.isBooleanSource(c, n) {
		err = l.branch(c, n, pass, fail)
	} else {
		expr := l.expr
		if l.isI32Expr(c, n, 0) {
			expr = l.exprI32
		} else if l.isU32Expr(c, n, 0) {
			expr = l.exprU32
		} else if l.isU64Expr(c, n, 0) {
			expr = l.exprU64
		}
		var word, zero, eq int
		if word, err = expr(c, n, 0); err == nil {
			zero, err = l.append(c, Inst{Op: Const})
		}
		if err == nil {
			eq, err = l.append(c, Inst{Op: Eq, A: word, B: zero})
		}
		if err == nil {
			l.flow.Blocks[c.block].End = Term{Op: Branch, Value: eq, Yes: c.edge(fail.block, fail.names), No: c.edge(pass.block, pass.names)}
		}
	}
	if err != nil {
		return nil, err
	}
	msg := aevNode{Type: "String", Value: json.RawMessage(`"Assertion failed"`)}
	if _, err := l.consumeText(fail, &msg, StderrLine, 0); err != nil {
		return nil, err
	}
	one, err := l.append(fail, Inst{Op: Const, Imm: 1})
	if err != nil {
		return nil, err
	}
	// The Aevix runtime uses process exit, not a lexical return.
	l.flow.Blocks[fail.block].End = Term{Op: Exit, Value: one}
	return pass, nil
}

// Fold the supported literal subset before native code generation, as the
// reference does for constant integer predicates. Unsupported literal-only
// forms are rejected rather than silently deferred to program execution.
func assertConstant(n *aevNode, depth int) (bool, bool, error) {
	if depth > 32 {
		return false, false, fmt.Errorf("assert condition exceeds bridge limits")
	}
	switch n.Type {
	case "Bool":
		var v bool
		if len(n.Value) == 0 || string(n.Value) == "null" || json.Unmarshal(n.Value, &v) != nil {
			return false, false, fmt.Errorf("invalid bool assertion condition")
		}
		return true, v, nil
	case "Number", "Neg":
		if v, ok := assertLiteral(n); ok {
			return true, v != 0, nil
		}
	case "Not":
		var inner aevNode
		if err := json.Unmarshal(n.Value, &inner); err != nil {
			return false, false, err
		}
		known, value, err := assertConstant(&inner, depth+1)
		return known, !value, err
	case "CmpOp":
		a, aok := assertLiteral(n.Left)
		b, bok := assertLiteral(n.Right)
		if aok && bok {
			switch n.Op {
			case "==":
				return true, a == b, nil
			case "!=":
				return true, a != b, nil
			case "<":
				return true, a < b, nil
			case "<=":
				return true, a <= b, nil
			case ">":
				return true, a > b, nil
			case ">=":
				return true, a >= b, nil
			}
		}
	}
	if n.Type != "And" && n.Type != "Or" && assertLiteralTree(n, depth) {
		return false, false, fmt.Errorf("unsupported compile-time assert expression")
	}
	return false, false, nil
}

func assertLiteral(n *aevNode) (float64, bool) {
	if n == nil {
		return 0, false
	}
	negative := n.Type == "Neg"
	var child aevNode
	if negative {
		if json.Unmarshal(n.Value, &child) != nil {
			return 0, false
		}
		n = &child
	}
	switch n.Type {
	case "Number":
		var v int64
		if json.Unmarshal(n.Value, &v) != nil {
			return 0, false
		}
		if negative {
			v = -v
		}
		return float64(v), v >= math.MinInt32 && v <= math.MaxInt32
	case "Float":
		var v float64
		if json.Unmarshal(n.Value, &v) != nil {
			return 0, false
		}
		if negative {
			v = -v
		}
		return v, true
	}
	return 0, false
}

func assertLiteralTree(n *aevNode, depth int) bool {
	if n == nil || depth > 32 {
		return false
	}
	switch n.Type {
	case "Number", "Float", "Bool", "String":
		return true
	case "Add", "Sub", "Mul", "Div", "Mod", "CmpOp":
		return assertLiteralTree(n.Left, depth+1) && assertLiteralTree(n.Right, depth+1)
	case "Neg", "Not":
		var child aevNode
		return json.Unmarshal(n.Value, &child) == nil && assertLiteralTree(&child, depth+1)
	}
	return false
}
