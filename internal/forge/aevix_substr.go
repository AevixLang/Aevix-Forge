package forge

func isSubstrText(n *aevNode) bool {
	return n.Type == "Call" && n.Callee == "substr" && len(n.Args) == 3 && len(n.RefArgs) == 0
}

func textRangeOperands(packed int64) (start, count int) {
	return int(packed & 255), int((packed >> 8) & 255)
}

func (l *aevLower) substrText(c *aevCursor, n *aevNode) (int, error) {
	src, err := l.textOperand(c, &n.Args[0])
	if err != nil {
		return 0, err
	}
	start, err := l.i32Operand(c, &n.Args[1], 0)
	if err != nil {
		return 0, err
	}
	count, err := l.i32Operand(c, &n.Args[2], 0)
	if err != nil {
		return 0, err
	}
	slot, err := l.newTextCell(c)
	if err != nil {
		return 0, err
	}
	_, err = l.append(c, Inst{Op: SubstrText, A: slot, B: src, Imm: int64(start | count<<8)})
	return slot, err
}
