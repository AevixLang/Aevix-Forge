package forge

import (
	"encoding/json"
	"fmt"
)

func signedSliceLiteral(n aevNode) *aevNode {
	if n.VarType != "int[]" && n.VarType != "i32[]" {
		return nil
	}
	var lit aevNode
	if json.Unmarshal(n.Value, &lit) != nil || lit.Type != "ArrayLit" || len(lit.Elements) == 0 {
		return nil
	}
	return &lit
}

func (l *aevLower) inlineSliceArgument(c *aevCursor, n *aevNode, element string) (int, error) {
	if !l.allowPrint || len(n.Elements) > 64 {
		return 0, fmt.Errorf("private slice argument literal exceeds the bridge limit")
	}
	if len(n.Elements) == 0 {
		if len(c.scopes) != 0 {
			return 0, fmt.Errorf("empty inline slice requires root lifetime")
		}
		id, err := l.reserveSliceResult(c, element)
		if err != nil {
			return 0, err
		}
		_, err = l.append(c, Inst{Op: InitEmptySlice, Imm: int64(id)})
		return id, err
	}
	raw, err := json.Marshal(len(n.Elements))
	if err != nil {
		return 0, err
	}
	size := &aevNode{Type: "Number", Value: raw}
	id, err := l.allocateSlice(c, element, size, 0)
	if err != nil {
		return 0, err
	}
	for i := range n.Elements {
		node := &n.Elements[i]
		index, err := l.append(c, Inst{Op: Const, Imm: int64(i)})
		if err != nil {
			return 0, err
		}
		checked, err := l.append(c, Inst{Op: CheckSliceIndex, A: index, Imm: int64(id)})
		if err != nil {
			return 0, err
		}
		var payload int
		op := StoreSliceElement
		if element == "string" {
			payload, err = l.textOperand(c, node)
			op = StoreTextSliceElement
		} else if element == "i32" {
			payload, err = l.i32Operand(c, node, 0)
		} else {
			payload, err = l.boolArgument(c, node, 0)
		}
		if err != nil {
			return 0, err
		}
		if _, err = l.append(c, Inst{Op: op, A: checked, B: payload, Imm: int64(id)}); err != nil {
			return 0, err
		}
	}
	return id, nil
}
