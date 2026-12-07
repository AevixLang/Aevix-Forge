package forge

import (
	"fmt"
	"maps"
	"slices"
)

type aevMatchCase struct {
	Value *aevNode
	Body  []aevNode
}

func (l *aevLower) lowerEnumMatch(c *aevCursor, n aevNode, loop *aevLoop, depth int) (*aevCursor, error) {
	input := l.enumOperand(c, n.Scrutinee)
	count := len(l.enums[input.typ])
	if count == 0 || len(n.Cases) > count {
		return nil, fmt.Errorf("match requires a supported enum scrutinee and distinct cases")
	}
	hasDefault := n.DefaultBody != nil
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
			c, err = l.lexical(c, branch.Body, loop, depth+1, 0)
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
		tail, err := l.lexical(yes, branch.Body, loop, depth+1, 0)
		if err != nil {
			return nil, err
		}
		tails = append(tails, tail)
		c = no
	}
	if hasDefault {
		tail, err := l.lexical(c, n.DefaultBody, loop, depth+1, 0)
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
