package forge

import (
	"encoding/json"
	"fmt"
)

func negativeIntegerMagnitude(raw json.RawMessage) (uint64, bool) {
	var magnitude uint64
	ok := len(raw) != 0 && string(raw) != "null" && json.Unmarshal(raw, &magnitude) == nil
	return magnitude, ok
}

func isArgCount(n *aevNode) bool {
	return n.Callee == "argc" && len(n.Args) == 0 && len(n.RefArgs) == 0
}

func (l *aevLower) isTextLen(c *aevCursor, n *aevNode) bool {
	return n.Callee == "len" && len(n.Args) == 1 && len(n.RefArgs) == 0 && l.isTextExpr(c, &n.Args[0])
}

func (l *aevLower) isParseTextI32(c *aevCursor, n *aevNode) bool {
	return n.Callee == "to_int" && len(n.Args) == 1 && len(n.RefArgs) == 0 && l.isTextExpr(c, &n.Args[0])
}

func (l *aevLower) isStringHash(c *aevCursor, n *aevNode) bool {
	return n.Callee == "str_hash" && len(n.Args) == 1 && len(n.RefArgs) == 0 && l.isTextExpr(c, &n.Args[0])
}

func isByteAt(n *aevNode) bool {
	return n.Callee == "byte_at" && len(n.Args) == 2 && len(n.RefArgs) == 0
}

// The checked AST does not annotate every node with its resolved type.
// Enter the i32 lane only for an explicitly supported shape.
func (l *aevLower) isI32Expr(c *aevCursor, n *aevNode, depth int) bool {
	if n == nil || depth > 32 {
		return false
	}
	switch n.Type {
	case "Index":
		return l.indexedSliceType(c, n) == "i32"
	case "MemberAccess":
		_, typ, err := l.structField(c, n)
		return err == nil && typ == "i32"
	case "Variable":
		var name string
		if json.Unmarshal(n.Value, &name) != nil {
			return false
		}
		ref, ok := c.cells[name]
		return ok && l.isI32(ref)
	case "Neg":
		var inner aevNode
		if json.Unmarshal(n.Value, &inner) != nil {
			return false
		}
		if inner.Type == "Number" {
			magnitude, ok := negativeIntegerMagnitude(inner.Value)
			return ok && magnitude <= 1<<31
		}
		return l.isI32Expr(c, &inner, depth+1)
	case "Call":
		_, arrayLength := l.fixedArrayLength(c, n)
		_, sliceLength := l.sliceLengthOperand(c, n)
		return arrayLength || sliceLength || l.isI32Call(n) || l.isTextLen(c, n) || isByteAt(n) || l.isLegacyNumericToInt(c, n) || l.isParseTextI32(c, n) || l.isStringHash(c, n) || isArgCount(n) || isFileI32(n) || (n.Callee == "to_i32" && len(n.Args) == 1 && len(n.RefArgs) == 0)
	case "Add", "Sub", "Mul", "Div", "Mod":
		left := l.isI32Expr(c, n.Left, depth+1)
		right := l.isI32Expr(c, n.Right, depth+1)
		return left && (right || fitsI32Literal(n.Right)) || right && fitsI32Literal(n.Left)
	}
	return false
}

// A default integer literal
// expression uses Aevix's default i32 arithmetic, never the i64 lane.
func defaultIntLiteralTree(n *aevNode, depth int) bool {
	if n == nil || depth > 32 {
		return false
	}
	switch n.Type {
	case "Number":
		return fitsI32Literal(n)
	case "Neg":
		var inner aevNode
		if json.Unmarshal(n.Value, &inner) != nil {
			return false
		}
		if inner.Type == "Number" {
			magnitude, ok := negativeIntegerMagnitude(inner.Value)
			return ok && magnitude <= 1<<31
		}
		return defaultIntLiteralTree(&inner, depth+1)
	case "Add", "Sub", "Mul", "Div", "Mod":
		return defaultIntLiteralTree(n.Left, depth+1) && defaultIntLiteralTree(n.Right, depth+1)
	}
	return false
}

func fitsI32Literal(n *aevNode) bool {
	if n == nil || n.Type != "Number" || len(n.Value) == 0 || string(n.Value) == "null" {
		return false
	}
	var number int32
	return json.Unmarshal(n.Value, &number) == nil
}

// exprI32 leaves a canonical sign-extended word. Widening then narrowing
// addition/subtraction/multiplication preserves exactly the low 32 bits.
// Division and remainder have their own checked width-specific operators.
func (l *aevLower) exprI32(c *aevCursor, n *aevNode, depth int) (int, error) {
	if n == nil || depth > 32 {
		return 0, fmt.Errorf("signed i32 expression exceeds bridge limits")
	}
	if n.Type == "Index" {
		if l.indexedSliceType(c, n) != "i32" {
			return 0, fmt.Errorf("expected a i32 slice element")
		}
		return l.loadIndexed(c, n, depth+1)
	}
	if n.Type == "MemberAccess" {
		ref, typ, err := l.structField(c, n)
		if err != nil || typ != "i32" {
			return 0, fmt.Errorf("expected a signed i32 field")
		}
		return l.memory(c, LoadCell, ref, 0)
	}
	if n.Type == "Variable" {
		var name string
		if json.Unmarshal(n.Value, &name) != nil {
			return 0, fmt.Errorf("invalid signed i32 variable")
		}
		ref, ok := c.cells[name]
		if !ok || !l.isI32(ref) {
			return 0, fmt.Errorf("expected a signed i32 cell")
		}
		return l.memory(c, LoadCell, ref, 0)
	}
	if n.Type == "Neg" {
		var inner aevNode
		if json.Unmarshal(n.Value, &inner) != nil {
			return 0, fmt.Errorf("invalid signed i32 negation")
		}
		if inner.Type == "Number" {
			magnitude, ok := negativeIntegerMagnitude(inner.Value)
			if !ok || magnitude > 1<<31 {
				return 0, fmt.Errorf("negative literal outside i32 range")
			}
			return l.append(c, Inst{Op: Const, Imm: -int64(magnitude)})
		}
		v, err := l.exprI32(c, &inner, depth+1)
		if err != nil {
			return 0, err
		}
		zero, err := l.append(c, Inst{Op: Const})
		if err != nil {
			return 0, err
		}
		neg, err := l.append(c, Inst{Op: Sub, A: zero, B: v})
		if err != nil {
			return 0, err
		}
		return l.append(c, Inst{Op: SignI32, A: neg})
	}
	var value int
	var err error
	if n.Type == "Call" {
		if l.isParseTextI32(c, n) || l.isStringHash(c, n) {
			cell, err := l.textOperand(c, &n.Args[0])
			if err != nil {
				return 0, err
			}
			op := ParseTextI32
			if n.Callee == "str_hash" {
				op = StringHash
			}
			return l.append(c, Inst{Op: op, A: cell})
		}
		if l.isTextLen(c, n) {
			cell, err := l.textOperand(c, &n.Args[0])
			if err != nil {
				return 0, err
			}
			return l.append(c, Inst{Op: LenText, A: cell})
		}
		if isByteAt(n) {
			cell, err := l.textOperand(c, &n.Args[0])
			if err != nil {
				return 0, err
			}
			index, err := l.i32Operand(c, &n.Args[1], depth+1)
			if err != nil {
				return 0, err
			}
			return l.append(c, Inst{Op: ByteAt, A: cell, B: index})
		}
		if isFileI32(n) {
			return l.fileI32(c, n, depth+1)
		}
		if isArgCount(n) {
			if !l.allowPrint {
				return 0, fmt.Errorf("argc requires a standalone Aevix program")
			}
			return l.append(c, Inst{Op: ArgCount})
		}
		if length, ok := l.fixedArrayLength(c, n); ok {
			return l.append(c, Inst{Op: Const, Imm: int64(length)})
		}
		if id, ok := l.sliceLengthOperand(c, n); ok {
			return l.append(c, Inst{Op: LenSlice, Imm: int64(id)})
		}
		if l.isI32Call(n) {
			return l.lowerCall(c, n, depth, true)
		}
		if l.isLegacyNumericToInt(c, n) {
			v, _, err := l.integerCastInput(c, &n.Args[0], depth+1)
			if err != nil {
				return 0, err
			}
			return l.append(c, Inst{Op: SignI32, A: v})
		}
		if n.Callee == "to_i32" && len(n.Args) == 1 && len(n.RefArgs) == 0 {
			if width := l.floatExprWidth(c, &n.Args[0], depth+1); width != 0 {
				return l.floatToInt(c, &n.Args[0], depth+1, width, false)
			}
			v, source, err := l.integerCastInput(c, &n.Args[0], depth+1)
			if err != nil || source == "i32" || source == "u8" {
				return v, err
			}
			if source == "u64" {
				// Reject high unsigned words before interpreting any sign.
				v, err = l.append(c, Inst{Op: CheckU32, A: v})
				if err != nil {
					return 0, err
				}
			}
			return l.append(c, Inst{Op: CheckI32, A: v})
		}
		return 0, fmt.Errorf("unsupported signed i32 call %q", n.Callee)
	} else {
		left, e := l.i32Operand(c, n.Left, depth+1)
		if e != nil {
			return 0, e
		}
		right, e := l.i32Operand(c, n.Right, depth+1)
		if e != nil {
			return 0, e
		}
		op := Add
		if n.Type == "Sub" {
			op = Sub
		} else if n.Type == "Mul" {
			op = Mul
		} else if n.Type == "Div" {
			return l.append(c, Inst{Op: SDiv32, A: left, B: right})
		} else if n.Type == "Mod" {
			return l.append(c, Inst{Op: SRem32, A: left, B: right})
		}
		value, err = l.append(c, Inst{Op: op, A: left, B: right})
	}
	if err != nil {
		return 0, err
	}
	return l.append(c, Inst{Op: SignI32, A: value})
}

func (l *aevLower) isI32(ref CellRef) bool {
	return !ref.Incoming && l.i32Cells&(uint64(1)<<ref.Index) != 0
}

func (l *aevLower) assignedI32(c *aevCursor, data json.RawMessage) (int, error) {
	var n aevNode
	if err := json.Unmarshal(data, &n); err != nil {
		return 0, fmt.Errorf("expected an i32 expression")
	}
	if n.Type == "Number" {
		return l.assignedValue(c, data)
	}
	if !l.isI32Expr(c, &n, 0) {
		return 0, fmt.Errorf("unsupported signed i32 expression")
	}
	return l.exprI32(c, &n, 0)
}

func (l *aevLower) storeNarrow(c *aevCursor, ref CellRef, op string, data json.RawMessage, unsigned bool) error {
	var old int
	var err error
	if op != "=" {
		old, err = l.memory(c, LoadCell, ref, 0)
		if err != nil {
			return err
		}
	}
	value, err := l.narrowAssignmentValue(c, old, op, data, unsigned)
	if err != nil {
		return err
	}
	_, err = l.memory(c, StoreCell, ref, value)
	return err
}

func (l *aevLower) narrowAssignmentValue(c *aevCursor, old int, op string, data json.RawMessage, unsigned bool) (int, error) {
	assign := l.assignedI32
	wrap := SignI32
	if unsigned {
		assign = l.assignedU32
		wrap = ZeroU32
	}
	v, err := assign(c, data)
	if err != nil {
		return 0, err
	}
	if op != "=" {
		arithmetic := Add
		switch op {
		case "+=":
		case "-=":
			arithmetic = Sub
		case "*=":
			arithmetic = Mul
		case "/=":
			arithmetic = SDiv32
			if unsigned {
				arithmetic = UDiv32
			}
		default:
			return 0, fmt.Errorf("unsupported 32-bit assignment %q", op)
		}
		v, err = l.append(c, Inst{Op: arithmetic, A: old, B: v})
		if err != nil {
			return 0, err
		}
		if arithmetic != SDiv32 && arithmetic != UDiv32 {
			v, err = l.append(c, Inst{Op: wrap, A: v})
			if err != nil {
				return 0, err
			}
		}
	}
	return v, nil
}

func (l *aevLower) isI32Call(n *aevNode) bool {
	id, ok := l.symbols[n.Callee]
	return ok && l.decls[id].ReturnType == "i32"
}
