package forge

import (
	"encoding/json"
	"fmt"
)

func (l *aevLower) lowerTextSelection(c *aevCursor, n aevNode, visit func(*aevCursor, json.RawMessage) (*aevCursor, error)) (*aevCursor, error) {
	if len(n.Cases) == 0 || len(n.Cases) > 16 || len(n.DefaultBody) == 0 {
		return nil, fmt.Errorf("text match requires bounded literal cases and a default")
	}
	seen := make(map[string]bool, len(n.Cases))
	for _, branch := range n.Cases {
		var key string
		if branch.Value == nil || branch.Value.Type != "String" || json.Unmarshal(branch.Value.Value, &key) != nil || seen[key] {
			return nil, fmt.Errorf("text match needs distinct literal keys")
		}
		seen[key] = true
	}
	scrutinee, err := l.textOperand(c, n.Scrutinee)
	if err != nil {
		return nil, err
	}
	env := *c
	tails := make([]*aevCursor, 0, len(n.Cases)+1)
	for _, branch := range n.Cases {
		key, err := l.textOperand(c, branch.Value)
		if err != nil {
			return nil, err
		}
		test, err := l.append(c, Inst{Op: EqText, A: scrutinee, B: key})
		if err != nil {
			return nil, err
		}
		yes, err := l.newBlock(env.names, env.cells, env.scopes, env.frames)
		if err != nil {
			return nil, err
		}
		no, err := l.newBlock(env.names, env.cells, env.scopes, env.frames)
		if err != nil {
			return nil, err
		}
		l.flow.Blocks[c.block].End = Term{Op: Branch, Value: test, Yes: c.edge(yes.block, yes.names), No: c.edge(no.block, no.names)}
		tail, err := visit(yes, branch.Body)
		if err != nil {
			return nil, err
		}
		if tail != nil {
			tails = append(tails, tail)
		}
		c = no
	}
	tail, err := visit(c, n.DefaultBody)
	if err != nil {
		return nil, err
	}
	if tail != nil {
		tails = append(tails, tail)
	}
	if len(tails) == 0 {
		return nil, nil
	}
	join, err := l.newBlock(env.names, env.cells, env.scopes, env.frames)
	if err != nil {
		return nil, err
	}
	for _, tail := range tails {
		l.jump(tail, join.block, join.names)
	}
	return join, nil
}

func (l *aevLower) returnTextSelection(c *aevCursor, n *aevNode) error {
	if l.flow.Void || l.boolResult || l.flow.TextResult || l.flow.SliceResult != 0 || l.recordResult != "" || l.flow.U64Result || l.flow.FloatResult != 0 {
		return fmt.Errorf("text match return needs a supported integer result")
	}
	if !l.options.DisableByteOrdinalMatch && l.flow.I32Result && l.flow.Cells < 64 {
		if first, value, ok := byteOrdinalMatch(n); ok {
			return l.returnByteOrdinalMatch(c, n, first, value)
		}
	}
	lower := l.assignedValue
	if l.flow.I32Result {
		lower = l.assignedI32
	} else if l.flow.U32Result {
		lower = l.assignedU32
	}
	_, err := l.lowerTextSelection(c, *n, func(arm *aevCursor, value json.RawMessage) (*aevCursor, error) {
		word, err := lower(arm, value)
		if err != nil {
			return nil, err
		}
		if err := l.unwind(arm, 0); err != nil {
			return nil, err
		}
		l.flow.Blocks[arm.block].End = Term{Op: Ret, Value: word}
		return nil, nil
	})
	return err
}
