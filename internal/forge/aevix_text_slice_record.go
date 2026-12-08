package forge

import "fmt"

func (l *aevLower) recordSliceField(base, field, id int) {
	if l.structSliceFields == nil {
		l.structSliceFields = make(map[[2]int]int)
	}
	l.structSliceFields[[2]int{base, field}] = id
}

// Each slice descriptor is immutable on a local record binding.
// Elements remain mutable when the descriptor is locally owned. Copies keep
// slice aliasing while the scalar fields are copied by value.
func (l *aevLower) assignTextSliceRecord(c *aevCursor, base int, typ string, rhs *aevNode, fresh bool) (*aevCursor, error) {
	if !fresh {
		return nil, fmt.Errorf("cannot replace a local text slice record")
	}
	if rhs.Type == "Call" {
		return l.assignRecordCall(c, base, typ, rhs, true)
	}
	layout := l.structs[typ]
	words := layout.scalarWords()
	if rhs.Type == "Variable" {
		source, sourceType, ok := l.findStruct(c, rhs)
		if !ok || sourceType != typ {
			return nil, fmt.Errorf("text slice record copy requires a matching local record")
		}
		for _, field := range layout.textSliceIndices {
			id, ok := l.structSliceFields[[2]int{source.Index, field}]
			if !ok {
				return nil, fmt.Errorf("source record lacks a text slice descriptor")
			}
			l.recordSliceField(base, field, id)
		}
		for i := 0; i < words; i++ {
			value, err := l.memory(c, LoadCell, CellRef{Index: source.Index + i}, 0)
			if err != nil {
				return nil, err
			}
			if _, err := l.memory(c, StoreCell, CellRef{Index: base + i}, value); err != nil {
				return nil, err
			}
		}
		return c, nil
	}
	order, err := structLiteralOrder(layout, typ, rhs)
	if err != nil {
		return nil, err
	}
	for field := range layout.order {
		node := &rhs.Args[order[field]]
		if layout.types[field] == "string[]" {
			id, ok := l.localSlice(c, node)
			if !ok && node.Type == "New" && node.Base == "string" && node.Size != nil {
				id, err = l.allocateSlice(c, "string", node.Size, 0)
				if err != nil {
					return nil, err
				}
				ok = true
			}
			if !ok || !l.flow.isTextSlice(id) {
				return nil, fmt.Errorf("text slice record requires a dynamic string slice")
			}
			l.recordSliceField(base, field, id)
			continue
		}
		dest := CellRef{Index: base + layout.scalarPosition(field)}
		if layout.types[field] == "bool" {
			c, err = l.assignBoolNode(c, dest, node)
			if err != nil {
				return nil, err
			}
		} else {
			value, err := l.structScalar(c, layout.types[field], node)
			if err != nil {
				return nil, err
			}
			if _, err := l.memory(c, StoreCell, dest, value); err != nil {
				return nil, err
			}
		}
	}
	return c, nil
}
