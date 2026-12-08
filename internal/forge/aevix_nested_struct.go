package forge

import (
	"encoding/json"
	"fmt"
)

type nestedStructField struct {
	typ   string
	first int
}

func lowerStructLayout(name string, decls map[string]aevNode, layouts map[string]structLayout, resolving map[string]bool) (structLayout, error) {
	if layout, ok := layouts[name]; ok {
		return layout, nil
	}
	decl, found := decls[name]
	if !found || resolving[name] {
		return structLayout{}, fmt.Errorf("invalid recursive structure %q", name)
	}
	if len(layouts)+len(resolving) >= 16 {
		return structLayout{}, fmt.Errorf("structure limit exceeded")
	}
	resolving[name] = true
	defer delete(resolving, name)
	flattened := decl
	flattened.Fields = nil
	nested := make(map[string]nestedStructField)
	logical := make([]string, 0, len(decl.Fields))
	used := make(map[string]bool, len(decl.Fields))
	for _, f := range decl.Fields {
		original := f.name()
		if original == "" || used[original] || f.Type != "StructField" {
			return structLayout{}, fmt.Errorf("invalid field in %q", name)
		}
		used[original] = true
		logical = append(logical, original)
		if _, isNested := decls[f.VarType]; !isNested {
			flattened.Fields = append(flattened.Fields, f)
			continue
		}
		child, err := lowerStructLayout(f.VarType, decls, layouts, resolving)
		if err != nil {
			return structLayout{}, err
		}
		if len(child.nested) != 0 || child.textField != 0 {
			return structLayout{}, fmt.Errorf("nested field %q must be a flat record without scalar text", original)
		}
		nested[original] = nestedStructField{typ: f.VarType, first: len(flattened.Fields)}
		for i, leaf := range child.order {
			encoded, _ := json.Marshal(original + "." + leaf)
			flattened.Fields = append(flattened.Fields, aevNode{Type: "StructField", Name: encoded, VarType: child.types[i]})
		}
	}
	layout, err := readStructLayout(flattened)
	if err != nil {
		return layout, err
	}
	if len(nested) != 0 {
		if !layout.hasSlice {
			return structLayout{}, fmt.Errorf("nested shapes currently require a slice-backed record")
		}
		layout.nested, layout.logicalOrder = nested, logical
	}
	if len(layouts) >= 16 {
		return structLayout{}, fmt.Errorf("structure limit exceeded")
	}
	layouts[name] = layout
	return layout, nil
}

func (l *aevLower) nestedProjection(c *aevCursor, n *aevNode) (CellRef, structLayout, nestedStructField, bool) {
	if n == nil || n.Type != "MemberAccess" {
		return CellRef{}, structLayout{}, nestedStructField{}, false
	}
	base, typ, ok := l.findStruct(c, n.Object)
	if !ok {
		return CellRef{}, structLayout{}, nestedStructField{}, false
	}
	layout := l.structs[typ]
	child, ok := layout.nested[n.Member]
	return base, layout, child, ok
}

// A nested field is a view onto the same verified scalar and descriptor
// slots, never an address arithmetic escape or a second struct allocation.
func (l *aevLower) flattenedField(c *aevCursor, n *aevNode) (CellRef, structLayout, int, bool) {
	if n == nil {
		return CellRef{}, structLayout{}, 0, false
	}
	if b, typ, ok := l.findStruct(c, n.Object); ok {
		layout := l.structs[typ]
		offset, found := layout.offsets[n.Member]
		return b, layout, offset, found
	}
	if b, outer, child, ok := l.nestedProjection(c, n.Object); ok {
		offset, found := l.structs[child.typ].offsets[n.Member]
		return b, outer, child.first + offset, found
	}
	return CellRef{}, structLayout{}, 0, false
}

func (l *aevLower) flattenStructArguments(c *aevCursor, layout structLayout, typ string, src *aevNode) ([]aevNode, error) {
	logical := layout
	if len(layout.nested) != 0 {
		logical.order = layout.logicalOrder
		logical.offsets = make(map[string]int, len(logical.order))
		for i, name := range logical.order {
			logical.offsets[name] = i
		}
	}
	order, err := structLiteralOrder(logical, typ, src)
	if err != nil {
		return nil, err
	}
	args := make([]aevNode, 0, len(layout.order))
	for i, name := range logical.order {
		expr := &src.Args[order[i]]
		child, nested := layout.nested[name]
		if !nested {
			args = append(args, *expr)
			continue
		}
		inner := l.structs[child.typ]
		if expr.Type == "StructLiteral" {
			childOrder, err := structLiteralOrder(inner, child.typ, expr)
			if err != nil {
				return nil, err
			}
			for k := range inner.order {
				args = append(args, expr.Args[childOrder[k]])
			}
		} else {
			// A stable local is the only indirect constructor source; it
			// keeps field ordering and does not cause repeated evaluation.
			_, actual, found := l.findStruct(c, expr)
			if !found || actual != child.typ {
				return nil, fmt.Errorf("nested constructor field %q requires a matching local record or literal", name)
			}
			for _, leaf := range inner.order {
				args = append(args, aevNode{Type: "MemberAccess", Object: expr, Member: leaf})
			}
		}
	}
	return args, nil
}
