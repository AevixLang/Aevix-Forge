package forge

import (
	"encoding/json"
	"fmt"
)

func emptySliceLiteral(n aevNode) string {
	var v aevNode
	if json.Unmarshal(n.Value, &v) != nil || v.Type != "ArrayLit" || len(v.Elements) != 0 {
		return ""
	}
	return aevSliceParamType(n.VarType)
}

func (l *aevLower) declareEmptySlice(c *aevCursor, name, element string) error {
	if len(c.scopes) != 0 {
		return fmt.Errorf("empty slice binding inside an epoch is not yet supported")
	}
	id, err := l.reserveSliceResult(c, element)
	if err != nil {
		return err
	}
	if _, err := l.append(c, Inst{Op: InitEmptySlice, Imm: int64(id)}); err != nil {
		return err
	}
	return l.bindLocalSlice(c, name, id)
}

func sliceAllocation(n aevNode) (*aevNode, string, bool) {
	var v aevNode
	if json.Unmarshal(n.Value, &v) != nil || v.Type != "New" || v.Size == nil {
		return nil, "", false
	}
	typ, declared := v.Base, n.VarType
	if typ == "int" {
		typ = "i32"
	}
	if declared == "int[]" {
		declared = "i32[]"
	}
	if (typ != "i64" && typ != "i32" && typ != "u32" && typ != "u8" && typ != "bool" && typ != "string") || (declared != "" && declared != typ+"[]") {
		return nil, "", false
	}
	return v.Size, typ, true
}

func aevSliceParamType(typ string) string {
	switch typ {
	case "i64[]":
		return "i64"
	case "i32[]", "int[]":
		return "i32"
	case "u32[]":
		return "u32"
	case "u8[]":
		return "u8"
	case "bool[]":
		return "bool"
	case "string[]":
		return "string"
	}
	return ""
}

func aevSliceElementKind(element string) uint8 {
	switch element {
	case "i64":
		return sliceI64
	case "i32":
		return sliceI32
	case "u32":
		return sliceU32
	case "u8":
		return sliceU8
	case "bool":
		return sliceBool
	case "string":
		return sliceString
	default:
		return 0
	}
}

func (l *aevLower) addBorrowedSlice(pos int, typ string) (int, error) {
	if l.flow.Slices >= 8 {
		return 0, fmt.Errorf("too many incoming slice descriptors")
	}
	id := l.flow.Slices
	l.flow.Slices++
	if typ == "string" {
		l.flow.SliceText |= 1 << id
	} else if typ == "bool" {
		l.flow.SliceBool |= 1 << id
	} else if typ == "u8" {
		l.flow.SliceByte |= 1 << id
	} else if typ != "i64" {
		l.flow.SliceNarrow |= 1 << id
		if typ == "u32" {
			l.flow.SliceUnsigned |= 1 << id
		}
	}
	if l.flow.SliceParams == nil {
		l.flow.SliceParams = make(map[int]int)
	}
	l.flow.SliceParams[pos] = id
	return id, nil
}

func (l *aevLower) bindBorrowedSlice(c *aevCursor, pos int, name, typ string) error {
	id, err := l.addBorrowedSlice(pos, typ)
	if err != nil {
		return err
	}
	return l.bindLocalSlice(c, name, id)
}

func (l *aevLower) sliceType(id int) string {
	if l.flow.sliceKind(id) == sliceBool {
		return "bool"
	}
	if l.flow.SliceByte&(1<<id) != 0 {
		return "u8"
	}
	if l.flow.isTextSlice(id) {
		return "string"
	}
	if l.flow.SliceUnsigned&(1<<id) != 0 {
		return "u32"
	}
	if l.flow.SliceNarrow&(1<<id) != 0 {
		return "i32"
	}
	return "i64"
}

func (l *aevLower) localSlice(c *aevCursor, n *aevNode) (int, bool) {
	if n != nil && n.Type == "MemberAccess" {
		base, layout, offset, ok := l.flattenedField(c, n)
		if !ok || aevSliceParamType(layout.types[offset]) == "" {
			return 0, false
		}
		id, ok := l.structSliceFields[[2]int{base.Index, offset}]
		return id, ok
	}
	if n == nil || n.Type != "Variable" {
		return 0, false
	}
	var name string
	if json.Unmarshal(n.Value, &name) != nil {
		return 0, false
	}
	ref, ok := c.cells[name]
	if !ok || !l.isSlice(ref) {
		return 0, false
	}
	return l.sliceCells[ref.Index], true
}

func (l *aevLower) indexedSliceType(c *aevCursor, n *aevNode) string {
	if id, ok := l.localSlice(c, n.Object); ok {
		return l.sliceType(id)
	}
	if n.Object != nil && n.Object.Type == "Variable" {
		var name string
		if json.Unmarshal(n.Object.Value, &name) == nil {
			if ref, found := c.cells[name]; found && l.isArray(ref) {
				id := l.arrayCells[ref.Index]
				if !l.flow.isTextArray(id) {
					return l.fixedNumericElement(id)
				}
			}
		}
	}
	return ""
}

func (l *aevLower) sliceAlias(c *aevCursor, n aevNode) (int, bool) {
	var value aevNode
	if json.Unmarshal(n.Value, &value) != nil {
		return 0, false
	}
	id, ok := l.localSlice(c, &value)
	if !ok {
		return 0, false
	}
	declared := n.VarType
	if declared == "int[]" {
		declared = "i32[]"
	}
	return id, declared == "" || declared == l.sliceType(id)+"[]"
}

func (l *aevLower) isSlice(ref CellRef) bool {
	_, ok := l.sliceCells[ref.Index]
	return !ref.Incoming && ok
}

func (l *aevLower) sliceLengthOperand(c *aevCursor, n *aevNode) (int, bool) {
	if n.Type != "Call" || n.Callee != "len" || len(n.Args) != 1 || len(n.RefArgs) != 0 {
		return 0, false
	}
	return l.localSlice(c, &n.Args[0])
}

// Match the reference distinction between a directly invalid constant
// (compile error) and an invalid value obtained at runtime (trap).
func sliceLiteralLength(size *aevNode, bytes int) (int64, bool, error) {
	node := size
	negative := size.Type == "Neg"
	var operand aevNode
	if negative {
		if json.Unmarshal(size.Value, &operand) != nil {
			return 0, false, nil
		}
		node = &operand
	}
	if node.Type != "Number" {
		return 0, false, nil
	}
	var unsigned uint64
	if len(node.Value) == 0 || string(node.Value) == "null" || json.Unmarshal(node.Value, &unsigned) != nil {
		return 0, true, fmt.Errorf("invalid integer literal for array size")
	}
	if negative || unsigned == 0 {
		return 0, true, fmt.Errorf("new requires an explicit positive array size, e.g. new int[16]")
	}
	if unsigned > uint64(maxSliceLength(bytes)) {
		return 0, true, fmt.Errorf("array size exceeds the allocation limit")
	}
	return int64(unsigned), true, nil
}

func (l *aevLower) declareSlice(c *aevCursor, name, typ string, size *aevNode, depth int) error {
	id, err := l.allocateSlice(c, typ, size, depth)
	if err != nil {
		return err
	}
	return l.bindLocalSlice(c, name, id)
}

func (l *aevLower) allocateSlice(c *aevCursor, typ string, size *aevNode, depth int) (int, error) {
	owner := 0
	if len(c.frames) > 0 {
		owner = c.frames[len(c.frames)-1].epoch
	}
	nestedByteScratch := typ == "u8" && depth != 0 && owner == 0
	if (depth != 0 && owner == 0 && !nestedByteScratch) || l.flow.Slices >= 8 || l.flow.Cells >= 64 {
		return 0, fmt.Errorf("slice allocation requires root or a direct epoch scope and an available descriptor")
	}
	bytes := 8
	if typ == "string" {
		bytes = 16
	} else if typ == "u8" || typ == "bool" {
		bytes = 1
	} else if typ != "i64" {
		bytes = 4
	}
	literal, constant, err := sliceLiteralLength(size, bytes)
	if err != nil {
		return 0, err
	}
	var length int
	switch {
	case constant:
		length, err = l.append(c, Inst{Op: Const, Imm: literal})
	case l.isI32Expr(c, size, 0):
		length, err = l.exprI32(c, size, 0)
	case l.isU32Expr(c, size, 0):
		length, err = l.exprU32(c, size, 0)
	default:
		// The checked source and i64 path rule out floats, logical values
		// and addresses. Keep all 64 bits until the runtime allocation check.
		length, err = l.expr(c, size, 0)
	}
	if err != nil {
		return 0, err
	}
	id := l.flow.Slices
	l.flow.Slices++
	if typ == "string" {
		l.flow.SliceText |= 1 << id
	} else if typ == "bool" {
		l.flow.SliceBool |= 1 << id
	} else if typ == "u8" {
		l.flow.SliceByte |= 1 << id
	} else if typ != "i64" {
		l.flow.SliceNarrow |= 1 << id
		if typ == "u32" {
			l.flow.SliceUnsigned |= 1 << id
		}
	}
	if owner != 0 {
		if l.flow.SliceOwners == nil {
			l.flow.SliceOwners = make(map[int]int)
		}
		l.flow.SliceOwners[id] = owner
	}
	if nestedByteScratch {
		l.flow.SliceScratch |= 1 << id
	}
	if _, err := l.append(c, Inst{Op: AllocSlice, A: length, Imm: int64(id)}); err != nil {
		return 0, err
	}
	return id, nil
}

// Binding a second name does not allocate or copy data. Both local names
// identify the same immutable descriptor and have the same IR owner.
func (l *aevLower) bindLocalSlice(c *aevCursor, name string, id int) error {
	if l.flow.Cells >= 64 {
		return fmt.Errorf("too many local slice bindings")
	}
	slot := l.flow.Cells
	l.flow.Cells++
	if c.cells == nil {
		c.cells = make(map[string]CellRef)
	}
	if l.sliceCells == nil {
		l.sliceCells = make(map[int]int)
	}
	l.sliceCells[slot] = id
	c.cells[name] = CellRef{Index: slot}
	return nil
}
