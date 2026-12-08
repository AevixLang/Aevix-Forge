package forge

import "fmt"

// A private by-value record is flattened into scalar word operands and
// checked borrowed slice descriptors in declared field order. The destination
// frame owns the scalar copies; only the underlying slice storage is shared.
func (l *aevLower) bindRecordArgument(c *aevCursor, pos int, name, typ string, record structLayout) error {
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
		if element := aevSliceParamType(fieldType); element != "" {
			id, err := l.addBorrowedSlice(lane, element)
			if err != nil {
				return err
			}
			l.recordSliceField(base, field, id)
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

func (l *aevLower) recordCallOperands(c *aevCursor, expr *aevNode, typ string, record structLayout, pos int, args []int, borrowed map[int]int) error {
	base, actual, ok := l.findStruct(c, expr)
	if !ok || actual != typ {
		return fmt.Errorf("by-value record argument requires a matching local structure")
	}
	for field, fieldType := range record.types {
		lane := pos + field
		if element := aevSliceParamType(fieldType); element != "" {
			id, ok := l.structSliceFields[[2]int{base.Index, field}]
			if !ok || l.sliceType(id) != element {
				return fmt.Errorf("invalid borrowed record slice field")
			}
			args[lane], borrowed[lane] = -1, id
		} else {
			value, err := l.memory(c, LoadCell, CellRef{Index: base.Index + record.scalarPosition(field)}, 0)
			if err != nil {
				return err
			}
			args[lane] = value
		}
	}
	return nil
}
