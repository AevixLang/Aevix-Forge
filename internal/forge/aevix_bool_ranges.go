package forge

import (
	"encoding/json"
	"slices"
	"strings"
)

type i32Span struct{ from, to int64 }

const lowI32 = -1 << 31
const highI32 = 1<<31 - 1

func normalizeI32Spans(all []i32Span) []i32Span {
	slices.SortFunc(all, func(a, b i32Span) int {
		if a.from < b.from {
			return -1
		}
		if a.from > b.from {
			return 1
		}
		return 0
	})
	result := all[:0]
	for _, v := range all {
		if v.from > v.to {
			continue
		}
		if k := len(result); k > 0 && v.from <= result[k-1].to+1 {
			result[k-1].to = max(result[k-1].to, v.to)
		} else {
			result = append(result, v)
		}
	}
	return result
}

// Check a very small effect-free fragment over one signed parameter.
// A matched predicate may be reordered because operands are only the same
// immutable argument and integer literals, never evaluations or calls.
func i32PredicateSpans(n *aevNode, param string, depth int) ([]i32Span, int, bool) {
	if n == nil || depth > 10 {
		return nil, 0, false
	}
	if n.Type == "Or" || n.Type == "And" {
		a, na, ok := i32PredicateSpans(n.Left, param, depth+1)
		if !ok {
			return nil, 0, false
		}
		b, nb, ok := i32PredicateSpans(n.Right, param, depth+1)
		if !ok || na+nb > 16 {
			return nil, 0, false
		}
		if n.Type == "Or" {
			return normalizeI32Spans(append(a, b...)), na + nb, true
		}
		overlap := make([]i32Span, 0, len(a)+len(b))
		for _, x := range a {
			for _, y := range b {
				lo, hi := max(x.from, y.from), min(x.to, y.to)
				if lo <= hi {
					overlap = append(overlap, i32Span{lo, hi})
				}
			}
		}
		return normalizeI32Spans(overlap), na + nb, true
	}
	if n.Type != "CmpOp" || n.Left == nil || n.Right == nil {
		return nil, 0, false
	}
	arg, lit, op := n.Left, n.Right, n.Op
	if arg.Type != "Variable" {
		arg, lit = lit, arg
		switch op {
		case "<":
			op = ">"
		case ">":
			op = "<"
		case "<=":
			op = ">="
		case ">=":
			op = "<="
		}
	}
	var name string
	if arg.Type != "Variable" || json.Unmarshal(arg.Value, &name) != nil || name != param {
		return nil, 0, false
	}
	val, ok := aevComparisonLiteral(lit)
	if !ok {
		return nil, 0, false
	}
	switch op {
	case "==":
		return []i32Span{{val, val}}, 1, true
	case "!=":
		return normalizeI32Spans([]i32Span{{lowI32, val - 1}, {val + 1, highI32}}), 1, true
	case "<":
		return normalizeI32Spans([]i32Span{{lowI32, val - 1}}), 1, true
	case "<=":
		return []i32Span{{lowI32, val}}, 1, true
	case ">":
		return normalizeI32Spans([]i32Span{{val + 1, highI32}}), 1, true
	case ">=":
		return []i32Span{{val, highI32}}, 1, true
	}
	return nil, 0, false
}

func (l *aevLower) inlineI32RangePredicate(c *aevCursor, n *aevNode, depth int) (int, bool, error) {
	if !l.options.EnableBoolRanges || !l.allowPrint || depth > 30 || len(n.Args) != 1 || len(n.RefArgs) != 0 {
		return 0, false, nil
	}
	callee, ok := l.symbols[n.Callee]
	if !ok {
		return 0, false, nil
	}
	fn := l.decls[callee]
	if fn.ReturnType != "bool" || len(fn.Params) != 1 || fn.Params[0].VarType != "i32" || fn.Params[0].IsRef ||
		len(fn.Body) != 1 || fn.Body[0].Type != "Return" || strings.TrimSpace(fn.Params[0].name()) == "" {
		return 0, false, nil
	}
	var predicate aevNode
	if json.Unmarshal(fn.Body[0].Value, &predicate) != nil {
		return 0, false, nil
	}
	spans, complexity, ok := i32PredicateSpans(&predicate, fn.Params[0].name(), 0)
	if !ok || complexity < 4 || len(spans) > 6 {
		return 0, false, nil
	}
	arg, err := l.i32Operand(c, &n.Args[0], depth)
	if err != nil {
		return 0, true, err
	}
	if len(spans) == 0 {
		v, e := l.append(c, Inst{Op: Const})
		return v, true, e
	}
	var value int
	for i, span := range spans {
		low, e := l.append(c, Inst{Op: Const, Imm: span.from})
		if e != nil {
			return 0, true, e
		}
		var test int
		if span.from == span.to {
			test, e = l.append(c, Inst{Op: Eq, A: arg, B: low})
		} else {
			delta, e := l.append(c, Inst{Op: Sub, A: arg, B: low})
			if e != nil {
				return 0, true, e
			}
			width, e := l.append(c, Inst{Op: Const, Imm: span.to - span.from + 1})
			if e != nil {
				return 0, true, e
			}
			test, e = l.append(c, Inst{Op: Ult, A: delta, B: width})
			if e != nil {
				return 0, true, e
			}
		}
		if e != nil {
			return 0, true, e
		}
		bit, e := l.append(c, Inst{Op: ConditionWord, A: test})
		if e != nil {
			return 0, true, e
		}
		if i == 0 {
			value = bit
		} else {
			// Intervals are disjoint, so the sum stays a canonical bool.
			value, e = l.append(c, Inst{Op: Add, A: value, B: bit})
			if e != nil {
				return 0, true, e
			}
		}
	}
	return value, true, nil
}
