package forge

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func fixedArrayType(typ string) (int, string) {
	element, dim, ok := strings.Cut(typ, "[")
	if element == "int" {
		element = "i32"
	} else if element == "float" {
		element = "f64"
	}
	if !ok || (element != "i64" && element != "i32" && element != "f64") {
		return 0, ""
	}
	dim, ok = strings.CutSuffix(dim, "]")
	if !ok {
		return 0, ""
	}
	n, err := strconv.Atoi(dim)
	if err != nil || n < 1 || n > 64 || strconv.Itoa(n) != dim {
		return 0, ""
	}
	return n, element
}

func (l *aevLower) fixedArrayDeclaration(c *aevCursor, n aevNode) (int, string) {
	if n.VarType != "" {
		return fixedArrayType(n.VarType)
	}
	var value aevNode
	if json.Unmarshal(n.Value, &value) != nil {
		return 0, ""
	}
	if value.Type == "Variable" {
		var name string
		if json.Unmarshal(value.Value, &name) == nil {
			if ref, ok := c.cells[name]; ok && l.isArray(ref) {
				id := l.arrayCells[ref.Index]
				if !l.flow.isTextArray(id) {
					return l.flow.Arrays[id], l.fixedNumericElement(id)
				}
			}
		}
		return 0, ""
	}
	if value.Type != "ArrayLit" || len(value.Elements) == 0 || len(value.Elements) > 64 {
		return 0, ""
	}
	allI32, allF64 := true, true
	for i := range value.Elements {
		element := &value.Elements[i]
		allI32 = allI32 && (fitsI32Literal(element) || l.isI32Expr(c, element, 0))
		allF64 = allF64 && l.floatExprWidth(c, element, 0) == 64
	}
	if allF64 {
		return len(value.Elements), "f64"
	}
	if allI32 {
		return len(value.Elements), "i32"
	}
	return 0, ""
}

func (l *aevLower) fixedNumericElement(id int) string {
	if l.flow.F64Arrays&(1<<id) != 0 {
		return "f64"
	}
	if l.isI32Array(id) {
		return "i32"
	}
	return "i64"
}

func (l *aevLower) f64ArrayName(c *aevCursor, n *aevNode) (int, bool) {
	var name string
	if n == nil || n.Type != "Variable" || json.Unmarshal(n.Value, &name) != nil {
		return 0, false
	}
	ref, ok := c.cells[name]
	if !ok || !l.isArray(ref) {
		return 0, false
	}
	id := l.arrayCells[ref.Index]
	return id, l.flow.F64Arrays&(1<<id) != 0
}

func (l *aevLower) printF64Array(c *aevCursor, id int) error {
	if err := l.printText(c, "["); err != nil {
		return err
	}
	for i := 0; i < l.flow.Arrays[id]; i++ {
		if i != 0 {
			if err := l.printText(c, ", "); err != nil {
				return err
			}
		}
		word, err := l.append(c, Inst{Op: Const, Imm: int64(i)})
		if err != nil {
			return err
		}
		checked, err := l.append(c, Inst{Op: CheckIndex, A: word, Imm: int64(id)})
		if err != nil {
			return err
		}
		value, err := l.append(c, Inst{Op: LoadElement, A: checked, Imm: int64(id)})
		if err != nil {
			return err
		}
		if _, err := l.append(c, Inst{Op: PrintF64, A: value}); err != nil {
			return err
		}
	}
	return l.printText(c, "]")
}

func (l *aevLower) isI32Array(id int) bool { return l.i32Arrays&(1<<id) != 0 }

func (l *aevLower) isArray(ref CellRef) bool {
	_, ok := l.arrayCells[ref.Index]
	return !ref.Incoming && ok
}

// Only resolve a plain local name. Other len operands may have effects
// or dynamically determined lengths and must not enter this constant path.
func (l *aevLower) fixedArrayLength(c *aevCursor, n *aevNode) (int, bool) {
	if n.Type != "Call" || n.Callee != "len" || len(n.Args) != 1 || len(n.RefArgs) != 0 || n.Args[0].Type != "Variable" {
		return 0, false
	}
	var name string
	if json.Unmarshal(n.Args[0].Value, &name) != nil {
		return 0, false
	}
	ref, ok := c.cells[name]
	if !ok || !l.isArray(ref) {
		return 0, false
	}
	return l.flow.Arrays[l.arrayCells[ref.Index]], true
}

func (l *aevLower) declareArray(c *aevCursor, name string, n int, element string, raw json.RawMessage) error {
	if l.flow.Cells >= 64 || l.arrayWords+n > 64 {
		return fmt.Errorf("too many array elements or local bindings")
	}
	id := len(l.flow.Arrays)
	switch element {
	case "i32":
		l.i32Arrays |= 1 << id
	case "f64":
		l.flow.F64Arrays |= 1 << id
	}
	l.flow.Arrays = append(l.flow.Arrays, n)
	l.arrayWords += n
	if err := l.assignArray(c, id, raw); err != nil {
		return err
	}
	if c.cells == nil {
		c.cells = make(map[string]CellRef)
	}
	if l.arrayCells == nil {
		l.arrayCells = make(map[int]int)
	}
	slot := l.flow.Cells
	l.flow.Cells++
	c.cells[name] = CellRef{Index: slot}
	l.arrayCells[slot] = id
	return nil
}

func (l *aevLower) assignArray(c *aevCursor, id int, raw json.RawMessage) error {
	var rhs aevNode
	if json.Unmarshal(raw, &rhs) != nil {
		return fmt.Errorf("invalid fixed integer array value")
	}
	n := l.flow.Arrays[id]
	if l.flow.isTextArray(id) {
		return fmt.Errorf("whole text array assignments are not supported")
	}
	if rhs.Type == "Variable" {
		var name string
		if json.Unmarshal(rhs.Value, &name) != nil {
			return fmt.Errorf("invalid source array binding")
		}
		ref, ok := c.cells[name]
		if !ok || !l.isArray(ref) || l.flow.isTextArray(l.arrayCells[ref.Index]) || l.flow.Arrays[l.arrayCells[ref.Index]] != n || l.fixedNumericElement(l.arrayCells[ref.Index]) != l.fixedNumericElement(id) {
			return fmt.Errorf("fixed array copy needs a local array of the same element type and size")
		}
		_, err := l.append(c, Inst{Op: CopyArray, A: id, B: l.arrayCells[ref.Index]})
		return err
	}
	if rhs.Type != "ArrayLit" || len(rhs.Elements) != n {
		return fmt.Errorf("fixed integer array needs a matching array or full literal")
	}
	// Evaluate every element before writing any destination slot. Literal
	// replacement may read the previous value of the destination array.
	var values [64]int
	for i := range rhs.Elements {
		el := &rhs.Elements[i]
		var err error
		if l.isI32Array(id) {
			values[i], err = l.i32Operand(c, el, 0)
		} else if l.flow.F64Arrays&(1<<id) != 0 {
			values[i], err = l.toFloat(c, el, 0, 64)
		} else if el.Type == "Number" {
			// The declared element type supplies the literal width.
			values[i], err = l.i64Literal(c, el.Value)
		} else {
			values[i], err = l.expr(c, el, 0)
		}
		if err != nil {
			return err
		}
	}
	for i, value := range values[:n] {
		index, err := l.append(c, Inst{Op: Const, Imm: int64(i)})
		if err != nil {
			return err
		}
		checked, err := l.append(c, Inst{Op: CheckIndex, A: index, Imm: int64(id)})
		if err != nil {
			return err
		}
		if _, err := l.append(c, Inst{Op: StoreElement, A: checked, B: value, Imm: int64(id)}); err != nil {
			return err
		}
	}
	return nil
}

func (l *aevLower) arrayIndex(c *aevCursor, node *aevNode, depth int) (checked, id int, load, store Op, err error) {
	if node.Object == nil || node.Index == nil || depth > 32 {
		err = fmt.Errorf("indexing requires a supported local array or slice")
		return
	}
	check := CheckIndex
	load, store = LoadElement, StoreElement
	if slice, ok := l.localSlice(c, node.Object); ok {
		id, check, load, store = slice, CheckSliceIndex, LoadSliceElement, StoreSliceElement
		if l.flow.isTextSlice(id) {
			load, store = LoadTextSliceElement, StoreTextSliceElement
		}
	} else {
		var name string
		if node.Object.Type != "Variable" || json.Unmarshal(node.Object.Value, &name) != nil {
			err = fmt.Errorf("indexing requires a supported local array or slice")
			return
		}
		ref, ok := c.cells[name]
		if !ok || !l.isArray(ref) {
			err = fmt.Errorf("indexing requires a supported local array or slice")
			return
		}
		id = l.arrayCells[ref.Index]
		if l.flow.isTextArray(id) {
			load, store = LoadTextElement, StoreTextElement
		}
	}
	var index int
	if node.Index.Type == "Number" {
		index, err = l.defaultIntegerLiteral(c, node.Index.Value)
	} else if l.isI32Expr(c, node.Index, depth) {
		index, err = l.exprI32(c, node.Index, depth)
	} else if l.isU32Expr(c, node.Index, depth) {
		// Native bounds checks use the same 32-bit lane, even for u32.
		// On failure its low 32 bits are formatted as a signed index.
		index, err = l.exprU32(c, node.Index, depth)
	} else {
		err = fmt.Errorf("array index requires i32, u32 or a default integer literal")
	}
	if err != nil {
		return
	}
	checked, err = l.append(c, Inst{Op: check, A: index, Imm: int64(id)})
	return
}

func (l *aevLower) loadIndexed(c *aevCursor, node *aevNode, depth int) (int, error) {
	index, id, load, _, err := l.arrayIndex(c, node, depth)
	if err != nil {
		return 0, err
	}
	if load == LoadTextElement || load == LoadTextSliceElement {
		return 0, fmt.Errorf("text array element requires a string context")
	}
	return l.append(c, Inst{Op: load, A: index, Imm: int64(id)})
}

func (l *aevLower) assignElement(c *aevCursor, node *aevNode, op string, raw json.RawMessage) error {
	var arithmetic Op
	switch op {
	case "=":
	case "+=":
		arithmetic = Add
	case "-=":
		arithmetic = Sub
	case "*=":
		arithmetic = Mul
	case "/=":
		arithmetic = SDiv
	default:
		return fmt.Errorf("unsupported array element assignment %q", op)
	}
	checked, id, load, store, err := l.arrayIndex(c, node, 0)
	if err != nil {
		return err
	}
	if store == StoreTextElement || store == StoreTextSliceElement {
		if store == StoreTextSliceElement && !l.flow.canWriteTextSlice(id) {
			return fmt.Errorf("borrowed string slices are read-only")
		}
		if op != "=" {
			return fmt.Errorf("text array elements currently support only plain assignment")
		}
		var rhs aevNode
		if json.Unmarshal(raw, &rhs) != nil {
			return fmt.Errorf("expected a string value")
		}
		text, err := l.textOperand(c, &rhs)
		if err != nil {
			return err
		}
		_, err = l.append(c, Inst{Op: store, A: checked, B: text, Imm: int64(id)})
		return err
	}
	if l.indexedSliceType(c, node) == "f64" {
		var old int
		if op != "=" {
			old, err = l.append(c, Inst{Op: load, A: checked, Imm: int64(id)})
			if err != nil {
				return err
			}
		}
		var rhs aevNode
		if json.Unmarshal(raw, &rhs) != nil {
			return fmt.Errorf("invalid floating array element")
		}
		value, err := l.toFloat(c, &rhs, 0, 64)
		if err != nil {
			return err
		}
		if op != "=" {
			binary := map[Op]Op{Add: AddF64, Sub: SubF64, Mul: MulF64, SDiv: DivF64}[arithmetic]
			value, err = l.append(c, Inst{Op: binary, A: old, B: value})
			if err != nil {
				return err
			}
		}
		_, err = l.append(c, Inst{Op: store, A: checked, B: value, Imm: int64(id)})
		return err
	}
	if l.indexedSliceType(c, node) == "bool" {
		var rhs aevNode
		if op != "=" || json.Unmarshal(raw, &rhs) != nil {
			return fmt.Errorf("boolean slice elements require a plain boolean assignment")
		}
		value, err := l.boolArgument(c, &rhs, 0)
		if err != nil {
			return err
		}
		_, err = l.append(c, Inst{Op: store, A: checked, B: value, Imm: int64(id)})
		return err
	}
	if l.indexedSliceType(c, node) == "u8" {
		var rhs aevNode
		if op != "=" || json.Unmarshal(raw, &rhs) != nil {
			return fmt.Errorf("u8 slice elements currently support only plain assignment")
		}
		value, err := l.byteOperand(c, &rhs, 0)
		if err != nil {
			return err
		}
		_, err = l.append(c, Inst{Op: store, A: checked, B: value, Imm: int64(id)})
		return err
	}
	// The bounds check and compound target read precede RHS effects.
	var old int
	if op != "=" {
		old, err = l.append(c, Inst{Op: load, A: checked, Imm: int64(id)})
		if err != nil {
			return err
		}
	}
	if typ := l.indexedSliceType(c, node); typ == "i32" || typ == "u32" {
		value, err := l.narrowAssignmentValue(c, old, op, raw, typ == "u32")
		if err != nil {
			return err
		}
		_, err = l.append(c, Inst{Op: store, A: checked, B: value, Imm: int64(id)})
		return err
	}
	var rhs aevNode
	if json.Unmarshal(raw, &rhs) != nil {
		return fmt.Errorf("invalid array element value")
	}
	value, err := l.expr(c, &rhs, 0)
	if err != nil {
		return err
	}
	if op != "=" {
		value, err = l.append(c, Inst{Op: arithmetic, A: old, B: value})
		if err != nil {
			return err
		}
	}
	_, err = l.append(c, Inst{Op: store, A: checked, B: value, Imm: int64(id)})
	return err
}

// Converting a fixed array at a slice parameter copies the value to arena
// storage. The callee may mutate that copy without changing the array.
func (l *aevLower) fixedArraySliceArgument(c *aevCursor, arg *aevNode, want string) (int, bool, error) {
	var name string
	if arg.Type != "Variable" || json.Unmarshal(arg.Value, &name) != nil {
		return 0, false, nil
	}
	ref, ok := c.cells[name]
	if !ok || !l.isArray(ref) {
		return 0, false, nil
	}
	array := l.arrayCells[ref.Index]
	if l.flow.isTextArray(array) || l.fixedNumericElement(array) != want {
		return 0, false, nil
	}
	count := l.flow.Arrays[array]
	n := &aevNode{Type: "Number", Value: json.RawMessage(strconv.Itoa(count))}
	slice, err := l.allocateSlice(c, want, n, 0)
	if err != nil {
		return 0, false, err
	}
	_, err = l.append(c, Inst{Op: CopyFixedToSlice, A: array, Imm: int64(slice)})
	return slice, err == nil, err
}
