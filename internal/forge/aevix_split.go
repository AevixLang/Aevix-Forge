package forge

import (
	"encoding/json"
	"fmt"
)

func splitInitializer(n aevNode) *aevNode {
	if n.VarType != "" && n.VarType != "string[]" {
		return nil
	}
	var call aevNode
	if json.Unmarshal(n.Value, &call) != nil || call.Type != "Call" || call.Callee != "split" ||
		len(call.Args) != 2 || len(call.RefArgs) != 0 {
		return nil
	}
	return &call
}

// Call the pinned Aevix runtime using its byte string ABI. It owns copies
// of the resulting pieces in the current arena; it does not borrow inputs.
func (l *aevLower) bindSplit(c *aevCursor, name string, n *aevNode, depth int) error {
	owner := textCellOwner(c)
	if !l.allowPrint || (depth != 0 && owner == 0) || l.flow.Slices >= 8 || l.flow.Cells >= 64 {
		return fmt.Errorf("split requires a program and a root or epoch allocation site")
	}
	defer l.beginTextScratch(c)()
	source, err := l.textOperand(c, &n.Args[0])
	if err != nil {
		return err
	}
	sep, err := l.textOperand(c, &n.Args[1])
	if err != nil {
		return err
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
		return err
	}
	return l.bindLocalSlice(c, name, id)
}
