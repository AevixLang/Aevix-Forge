package forge

import (
	"encoding/json"
	"fmt"
)

func privateTextIsDynamic(fn aevNode) bool {
	if fn.ReturnType != "string" {
		return false
	}
	_, err := literalResults(fn.Body, 0)
	return err != nil
}

// An existing target may be a borrowed argument or belong to an outer epoch.
// Call into fresh current-epoch staging even when the target's slot aliases
// an argument, then use the ordinary checked text publication operation.
func (l *aevLower) assignPrivateTextCall(c *aevCursor, dest, callee int, n *aevNode) error {
	if !privateTextIsDynamic(l.decls[callee]) {
		return l.assignLiteralTextCall(c, dest, callee, n)
	}
	slot, err := l.newTextCell(c)
	if err != nil {
		return err
	}
	if err := l.lowerPrivateTextCall(c, slot, callee, n); err != nil {
		return err
	}
	_, err = l.append(c, Inst{Op: CopyText, A: dest, B: slot})
	return err
}

func (l *aevLower) lowerPrivateTextCall(c *aevCursor, slot, callee int, n *aevNode) error {
	if !privateTextIsDynamic(l.decls[callee]) {
		return l.assignLiteralTextCall(c, slot, callee, n)
	}
	_, err := l.lowerCallWithRecord(c, n, 0, true, "", 0, [maxPrivateSliceResults]int{}, slot+1)
	return err
}

func (l *aevLower) returnPrivateText(c *aevCursor, raw json.RawMessage) error {
	var expr aevNode
	if len(c.scopes) != 0 || json.Unmarshal(raw, &expr) != nil {
		return fmt.Errorf("cannot return a computed string from inside a callee epoch")
	}
	source, err := l.textOperand(c, &expr)
	if err != nil {
		return err
	}
	staged, err := l.newTextCell(c)
	if err != nil {
		return err
	}
	if _, err := l.append(c, Inst{Op: CopyText, A: staged, B: source}); err != nil {
		return err
	}
	if err := l.unwind(c, 0); err != nil {
		return err
	}
	l.flow.Blocks[c.block].End = Term{Op: Ret, Value: staged}
	return nil
}
