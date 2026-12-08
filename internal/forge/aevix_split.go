package forge

import (
	"encoding/json"
	"fmt"
)

func isSplitText(n *aevNode) bool {
	return n != nil && n.Type == "Call" && n.Callee == "split" && len(n.Args) == 2 && len(n.RefArgs) == 0
}

func splitInitializer(n aevNode) *aevNode {
	if n.VarType != "" && n.VarType != "string[]" {
		return nil
	}
	var call aevNode
	if json.Unmarshal(n.Value, &call) != nil || !isSplitText(&call) {
		return nil
	}
	return &call
}

func (l *aevLower) bindSplit(c *aevCursor, name string, n *aevNode, depth int) error {
	if depth != 0 && textCellOwner(c) == 0 {
		return fmt.Errorf("split requires a root or epoch allocation site")
	}
	id, err := l.allocateSplit(c, n)
	if err != nil {
		return err
	}
	return l.bindLocalSlice(c, name, id)
}

// Call the pinned Aevix runtime using its byte string ABI. It owns copies
// of the resulting pieces in the current arena; it does not borrow inputs.
// The verifier rejects a root allocation that can be revisited in a loop.
func (l *aevLower) allocateSplit(c *aevCursor, n *aevNode) (int, error) {
	owner := textCellOwner(c)
	if !l.allowPrint || l.flow.Slices >= 8 || l.flow.Cells >= 64 {
		return 0, fmt.Errorf("split requires a program with an available string slice descriptor")
	}
	defer l.beginTextScratch(c)()
	source, err := l.textOperand(c, &n.Args[0])
	if err != nil {
		return 0, err
	}
	sep, err := l.textOperand(c, &n.Args[1])
	if err != nil {
		return 0, err
	}
	id := l.flow.Slices
	l.flow.Slices++
	l.flow.SliceText |= 1 << id
	if owner != 0 {
		if l.flow.SliceOwners == nil {
			l.flow.SliceOwners = make(map[int]int)
		}
		l.flow.SliceOwners[id] = owner
	}
	if _, err := l.append(c, Inst{Op: SplitText, A: source, B: sep, Imm: int64(id)}); err != nil {
		return 0, err
	}
	return id, nil
}
