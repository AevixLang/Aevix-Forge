package forge

import (
	"encoding/json"
	"fmt"
)

func loopRaw(v any) json.RawMessage {
	// All callers use scalar or synthesized node values built from validated JSON.
	b, _ := json.Marshal(v)
	return b
}

// For-in takes a snapshot of the iterable value before entering the loop.
// Fixed arrays copy their elements; slices keep the original backing storage
// but not a reference to a replaceable descriptor.
func (l *aevLower) lowerForIn(c *aevCursor, s aevNode, depth int) (*aevCursor, error) {
	if s.Iterable == nil || s.LoopVar == "" {
		return nil, fmt.Errorf("incomplete for-in statement")
	}
	if _, found := c.cells[s.LoopVar]; found {
		return nil, fmt.Errorf("for-in loop variable shadowing is not supported")
	}
	if _, found := c.values[s.LoopVar]; found {
		return nil, fmt.Errorf("for-in loop variable shadowing is not supported")
	}
	inside, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	l.jump(c, inside.block, c.names)
	suffix := fmt.Sprintf(":%d", inside.block)
	sequenceName := "#for-in-sequence" + suffix
	counter := aevNode{Type: "Variable", Value: loopRaw("#for-in-index" + suffix)}
	sequence := aevNode{Type: "Variable", Value: loopRaw(sequenceName)}

	element := ""
	id, isSlice := l.localSlice(inside, s.Iterable)
	if !isSlice && isSplitText(s.Iterable) {
		id, err = l.allocateSplit(inside, s.Iterable)
		if err != nil {
			return nil, err
		}
		isSlice = true
	}
	if isSlice {
		element = l.sliceType(id)
		if element == "u8" {
			return nil, fmt.Errorf("for-in byte elements are not yet supported")
		}
		if l.flow.canRebindSlice(id) {
			id, err = l.snapshotSliceView(inside, id)
			if err != nil {
				return nil, err
			}
		}
		if err := l.bindLocalSlice(inside, sequenceName, id); err != nil {
			return nil, err
		}
	} else if slot, ok := l.localForInTextStorage(inside, s.Iterable); ok {
		// new string[constant] is a source slice implemented in inline
		// storage. Retain the same slots so element mutation stays visible.
		element = "string"
		inside.cells[sequenceName] = slot
	} else {
		raw := loopRaw(s.Iterable)
		n, narrow := l.fixedArrayDeclaration(inside, aevNode{Value: raw})
		if n == 0 {
			return nil, fmt.Errorf("for-in requires a supported fixed array or local slice, got %s", s.Iterable.Type)
		}
		element = "i64"
		if narrow {
			element = "i32"
		}
		if err := l.declareArray(inside, sequenceName, n, narrow, raw); err != nil {
			return nil, err
		}
	}

	init := aevNode{Type: "Let", VarType: "i32", Name: counter.Value, Value: loopRaw(aevNode{Type: "Number", Value: loopRaw(0)})}
	limit := aevNode{Type: "Call", Callee: "len", Args: []aevNode{sequence}}
	cond := aevNode{Type: "CmpOp", Op: "<", Left: &counter, Right: &limit}
	step := aevNode{Type: "Assign", Op: "+=", Name: loopRaw(counter), Value: loopRaw(aevNode{Type: "Number", Value: loopRaw(1)})}
	indexed := aevNode{Type: "Index", Object: &sequence, Index: &counter}
	binding := aevNode{Type: "Let", VarType: element, Name: loopRaw(s.LoopVar), Value: loopRaw(indexed)}
	body := append([]aevNode{binding}, s.Body...)
	tail, err := l.lowerLoop(inside, aevNode{Type: "For", Init: &init, Condition: &cond, Step: &step, Body: body}, depth+1)
	if err != nil || tail == nil {
		return nil, err
	}
	outside, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	l.jump(tail, outside.block, outside.names)
	return outside, nil
}

func (l *aevLower) localForInTextStorage(c *aevCursor, n *aevNode) (CellRef, bool) {
	var name string
	if n.Type != "Variable" || json.Unmarshal(n.Value, &name) != nil {
		return CellRef{}, false
	}
	slot, ok := c.cells[name]
	return slot, ok && l.isArray(slot) && l.flow.isTextArray(l.arrayCells[slot.Index])
}
