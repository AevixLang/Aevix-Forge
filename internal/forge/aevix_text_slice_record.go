package forge

import "fmt"

func (l *aevLower) recordSliceField(base, field, id int) {
	if l.structSliceFields == nil {
		l.structSliceFields = make(map[[2]int]int)
	}
	l.structSliceFields[[2]int{base, field}] = id
}

// Local root numeric fields may own writable descriptor views.
// Elements remain mutable when the descriptor is locally owned. Copies keep
// slice aliasing while the scalar fields are copied by value.
func (l *aevLower) assignSliceRecord(c *aevCursor, base int, typ string, rhs *aevNode, fresh bool) (*aevCursor, error) {
	if !fresh {
		return nil, fmt.Errorf("cannot replace a local slice record")
	}
	if rhs.Type == "Call" {
		return l.assignRecordCall(c, base, typ, rhs, true)
	}
	layout := l.structs[typ]
	if rhs.Type == "Variable" {
		source, sourceType, ok := l.findStruct(c, rhs)
		if !ok || sourceType != typ {
			return nil, fmt.Errorf("slice record copy requires a matching local record")
		}
		for _, field := range layout.sliceIndices {
			id, ok := l.structSliceFields[[2]int{source.Index, field}]
			if !ok {
				return nil, fmt.Errorf("source record lacks a slice descriptor")
			}
			if (l.ownsSliceRoot(id) && base != l.recordBaseForView()) || l.flow.isSliceRef(id) {
				var err error
				id, err = l.snapshotSliceView(c, id)
				if err != nil {
					return nil, err
				}
			}
			l.recordSliceField(base, field, id)
		}
		for field, fieldType := range layout.types {
			if fieldType == "string" {
				from, found := l.structTextFields[source.Index]
				if !found {
					return nil, fmt.Errorf("source record lacks a text field")
				}
				to, err := l.recordTextSlot(c, base)
				if err != nil {
					return nil, err
				}
				if _, err = l.append(c, Inst{Op: CopyText, A: to, B: from}); err != nil {
					return nil, err
				}
				continue
			}
			if aevSliceParamType(fieldType) != "" {
				continue
			}
			i := layout.scalarPosition(field)
			value, err := l.memory(c, LoadCell, l.recordScalarCell(source.Index, layout, field), 0)
			if err != nil {
				return nil, err
			}
			if _, err := l.memory(c, StoreCell, CellRef{Index: base + i}, value); err != nil {
				return nil, err
			}
		}
		return c, nil
	}
	arguments, err := l.flattenStructArguments(c, layout, typ, rhs)
	if err != nil {
		return nil, err
	}
	for field := range layout.order {
		node := &arguments[field]
		if layout.types[field] == "string" {
			to, err := l.recordTextSlot(c, base)
			if err != nil {
				return nil, err
			}
			if err = l.setText(c, to, node); err != nil {
				return nil, err
			}
			continue
		}
		if element := aevSliceParamType(layout.types[field]); element != "" {
			id, ok := l.localSlice(c, node)
			ownedHere := false
			baseType := node.Base
			if baseType == "int" {
				baseType = "i32"
			}
			if !ok && node.Type == "New" && baseType == element && node.Size != nil {
				id, err = l.allocateSlice(c, element, node.Size, 0)
				if err != nil {
					return nil, err
				}
				ok = true
				ownedHere = l.ownsSliceRoot(id) && base != l.recordBaseForView()
			}
			if !ok || l.sliceType(id) != element {
				return nil, fmt.Errorf("slice record requires a dynamic slice of the declared element type")
			}
			if ownedHere {
				// An anonymous initializer has no prior descriptor alias.
				// Adopt its allocated descriptor instead of copying a pair.
				l.flow.SliceViews |= 1 << id
				l.flow.SliceInitViews |= 1 << id
			} else if (l.ownsSliceRoot(id) && base != l.recordBaseForView()) || l.flow.isSliceRef(id) {
				id, err = l.snapshotSliceView(c, id)
				if err != nil {
					return nil, err
				}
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
