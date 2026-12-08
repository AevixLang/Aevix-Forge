package forge

import "fmt"

func isBytesToText(n *aevNode) bool {
	return n.Type == "Call" && n.Callee == "string_from_bytes" && len(n.Args) == 2 && len(n.RefArgs) == 0
}

func (l *aevLower) bytesToText(c *aevCursor, n *aevNode) (int, error) {
	source, ok := l.localSlice(c, &n.Args[0])
	if !ok || l.flow.sliceKind(source) != sliceU8 {
		return 0, fmt.Errorf("string_from_bytes requires a checked u8 slice")
	}
	count, err := l.i32Operand(c, &n.Args[1], 0)
	if err != nil {
		return 0, err
	}
	dest, err := l.newTextCell(c)
	if err != nil {
		return 0, err
	}
	_, err = l.append(c, Inst{Op: BytesToText, A: dest, B: source, Imm: int64(count)})
	return dest, err
}
