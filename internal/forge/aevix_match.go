package forge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

type aevMatchCase struct {
	Value *aevNode
	Body  json.RawMessage
}

func (l *aevLower) lowerEnumMatch(c *aevCursor, n aevNode, loop *aevLoop, depth int) (*aevCursor, error) {
	return l.lowerEnumSelection(c, n, func(arm *aevCursor, raw json.RawMessage) (*aevCursor, error) {
		var body []aevNode
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, fmt.Errorf("invalid match statement arm")
		}
		return l.lexical(arm, body, loop, depth+1, 0)
	})
}

func matchInitializer(raw json.RawMessage) *aevNode {
	// Native AST nodes spell their type literally. Avoid decoding other
	// initializers a second time on the normal non-match path.
	if !bytes.Contains(raw, []byte(`"MatchExpr"`)) {
		return nil
	}
	var n aevNode
	if json.Unmarshal(raw, &n) != nil || n.Type != "MatchExpr" {
		return nil
	}
	return &n
}

func (l *aevLower) bindMatchInitializer(c *aevCursor, name, typ string, n aevNode) (*aevCursor, error) {
	var lower func(*aevCursor, json.RawMessage) (int, error)
	switch typ {
	case "i64":
		lower = l.assignedValue
	case "i32":
		lower = l.assignedI32
	case "u32":
		lower = l.assignedU32
	default:
		return nil, fmt.Errorf("match initializer requires an explicit i64, i32 or u32 type")
	}
	ref := CellRef{Index: l.flow.Cells}
	l.flow.Cells++
	selectArms := l.lowerEnumSelection
	if l.isTextExpr(c, n.Scrutinee) {
		selectArms = l.lowerTextSelection
	}
	next, err := selectArms(c, n, func(arm *aevCursor, expr json.RawMessage) (*aevCursor, error) {
		id, err := lower(arm, expr)
		if err != nil {
			return nil, err
		}
		_, err = l.memory(arm, StoreCell, ref, id)
		return arm, err
	})
	if err != nil {
		return nil, err
	}
	if next.cells == nil {
		next.cells = make(map[string]CellRef)
	}
	switch typ {
	case "i32":
		l.i32Cells |= 1 << ref.Index
	case "u32":
		l.u32Cells |= 1 << ref.Index
	}
	next.cells[name] = ref
	return next, nil
}

func (l *aevLower) lowerEnumSelection(c *aevCursor, n aevNode, visit func(*aevCursor, json.RawMessage) (*aevCursor, error)) (*aevCursor, error) {
	input := l.enumOperand(c, n.Scrutinee)
	count := len(l.enums[input.typ])
	if count == 0 || len(n.Cases) > count {
		return nil, fmt.Errorf("match requires a supported enum scrutinee and distinct cases")
	}
	hasDefault := len(n.DefaultBody) != 0
	if !hasDefault && len(n.Cases) != count {
		return nil, fmt.Errorf("enum match must be exhaustive without a default")
	}
	branches := n.Cases
	tags := make([]int, len(branches))
	var seen uint16
	for i, branch := range branches {
		pat := l.enumOperand(c, branch.Value)
		if pat.typ != input.typ || pat.tag < 0 || seen&(1<<pat.tag) != 0 {
			return nil, fmt.Errorf("match requires distinct named variants of the same enum")
		}
		tags[i] = pat.tag
		seen |= 1 << pat.tag
	}
	// The scalar storage is private. Saving the scrutinee also keeps the
	// same snapshot as comparisons cross block-local SSA namespaces.
	if l.flow.Cells >= 64 {
		return nil, fmt.Errorf("enum match has no available snapshot slot")
	}
	tag, err := l.enumTag(c, input)
	if err != nil {
		return nil, err
	}
	slot := CellRef{Index: l.flow.Cells}
	l.flow.Cells++
	if _, err := l.memory(c, StoreCell, slot, tag); err != nil {
		return nil, err
	}
	env := *c
	env.names, env.cells = slices.Clone(c.names), maps.Clone(c.cells)
	env.frames = slices.Clone(c.frames)
	tails := make([]*aevCursor, 0, len(branches)+1)
	for i, branch := range branches {
		if !hasDefault && i == len(branches)-1 {
			// A checked enum value must be one of its declared variants,
			// so the last arm is selected when every earlier test failed.
			c, err = visit(c, branch.Body)
			if err != nil {
				return nil, err
			}
			tails = append(tails, c)
			break
		}
		yes, err := l.newBlock(env.names, env.cells, env.scopes, env.frames)
		if err != nil {
			return nil, err
		}
		no, err := l.newBlock(env.names, env.cells, env.scopes, env.frames)
		if err != nil {
			return nil, err
		}
		tag, err := l.memory(c, LoadCell, slot, 0)
		if err != nil {
			return nil, err
		}
		expected, err := l.append(c, Inst{Op: Const, Imm: int64(tags[i])})
		if err != nil {
			return nil, err
		}
		test, err := l.append(c, Inst{Op: Eq, A: tag, B: expected})
		if err != nil {
			return nil, err
		}
		l.flow.Blocks[c.block].End = Term{Op: Branch, Value: test, Yes: c.edge(yes.block, yes.names), No: c.edge(no.block, no.names)}
		tail, err := visit(yes, branch.Body)
		if err != nil {
			return nil, err
		}
		tails = append(tails, tail)
		c = no
	}
	if hasDefault {
		tail, err := visit(c, n.DefaultBody)
		if err != nil {
			return nil, err
		}
		tails = append(tails, tail)
	}
	var join *aevCursor
	for _, tail := range tails {
		if tail == nil {
			continue
		}
		if join == nil {
			join, err = l.newBlock(env.names, env.cells, env.scopes, env.frames)
			if err != nil {
				return nil, err
			}
		}
		l.jump(tail, join.block, join.names)
	}
	return join, nil
}
