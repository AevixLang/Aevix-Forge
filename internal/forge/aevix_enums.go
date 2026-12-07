package forge

import (
	"encoding/json"
	"fmt"
)

func addEnum(enums map[string][]string, n aevNode) error {
	name := n.name()
	if name == "" || enums[name] != nil || len(enums) >= 16 || len(n.Variants) < 1 || len(n.Variants) > 16 {
		return fmt.Errorf("invalid enum name or enumeration limit")
	}
	names := make(map[string]bool, len(n.Variants))
	for _, v := range n.Variants {
		if v == "" || names[v] {
			return fmt.Errorf("enum %q requires distinct named variants", name)
		}
		names[v] = true
	}
	enums[name] = n.Variants
	return nil
}

// Tags are private implementation details of the source bridge, not numeric
// source expressions. Only this nominal enum path can read or write them.
type enumOperand struct {
	typ  string
	tag  int // nonnegative for a static variant, -1 for a local slot
	slot CellRef
}

func (l *aevLower) enumType(ref CellRef) string {
	if ref.Incoming {
		return ""
	}
	return l.enumCells[ref.Index]
}

func (l *aevLower) enumOperand(c *aevCursor, n *aevNode) enumOperand {
	if n == nil || len(l.enums) == 0 {
		return enumOperand{}
	}
	var name string
	switch n.Type {
	case "Variable":
		if json.Unmarshal(n.Value, &name) == nil {
			if ref, ok := c.cells[name]; ok {
				return enumOperand{typ: l.enumType(ref), tag: -1, slot: ref}
			}
		}
	case "MemberAccess":
		if n.Object != nil && n.Object.Type == "Variable" && json.Unmarshal(n.Object.Value, &name) == nil {
			if _, shadow := c.cells[name]; shadow {
				return enumOperand{}
			}
			if _, shadow := c.values[name]; shadow {
				return enumOperand{}
			}
			for i, variant := range l.enums[name] {
				if variant == n.Member {
					return enumOperand{typ: name, tag: i}
				}
			}
		}
	}
	return enumOperand{}
}

func (l *aevLower) localEnumType(c *aevCursor, n aevNode) string {
	if n.VarType != "" {
		if l.enums[n.VarType] != nil {
			return n.VarType
		}
		return ""
	}
	var initial aevNode
	if json.Unmarshal(n.Value, &initial) == nil {
		return l.enumOperand(c, &initial).typ
	}
	return ""
}

func (l *aevLower) enumTag(c *aevCursor, val enumOperand) (int, error) {
	if val.tag >= 0 {
		return l.append(c, Inst{Op: Const, Imm: int64(val.tag)})
	}
	return l.memory(c, LoadCell, val.slot, 0)
}

func (l *aevLower) bindEnum(c *aevCursor, name, typ string, raw json.RawMessage) error {
	ref := CellRef{Index: l.flow.Cells}
	l.flow.Cells++
	if c.cells == nil {
		c.cells = make(map[string]CellRef)
	}
	if l.enumCells == nil {
		l.enumCells = make(map[int]string)
	}
	if err := l.assignEnum(c, ref, typ, raw); err != nil {
		return err
	}
	c.cells[name], l.enumCells[ref.Index] = ref, typ
	return nil
}

func (l *aevLower) assignEnum(c *aevCursor, ref CellRef, typ string, raw json.RawMessage) error {
	var initial aevNode
	if json.Unmarshal(raw, &initial) != nil {
		return fmt.Errorf("expected an initialized enum expression")
	}
	val := l.enumOperand(c, &initial)
	if val.typ != typ {
		return fmt.Errorf("enum value must have type %q", typ)
	}
	id, err := l.enumTag(c, val)
	if err != nil {
		return err
	}
	_, err = l.memory(c, StoreCell, ref, id)
	return err
}

func (l *aevLower) printEnum(c *aevCursor, val enumOperand) (*aevCursor, error) {
	names := l.enums[val.typ]
	if val.tag >= 0 {
		return c, l.printText(c, names[val.tag])
	}
	if len(names) == 1 {
		return c, l.printText(c, names[0])
	}
	join, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	for i, label := range names[:len(names)-1] {
		yes, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
		if err != nil {
			return nil, err
		}
		no, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
		if err != nil {
			return nil, err
		}
		tag, err := l.enumTag(c, val)
		if err != nil {
			return nil, err
		}
		expected, err := l.append(c, Inst{Op: Const, Imm: int64(i)})
		if err != nil {
			return nil, err
		}
		test, err := l.append(c, Inst{Op: Eq, A: tag, B: expected})
		if err != nil {
			return nil, err
		}
		l.flow.Blocks[c.block].End = Term{Op: Branch, Value: test, Yes: c.edge(yes.block, yes.names), No: c.edge(no.block, no.names)}
		if err := l.printText(yes, label); err != nil {
			return nil, err
		}
		l.jump(yes, join.block, join.names)
		c = no
	}
	if err := l.printText(c, names[len(names)-1]); err != nil {
		return nil, err
	}
	l.jump(c, join.block, join.names)
	return join, nil
}
