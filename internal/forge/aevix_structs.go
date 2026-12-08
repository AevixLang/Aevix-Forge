package forge

import (
	"encoding/json"
	"fmt"
)

type structLayout struct {
	order        []string
	types        []string
	offsets      map[string]int
	hasBool      bool
	hasSlice     bool // at most four typed slice fields
	sliceIndices []int
	textField    int // one-based scalar string field; zero when absent
}

func (s structLayout) scalarWords() int {
	count := len(s.order) - len(s.sliceIndices)
	if s.textField != 0 {
		count--
	}
	return count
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
		if element := aevSliceParamType(typ); element != "" {
			typ = element + "[]"
		}
		if field.Type != "StructField" || name == "" || duplicate || (typ != "i64" && typ != "i32" && typ != "u32" && typ != "bool" && !(typ == "string" && out.textField == 0) && (aevSliceParamType(typ) == "" || len(out.sliceIndices) >= maxPrivateSliceResults)) {
			return out, fmt.Errorf("structure %q requires unique named i64, i32, u32 or bool fields, one string, or up to four supported slice fields", n.name())
		}
		out.offsets[name] = i
		out.order = append(out.order, name)
		out.types = append(out.types, typ)
		out.hasBool = out.hasBool || typ == "bool"
		if typ == "string" {
			out.textField = i + 1
		}
		if aevSliceParamType(typ) != "" {
			out.hasSlice = true
			out.sliceIndices = append(out.sliceIndices, i)
		}
	}
	if out.textField != 0 && len(out.sliceIndices) == maxPrivateSliceResults {
		return out, fmt.Errorf("structure %q cannot return four slices and a scalar string together", n.name())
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
	if value.Type == "Call" {
		if callee, found := l.symbols[value.Callee]; found {
			name := l.decls[callee].ReturnType
			if _, ok := l.structs[name]; ok {
				return name, true
			}
		}
		return "", false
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

func (l *aevLower) declareStruct(c *aevCursor, name, typ string, body json.RawMessage) (*aevCursor, error) {
	width := max(1, l.structs[typ].scalarWords())
	if l.flow.Cells+width > 64 {
		return nil, fmt.Errorf("too many structure fields or local bindings")
	}
	base := l.flow.Cells
	l.flow.Cells += width
	c, err := l.assignStruct(c, base, typ, body, true)
	if err != nil {
		return nil, err
	}
	if c.cells == nil {
		c.cells = make(map[string]CellRef)
	}
	if l.structCells == nil {
		l.structCells = make(map[int]string)
	}
	c.cells[name] = CellRef{Index: base}
	l.structCells[base] = typ
	return c, nil
}

func (l *aevLower) assignStruct(c *aevCursor, base int, typ string, body json.RawMessage, fresh bool) (*aevCursor, error) {
	layout := l.structs[typ]
	width := len(layout.order)
	var rhs aevNode
	if json.Unmarshal(body, &rhs) != nil {
		return nil, fmt.Errorf("invalid structure value")
	}
	if layout.hasSlice {
		return l.assignSliceRecord(c, base, typ, &rhs, fresh)
	}
	if layout.textField != 0 {
		return l.assignTextRecord(c, base, typ, &rhs, fresh)
	}
	if rhs.Type == "Call" {
		return l.assignRecordCall(c, base, typ, &rhs, fresh)
	}
	var values [16]int
	if rhs.Type == "Variable" {
		source, sourceType, ok := l.findStruct(c, &rhs)
		if !ok || sourceType != typ {
			return nil, fmt.Errorf("structure copy needs a local value of the same type")
		}
		if source.Index == base {
			return c, nil
		}
		for i := 0; i < width; i++ {
			word, err := l.memory(c, LoadCell, l.recordScalarCell(source.Index, layout, i), 0)
			if err != nil {
				return nil, err
			}
			values[i] = word
		}
	} else {
		order, err := structLiteralOrder(layout, typ, &rhs)
		if err != nil {
			return nil, err
		}
		if layout.hasBool {
			return l.assignBoolStructLiteral(c, layout, base, &rhs, order, fresh)
		}
		for i, arg := range order[:width] {
			word, err := l.structScalar(c, layout.types[i], &rhs.Args[arg])
			if err != nil {
				return nil, err
			}
			values[i] = word
		}
	}
	// Every value must be captured before the first destination write.
	for i, word := range values[:width] {
		if _, err := l.memory(c, StoreCell, CellRef{Index: base + i}, word); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func structLiteralOrder(layout structLayout, typ string, literal *aevNode) ([16]int, error) {
	var order [16]int
	width := len(layout.order)
	if literal.Type != "StructLiteral" || literal.name() != typ || len(literal.Args) != width ||
		len(literal.FieldNames) != width {
		return order, fmt.Errorf("local structure requires a matching complete literal")
	}
	var seen [16]bool
	named := literal.FieldNames[0] != ""
	for i, field := range literal.FieldNames {
		if (field != "") != named {
			return order, fmt.Errorf("mixed named and positional fields")
		}
		dest := i
		if named {
			var ok bool
			dest, ok = layout.offsets[field]
			if !ok || seen[dest] {
				return order, fmt.Errorf("unknown or duplicate structure field %q", field)
			}
		}
		seen[dest], order[dest] = true, i
	}
	// Native Aevix evaluates expressions in declaration order even when
	// named arguments appear in a different order in the source.
	return order, nil
}

func (l *aevLower) assignBoolStructLiteral(c *aevCursor, layout structLayout, base int, rhs *aevNode, order [16]int, fresh bool) (*aevCursor, error) {
	width := len(layout.order)
	var slots [16]CellRef
	if fresh {
		// The destination has no lexical name yet; no RHS can observe it.
		for i := range slots[:width] {
			slots[i] = CellRef{Index: base + i}
		}
	} else {
		// Bool materialization can split blocks, so a word from an earlier
		// field may not dominate the current block. Stage into private cells
		// and publish only after every RHS has finished. Expressions cannot
		// address these cells; later literals in this frame reuse them.
		for len(l.structScratch) < width {
			if l.flow.Cells >= 64 {
				return nil, fmt.Errorf("too many local bindings for a structure replacement")
			}
			l.structScratch = append(l.structScratch, CellRef{Index: l.flow.Cells})
			l.flow.Cells++
		}
		copy(slots[:], l.structScratch[:width])
	}
	for i, arg := range order[:width] {
		node := &rhs.Args[arg]
		if layout.types[i] == "bool" {
			var err error
			c, err = l.assignBoolNode(c, slots[i], node)
			if err != nil {
				return nil, err
			}
			continue
		}
		word, err := l.structScalar(c, layout.types[i], node)
		if err != nil {
			return nil, err
		}
		if _, err := l.memory(c, StoreCell, slots[i], word); err != nil {
			return nil, err
		}
	}
	if !fresh {
		for i, slot := range slots[:width] {
			word, err := l.memory(c, LoadCell, slot, 0)
			if err != nil {
				return nil, err
			}
			if _, err := l.memory(c, StoreCell, CellRef{Index: base + i}, word); err != nil {
				return nil, err
			}
		}
	}
	return c, nil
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
	fieldType := layout.types[offset]
	if aevSliceParamType(fieldType) != "" {
		return CellRef{Index: -1}, fieldType, nil
	}
	if fieldType == "string" {
		slot, ok := l.structTextFields[base.Index]
		if !ok {
			return CellRef{}, "", fmt.Errorf("record has no initialized text field")
		}
		return CellRef{Index: slot}, fieldType, nil
	}
	return l.recordScalarCell(base.Index, layout, offset), fieldType, nil
}

func (l *aevLower) assignField(c *aevCursor, dst *aevNode, op string, raw json.RawMessage) (*aevCursor, error) {
	ref, typ, err := l.structField(c, dst)
	if err != nil {
		return nil, err
	}
	if aevSliceParamType(typ) != "" {
		return c, l.rebindRecordSlice(c, dst, op, raw)
	}
	if typ == "i32" || typ == "u32" {
		return c, l.storeNarrow(c, ref, op, raw, typ == "u32")
	}
	if op != "=" {
		return nil, fmt.Errorf("%s structure field assignment supports only =", typ)
	}
	if typ == "bool" {
		return l.assignBool(c, ref, raw)
	}
	if typ == "string" {
		return c, l.assignText(c, ref.Index, raw)
	}
	var rhs aevNode
	if json.Unmarshal(raw, &rhs) != nil {
		return nil, fmt.Errorf("invalid structure field value")
	}
	val, err := l.expr(c, &rhs, 0)
	if err != nil {
		return nil, err
	}
	_, err = l.memory(c, StoreCell, ref, val)
	return c, err
}

// Scalar fields use packed slots independent of the typed slice descriptor.
func (s structLayout) scalarPosition(field int) int {
	position := field
	if s.textField != 0 && s.textField <= field {
		position--
	}
	for _, index := range s.sliceIndices {
		if index < field {
			position--
		}
	}
	return position
}
