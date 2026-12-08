package forge

import "fmt"

// A private by-value record is flattened into scalar word operands and
// checked borrowed slice descriptors in declared field order. The destination
// frame owns the scalar copies; only the underlying slice storage is shared.
func (l *aevLower) bindRecordArgument(c *aevCursor, pos int, name, typ string, record structLayout, byRef bool) error {
	if byRef && record.textField != 0 {
		return fmt.Errorf("cannot borrow a record with scalar text by reference yet")
	}
	width := max(1, record.scalarWords())
	if l.flow.Cells+width > 64 {
		return fmt.Errorf("no slots for by-value record parameter")
	}
	base := l.flow.Cells
	l.flow.Cells += width
	if l.structCells == nil {
		l.structCells = make(map[int]string)
	}
	l.structCells[base] = typ
	c.cells[name] = CellRef{Index: base}
	for field, fieldType := range record.types {
		lane := pos + field
		if fieldType == "string" {
			slot, err := l.recordTextSlot(c, base)
			if err != nil {
				return err
			}
			if l.flow.TextParams == nil {
				l.flow.TextParams = make(map[int]int)
			}
			l.flow.TextParams[lane] = slot
			continue
		}
		if element := aevSliceParamType(fieldType); element != "" {
			id, err := l.addBorrowedSlice(lane, element)
			if err != nil {
				return err
			}
			if byRef {
				l.flow.SliceRefParams |= 1 << id
				if element == "string" {
					l.flow.MutableTextParams |= 1 << id
				}
			}
			l.recordSliceField(base, field, id)
			continue
		}
		if byRef {
			if l.structRefFields == nil {
				l.structRefFields = make(map[[2]int]CellRef)
			}
			l.flow.RefMask |= 1 << lane
			l.structRefFields[[2]int{base, field}] = CellRef{Index: lane, Incoming: true}
			continue
		}
		if fieldType == "i32" {
			l.flow.I32Args |= 1 << lane
		}
		if fieldType == "u32" {
			l.flow.U32Args |= 1 << lane
		}
		if _, err := l.memory(c, StoreCell, CellRef{Index: base + record.scalarPosition(field)}, lane); err != nil {
			return err
		}
	}
	return nil
}

func (l *aevLower) recordCallOperands(c *aevCursor, expr *aevNode, typ string, record structLayout, pos int, args []int, borrowed, texts map[int]int, refs map[int]CellRef, byRef bool) error {
	base, actual, ok := l.findStruct(c, expr)
	physical := record
	first := 0
	if !ok && !byRef {
		if outer, layout, child, found := l.nestedProjection(c, expr); found {
			base, actual, physical, first, ok = outer, child.typ, layout, child.first, true
		}
	}
	if !ok || actual != typ {
		return fmt.Errorf("record argument requires a matching addressable structure")
	}
	for field, fieldType := range record.types {
		physicalField := first + field
		lane := pos + field
		if fieldType == "string" {
			slot, ok := l.structTextFields[base.Index]
			if !ok || byRef {
				return fmt.Errorf("text field must belong to a by-value record")
			}
			args[lane], texts[lane] = -1, slot
			continue
		}
		if element := aevSliceParamType(fieldType); element != "" {
			id, ok := l.structSliceFields[[2]int{base.Index, physicalField}]
			if !ok || l.sliceType(id) != element {
				return fmt.Errorf("invalid borrowed record slice field")
			}
			args[lane], borrowed[lane] = -1, id
		} else if byRef {
			args[lane], refs[lane] = -1, l.recordScalarCell(base.Index, physical, physicalField)
		} else {
			value, err := l.memory(c, LoadCell, l.recordScalarCell(base.Index, physical, physicalField), 0)
			if err != nil {
				return err
			}
			args[lane] = value
		}
	}
	return nil
}

// A borrowed record has no writable whole-record slot. Its scalar fields
// resolve directly to typed incoming addresses, including when forwarded.
func (l *aevLower) hasRecordRefs(base int) bool {
	for key := range l.structRefFields {
		if key[0] == base {
			return true
		}
	}
	return false
}

func (l *aevLower) recordScalarCell(base int, layout structLayout, field int) CellRef {
	if ref, ok := l.structRefFields[[2]int{base, field}]; ok {
		return ref
	}
	return CellRef{Index: base + layout.scalarPosition(field)}
}
