package forge

import (
	"encoding/json"
	"fmt"
	"slices"
)

const maxTextChoices = 16

// For a private function that only returns string literals, carry an ordinal
// over the internal ABI rather than an address into the callee's arena.
// Both sides use this exact deterministic walk. A nonliteral return uses the typed text ABI.
func literalResults(body []aevNode, depth int) ([]string, error) {
	var result []string
	var walk func([]aevNode, int) error
	walk = func(nodes []aevNode, depth int) error {
		if depth > 64 {
			return fmt.Errorf("private literal result exceeds nesting limit")
		}
		for _, n := range nodes {
			if n.Type == "Return" {
				var v aevNode
				var value string
				if json.Unmarshal(n.Value, &v) != nil || v.Type != "String" || json.Unmarshal(v.Value, &value) != nil {
					return fmt.Errorf("Forge currently returns only direct string literals from private functions")
				}
				if !slices.Contains(result, value) {
					if len(result) == maxTextChoices {
						return fmt.Errorf("private literal result table limit reached")
					}
					result = append(result, value)
				}
			}
			for _, inner := range [][]aevNode{n.Body, n.ThenBody, n.ElseBody} {
				if len(inner) > 0 {
					if err := walk(inner, depth+1); err != nil {
						return err
					}
				}
			}
			if n.Type == "Match" {
				arms := make([]json.RawMessage, 0, len(n.Cases)+1)
				for _, arm := range n.Cases {
					arms = append(arms, arm.Body)
				}
				arms = append(arms, n.DefaultBody)
				for _, arm := range arms {
					if len(arm) == 0 {
						continue
					}
					var inner []aevNode
					if json.Unmarshal(arm, &inner) != nil {
						return fmt.Errorf("invalid match in literal result function")
					}
					if err := walk(inner, depth+1); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if err := walk(body, depth); err != nil {
		return nil, err
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("private string function has no literal return")
	}
	return result, nil
}

func (l *aevLower) textCall(n *aevNode) (int, bool) {
	if n == nil || n.Type != "Call" || !l.allowPrint {
		return 0, false
	}
	callee, ok := l.symbols[n.Callee]
	return callee, ok && l.decls[callee].ReturnType == "string"
}

func (l *aevLower) assignLiteralTextCall(c *aevCursor, slot, callee int, n *aevNode) error {
	table, ok := l.textChoices[callee]
	if !ok {
		choices, err := literalResults(l.decls[callee].Body, 0)
		if err != nil {
			return err
		}
		indices := make([]int, 0, len(choices))
		for _, choice := range choices {
			index, err := l.internText(choice)
			if err != nil {
				return err
			}
			indices = append(indices, index)
		}
		table = len(l.flow.TextChoiceTables)
		l.flow.TextChoiceTables = append(l.flow.TextChoiceTables, indices)
		if l.textChoices == nil {
			l.textChoices = make(map[int]int)
		}
		l.textChoices[callee] = table
	}
	selected, err := l.lowerCallWithRecord(c, n, 0, true, "", 0, [maxPrivateSliceResults]int{}, 0)
	if err != nil {
		return err
	}
	_, err = l.append(c, Inst{Op: SelectTextLiteral, A: slot, B: selected, Imm: int64(table)})
	return err
}

func (l *aevLower) returnLiteralText(c *aevCursor, raw json.RawMessage) error {
	if len(c.scopes) != 0 {
		return fmt.Errorf("cannot return a string from inside an epoch")
	}
	var n aevNode
	var text string
	if json.Unmarshal(raw, &n) != nil || n.Type != "String" || json.Unmarshal(n.Value, &text) != nil {
		return fmt.Errorf("expected a direct string literal return")
	}
	selected := slices.Index(l.textResults, text)
	if selected < 0 {
		return fmt.Errorf("unknown private result literal")
	}
	v, err := l.append(c, Inst{Op: Const, Imm: int64(selected)})
	if err != nil {
		return err
	}
	if err := l.unwind(c, 0); err != nil {
		return err
	}
	l.flow.Blocks[c.block].End = Term{Op: Ret, Value: v}
	return nil
}
