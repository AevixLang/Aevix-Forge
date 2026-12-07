package forge

import (
	"encoding/json"
	"fmt"
)

type structLayout struct {
	order   []string
	types   []string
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
		typ := field.VarType
		if typ == "int" {
			typ = "i32"
		}
		if field.Type != "StructField" || name == "" || duplicate || (typ != "i64" && typ != "i32" && typ != "u32") {
			return out, fmt.Errorf("structure %q requires unique named i64, i32 or u32 fields", n.name())
		}
		out.offsets[name] = i
		out.order = append(out.order, name)
		out.types = append(out.types, typ)
	}
	return out, nil
}

func (l *aevLower) localStructType(c *aevCursor, n aevNode) (string, bool) {
	if _, ok := l.structs[n.VarType]; ok {
		return n.VarType, true
	}
	if n.VarType != "" || len(l.structs) == 0 {
		return "", false
	}
	var value aevNode
	if json.Unmarshal(n.Value, &value) != nil {
		return "", false
	}
	if value.Type == "Variable" {
		_, typ, ok := l.findStruct(c, &value)
		return typ, ok
	}
	if value.Type != "StructLiteral" {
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
	width := len(l.structs[typ].order)
	if l.flow.Cells+width > 64 {
		return fmt.Errorf("too many structure fields or local bindings")
	}
	base := l.flow.Cells
	l.flow.Cells += width
	if err := l.assignStruct(c, base, typ, body); err != nil {
		return err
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

func (l *aevLower) assignStruct(c *aevCursor, base int, typ string, body json.RawMessage) error {
	layout := l.structs[typ]
	width := len(layout.order)
	var rhs aevNode
	if json.Unmarshal(body, &rhs) != nil {
		return fmt.Errorf("invalid structure value")
	}
	var values [16]int
	if rhs.Type == "Variable" {
		source, sourceType, ok := l.findStruct(c, &rhs)
		if !ok || sourceType != typ {
			return fmt.Errorf("structure copy needs a local value of the same type")
		}
		if source.Index == base {
			return nil
		}
		for i := 0; i < width; i++ {
			word, err := l.memory(c, LoadCell, CellRef{Index: source.Index + i}, 0)
			if err != nil {
				return err
			}
			values[i] = word
		}
	} else {
		var err error
		values, err = l.structLiteralValues(c, layout, typ, &rhs)
		if err != nil {
			return err
		}
	}
	// Every value must be captured before the first destination write.
	for i, word := range values[:width] {
		if _, err := l.memory(c, StoreCell, CellRef{Index: base + i}, word); err != nil {
			return err
		}
	}
	return nil
}

func (l *aevLower) structLiteralValues(c *aevCursor, layout structLayout, typ string, literal *aevNode) ([16]int, error) {
	var values [16]int
	width := len(layout.order)
	if literal.Type != "StructLiteral" || literal.name() != typ || len(literal.Args) != width ||
		len(literal.FieldNames) != width {
		return values, fmt.Errorf("local structure requires a matching complete literal")
	}
	var order [16]int
	var seen [16]bool
	named := literal.FieldNames[0] != ""
	for i, field := range literal.FieldNames {
		if (field != "") != named {
			return values, fmt.Errorf("mixed named and positional fields")
		}
		dest := i
		if named {
			var ok bool
			dest, ok = layout.offsets[field]
			if !ok || seen[dest] {
				return values, fmt.Errorf("unknown or duplicate structure field %q", field)
			}
		}
		seen[dest], order[dest] = true, i
	}
	// Native Aevix evaluates expressions in declaration order even when
	// named arguments appear in a different order in the source.
	for i, arg := range order[:width] {
		word, err := l.structScalar(c, layout.types[i], &literal.Args[arg])
		if err != nil {
			return values, err
		}
		values[i] = word
	}
	return values, nil
}

func (l *aevLower) structScalar(c *aevCursor, typ string, n *aevNode) (int, error) {
	switch typ {
	case "i32":
		if n.Type == "Number" {
			return l.defaultIntegerLiteral(c, n.Value)
		}
		if l.isI32Expr(c, n, 0) {
			return l.exprI32(c, n, 0)
		}
	case "u32":
		if n.Type == "Number" {
			return l.unsigned32Literal(c, n.Value)
		}
		if l.isU32Expr(c, n, 0) {
			return l.exprU32(c, n, 0)
		}
	case "i64":
		return l.expr(c, n, 0)
	}
	return 0, fmt.Errorf("structure field requires a %s expression", typ)
}

func (l *aevLower) findStruct(c *aevCursor, node *aevNode) (CellRef, string, bool) {
	var name string
	if node == nil || node.Type != "Variable" || json.Unmarshal(node.Value, &name) != nil {
		return CellRef{}, "", false
	}
	base, ok := c.cells[name]
	if !ok || !l.isStruct(base) {
		return CellRef{}, "", false
	}
	return base, l.structCells[base.Index], true
}

func (l *aevLower) structField(c *aevCursor, n *aevNode) (CellRef, string, error) {
	base, typ, ok := l.findStruct(c, n.Object)
	if !ok {
		return CellRef{}, "", fmt.Errorf("structure field access needs a local structure variable")
	}
	layout := l.structs[typ]
	offset, ok := layout.offsets[n.Member]
	if !ok {
		return CellRef{}, "", fmt.Errorf("unknown structure field %q", n.Member)
	}
	return CellRef{Index: base.Index + offset}, layout.types[offset], nil
}

func (l *aevLower) assignField(c *aevCursor, dst *aevNode, op string, raw json.RawMessage) error {
	ref, typ, err := l.structField(c, dst)
	if err != nil {
		return err
	}
	if typ == "i32" || typ == "u32" {
		return l.storeNarrow(c, ref, op, raw, typ == "u32")
	}
	if op != "=" {
		return fmt.Errorf("i64 structure field assignment supports only =")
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
