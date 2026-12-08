package forge

import (
	"encoding/json"
	"fmt"
)

// Transport a checked boolean as a canonical 0/1 word in the private scalar
// calling convention without cutting the caller's current SSA block.
func (l *aevLower) boolArgument(c *aevCursor, n *aevNode, depth int) (int, error) {
	if depth > 32 {
		return 0, fmt.Errorf("boolean argument nesting limit reached")
	}
	switch n.Type {
	case "Index":
		if l.indexedSliceType(c, n) == "bool" {
			return l.loadIndexed(c, n, depth+1)
		}
	case "Bool":
		switch string(n.Value) {
		case "true":
			return l.append(c, Inst{Op: Const, Imm: 1})
		case "false":
			return l.append(c, Inst{Op: Const})
		}
	case "Variable":
		var name string
		if json.Unmarshal(n.Value, &name) == nil {
			if ref, ok := c.cells[name]; ok && l.isBool(ref) {
				return l.memory(c, LoadCell, ref, 0)
			}
		}
	case "MemberAccess":
		ref, typ, err := l.structField(c, n)
		if err != nil {
			return 0, err
		}
		if typ == "bool" {
			return l.memory(c, LoadCell, ref, 0)
		}
	case "Not":
		var inner aevNode
		if json.Unmarshal(n.Value, &inner) != nil {
			return 0, fmt.Errorf("invalid logical negation")
		}
		value, err := l.boolArgument(c, &inner, depth+1)
		if err != nil {
			return 0, err
		}
		one, err := l.append(c, Inst{Op: Const, Imm: 1})
		if err != nil {
			return 0, err
		}
		return l.append(c, Inst{Op: Sub, A: one, B: value})
	case "CmpOp":
		value, invert, err := l.condition(c, n)
		if err != nil {
			return 0, err
		}
		var bit int64
		if invert {
			bit = 1
		}
		return l.append(c, Inst{Op: ConditionWord, A: value, Imm: bit})
	case "Call":
		if isRuntimeBool(n) {
			v, err := l.runtimeBool(c, n)
			if err != nil {
				return 0, err
			}
			return l.append(c, Inst{Op: ConditionWord, A: v})
		}
		if l.isBoolCall(n) {
			if v, matched, err := l.inlineI32RangePredicate(c, n, depth+1); matched {
				return v, err
			}
			return l.lowerCall(c, n, depth+1, true)
		}
	case "And", "Or":
		return 0, fmt.Errorf("bind short-circuit boolean arguments to a local first")
	}
	return 0, fmt.Errorf("private bool parameter needs a checked boolean argument")
}
