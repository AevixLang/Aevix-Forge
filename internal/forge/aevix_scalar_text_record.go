package forge

import "fmt"

// A scalar string field occupies its own ordinary checked text slot rather
// than the packed scalar-word storage. It can share the private text return
// ABI while numeric result fields use caller-owned scalar destinations.
func (l *aevLower) recordTextSlot(c *aevCursor, base int) (int, error) {
	if slot, ok := l.structTextFields[base]; ok {
		return slot, nil
	}
	slot, err := l.newTextCell(c)
	if err != nil {
		return 0, err
	}
	if l.structTextFields == nil {
		l.structTextFields = make(map[int]int)
	}
	l.structTextFields[base] = slot
	return slot, nil
}

func (l *aevLower) assignTextRecord(c *aevCursor, base int, typ string, src *aevNode, fresh bool) (*aevCursor, error) {
	if !fresh {
		return nil, fmt.Errorf("cannot replace a whole text record yet")
	}
	if src.Type == "Call" {
		return l.assignRecordCall(c, base, typ, src, true)
	}
	layout := l.structs[typ]
	slot, err := l.recordTextSlot(c, base)
	if err != nil {
		return nil, err
	}
	if src.Type == "Variable" {
		source, actual, ok := l.findStruct(c, src)
		if !ok || actual != typ {
			return nil, fmt.Errorf("text record copy requires matching structure")
		}
		from, ok := l.structTextFields[source.Index]
		if !ok {
			return nil, fmt.Errorf("cannot copy an uninitialized text record")
		}
		if _, err := l.append(c, Inst{Op: CopyText, A: slot, B: from}); err != nil {
			return nil, err
		}
		for field, fieldType := range layout.types {
			if fieldType == "string" {
				continue
			}
			word, err := l.memory(c, LoadCell, l.recordScalarCell(source.Index, layout, field), 0)
			if err != nil {
				return nil, err
			}
			if _, err := l.memory(c, StoreCell, l.recordScalarCell(base, layout, field), word); err != nil {
				return nil, err
			}
		}
		return c, nil
	}
	order, err := structLiteralOrder(layout, typ, src)
	if err != nil {
		return nil, err
	}
	for field, fieldType := range layout.types {
		arg := &src.Args[order[field]]
		if fieldType == "string" {
			if err := l.setText(c, slot, arg); err != nil {
				return nil, err
			}
			continue
		}
		ref := l.recordScalarCell(base, layout, field)
		if fieldType == "bool" {
			c, err = l.assignBoolNode(c, ref, arg)
			if err != nil {
				return nil, err
			}
			continue
		}
		word, err := l.structScalar(c, fieldType, arg)
		if err != nil {
			return nil, err
		}
		if _, err := l.memory(c, StoreCell, ref, word); err != nil {
			return nil, err
		}
	}
	return c, nil
}
