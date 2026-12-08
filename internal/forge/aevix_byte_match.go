package forge

import "encoding/json"

// Recognize an order-independent, contiguous map from byte literals to
// consecutive i32 constants. No evaluation or effects are dropped: every
// optimized arm was a literal, while the original default is kept.
func byteOrdinalMatch(n *aevNode) (first, initial int64, ok bool) {
	if len(n.Cases) < 4 || len(n.Cases) > 16 || len(n.DefaultBody) == 0 {
		return
	}
	byKey := make(map[int64]int64, len(n.Cases))
	first = 256
	for _, branch := range n.Cases {
		var key string
		var expr aevNode
		var number int32
		if branch.Value == nil || branch.Value.Type != "String" ||
			json.Unmarshal(branch.Value.Value, &key) != nil || len(key) != 1 ||
			json.Unmarshal(branch.Body, &expr) != nil || !fitsI32Literal(&expr) ||
			json.Unmarshal(expr.Value, &number) != nil {
			return 0, 0, false
		}
		code := int64(key[0])
		if _, duplicate := byKey[code]; duplicate {
			return 0, 0, false
		}
		byKey[code] = int64(number)
		first = min(first, code)
	}
	initial = byKey[first]
	for i := int64(0); i < int64(len(n.Cases)); i++ {
		if value, found := byKey[first+i]; !found || value != initial+i {
			return 0, 0, false
		}
	}
	return first, initial, true
}

func (l *aevLower) returnByteOrdinalMatch(c *aevCursor, n *aevNode, first, initial int64) error {
	text, err := l.textOperand(c, n.Scrutinee)
	if err != nil {
		return err
	}
	// Evaluate the source only once. An input of two bytes (including a
	// multibyte UTF-8 character) cannot match a one-byte key.
	length, err := l.append(c, Inst{Op: LenText, A: text})
	if err != nil {
		return err
	}
	one, err := l.append(c, Inst{Op: Const, Imm: 1})
	if err != nil {
		return err
	}
	single, err := l.append(c, Inst{Op: Eq, A: length, B: one})
	if err != nil {
		return err
	}
	singleWord, err := l.append(c, Inst{Op: ConditionWord, A: single})
	if err != nil {
		return err
	}
	zero, err := l.append(c, Inst{Op: Const})
	if err != nil {
		return err
	}
	code, err := l.append(c, Inst{Op: ByteAt, A: text, B: zero})
	if err != nil {
		return err
	}
	offset, err := l.append(c, Inst{Op: Const, Imm: first})
	if err != nil {
		return err
	}
	delta, err := l.append(c, Inst{Op: Sub, A: code, B: offset})
	if err != nil {
		return err
	}
	count, err := l.append(c, Inst{Op: Const, Imm: int64(len(n.Cases))})
	if err != nil {
		return err
	}
	span, err := l.append(c, Inst{Op: Ult, A: delta, B: count})
	if err != nil {
		return err
	}
	spanWord, err := l.append(c, Inst{Op: ConditionWord, A: span})
	if err != nil {
		return err
	}
	both, err := l.append(c, Inst{Op: Mul, A: spanWord, B: singleWord})
	if err != nil {
		return err
	}
	test, err := l.append(c, Inst{Op: Eq, A: both, B: one})
	if err != nil {
		return err
	}
	// An SSA value cannot cross a block without an explicit parameter.
	// Use one private word rather than increasing lexical edge arity.
	scratch := CellRef{Index: l.flow.Cells}
	l.flow.Cells++
	if _, err = l.memory(c, StoreCell, scratch, delta); err != nil {
		return err
	}
	yes, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return err
	}
	no, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return err
	}
	l.flow.Blocks[c.block].End = Term{Op: Branch, Value: test, Yes: c.edge(yes.block, yes.names), No: c.edge(no.block, no.names)}
	value, err := l.memory(yes, LoadCell, scratch, 0)
	if err != nil {
		return err
	}
	if initial != 0 {
		base, err := l.append(yes, Inst{Op: Const, Imm: initial})
		if err != nil {
			return err
		}
		value, err = l.append(yes, Inst{Op: Add, A: value, B: base})
		if err != nil {
			return err
		}
	}
	fallback, err := l.assignedI32(no, n.DefaultBody)
	if err != nil {
		return err
	}
	if err = l.unwind(yes, 0); err != nil {
		return err
	}
	if err = l.unwind(no, 0); err != nil {
		return err
	}
	l.flow.Blocks[yes.block].End = Term{Op: Ret, Value: value}
	l.flow.Blocks[no.block].End = Term{Op: Ret, Value: fallback}
	return nil
}
