package forge

import (
	"encoding/json"
	"fmt"
)

type structLayout struct {
	order   []string
	offsets map[string]int
}

func readStructLayout(n aevNode) (structLayout, error) {
	out := structLayout{offsets: make(map[string]int)}
	if n.name() == "" || len(n.Fields) == 0 || len(n.Fields) > 16 {
		return out, fmt.Errorf("structure needs a name and 1 to 16 fields")
	}
	for i, field := range n.Fields {
		name := field.name()
		_, duplicate := out.offsets[name]
		if field.Type != "StructField" || name == "" || duplicate || field.VarType != "i64" {
			return out, fmt.Errorf("structure %q requires unique named i64 fields", n.name())
		}
		out.offsets[name] = i
		out.order = append(out.order, name)
	}
	return out, nil
}

func (l *aevLower) localStructType(n aevNode) (string, bool) {
	if _, ok := l.structs[n.VarType]; ok {
		return n.VarType, true
	}
	if n.VarType != "" || len(l.structs) == 0 {
		return "", false
	}
	var value aevNode
	if json.Unmarshal(n.Value, &value) != nil || value.Type != "StructLiteral" {
		return "", false
	}
	name := value.name()
	_, ok := l.structs[name]
	return name, ok
}

func (l *aevLower) isStruct(ref CellRef) bool {
	_, ok := l.structCells[ref.Index]
	return !ref.Incoming && ok
}

func (l *aevLower) declareStruct(c *aevCursor, name, typ string, body json.RawMessage) error {
	layout := l.structs[typ]
	width := len(layout.order)
	var literal aevNode
	if json.Unmarshal(body, &literal) != nil || literal.Type != "StructLiteral" ||
		literal.name() != typ || len(literal.Args) != width || len(literal.FieldNames) != width {
		return fmt.Errorf("local structure requires a matching complete literal")
	}
	if l.flow.Cells+width > 64 {
		return fmt.Errorf("too many structure fields or local bindings")
	}
	var order [16]int
	var seen [16]bool
	named := literal.FieldNames[0] != ""
	for i, field := range literal.FieldNames {
		if (field != "") != named {
			return fmt.Errorf("mixed named and positional fields")
		}
		dest := i
		if named {
			var ok bool
			dest, ok = layout.offsets[field]
			if !ok || seen[dest] {
				return fmt.Errorf("unknown or duplicate structure field %q", field)
			}
		}
		seen[dest], order[dest] = true, i
	}
	base := l.flow.Cells
	l.flow.Cells += width
	// Native Aevix evaluates expressions in declaration order even when
	// named arguments appear in a different order in the source.
	for i, arg := range order[:width] {
		val, err := l.expr(c, &literal.Args[arg], 0)
		if err != nil {
			return err
		}
		if _, err := l.memory(c, StoreCell, CellRef{Index: base + i}, val); err != nil {
			return err
		}
	}
	if c.cells == nil {
		c.cells = make(map[string]CellRef)
	}
	if l.structCells == nil {
		l.structCells = make(map[int]string)
	}
	c.cells[name] = CellRef{Index: base}
	l.structCells[base] = typ
	return nil
}

func (l *aevLower) structField(c *aevCursor, n *aevNode) (CellRef, error) {
	if n.Object == nil || n.Object.Type != "Variable" {
		return CellRef{}, fmt.Errorf("structure field access needs a local structure variable")
	}
	var name string
	if json.Unmarshal(n.Object.Value, &name) != nil {
		return CellRef{}, fmt.Errorf("invalid structure binding")
	}
	base, ok := c.cells[name]
	if !ok || !l.isStruct(base) {
		return CellRef{}, fmt.Errorf("structure field access needs a local structure variable")
	}
	offset, ok := l.structs[l.structCells[base.Index]].offsets[n.Member]
	if !ok {
		return CellRef{}, fmt.Errorf("unknown structure field %q", n.Member)
	}
	return CellRef{Index: base.Index + offset}, nil
}

func (l *aevLower) assignField(c *aevCursor, dst *aevNode, op string, raw json.RawMessage) error {
	if op != "=" {
		return fmt.Errorf("structure field assignment supports only =")
	}
	ref, err := l.structField(c, dst)
	if err != nil {
		return err
	}
	var rhs aevNode
	if json.Unmarshal(raw, &rhs) != nil {
		return fmt.Errorf("invalid structure field value")
	}
	val, err := l.expr(c, &rhs, 0)
	if err != nil {
		return err
	}
	_, err = l.memory(c, StoreCell, ref, val)
	return err
}
