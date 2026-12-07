package forge

const (
	textSigned32 = iota
	textSigned64
	textUnsigned64
)

func isFormatText(n *aevNode) bool {
	return n.Type == "Call" && n.Callee == "to_str" && len(n.Args) == 1 && len(n.RefArgs) == 0
}

func (l *aevLower) formatText(c *aevCursor, n *aevNode) (int, error) {
	if l.isTextExpr(c, n) {
		return l.textOperand(c, n)
	}
	v, kind, err := l.integerCastInput(c, n, 0)
	if err != nil {
		return 0, err
	}
	format := textSigned64
	if kind == "i32" {
		format = textSigned32
	} else if kind == "u32" || kind == "u64" {
		format = textUnsigned64
	}
	slot, err := l.newTextCell(c)
	if err != nil {
		return 0, err
	}
	_, err = l.append(c, Inst{Op: FormatIntegerText, A: slot, B: v, Imm: int64(format)})
	return slot, err
}
