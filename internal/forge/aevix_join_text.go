package forge

import "fmt"

func isJoinText(n *aevNode) bool {
	return n.Type == "Call" && n.Callee == "join" && len(n.Args) == 2 && len(n.RefArgs) == 0
}

func (l *aevLower) joinText(c *aevCursor, n *aevNode) (int, error) {
	src, ok := l.localSlice(c, &n.Args[0])
	if !ok && isSplitText(&n.Args[0]) {
		var err error
		src, err = l.allocateSplit(c, &n.Args[0])
		if err != nil {
			return 0, err
		}
		ok = true
	}
	if !ok || !l.flow.isTextSlice(src) {
		return 0, fmt.Errorf("join requires a supported string slice")
	}
	// The separator may have effects. Preserve the evaluated list value,
	// rather than passing a mutable record descriptor after that evaluation.
	if l.flow.canRebindSlice(src) {
		var err error
		src, err = l.snapshotSliceView(c, src)
		if err != nil {
			return 0, err
		}
	}
	sep, err := l.textOperand(c, &n.Args[1])
	if err != nil {
		return 0, err
	}
	out, err := l.newTextCell(c)
	if err != nil {
		return 0, err
	}
	_, err = l.append(c, Inst{Op: JoinText, A: out, B: sep, Imm: int64(src)})
	return out, err
}
