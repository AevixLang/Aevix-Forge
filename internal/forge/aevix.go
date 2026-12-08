package forge

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"
)

type aevNode struct {
	Callee                 string
	Args                   []aevNode
	RefArgs                []int `json:"explicit_ref_args"`
	Type                   string
	Name                   json.RawMessage
	VarType                string `json:"var_type"`
	ReturnType             string `json:"return_type"`
	IsRef                  bool   `json:"is_ref"`
	Op                     string
	Value                  json.RawMessage
	Left, Right, Condition *aevNode
	Object, Index          *aevNode
	Scrutinee              *aevNode
	Iterable               *aevNode
	LoopVar                string `json:"var"`
	Cases                  []aevMatchCase
	DefaultBody            json.RawMessage `json:"default_body"`
	Elements               []aevNode
	Variants               []string
	Fields                 []aevNode
	FieldNames             []string `json:"field_names"`
	Member                 string
	Base                   string
	Size                   *aevNode
	Init, Step             *aevNode
	Deferred               *aevNode `json:"call"`
	Params, Body           []aevNode
	ThenBody               []aevNode `json:"then_body"`
	ElseBody               []aevNode `json:"else_body"`
}

// LowerCheckedAevix decodes the schema-7 output after the native checker
// has accepted the exact source snapshot. It recognizes a bounded subset.
func LowerCheckedAevix(data []byte, name string) (Module, error) {
	return lowerCheckedAevix(data, name, false, AevixLowerOptions{})
}

// LowerCheckedAevixProgram lowers top-level scalar statements to native main.
func LowerCheckedAevixProgram(data []byte) (Module, error) {
	return LowerCheckedAevixProgramWithOptions(data, AevixLowerOptions{})
}

// MaxCheckedAevixBytes bounds the merged native AST, not the original
// source snapshot or the function/instruction budgets. Node metadata and
// imported declarations are substantially larger than their source bytes.
const MaxCheckedAevixBytes = 1 << 20

// AevixLowerOptions controls optional checked-source transformations.
type AevixLowerOptions struct {
	NativeSignatures        map[string]NativeSignature
	EnableBoolRanges        bool
	DisableByteOrdinalMatch bool
	DisableByteEquality     bool
}

func LowerCheckedAevixProgramWithOptions(data []byte, opts AevixLowerOptions) (Module, error) {
	return lowerCheckedAevix(data, "", true, opts)
}

func lowerCheckedAevix(data []byte, name string, program bool, opts AevixLowerOptions) (Module, error) {
	if len(data) > MaxCheckedAevixBytes {
		return Module{}, fmt.Errorf("checked AST exceeds %d bytes", MaxCheckedAevixBytes)
	}
	if !utf8.Valid(data) {
		return Module{}, fmt.Errorf("checked AST is not valid UTF-8")
	}
	var ast struct {
		Type          string
		SchemaVersion int
		Body          []json.RawMessage
	}
	if err := json.Unmarshal(data, &ast); err != nil {
		return Module{}, fmt.Errorf("read checked AST: %w", err)
	}
	if ast.SchemaVersion != 7 || ast.Type != "Program" || len(ast.Body) < 1 || len(ast.Body) > 256 {
		return Module{}, fmt.Errorf("unsupported Aevix module: expected nonempty schema 7 module within size limits")
	}
	cellMode := false
	symbols := make(map[string]int, len(ast.Body))
	var decls, body []aevNode
	structs := make(map[string]structLayout)
	enums := make(map[string][]string)
	typedBody := make([]aevNode, len(ast.Body))
	for i, raw := range ast.Body {
		var fn aevNode
		if err := json.Unmarshal(raw, &fn); err != nil {
			return Module{}, fmt.Errorf("read checked declaration: %w", err)
		}
		typedBody[i] = fn
	}
	live, err := reachableAevixDeclarations(ast.Body, typedBody, program)
	if err != nil {
		return Module{}, err
	}
	structDecls := make(map[string]aevNode)
	for _, fn := range typedBody {
		if fn.Type == "StructDecl" {
			structDecls[fn.name()] = fn
		}
	}
	resolving := make(map[string]bool)
	for _, fn := range typedBody {
		if fn.Type == "EnumDecl" {
			if err := addEnum(enums, fn); err != nil {
				return Module{}, err
			}
			continue
		}
		if fn.Type == "StructDecl" {
			if program && !live["structure:"+fn.name()] {
				continue
			}
			if _, err := lowerStructLayout(fn.name(), structDecls, structs, resolving); err != nil {
				return Module{}, err
			}
			continue
		}
	}
	for _, fn := range typedBody {
		if fn.Type == "EnumDecl" || fn.Type == "StructDecl" {
			continue
		}
		if program && fn.Type == "FuncDecl" && !live["function:"+fn.name()] {
			continue
		}
		if program && fn.Type != "FuncDecl" {
			body = append(body, fn)
			continue
		}
		// The native checker treats int and i32 as aliases. Normalize only
		// scalar declarations; typed array and reference rules stay unchanged.
		if fn.ReturnType == "int" {
			fn.ReturnType = "i32"
		}
		for i := range fn.Params {
			if fn.Params[i].VarType == "int" && !fn.Params[i].IsRef {
				fn.Params[i].VarType = "i32"
			}
		}
		i := len(decls)
		decls = append(decls, fn)
		id := fn.name()
		_, duplicate := symbols[id]
		layout, record := structs[fn.ReturnType]
		record = program && record && layout.scalarWords() <= maxPrivateRecordWords
		if record || (program && (fn.ReturnType == "string" || fn.ReturnType == "string[]")) {
			cellMode = true
		}
		if duplicate || fn.Type != "FuncDecl" || id == "" || (fn.ReturnType != "i64" && fn.ReturnType != "i32" && fn.ReturnType != "u32" && fn.ReturnType != "u64" && fn.ReturnType != "bool" && aevFloatWidth(fn.ReturnType) == 0 && !fn.isVoid() && !record && !(program && (fn.ReturnType == "string" || fn.ReturnType == "string[]"))) || len(fn.Params) > 8 || len(fn.Body) == 0 {
			return Module{}, fmt.Errorf("unsupported Aevix function shape: %q returns %q with %d parameters", id, fn.ReturnType, len(fn.Params))
		}
		symbols[id] = i
		for _, p := range fn.Params {
			cellMode = cellMode || p.IsRef
		}
	}
	native, err := appendNativeDeclarations(opts.NativeSignatures, program, &decls, symbols, structs, enums)
	if err != nil {
		return Module{}, err
	}
	if program && len(body) == 0 {
		return Module{}, fmt.Errorf("empty program entry")
	}
	count := len(decls)
	if program {
		count++
	}
	if count > maxModuleFunctions {
		return Module{}, fmt.Errorf("module has %d functions; limit is %d", count, maxModuleFunctions)
	}
	entry, ok := symbols[name]
	if program {
		entry = len(decls)
		decls = append(decls, aevNode{Name: json.RawMessage(`"program"`), Body: body})
	} else if !ok {
		return Module{}, fmt.Errorf("entry function %q not found", name)
	}
	if decls[entry].ReturnType == "bool" || decls[entry].ReturnType == "i32" || decls[entry].ReturnType == "u32" || decls[entry].ReturnType == "u64" || aevFloatWidth(decls[entry].ReturnType) != 0 {
		return Module{}, fmt.Errorf("unsupported Aevix result: exported entry uses i64 ABI")
	}
	for _, p := range decls[entry].Params {
		if p.IsRef || p.VarType != "i64" {
			return Module{}, fmt.Errorf("unsupported Aevix parameter: exported entry must take by-value i64")
		}
	}
	m := Module{Entry: entry, Functions: make([]Flow, len(decls)), Program: program, Native: native}
	for i, fn := range decls {
		if spec, ok := native[i]; ok {
			m.Functions[i] = nativeThunkFlow(spec.Signature)
			continue
		}
		flow, err := lowerAevixFunction(fn, symbols, decls, structs, enums, cellMode, program && i == entry, program, opts)
		if err != nil {
			return Module{}, fmt.Errorf("%s: %w", fn.name(), err)
		}
		m.Functions[i] = flow
	}
	return m, m.Verify()
}

func (n aevNode) name() string {
	var id string
	if json.Unmarshal(n.Name, &id) != nil {
		return ""
	}
	return id
}

func (n aevNode) isVoid() bool { return n.ReturnType == "" || n.ReturnType == "void" }

type capturedCall struct {
	callee int
	slots  []CellRef
}
type cleanupFrame struct {
	epoch int
	calls []capturedCall
}

type aevLower struct {
	i32Arrays         uint64
	options           AevixLowerOptions
	textScratchActive bool
	textScratchOwner  int
	textScratchNext   int
	textScratch       [17][]int
	textDepth         int
	structTextFields  map[int]int
	structSliceFields map[[2]int]int // local record base and declared field to string slice descriptor
	u32Cells          uint64
	u64Cells          uint64
	arrayCells        map[int]int // lexical cell ID to array ID; never used as scalar storage
	arrayWords        int
	sliceCells        map[int]int
	structs           map[string]structLayout
	enums             map[string][]string
	enumCells         map[int]string
	recordResult      string
	recordBase        int
	recordArgs        int
	structScratch     []CellRef          // private per-function staging slots for replacement literals
	structRefFields   map[[2]int]CellRef // record base and declared field to incoming scalar address
	structCells       map[int]string     // lexical base cell ID to nominal structure name
	i32Cells          uint64
	flow              Flow
	symbols           map[string]int
	decls             []aevNode
	cellMode          bool
	boolCells         uint64
	textResults       []string
	textChoices       map[int]int
	boolResult        bool
	boolReturn        CellRef
	program           bool
	allowPrint        bool
}
type aevCursor struct {
	block  int
	names  []string
	values map[string]int
	cells  map[string]CellRef
	scopes []int
	frames []cleanupFrame
}
type aevLoop struct {
	header, exit     int
	names, exitNames []string
	step             *aevNode
	stepBlock        *aevCursor
	cells            map[string]CellRef
	scopes           []int
	frames           []cleanupFrame
}

func (l *aevLower) continueLoop(c *aevCursor, loop *aevLoop) error {
	target := loop.header
	if loop.step != nil {
		if loop.stepBlock == nil {
			next, err := l.newBlock(loop.names, loop.cells, loop.scopes, loop.frames)
			if err != nil {
				return err
			}
			loop.stepBlock = next
		}
		target = loop.stepBlock.block
	}
	l.jump(c, target, loop.names)
	return nil
}

func lowerAevixFunction(fn aevNode, symbols map[string]int, decls []aevNode, structs map[string]structLayout, enums map[string][]string, cellMode, program, allowPrint bool, opts AevixLowerOptions) (Flow, error) {
	names := make([]string, 0, len(fn.Params))
	seen := make(map[string]bool, len(fn.Params))
	var positions [8]int
	for i, p := range fn.Params {
		id := p.name()
		isSlice := aevSliceParamType(p.VarType) != ""
		isText := allowPrint && p.VarType == "string"
		isBool := p.VarType == "bool"
		record, hasRecord := structs[p.VarType]
		isRecord := hasRecord && allowPrint
		isReference := p.IsRef && p.VarType != "i64" && !isRecord
		positions[i] = len(names)
		if p.Type != "Param" || id == "" || (p.VarType != "i64" && (isReference ||
			(p.VarType != "i32" && p.VarType != "u32" && p.VarType != "u64" && !isSlice && !isText && !isRecord && !isBool && aevFloatWidth(p.VarType) == 0))) || seen[id] {
			return Flow{}, fmt.Errorf("unsupported Aevix parameter: expected scalar, ref i64, borrowed string/slice or a supported record")
		}
		seen[id] = true
		if isRecord {
			cellMode = true
			for field := range record.order {
				names = append(names, fmt.Sprintf("#argument%d.%d", i, field))
			}
			continue
		}
		cellMode = cellMode || isSlice || isText || isBool || p.VarType == "i32" || p.VarType == "u32" || p.VarType == "u64" || aevFloatWidth(p.VarType) != 0
		names = append(names, id)
	}
	argumentWords := len(names)
	layout, returnsRecord := structs[fn.ReturnType]
	resultWords := layout.scalarWords()
	resultLanes, packedWords := privateRecordOutputLayout(argumentWords, resultWords)
	if returnsRecord {
		if program || !allowPrint || resultWords > maxPrivateRecordWords {
			return Flow{}, fmt.Errorf("record result requires a supported private program function")
		}
		for i := 0; i < resultLanes; i++ {
			names = append(names, fmt.Sprintf("#return%d", i))
		}
		cellMode = true
	}
	if len(names) > 8 {
		return Flow{}, fmt.Errorf("private ABI has %d logical arguments after lowering aggregates; limit is 8", len(names))
	}
	l := aevLower{options: opts, symbols: symbols, decls: decls, structs: structs, enums: enums, cellMode: cellMode, program: program, allowPrint: allowPrint}
	l.flow.Void = !program && (fn.isVoid() || (resultWords != 0 && !layout.hasSlice && layout.textField == 0))
	l.boolResult = fn.ReturnType == "bool"
	if fn.ReturnType == "string[]" {
		l.flow.SliceResult = sliceString
	}
	for i, field := range layout.sliceIndices {
		kind := aevSliceElementKind(aevSliceParamType(layout.types[field]))
		if i == 0 {
			l.flow.SliceResult = kind
		} else if i == 1 {
			l.flow.SliceResult2 = kind
		} else if i == 2 {
			l.flow.SliceResult3 = kind
		} else {
			l.flow.SliceResult4 = kind
		}
	}
	if fn.ReturnType == "string" {
		l.textResults, _ = literalResults(fn.Body, 0)
		l.flow.TextResult = l.textResults == nil
	}
	if returnsRecord {
		l.flow.TextResult = layout.textField != 0
		l.recordResult = fn.ReturnType
		l.recordArgs = argumentWords
		l.flow.PackedRecordWords = packedWords
		l.flow.RefMask = uint8(((1 << resultLanes) - 1) << l.recordArgs)
	}
	l.flow.I32Result = fn.ReturnType == "i32"
	l.flow.U32Result = fn.ReturnType == "u32"
	l.flow.U64Result = fn.ReturnType == "u64"
	l.flow.FloatResult = aevFloatWidth(fn.ReturnType)
	if program {
		l.flow.Texts = []string{""}
	}
	entry, err := l.newBlock(names, nil, nil, nil)
	if err != nil {
		return Flow{}, err
	}
	if cellMode {
		for index, param := range fn.Params {
			i, name := positions[index], param.name()
			if record, ok := structs[param.VarType]; ok {
				if err := l.bindRecordArgument(entry, i, name, param.VarType, record, param.IsRef); err != nil {
					return Flow{}, err
				}
				continue
			}
			if param.IsRef {
				l.flow.RefMask |= 1 << i
				entry.cells[name] = CellRef{Index: i, Incoming: true}
			} else if typ := aevSliceParamType(param.VarType); typ != "" {
				if err := l.bindBorrowedSlice(entry, i, name, typ); err != nil {
					return Flow{}, err
				}
			} else if param.VarType == "string" {
				slot, err := l.newTextCell(entry)
				if err != nil {
					return Flow{}, err
				}
				if l.flow.TextParams == nil {
					l.flow.TextParams = make(map[int]int)
				}
				l.flow.TextParams[i] = slot
				entry.cells[name] = CellRef{Index: slot}
			} else if width := aevFloatWidth(param.VarType); width != 0 {
				if l.flow.Cells >= 64 {
					return Flow{}, fmt.Errorf("no slot for incoming float")
				}
				ref := l.allocFloatCell(width)
				entry.cells[name] = ref
				if width == 32 {
					l.flow.F32Args |= 1 << i
				} else {
					l.flow.F64Args |= 1 << i
				}
				if _, err := l.append(entry, Inst{Op: floatingOp(StoreF64, width), A: ref.Index, B: i}); err != nil {
					return Flow{}, err
				}
			} else {
				if err := l.bindCell(entry, name, i); err != nil {
					return Flow{}, err
				}
				if param.VarType == "i32" {
					l.flow.I32Args |= 1 << i
					l.i32Cells |= uint64(1) << entry.cells[name].Index
				} else if param.VarType == "u32" {
					l.flow.U32Args |= 1 << i
					l.u32Cells |= uint64(1) << entry.cells[name].Index
				} else if param.VarType == "u64" {
					l.flow.U64Args |= 1 << i
					l.u64Cells |= uint64(1) << entry.cells[name].Index
				} else if param.VarType == "bool" {
					l.boolCells |= uint64(1) << entry.cells[name].Index
				}
			}
		}
		entry.names = nil
		clear(entry.values)
	}
	if returnsRecord {
		staging := max(1, resultWords)
		if l.flow.Cells+staging > 64 {
			return Flow{}, fmt.Errorf("no slots for record result staging")
		}
		l.recordBase = l.flow.Cells
		l.flow.Cells += staging
	}
	if l.boolResult {
		if l.flow.Cells >= 64 {
			return Flow{}, fmt.Errorf("no slot to stage boolean result")
		}
		l.boolReturn = CellRef{Index: l.flow.Cells}
		l.flow.Cells++
	}
	end, err := l.lexical(entry, fn.Body, nil, 0, 0)
	if err != nil {
		return Flow{}, err
	}
	if end != nil {
		if l.recordResult != "" || l.flow.TextResult {
			return Flow{}, fmt.Errorf("private aggregate or string function has a path without a result")
		}
		if l.flow.Void {
			l.flow.Blocks[end.block].End = Term{Op: Ret, Value: -1}
			return l.flow, nil
		}
		if !program {
			return Flow{}, fmt.Errorf("unsupported function: an exit lacks a return")
		}
		v, err := l.append(end, Inst{Op: Const})
		if err != nil {
			return Flow{}, err
		}
		l.flow.Blocks[end.block].End = Term{Op: Ret, Value: v}
	}
	return l.flow, nil
}

func (l *aevLower) newBlock(names []string, cells map[string]CellRef, scopes []int, frames []cleanupFrame) (*aevCursor, error) {
	if len(l.flow.Blocks) >= maxNativeBlocks {
		return nil, fmt.Errorf("Aevix function exceeds %d control-flow blocks", maxNativeBlocks)
	}
	if len(names) > 8 {
		return nil, fmt.Errorf("Aevix block has %d live incoming bindings; limit is 8", len(names))
	}
	c := &aevCursor{block: len(l.flow.Blocks), names: append([]string(nil), names...), values: make(map[string]int, len(names)), scopes: slices.Clone(scopes), frames: slices.Clone(frames)}
	if l.cellMode || len(cells) > 0 {
		c.cells = maps.Clone(cells)
		if c.cells == nil {
			c.cells = make(map[string]CellRef)
		}
	}
	for i, n := range names {
		c.values[n] = i
	}
	l.flow.Blocks = append(l.flow.Blocks, Block{Params: len(names)})
	return c, nil
}

func (l *aevLower) append(c *aevCursor, v Inst) (int, error) {
	b := &l.flow.Blocks[c.block]
	id := b.Params + len(b.Values)
	if id >= 256 {
		return 0, fmt.Errorf("Aevix block value limit reached")
	}
	b.Values = append(b.Values, v)
	return id, nil
}

func (l *aevLower) memory(c *aevCursor, op Op, ref CellRef, a int) (int, error) {
	id, err := l.append(c, Inst{Op: op, A: a})
	if err != nil {
		return 0, err
	}
	b := &l.flow.Blocks[c.block]
	if b.Memory == nil {
		b.Memory = make(map[int]CellRef)
	}
	b.Memory[id-b.Params] = ref
	return id, nil
}

func (l *aevLower) bindCell(c *aevCursor, name string, v int) error {
	if l.flow.Cells >= 64 {
		return fmt.Errorf("Aevix addressable slot limit reached")
	}
	slot := CellRef{Index: l.flow.Cells}
	l.flow.Cells++
	c.cells[name] = slot
	_, err := l.memory(c, StoreCell, slot, v)
	return err
}

// Bool cells are implementation details of the checked source bridge: only
// canonical 0/1 is stored, and they are never exposed to word expressions or ref.
func (l *aevLower) isBoolCall(n *aevNode) bool {
	if n == nil || n.Type != "Call" {
		return false
	}
	i, ok := l.symbols[n.Callee]
	return ok && l.decls[i].ReturnType == "bool"
}

func (l *aevLower) isBool(ref CellRef) bool {
	return !ref.Incoming && l.boolCells&(uint64(1)<<ref.Index) != 0
}

func (l *aevLower) assignBool(c *aevCursor, ref CellRef, data json.RawMessage) (*aevCursor, error) {
	var cond aevNode
	if err := json.Unmarshal(data, &cond); err != nil {
		return nil, fmt.Errorf("expected a bool expression")
	}
	return l.assignBoolNode(c, ref, &cond)
}

func (l *aevLower) assignBoolNode(c *aevCursor, ref CellRef, cond *aevNode) (*aevCursor, error) {
	yes, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	no, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	join, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	if err := l.branch(c, cond, yes, no); err != nil {
		return nil, err
	}
	for i, arm := range []*aevCursor{no, yes} {
		v, err := l.append(arm, Inst{Op: Const, Imm: int64(i)})
		if err != nil {
			return nil, err
		}
		if _, err := l.memory(arm, StoreCell, ref, v); err != nil {
			return nil, err
		}
		l.jump(arm, join.block, join.names)
	}
	return join, nil
}

func (c *aevCursor) edge(target int, names []string) Edge {
	args := make([]int, len(names))
	for i, n := range names {
		args[i] = c.values[n]
	}
	return Edge{To: target, Args: args}
}

func (l *aevLower) jump(c *aevCursor, target int, names []string) {
	l.flow.Blocks[c.block].End = Term{Op: Jump, Yes: c.edge(target, names)}
}

// A Number expression normally has the language's default integer width.
// Accept a bare literal only in a known i64 destination and only when it
// fits the default signed range; never widen a whole untyped expression.
func (l *aevLower) assignedValue(c *aevCursor, data json.RawMessage) (int, error) {
	var n aevNode
	if err := json.Unmarshal(data, &n); err != nil {
		return 0, fmt.Errorf("expected an expression")
	}
	if n.Type == "Number" {
		return l.defaultIntegerLiteral(c, n.Value)
	}
	return l.expr(c, &n, 0)
}

// A bare literal in a native coercion context is materialized at i64
// width. This is intentionally not the default expression literal rule.
func (l *aevLower) contextualI64(c *aevCursor, raw json.RawMessage, depth int) (int, error) {
	var n aevNode
	if json.Unmarshal(raw, &n) != nil {
		return 0, fmt.Errorf("expected an i64 expression")
	}
	if n.Type == "Number" {
		return l.i64Literal(c, n.Value)
	}
	return l.expr(c, &n, depth)
}

func (l *aevLower) i64Literal(c *aevCursor, raw json.RawMessage) (int, error) {
	var v int64
	if err := json.Unmarshal(raw, &v); err != nil || len(raw) == 0 || string(raw) == "null" || v < 0 {
		return 0, fmt.Errorf("literal outside i64 range")
	}
	return l.append(c, Inst{Op: Const, Imm: v})
}

func (l *aevLower) defaultIntegerLiteral(c *aevCursor, raw json.RawMessage) (int, error) {
	var v int64
	if err := json.Unmarshal(raw, &v); err != nil || len(raw) == 0 || string(raw) == "null" || v < 0 || v > 2147483647 {
		return 0, fmt.Errorf("literal outside the bridge's checked integer range")
	}
	return l.append(c, Inst{Op: Const, Imm: v})
}

func (l *aevLower) condition(c *aevCursor, n *aevNode) (int, bool, error) {
	if n == nil || n.Type != "CmpOp" {
		return 0, false, fmt.Errorf("unsupported Aevix condition: expected a signed i64 comparison")
	}
	if width := l.floatExprWidth(c, n.Left, 0); width != 0 || l.floatExprWidth(c, n.Right, 0) != 0 {
		id, err := l.compareFloat(c, n, width)
		return id, false, err
	}
	left, right := l.enumOperand(c, n.Left), l.enumOperand(c, n.Right)
	if left.typ != "" || right.typ != "" {
		if left.typ != right.typ || (n.Op != "==" && n.Op != "!=") {
			return 0, false, fmt.Errorf("enum comparison requires == or != and matching enum types")
		}
		a, err := l.enumTag(c, left)
		if err != nil {
			return 0, false, err
		}
		b, err := l.enumTag(c, right)
		if err != nil {
			return 0, false, err
		}
		id, err := l.append(c, Inst{Op: Eq, A: a, B: b})
		return id, n.Op == "!=", err
	}
	if l.isTextExpr(c, n.Left) || l.isTextExpr(c, n.Right) {
		if n.Op != "==" && n.Op != "!=" {
			return 0, false, fmt.Errorf("unsupported string comparison")
		}
		// The right operand is immutable text with no effects. Remove the
		// ephemeral one-byte string without reordering evaluation of the
		// source or index; all other source shapes retain ordinary equality.
		if !l.options.DisableByteEquality && n.Left != nil && n.Right != nil && isCharAtText(n.Left) &&
			(n.Right.Type == "Variable" || n.Right.Type == "String") &&
			l.isTextExpr(c, n.Right) {
			src, err := l.textOperand(c, &n.Left.Args[0])
			if err != nil {
				return 0, false, err
			}
			index, err := l.i32Operand(c, &n.Left.Args[1], 0)
			if err != nil {
				return 0, false, err
			}
			other, err := l.textOperand(c, n.Right)
			if err != nil {
				return 0, false, err
			}
			id, err := l.append(c, Inst{Op: EqCharAtText, A: src, B: other, Imm: int64(index)})
			return id, n.Op != "==", err
		}
		a, err := l.textOperand(c, n.Left)
		if err != nil {
			return 0, false, err
		}
		b, err := l.textOperand(c, n.Right)
		if err != nil {
			return 0, false, err
		}
		v, err := l.append(c, Inst{Op: EqText, A: a, B: b})
		return v, n.Op == "!=", err
	}
	integerExpr := l.expr
	// The checked AST leaves bare Number operands untyped. In the
	// signed i32 lane, materialize them only after a checked range parse.
	i32Operand := func(n *aevNode) bool {
		return n != nil && (n.Type == "Number" || l.isI32Expr(c, n, 0))
	}
	i32 := i32Operand(n.Left) && i32Operand(n.Right)
	u32 := l.isU32Expr(c, n.Left, 0) && l.isU32Expr(c, n.Right, 0)
	u64 := l.isU64Expr(c, n.Left, 0) && l.isU64Expr(c, n.Right, 0)
	if u64 {
		integerExpr = l.exprU64
	} else if i32 {
		integerExpr = l.i32Operand
	} else if u32 {
		integerExpr = l.exprU32
	} else if l.knownI64Initializer(c, n.Left) || l.knownI64Initializer(c, n.Right) {
		integerExpr = func(c *aevCursor, operand *aevNode, depth int) (int, error) {
			if value, literal := aevComparisonLiteral(operand); literal {
				return l.append(c, Inst{Op: Const, Imm: value})
			}
			return l.expr(c, operand, depth)
		}
	}
	a, err := integerExpr(c, n.Left, 0)
	if err != nil {
		return 0, false, err
	}
	b, err := integerExpr(c, n.Right, 0)
	if err != nil {
		return 0, false, err
	}
	op, invert := Slt, false
	if i32 {
		op = Slt32
	} else if u32 || u64 {
		op = Ult
	}
	switch n.Op {
	case "<":
	case ">":
		a, b = b, a
	case "<=":
		a, b = b, a
		invert = true
	case ">=":
		invert = true
	case "==":
		op = Eq
	case "!=":
		op = Eq
		invert = true
	default:
		return 0, false, fmt.Errorf("unsupported Aevix comparison %q", n.Op)
	}
	v, err := l.append(c, Inst{Op: op, A: a, B: b})
	return v, invert, err
}

func (l *aevLower) branch(c *aevCursor, cond *aevNode, yes, no *aevCursor) error {
	return l.branchCondition(c, cond, yes, no, 0)
}

// Logical expressions are control flow, not eager word arithmetic. The RHS
// lives in a separate block with only the edge that requires evaluation.
func (l *aevLower) branchCondition(c *aevCursor, cond *aevNode, yes, no *aevCursor, depth int) error {
	if cond == nil || depth > 32 {
		return fmt.Errorf("missing condition or logical nesting limit reached")
	}
	var v int
	var err error
	switch cond.Type {
	case "And", "Or":
		rhs, e := l.newBlock(c.names, c.cells, c.scopes, c.frames)
		if e != nil {
			return e
		}
		if cond.Type == "And" {
			e = l.branchCondition(c, cond.Left, rhs, no, depth+1)
		} else {
			e = l.branchCondition(c, cond.Left, yes, rhs, depth+1)
		}
		if e != nil {
			return e
		}
		return l.branchCondition(rhs, cond.Right, yes, no, depth+1)
	case "Not":
		var operand aevNode
		if e := json.Unmarshal(cond.Value, &operand); e != nil {
			return fmt.Errorf("invalid logical negation")
		}
		return l.branchCondition(c, &operand, no, yes, depth+1)
	case "Index":
		word, e := l.boolArgument(c, cond, depth+1)
		if e != nil {
			return e
		}
		zero, e := l.append(c, Inst{Op: Const})
		if e != nil {
			return e
		}
		v, err = l.append(c, Inst{Op: Eq, A: word, B: zero})
		yes, no = no, yes
	case "Variable", "MemberAccess":
		var ref CellRef
		if cond.Type == "MemberAccess" {
			cell, typ, e := l.structField(c, cond)
			if e != nil {
				return e
			}
			if typ != "bool" {
				return fmt.Errorf("expected a bool structure field")
			}
			ref = cell
		} else {
			var name string
			if e := json.Unmarshal(cond.Value, &name); e != nil {
				return fmt.Errorf("invalid bool variable")
			}
			cell, ok := c.cells[name]
			if !ok || !l.isBool(cell) {
				return fmt.Errorf("expected a local bool variable")
			}
			ref = cell
		}
		value, e := l.memory(c, LoadCell, ref, 0)
		if e != nil {
			return e
		}
		zero, e := l.append(c, Inst{Op: Const})
		if e != nil {
			return e
		}
		v, err = l.append(c, Inst{Op: Eq, A: value, B: zero})
		yes, no = no, yes
	case "Call":
		if isRuntimeBool(cond) {
			v, err = l.runtimeBool(c, cond)
			break
		}
		if !l.isBoolCall(cond) {
			return fmt.Errorf("unsupported boolean call %q", cond.Callee)
		}
		word, matched, e := l.inlineI32RangePredicate(c, cond, depth+1)
		if !matched {
			word, e = l.lowerCall(c, cond, depth+1, true)
		}
		if e != nil {
			return e
		}
		zero, e := l.append(c, Inst{Op: Const})
		if e != nil {
			return e
		}
		v, err = l.append(c, Inst{Op: Eq, A: word, B: zero})
		yes, no = no, yes
	case "Bool":
		// Keep both syntactic edges for the verifier. Native execution selects
		// only the expected one; a later CFG optimizer can fold the comparison.
		var bit int64
		switch string(cond.Value) {
		case "true":
		case "false":
			bit = 1
		default:
			return fmt.Errorf("invalid bool literal")
		}
		a, e := l.append(c, Inst{Op: Const, Imm: bit})
		if e != nil {
			return e
		}
		b, e := l.append(c, Inst{Op: Const})
		if e != nil {
			return e
		}
		v, err = l.append(c, Inst{Op: Eq, A: a, B: b})
	default:
		var invert bool
		v, invert, err = l.condition(c, cond)
		if invert {
			yes, no = no, yes
		}
	}
	if err != nil {
		return err
	}
	l.flow.Blocks[c.block].End = Term{Op: Branch, Value: v, Yes: c.edge(yes.block, yes.names), No: c.edge(no.block, no.names)}
	return nil
}

// Body cursors own their lexical variable maps. Only the bindings visible on
// entry to a branch/loop are passed to its join or backedge.
func (l *aevLower) statements(c *aevCursor, body []aevNode, loop *aevLoop, depth int) (*aevCursor, error) {
	if depth > 16 {
		return nil, fmt.Errorf("statement nesting limit reached")
	}
	for _, s := range body {
		if c == nil {
			return nil, fmt.Errorf("unsupported statements after terminated path")
		}
		switch s.Type {
		case "Print":
			if !l.allowPrint || len(s.Args) == 0 {
				return nil, fmt.Errorf("unsupported print: need program entry and scalar args")
			}
			for i := range s.Args {
				if i > 0 {
					if _, err := l.append(c, Inst{Op: PrintSpace}); err != nil {
						return nil, err
					}
				}
				var err error
				if id, ok := l.f64ArrayName(c, &s.Args[i]); ok {
					err = l.printF64Array(c, id)
				} else if l.program || l.isPrintedStringIndex(c, &s.Args[i]) || l.isBooleanSource(c, &s.Args[i]) || l.isTextExpr(c, &s.Args[i]) || l.floatExprWidth(c, &s.Args[i], 0) != 0 || l.isU64Expr(c, &s.Args[i], 0) {
					c, err = l.printValue(c, &s.Args[i])
				} else {
					// Keep the scalar fast path for internal procedures.
					var value int
					integerExpr := l.expr
					if l.isI32Expr(c, &s.Args[i], 0) || defaultIntLiteralTree(&s.Args[i], 0) {
						integerExpr = l.i32Operand
					} else if l.isU32Expr(c, &s.Args[i], 0) {
						integerExpr = l.exprU32
					}
					value, err = integerExpr(c, &s.Args[i], 0)
					if err == nil {
						_, err = l.append(c, Inst{Op: PrintWord, A: value})
					}
				}
				if err != nil {
					return nil, err
				}
			}
			if _, err := l.append(c, Inst{Op: PrintLine}); err != nil {
				return nil, err
			}
		case "Return":
			if l.program {
				return nil, fmt.Errorf("explicit program return is not supported")
			}
			if m := matchInitializer(s.Value); m != nil && l.isTextExpr(c, m.Scrutinee) {
				if err := l.returnTextSelection(c, m); err != nil {
					return nil, err
				}
				c = nil
				continue
			}
			if l.flow.SliceResult != 0 && l.recordResult == "" {
				if err := l.returnTextSlice(c, s.Value); err != nil {
					return nil, err
				}
				c = nil
				continue
			}
			if l.flow.TextResult && l.recordResult == "" {
				if err := l.returnPrivateText(c, s.Value); err != nil {
					return nil, err
				}
				c = nil
				continue
			}
			if l.textResults != nil {
				if err := l.returnLiteralText(c, s.Value); err != nil {
					return nil, err
				}
				c = nil
				continue
			}
			if l.boolResult {
				tail, err := l.assignBool(c, l.boolReturn, s.Value)
				if err != nil {
					return nil, err
				}
				value, err := l.memory(tail, LoadCell, l.boolReturn, 0)
				if err != nil {
					return nil, err
				}
				if err := l.unwind(tail, 0); err != nil {
					return nil, err
				}
				l.flow.Blocks[tail.block].End = Term{Op: Ret, Value: value}
				c = nil
				continue
			}
			if l.recordResult != "" {
				if err := l.returnRecord(c, s.Value); err != nil {
					return nil, err
				}
				c = nil
				continue
			}
			v := -1
			if l.flow.Void {
				if len(s.Value) != 0 {
					return nil, fmt.Errorf("void return cannot carry a value")
				}
			} else {
				var err error
				if width := l.flow.FloatResult; width != 0 {
					var expr aevNode
					if json.Unmarshal(s.Value, &expr) != nil {
						return nil, fmt.Errorf("expected a floating return expression")
					}
					v, err = l.exprFloat(c, &expr, 0, width)
				} else if l.flow.I32Result {
					v, err = l.assignedI32(c, s.Value)
				} else if l.flow.U32Result {
					v, err = l.assignedU32(c, s.Value)
				} else if l.flow.U64Result {
					v, err = l.assignedU64(c, s.Value)
				} else if !l.program {
					v, err = l.contextualI64(c, s.Value, 0)
				} else {
					v, err = l.assignedValue(c, s.Value)
				}
				if err != nil {
					return nil, err
				}
			}
			if err := l.unwind(c, 0); err != nil {
				return nil, err
			}
			l.flow.Blocks[c.block].End = Term{Op: Ret, Value: v}
			c = nil
		case "Call":
			if s.Callee == "assert" && len(s.Args) == 1 && len(s.RefArgs) == 0 {
				var err error
				c, err = l.lowerAssert(c, &s.Args[0])
				if err != nil {
					return nil, err
				}
				continue
			}
			if s.Callee == "exit" && len(s.Args) == 1 && len(s.RefArgs) == 0 {
				if !l.allowPrint {
					return nil, fmt.Errorf("exit requires an Aevix program")
				}
				value, err := l.i32Operand(c, &s.Args[0], 0)
				if err != nil {
					return nil, err
				}
				// Process exit does not return through lexical cleanup.
				l.flow.Blocks[c.block].End = Term{Op: Exit, Value: value}
				c = nil
				continue
			}
			if isRuntimeBool(&s) {
				if _, err := l.runtimeBool(c, &s); err != nil {
					return nil, err
				}
				continue
			}
			if _, err := l.lowerCall(c, &s, 0, false); err != nil {
				return nil, err
			}
		case "Defer":
			if err := l.captureDefer(c, s.Deferred); err != nil {
				return nil, err
			}
		case "Let":
			if s.VarType == "int" {
				s.VarType = "i32"
			} else if s.VarType == "" {
				// Infer only when the checked expression's source type
				// is represented by this bridge. In particular keep f32
				// at its original width rather than promoting it to f64.
				var src aevNode
				if json.Unmarshal(s.Value, &src) == nil {
					if l.allowPrint && l.isTextExpr(c, &src) {
						s.VarType = "string"
					} else if l.isBooleanSource(c, &src) {
						s.VarType = "bool"
					} else if width := l.floatExprWidth(c, &src, 0); width != 0 {
						if width == 32 {
							s.VarType = "f32"
						} else {
							s.VarType = "f64"
						}
					} else if fitsI32Literal(&src) || l.isI32Expr(c, &src, 0) {
						s.VarType = "i32"
					} else if l.knownI64Initializer(c, &src) {
						s.VarType = "i64"
					}
				}
			}
			name := s.name()
			_, shadow := c.values[name]
			_, cellShadow := c.cells[name]
			if call := splitInitializer(s); call != nil {
				if name == "" || shadow || cellShadow {
					return nil, fmt.Errorf("invalid split result binding")
				}
				if err := l.bindSplit(c, name, call, depth); err != nil {
					return nil, err
				}
				continue
			}
			if call := l.textSliceInitializer(s); call != nil {
				if name == "" || shadow || cellShadow {
					return nil, fmt.Errorf("unsafe text slice result binding")
				}
				if err := l.bindTextSliceCall(c, name, call); err != nil {
					return nil, err
				}
				continue
			}
			if match := matchInitializer(s.Value); match != nil {
				if name == "" || shadow || cellShadow || l.flow.Cells >= 64 {
					return nil, fmt.Errorf("unsupported match initializer local declaration")
				}
				next, err := l.bindMatchInitializer(c, name, s.VarType, *match)
				if err != nil {
					return nil, err
				}
				c = next
				continue
			}
			if s.VarType == "f64" || s.VarType == "float" || s.VarType == "f32" {
				if name == "" || shadow || cellShadow || l.flow.Cells >= 64 {
					return nil, fmt.Errorf("unsupported f64 local declaration")
				}
				width := 64
				if s.VarType == "f32" {
					width = 32
				}
				if err := l.bindFloat(c, name, s.Value, width); err != nil {
					return nil, err
				}
				continue
			}
			if typ := l.localEnumType(c, s); typ != "" {
				if name == "" || shadow || cellShadow || l.flow.Cells >= 64 {
					return nil, fmt.Errorf("unsupported enum local declaration")
				}
				if err := l.bindEnum(c, name, typ, s.Value); err != nil {
					return nil, err
				}
				continue
			}
			if typ, isStruct := l.localStructType(c, s); isStruct {
				if name == "" || shadow || cellShadow {
					return nil, fmt.Errorf("unsupported structure local declaration")
				}
				next, err := l.declareStruct(c, name, typ, s.Value)
				if err != nil {
					return nil, err
				}
				c = next
				continue
			}
			if id, ok := l.sliceAlias(c, s); ok {
				if name == "" || shadow || cellShadow {
					return nil, fmt.Errorf("unsupported slice alias declaration")
				}
				if l.flow.canRebindSlice(id) {
					var err error
					id, err = l.snapshotSliceView(c, id)
					if err != nil {
						return nil, err
					}
				}
				if err := l.bindLocalSlice(c, name, id); err != nil {
					return nil, err
				}
				continue
			}
			if size := localTextArraySize(s); size != 0 && l.allowPrint && l.flow.SliceResult == 0 {
				if name == "" || shadow || cellShadow {
					return nil, fmt.Errorf("invalid local text array name")
				}
				if err := l.declareTextArray(c, name, size); err != nil {
					return nil, err
				}
				continue
			}
			if lit := signedSliceLiteral(s); lit != nil {
				if name == "" || shadow || cellShadow {
					return nil, fmt.Errorf("invalid signed integer slice literal binding")
				}
				id, err := l.inlineSliceArgument(c, lit, "i32")
				if err != nil {
					return nil, err
				}
				if err := l.bindLocalSlice(c, name, id); err != nil {
					return nil, err
				}
				continue
			}
			if typ := emptySliceLiteral(s); typ != "" {
				if name == "" || shadow || cellShadow {
					return nil, fmt.Errorf("unsupported empty slice declaration")
				}
				if err := l.declareEmptySlice(c, name, typ); err != nil {
					return nil, err
				}
				continue
			}
			if allocation, typ, ok := sliceAllocation(s); ok {
				if name == "" || shadow || cellShadow {
					return nil, fmt.Errorf("unsupported slice local declaration")
				}
				if err := l.declareSlice(c, name, typ, allocation, depth); err != nil {
					return nil, err
				}
				continue
			}
			if n, element := l.fixedArrayDeclaration(c, s); n > 0 {
				if name == "" || shadow || cellShadow {
					return nil, fmt.Errorf("unsupported array local declaration")
				}
				if err := l.declareArray(c, name, n, element, s.Value); err != nil {
					return nil, err
				}
				continue
			}
			if s.VarType == "string" {
				if name == "" || shadow || cellShadow {
					return nil, fmt.Errorf("unsupported string local declaration")
				}
				slot, err := l.newTextCell(c)
				if err != nil {
					return nil, err
				}
				if err := l.assignText(c, slot, s.Value); err != nil {
					return nil, err
				}
				if c.cells == nil {
					c.cells = make(map[string]CellRef)
				}
				c.cells[name] = CellRef{Index: slot}
				continue
			}
			if s.VarType == "u64" {
				if name == "" || shadow || cellShadow || l.flow.Cells >= 64 {
					return nil, fmt.Errorf("unsupported u64 local declaration")
				}
				ref := CellRef{Index: l.flow.Cells}
				l.flow.Cells++
				l.u64Cells |= uint64(1) << ref.Index
				if err := l.storeU64(c, ref, "=", s.Value); err != nil {
					return nil, err
				}
				if c.cells == nil {
					c.cells = make(map[string]CellRef)
				}
				c.cells[name] = ref
				continue
			}
			if s.VarType == "i32" || s.VarType == "u32" {
				if name == "" || shadow || cellShadow || l.flow.Cells >= 64 {
					return nil, fmt.Errorf("unsupported 32-bit local declaration")
				}
				ref := CellRef{Index: l.flow.Cells}
				l.flow.Cells++
				unsigned := s.VarType == "u32"
				if unsigned {
					l.u32Cells |= uint64(1) << ref.Index
				} else {
					l.i32Cells |= uint64(1) << ref.Index
				}
				if err := l.storeNarrow(c, ref, "=", s.Value, unsigned); err != nil {
					return nil, err
				}
				if c.cells == nil {
					c.cells = make(map[string]CellRef)
				}
				c.cells[name] = ref
				continue
			}
			if s.VarType == "bool" {
				if name == "" || shadow || cellShadow || l.flow.Cells >= 64 {
					return nil, fmt.Errorf("unsupported bool local declaration")
				}
				ref := CellRef{Index: l.flow.Cells}
				l.boolCells |= uint64(1) << ref.Index
				l.flow.Cells++
				join, err := l.assignBool(c, ref, s.Value)
				if err != nil {
					return nil, err
				}
				if join.cells == nil {
					join.cells = make(map[string]CellRef)
				}
				join.cells[name] = ref
				c = join
				continue
			}
			if name == "" || s.VarType != "i64" || shadow || cellShadow || len(c.names) >= 8 {
				return nil, fmt.Errorf("unsupported local %q (declared type %q): expected a supported binding without shadowing", name, s.VarType)
			}
			v, err := l.contextualI64(c, s.Value, 0)
			if err != nil {
				return nil, err
			}
			if l.cellMode {
				if err := l.bindCell(c, name, v); err != nil {
					return nil, err
				}
			} else {
				c.names = append(c.names, name)
				c.values[name] = v
			}
		case "Assign":
			var dst aevNode
			var name string
			if err := json.Unmarshal(s.Name, &dst); err != nil {
				return nil, fmt.Errorf("unsupported assignment target")
			}
			if dst.Type == "MemberAccess" {
				next, err := l.assignField(c, &dst, s.Op, s.Value)
				if err != nil {
					return nil, err
				}
				c = next
				continue
			}
			if dst.Type == "Index" {
				if err := l.assignElement(c, &dst, s.Op, s.Value); err != nil {
					return nil, err
				}
				continue
			}
			if dst.Type != "Variable" || json.Unmarshal(dst.Value, &name) != nil {
				return nil, fmt.Errorf("unsupported assignment target")
			}
			old, ok := c.values[name]
			ref, addressable := c.cells[name]
			if !ok && !addressable {
				return nil, fmt.Errorf("unsupported assignment to %q", name)
			}
			if width := l.floatCellWidth(ref); addressable && width != 0 {
				if err := l.assignFloat(c, ref, s.Op, s.Value, width); err != nil {
					return nil, err
				}
				continue
			}
			if addressable && l.enumType(ref) != "" {
				if s.Op != "=" {
					return nil, fmt.Errorf("enum assignment supports only =")
				}
				if err := l.assignEnum(c, ref, l.enumType(ref), s.Value); err != nil {
					return nil, err
				}
				continue
			}
			if addressable && l.isStruct(ref) {
				if l.hasRecordRefs(ref.Index) {
					return nil, fmt.Errorf("cannot replace a borrowed record")
				}
				if s.Op != "=" {
					return nil, fmt.Errorf("whole-structure assignment supports only =")
				}
				next, err := l.assignStruct(c, ref.Index, l.structCells[ref.Index], s.Value, false)
				if err != nil {
					return nil, err
				}
				c = next
				continue
			}
			if addressable && l.isSlice(ref) {
				return nil, fmt.Errorf("slice descriptor reassignment is not supported")
			}
			if addressable && l.isArray(ref) {
				if s.Op != "=" {
					return nil, fmt.Errorf("fixed array assignment supports only =")
				}
				if err := l.assignArray(c, l.arrayCells[ref.Index], s.Value); err != nil {
					return nil, err
				}
				continue
			}
			if addressable && l.isText(ref) {
				if s.Op != "=" {
					return nil, fmt.Errorf("unsupported string assignment operator")
				}
				if err := l.assignText(c, ref.Index, s.Value); err != nil {
					return nil, err
				}
				continue
			}
			if addressable && l.isU64(ref) {
				if err := l.storeU64(c, ref, s.Op, s.Value); err != nil {
					return nil, err
				}
				continue
			}
			if addressable && (l.isI32(ref) || l.isU32(ref)) {
				if err := l.storeNarrow(c, ref, s.Op, s.Value, l.isU32(ref)); err != nil {
					return nil, err
				}
				continue
			}
			if addressable && l.isBool(ref) {
				if s.Op != "=" {
					return nil, fmt.Errorf("unsupported bool assignment operator")
				}
				var err error
				c, err = l.assignBool(c, ref, s.Value)
				if err != nil {
					return nil, err
				}
				continue
			}
			// Match Aevix: a compound assignment reads the old value before a RHS
			// call can mutate that same cell through an alias.
			if addressable && s.Op != "=" {
				var err error
				old, err = l.memory(c, LoadCell, ref, 0)
				if err != nil {
					return nil, err
				}
			}
			v, err := l.assignedValue(c, s.Value)
			if err != nil {
				return nil, err
			}
			if s.Op != "=" {
				op := Add
				switch s.Op {
				case "+=":
				case "-=":
					op = Sub
				case "*=":
					op = Mul
				case "/=":
					op = SDiv
				default:
					return nil, fmt.Errorf("unsupported assignment %q", s.Op)
				}
				v, err = l.append(c, Inst{Op: op, A: old, B: v})
				if err != nil {
					return nil, err
				}
			}
			if addressable {
				if _, err := l.memory(c, StoreCell, ref, v); err != nil {
					return nil, err
				}
			} else {
				c.values[name] = v
			}
		case "If":
			names := c.names
			yes, err := l.newBlock(names, c.cells, c.scopes, c.frames)
			if err != nil {
				return nil, err
			}
			no, err := l.newBlock(names, c.cells, c.scopes, c.frames)
			if err != nil {
				return nil, err
			}
			if err := l.branch(c, s.Condition, yes, no); err != nil {
				return nil, err
			}
			yes, err = l.lexical(yes, s.ThenBody, loop, depth+1, 0)
			if err != nil {
				return nil, err
			}
			no, err = l.lexical(no, s.ElseBody, loop, depth+1, 0)
			if err != nil {
				return nil, err
			}
			if yes == nil && no == nil {
				c = nil
				continue
			}
			join, err := l.newBlock(names, c.cells, c.scopes, c.frames)
			if err != nil {
				return nil, err
			}
			if yes != nil {
				l.jump(yes, join.block, names)
			}
			if no != nil {
				l.jump(no, join.block, names)
			}
			c = join
		case "Match":
			var err error
			c, err = l.lowerEnumMatch(c, s, loop, depth)
			if err != nil {
				return nil, err
			}
		case "Hot":
			var err error
			c, err = l.lowerHot(c, s.Body, loop, depth)
			if err != nil {
				return nil, err
			}
		case "Epoch":
			var err error
			c, err = l.lowerEpoch(c, s.Body, loop, depth)
			if err != nil {
				return nil, err
			}
		case "ForIn":
			var err error
			c, err = l.lowerForIn(c, s, depth)
			if err != nil {
				return nil, err
			}
		case "While", "For":
			var err error
			c, err = l.lowerLoop(c, s, depth)
			if err != nil {
				return nil, err
			}
		case "Break", "Continue":
			if loop == nil {
				return nil, fmt.Errorf("loop transfer outside loop")
			}
			if err := l.unwind(c, len(loop.frames)); err != nil {
				return nil, err
			}
			if s.Type == "Break" {
				l.jump(c, loop.exit, loop.exitNames)
			} else if err := l.continueLoop(c, loop); err != nil {
				return nil, err
			}
			c = nil
		default:
			return nil, fmt.Errorf("unsupported Aevix statement %q", s.Type)
		}
	}
	return c, nil
}

// A deferred argument is captured now in a private scalar frame slot; loads
// on exits never re-evaluate the source expression or an aliased variable.
func (l *aevLower) captureDefer(c *aevCursor, n *aevNode) error {
	if n == nil || n.Type != "Call" || len(n.RefArgs) != 0 || len(c.frames) == 0 {
		return fmt.Errorf("unsupported defer: expected a direct by-value void call")
	}
	callee, ok := l.symbols[n.Callee]
	if !ok || !l.decls[callee].isVoid() || len(n.Args) != len(l.decls[callee].Params) {
		return fmt.Errorf("unsupported defer target %q", n.Callee)
	}
	cap := capturedCall{callee: callee}
	for i, arg := range n.Args {
		p := l.decls[callee].Params[i]
		if p.VarType != "i64" || p.IsRef || l.flow.Cells >= 64 {
			return fmt.Errorf("defer requires supported by-value i64 arguments and free capture slots")
		}
		// The native defer path coerces immediately to the parameter width.
		raw, err := json.Marshal(arg)
		if err != nil {
			return err
		}
		v, err := l.contextualI64(c, raw, 0)
		if err != nil {
			return err
		}
		slot := CellRef{Index: l.flow.Cells}
		l.flow.Cells++
		if _, err := l.memory(c, StoreCell, slot, v); err != nil {
			return err
		}
		cap.slots = append(cap.slots, slot)
	}
	i := len(c.frames) - 1
	c.frames[i].calls = append(slices.Clone(c.frames[i].calls), cap)
	return nil
}

func (l *aevLower) lexical(c *aevCursor, body []aevNode, loop *aevLoop, depth, epoch int) (*aevCursor, error) {
	keep := len(c.frames)
	c.frames = append(c.frames, cleanupFrame{epoch: epoch})
	tail, err := l.statements(c, body, loop, depth)
	if err != nil || tail == nil {
		return nil, err
	}
	if err := l.unwind(tail, keep); err != nil {
		return nil, err
	}
	tail.frames = tail.frames[:keep]
	return tail, nil
}

// Preserve interleaving: the deferred calls of a frame run before the
// corresponding epoch is restored; inner frames complete before outer ones.
func (l *aevLower) unwind(c *aevCursor, keep int) error {
	for i := len(c.frames) - 1; i >= keep; i-- {
		f := c.frames[i]
		for j := len(f.calls) - 1; j >= 0; j-- {
			action := f.calls[j]
			argv := make([]int, len(action.slots))
			for k, slot := range action.slots {
				v, err := l.memory(c, LoadCell, slot, 0)
				if err != nil {
					return err
				}
				argv[k] = v
			}
			b := &l.flow.Blocks[c.block]
			n := len(b.Values)
			if _, err := l.append(c, Inst{Op: Call}); err != nil {
				return err
			}
			if b.Calls == nil {
				b.Calls = make(map[int]DirectCall)
			}
			b.Calls[n] = DirectCall{Callee: action.callee, Args: argv}
		}
		if f.epoch != 0 {
			if _, err := l.append(c, Inst{Op: EpochEnd, Imm: int64(f.epoch)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// A hot block currently carries no Forge-specific optimization. It does
// introduce a lexical cleanup scope, including on loop and function exits.
func (l *aevLower) lowerHot(c *aevCursor, body []aevNode, loop *aevLoop, depth int) (*aevCursor, error) {
	inside, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	l.jump(c, inside.block, c.names)
	tail, err := l.lexical(inside, body, loop, depth+1, 0)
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

func (l *aevLower) lowerEpoch(c *aevCursor, body []aevNode, loop *aevLoop, depth int) (*aevCursor, error) {
	if l.flow.Epochs >= 16 {
		return nil, fmt.Errorf("epoch site limit reached")
	}
	l.flow.Epochs++
	site := l.flow.Epochs
	inside, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	l.jump(c, inside.block, c.names)
	if _, err := l.append(inside, Inst{Op: EpochBegin, Imm: int64(site)}); err != nil {
		return nil, err
	}
	inside.scopes = append(inside.scopes, site)
	tail, err := l.lexical(inside, body, loop, depth+1, site)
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

// A for initializer belongs to the loop scope, unlike a while. Break and
// the false condition edge pass only outer bindings. Continue and natural
// fall-through go to the step block when it exists, not straight to the test.
func (l *aevLower) lowerLoop(c *aevCursor, s aevNode, depth int) (*aevCursor, error) {
	exitNames := append([]string(nil), c.names...)
	exitCells := maps.Clone(c.cells)
	if s.Type == "For" {
		if s.Condition == nil {
			return nil, fmt.Errorf("unsupported for without an explicit condition")
		}
		if s.Step != nil && s.Step.Type != "Assign" {
			return nil, fmt.Errorf("unsupported for step")
		}
		if s.Init != nil {
			if s.Init.Type != "Let" && s.Init.Type != "Assign" {
				return nil, fmt.Errorf("unsupported for initializer")
			}
			var err error
			c, err = l.statements(c, []aevNode{*s.Init}, nil, depth+1)
			if err != nil {
				return nil, err
			}
		}
	}
	names := c.names
	header, err := l.newBlock(names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	body, err := l.newBlock(names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	exit, err := l.newBlock(exitNames, exitCells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	l.jump(c, header.block, names)
	if err := l.branch(header, s.Condition, body, exit); err != nil {
		return nil, err
	}
	loop := &aevLoop{header: header.block, exit: exit.block, names: names, exitNames: exitNames, step: s.Step, cells: c.cells, scopes: c.scopes, frames: c.frames}
	tail, err := l.lexical(body, s.Body, loop, depth+1, 0)
	if err != nil {
		return nil, err
	}
	if tail != nil {
		if err := l.continueLoop(tail, loop); err != nil {
			return nil, err
		}
	}
	if loop.stepBlock != nil {
		step, err := l.statements(loop.stepBlock, []aevNode{*loop.step}, nil, depth+1)
		if err != nil {
			return nil, err
		}
		l.jump(step, header.block, names)
	}
	return exit, nil
}

func (l *aevLower) internText(text string) (int, error) {
	if len(l.flow.Texts) == 0 {
		l.flow.Texts = []string{""}
	}
	for i, old := range l.flow.Texts {
		if old == text {
			return i, nil
		}
	}
	if len(l.flow.Texts) >= 64 {
		return 0, fmt.Errorf("program text table limit reached")
	}
	i := len(l.flow.Texts)
	l.flow.Texts = append(l.flow.Texts, text)
	return i, nil
}

func (l *aevLower) printText(c *aevCursor, text string) error {
	i, err := l.internText(text)
	if err != nil {
		return err
	}
	_, err = l.append(c, Inst{Op: PrintText, Imm: int64(i)})
	return err
}

func (l *aevLower) isText(ref CellRef) bool {
	return !ref.Incoming && l.flow.TextCells&(uint64(1)<<ref.Index) != 0
}

// The descriptor of an expression temporary can be reused after a
// synchronous consumer or a copy into an existing destination. The arena
// bytes themselves stay live. Never pool lexical slots; nested evaluations
// keep all scratch acquired by the outer expression until it publishes.
func (l *aevLower) beginTextScratch(c *aevCursor) func() {
	if l.textScratchActive {
		return func() {}
	}
	l.textScratchActive = true
	l.textScratchOwner = textCellOwner(c)
	l.textScratchNext = 0
	return func() { l.textScratchActive = false }
}

func (l *aevLower) consumeText(c *aevCursor, n *aevNode, op Op, handle int) (int, error) {
	defer l.beginTextScratch(c)()
	text, err := l.textOperand(c, n)
	if err != nil {
		return 0, err
	}
	if op == FilePut {
		return l.append(c, Inst{Op: op, A: handle, B: text})
	}
	return l.append(c, Inst{Op: op, A: text})
}

func textCellOwner(c *aevCursor) int {
	if len(c.scopes) > 0 {
		return c.scopes[len(c.scopes)-1]
	}
	return 0
}

func (l *aevLower) newTextCell(c *aevCursor) (int, error) {
	if !l.allowPrint {
		return 0, fmt.Errorf("string values require a standalone Aevix program")
	}
	owner := textCellOwner(c)
	scratch := l.textScratchActive && owner == l.textScratchOwner
	if scratch {
		if i := l.textScratchNext; i < len(l.textScratch[owner]) {
			l.textScratchNext++
			return l.textScratch[owner][i], nil
		}
	}
	if len(l.flow.Texts) == 0 {
		l.flow.Texts = []string{""}
	}
	if l.flow.Cells >= 64 {
		return 0, fmt.Errorf("addressable slot limit reached")
	}
	i := l.flow.Cells
	l.flow.Cells++
	l.flow.TextCells |= uint64(1) << i
	if owner != 0 {
		if l.flow.TextOwners == nil {
			l.flow.TextOwners = make(map[int]int)
		}
		l.flow.TextOwners[i] = owner
	}
	if scratch {
		l.textScratch[owner] = append(l.textScratch[owner], i)
		l.textScratchNext++
	}
	return i, nil
}

func isArgText(n *aevNode) bool {
	return n.Type == "Call" && n.Callee == "arg" && len(n.Args) == 1 && len(n.RefArgs) == 0
}

func (l *aevLower) isTextExpr(c *aevCursor, n *aevNode) bool {
	return l.isTextExprDepth(c, n, 0)
}

func (l *aevLower) isTextExprDepth(c *aevCursor, n *aevNode, depth int) bool {
	if n == nil || depth > 32 {
		return false
	}
	if n.Type == "String" || isArgText(n) || isFileNext(n) || isFormatText(n) || isSubstrText(n) || isCharAtText(n) || isBytesToText(n) || isJoinText(n) {
		return true
	}
	if n.Type == "MemberAccess" {
		_, typ, err := l.structField(c, n)
		return err == nil && typ == "string"
	}
	if n.Type == "Index" {
		return l.isTextArrayIndex(c, n)
	}
	if n.Type == "Add" {
		return l.isTextExprDepth(c, n.Left, depth+1) && l.isTextExprDepth(c, n.Right, depth+1)
	}
	if _, ok := l.textCall(n); ok {
		return true
	}
	if n.Type != "Variable" {
		return false
	}
	var name string
	if json.Unmarshal(n.Value, &name) != nil {
		return false
	}
	ref, ok := c.cells[name]
	return ok && l.isText(ref)
}

func (l *aevLower) setText(c *aevCursor, slot int, n *aevNode) error {
	if n == nil || !l.isTextExpr(c, n) {
		return fmt.Errorf("unsupported string expression: expected a literal or variable")
	}
	defer l.beginTextScratch(c)()
	if callee, ok := l.textCall(n); ok {
		return l.assignPrivateTextCall(c, slot, callee, n)
	}
	if n.Type == "String" {
		var value string
		if err := json.Unmarshal(n.Value, &value); err != nil {
			return fmt.Errorf("invalid string literal")
		}
		literal, err := l.internText(value)
		if err != nil {
			return err
		}
		_, err = l.append(c, Inst{Op: SetText, A: slot, Imm: int64(literal)})
		return err
	}
	operand, err := l.textOperand(c, n)
	if err != nil {
		return err
	}
	_, err = l.append(c, Inst{Op: CopyText, A: slot, B: operand})
	return err
}

func (l *aevLower) assignText(c *aevCursor, slot int, data json.RawMessage) error {
	var n aevNode
	if err := json.Unmarshal(data, &n); err != nil {
		return fmt.Errorf("expected a string expression")
	}
	return l.setText(c, slot, &n)
}

func (l *aevLower) textOperand(c *aevCursor, n *aevNode) (int, error) {
	if l.textDepth >= 32 {
		return 0, fmt.Errorf("string expression exceeds bridge nesting limit")
	}
	l.textDepth++
	defer func() { l.textDepth-- }()
	if callee, ok := l.textCall(n); ok {
		slot, err := l.newTextCell(c)
		if err != nil {
			return 0, err
		}
		return slot, l.lowerPrivateTextCall(c, slot, callee, n)
	}
	if l.isTextArrayIndex(c, n) {
		checked, id, load, _, err := l.arrayIndex(c, n, 0)
		if err != nil {
			return 0, err
		}
		cell, err := l.newTextCell(c)
		if err != nil {
			return 0, err
		}
		_, err = l.append(c, Inst{Op: load, A: checked, B: cell, Imm: int64(id)})
		return cell, err
	}
	if n != nil && isJoinText(n) {
		return l.joinText(c, n)
	}
	if n != nil && isBytesToText(n) {
		return l.bytesToText(c, n)
	}
	if n != nil && isCharAtText(n) {
		return l.charAtText(c, n)
	}
	if n != nil && isSubstrText(n) {
		return l.substrText(c, n)
	}
	if n != nil && n.Type == "MemberAccess" {
		ref, typ, err := l.structField(c, n)
		if err != nil {
			return 0, err
		}
		if typ == "string" {
			return ref.Index, nil
		}
	}
	if n != nil && n.Type == "Variable" && l.isTextExpr(c, n) {
		var name string
		_ = json.Unmarshal(n.Value, &name)
		return c.cells[name].Index, nil
	}
	if n != nil && n.Type == "Add" && l.isTextExpr(c, n) {
		a, err := l.textOperand(c, n.Left)
		if err != nil {
			return 0, err
		}
		b, err := l.textOperand(c, n.Right)
		if err != nil {
			return 0, err
		}
		slot, err := l.newTextCell(c)
		if err != nil {
			return 0, err
		}
		_, err = l.append(c, Inst{Op: ConcatText, A: slot, B: a, Imm: int64(b)})
		return slot, err
	}
	if n != nil && isFormatText(n) {
		return l.formatText(c, &n.Args[0])
	}
	if n != nil && isFileNext(n) {
		return l.nextFileLine(c, n)
	}
	if n != nil && isArgText(n) {
		if !l.allowPrint {
			return 0, fmt.Errorf("argument text requires a standalone Aevix program")
		}
		index, err := l.i32Operand(c, &n.Args[0], 0)
		if err != nil {
			return 0, err
		}
		slot, err := l.newTextCell(c)
		if err != nil {
			return 0, err
		}
		_, err = l.append(c, Inst{Op: ArgText, A: slot, B: index})
		return slot, err
	}
	if n == nil || n.Type != "String" {
		return 0, fmt.Errorf("expected a string literal or variable")
	}
	i, err := l.newTextCell(c)
	if err != nil {
		return 0, err
	}
	return i, l.setText(c, i, n)
}

// Checked source has already resolved operand types; only enumerate node
// shapes our branch lowerer knows how to materialize as a bool.
func (l *aevLower) isBooleanSource(c *aevCursor, n *aevNode) bool {
	switch n.Type {
	case "Index":
		return l.indexedSliceType(c, n) == "bool"
	case "Bool", "CmpOp", "And", "Or", "Not":
		return true
	case "Call":
		return l.isBoolCall(n) || isRuntimeBool(n)
	case "MemberAccess":
		_, typ, err := l.structField(c, n)
		return err == nil && typ == "bool"
	case "Variable":
		var name string
		if json.Unmarshal(n.Value, &name) == nil {
			ref, ok := c.cells[name]
			return ok && l.isBool(ref)
		}
	}
	return false
}

func (l *aevLower) isPrintedStringIndex(c *aevCursor, n *aevNode) bool {
	// The pinned backend only accepts a named string or a member here.
	return n.Type == "Index" && n.Index != nil && n.Object != nil &&
		(n.Object.Type == "Variable" || n.Object.Type == "MemberAccess") && l.isTextExpr(c, n.Object)
}

func (l *aevLower) printValue(c *aevCursor, n *aevNode) (*aevCursor, error) {
	if l.isPrintedStringIndex(c, n) {
		cell, err := l.textOperand(c, n.Object)
		if err != nil {
			return nil, err
		}
		index, err := l.i32Operand(c, n.Index, 0)
		if err != nil {
			return nil, err
		}
		_, err = l.append(c, Inst{Op: PrintTextIndex, A: cell, B: index})
		return c, err
	}
	if width := l.floatExprWidth(c, n, 0); width != 0 {
		val, err := l.exprFloat(c, n, 0, width)
		if err != nil {
			return nil, err
		}
		_, err = l.append(c, Inst{Op: floatingOp(PrintF64, width), A: val})
		return c, err
	}
	if val := l.enumOperand(c, n); val.typ != "" {
		return l.printEnum(c, val)
	}
	isBool := false
	switch n.Type {
	case "Index":
		isBool = l.indexedSliceType(c, n) == "bool"
	case "String":
		var value string
		if err := json.Unmarshal(n.Value, &value); err != nil {
			return nil, fmt.Errorf("invalid string literal")
		}
		return c, l.printText(c, value)
	case "Bool", "CmpOp", "And", "Or", "Not":
		isBool = true
	case "Call":
		isBool = isRuntimeBool(n) || l.isBoolCall(n)
	case "MemberAccess":
		_, typ, err := l.structField(c, n)
		if err != nil {
			return nil, err
		}
		isBool = typ == "bool"
	case "Variable":
		var name string
		if json.Unmarshal(n.Value, &name) == nil {
			if ref, ok := c.cells[name]; ok {
				if l.isText(ref) {
					_, err := l.append(c, Inst{Op: PrintTextCell, A: ref.Index})
					return c, err
				}
				isBool = l.isBool(ref)
			}
		}
	}
	if l.isTextExpr(c, n) {
		_, err := l.consumeText(c, n, PrintTextCell, 0)
		return c, err
	}
	if !isBool {
		integerExpr := l.expr
		printOp := PrintWord
		if l.isU64Expr(c, n, 0) {
			integerExpr, printOp = l.exprU64, PrintU64
		} else if l.isI32Expr(c, n, 0) || defaultIntLiteralTree(n, 0) {
			integerExpr = l.i32Operand
		} else if l.isU32Expr(c, n, 0) {
			integerExpr = l.exprU32
		}
		v, err := integerExpr(c, n, 0)
		if err != nil {
			return nil, err
		}
		_, err = l.append(c, Inst{Op: printOp, A: v})
		return c, err
	}
	yes, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	no, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	join, err := l.newBlock(c.names, c.cells, c.scopes, c.frames)
	if err != nil {
		return nil, err
	}
	if err := l.branch(c, n, yes, no); err != nil {
		return nil, err
	}
	if err := l.printText(yes, "true"); err != nil {
		return nil, err
	}
	if err := l.printText(no, "false"); err != nil {
		return nil, err
	}
	l.jump(yes, join.block, join.names)
	l.jump(no, join.block, join.names)
	return join, nil
}

func (l *aevLower) expr(c *aevCursor, n *aevNode, depth int) (int, error) {
	b := &l.flow.Blocks[c.block]
	if n == nil || depth > 32 || len(b.Values)+b.Params >= 256 {
		return 0, fmt.Errorf("missing expression or bridge limit reached")
	}
	if n.Type == "MemberAccess" {
		ref, typ, err := l.structField(c, n)
		if err != nil {
			return 0, err
		}
		if typ != "i64" {
			return 0, fmt.Errorf("i64 expression requires an i64 field or explicit numeric widening")
		}
		return l.memory(c, LoadCell, ref, 0)
	}
	if n.Type == "Index" {
		if typ := l.indexedSliceType(c, n); typ != "" && typ != "i64" {
			return 0, fmt.Errorf("narrow slice element requires explicit widening in an i64 expression")
		}
		return l.loadIndexed(c, n, depth+1)
	}
	if n.Type == "Variable" {
		var id string
		if err := json.Unmarshal(n.Value, &id); err != nil {
			return 0, fmt.Errorf("invalid variable")
		}
		if ref, ok := c.cells[id]; ok {
			if l.isBool(ref) || l.isText(ref) || l.isI32(ref) || l.isU32(ref) || l.isU64(ref) || l.isArray(ref) || l.isSlice(ref) || l.isStruct(ref) || l.enumType(ref) != "" || l.floatCellWidth(ref) != 0 {
				return 0, fmt.Errorf("non-integer variable is not an i64 expression")
			}
			return l.memory(c, LoadCell, ref, 0)
		}
		if v, ok := c.values[id]; ok {
			return v, nil
		}
		return 0, fmt.Errorf("unsupported variable %q", id)
	}
	if n.Type == "Call" && n.Callee == "to_i64" && len(n.Args) == 1 && len(n.RefArgs) == 0 {
		lenCall := &n.Args[0]
		if lenCall.Type == "Call" && lenCall.Callee == "len" && len(lenCall.Args) == 1 && len(lenCall.RefArgs) == 0 && l.isTextExpr(c, &lenCall.Args[0]) {
			slot, err := l.textOperand(c, &lenCall.Args[0])
			if err != nil {
				return 0, err
			}
			return l.append(c, Inst{Op: LenText, A: slot})
		}
		// The legacy integer cast widens narrow types and preserves the
		// machine bits on u64 to i64, unlike checked numeric casts.
		v, _, err := l.integerCastInput(c, lenCall, depth+1)
		return v, err
	}
	if n.Type == "Call" {
		if l.floatCallWidth(n) != 0 {
			return 0, fmt.Errorf("floating call result cannot be used as i64")
		}
		if l.isI32Call(n) || l.isU32Call(n) {
			return 0, fmt.Errorf("32-bit call result requires explicit widening in an i64 expression")
		}
		if l.isU64Call(n) {
			return 0, fmt.Errorf("u64 call result cannot be used as i64")
		}
		return l.lowerCall(c, n, depth, true)
	}

	if n.Type == "Neg" {
		var inner aevNode
		if json.Unmarshal(n.Value, &inner) != nil {
			return 0, fmt.Errorf("invalid signed integer negation")
		}
		if inner.Type == "Number" {
			magnitude, ok := negativeIntegerMagnitude(inner.Value)
			if !ok || magnitude > 1<<63 {
				return 0, fmt.Errorf("negative literal outside i64 range")
			}
			return l.append(c, Inst{Op: Const, Imm: int64(0 - magnitude)})
		}
		v, err := l.expr(c, &inner, depth+1)
		if err != nil {
			return 0, err
		}
		zero, err := l.append(c, Inst{Op: Const})
		if err != nil {
			return 0, err
		}
		return l.append(c, Inst{Op: Sub, A: zero, B: v})
	}

	var op Op
	switch n.Type {
	case "Add":
		op = Add
	case "Sub":
		op = Sub
	case "Mul":
		op = Mul
	case "Div":
		op = SDiv
	case "Mod":
		op = SRem
	default:
		return 0, fmt.Errorf("unsupported Aevix expression %q", n.Type)
	}
	a, err := l.expr(c, n.Left, depth+1)
	if err != nil {
		return 0, err
	}
	right, err := l.expr(c, n.Right, depth+1)
	if err != nil {
		return 0, err
	}
	if len(b.Values)+b.Params >= 256 {
		return 0, fmt.Errorf("bridge value limit reached")
	}
	id := b.Params + len(b.Values)
	b.Values = append(b.Values, Inst{Op: op, A: a, B: right})
	return id, nil
}

func (l *aevLower) lowerCall(c *aevCursor, n *aevNode, depth int, requireValue bool) (int, error) {
	if callee, text := l.textCall(n); text {
		if requireValue {
			return 0, fmt.Errorf("private string result requires a text destination")
		}
		if privateTextIsDynamic(l.decls[callee]) {
			slot, err := l.newTextCell(c)
			if err != nil {
				return 0, err
			}
			return l.lowerCallWithRecord(c, n, depth, false, "", 0, [maxPrivateSliceResults]int{}, slot+1)
		}
	}
	return l.lowerCallWithRecord(c, n, depth, requireValue, "", 0, [maxPrivateSliceResults]int{}, 0)
}

func (l *aevLower) lowerCallWithRecord(c *aevCursor, n *aevNode, depth int, requireValue bool, outType string, outBase int, sliceOut [maxPrivateSliceResults]int, textOut int) (int, error) {

	callee, ok := l.symbols[n.Callee]
	if !ok || (requireValue && l.decls[callee].isVoid()) || len(n.Args) != len(l.decls[callee].Params) {
		return 0, fmt.Errorf("unsupported Aevix call to %q", n.Callee)
	}
	recordType := l.decls[callee].ReturnType
	wantsText := privateTextIsDynamic(l.decls[callee]) || l.structs[recordType].textField != 0
	if (textOut != 0) != wantsText {
		return 0, fmt.Errorf("call to %q requires a matching string result destination", n.Callee)
	}
	count := len(l.structs[recordType].sliceIndices)
	if recordType == "string[]" {
		count = 1
	}
	for lane, slot := range sliceOut {
		if (lane < count) != (slot != 0) {
			return 0, fmt.Errorf("call to %q requires matching slice result bindings", n.Callee)
		}
	}
	layout, isRecord := l.structs[recordType]
	words := layout.scalarWords()
	if (outType == "" && isRecord) || (outType != "" && (!isRecord || outType != recordType)) {
		return 0, fmt.Errorf("call to %q requires a matching private record destination", n.Callee)
	}
	params := l.decls[callee].Params
	for _, pos := range n.RefArgs {
		if pos < 0 || pos >= len(params) || !params[pos].IsRef {
			return 0, fmt.Errorf("invalid explicit ref argument")
		}
	}
	var positions [8]int
	argumentWords := 0
	for i, p := range params {
		positions[i] = argumentWords
		if record, ok := l.structs[p.VarType]; ok {
			argumentWords += len(record.order)
		} else {
			argumentWords++
		}
	}
	resultLanes, packedWords := privateRecordOutputLayout(argumentWords, words)
	if argumentWords+resultLanes > 8 {
		return 0, fmt.Errorf("private call argument word limit reached")
	}
	argv := make([]int, argumentWords+resultLanes)
	var refs map[int]CellRef
	var borrowed, texts map[int]int
	for i, p := range params {
		pos := positions[i]
		if record, ok := l.structs[p.VarType]; ok {
			if len(record.sliceIndices) != 0 && borrowed == nil {
				borrowed = make(map[int]int)
			}
			if p.IsRef && refs == nil {
				refs = make(map[int]CellRef)
			}
			if record.textField != 0 && texts == nil {
				texts = make(map[int]int)
			}
			if err := l.recordCallOperands(c, &n.Args[i], p.VarType, record, pos, argv, borrowed, texts, refs, p.IsRef); err != nil {
				return 0, err
			}
		} else if p.IsRef {
			var name string
			arg := n.Args[i]
			if arg.Type != "Variable" || json.Unmarshal(arg.Value, &name) != nil {
				return 0, fmt.Errorf("ref argument requires an addressable i64 variable")
			}
			ref, ok := c.cells[name]
			if !ok || l.isBool(ref) || l.isText(ref) || l.isI32(ref) || l.isU32(ref) || l.isU64(ref) || l.isArray(ref) || l.isSlice(ref) || l.isStruct(ref) || l.enumType(ref) != "" || l.floatCellWidth(ref) != 0 {
				return 0, fmt.Errorf("ref argument is not an addressable i64")
			}
			if refs == nil {
				refs = make(map[int]CellRef)
			}
			refs[pos] = ref
			argv[pos] = -1
		} else if want := aevSliceParamType(p.VarType); want != "" {
			arg := &n.Args[i]
			id, ok := l.localSlice(c, arg)
			if !ok && (want == "i32" || want == "i64") {
				var err error
				id, ok, err = l.fixedArraySliceArgument(c, arg, want)
				if err != nil {
					return 0, err
				}
			}
			if !ok && want == "string" && isSplitText(arg) {
				var err error
				id, err = l.allocateSplit(c, arg)
				if err != nil {
					return 0, err
				}
				ok = true
			}
			if !ok && arg.Type == "ArrayLit" && (want == "string" || want == "bool" || want == "i32") {
				var err error
				id, err = l.inlineSliceArgument(c, arg, want)
				if err != nil {
					return 0, err
				}
				ok = true
			}
			if !ok || l.sliceType(id) != want {
				return 0, fmt.Errorf("slice argument requires a compatible named slice or checked literal")
			}
			if borrowed == nil {
				borrowed = make(map[int]int)
			}
			borrowed[pos], argv[pos] = id, -1
		} else if p.VarType == "bool" {
			word, err := l.boolArgument(c, &n.Args[i], depth+1)
			if err != nil {
				return 0, err
			}
			argv[pos] = word
		} else if p.VarType == "string" {
			slot, err := l.textOperand(c, &n.Args[i])
			if err != nil {
				return 0, err
			}
			if texts == nil {
				texts = make(map[int]int)
			}
			texts[pos], argv[pos] = slot, -1
		} else if width := aevFloatWidth(p.VarType); width != 0 {
			arg := &n.Args[i]
			if l.floatExprWidth(c, arg, 0) != width {
				return 0, fmt.Errorf("floating argument requires matching width")
			}
			v, err := l.exprFloat(c, arg, depth+1, width)
			if err != nil {
				return 0, err
			}
			argv[pos] = v
		} else {
			arg := &n.Args[i]
			if p.VarType == "i64" && arg.Type == "Number" {
				v, err := l.i64Literal(c, arg.Value)
				if err != nil {
					return 0, err
				}
				argv[pos] = v
				continue
			}
			integerExpr := l.expr
			if p.VarType == "i32" {
				if arg.Type == "Number" {
					v, err := l.i32Operand(c, arg, depth+1)
					if err != nil {
						return 0, err
					}
					argv[pos] = v
					continue
				}
				if !l.isI32Expr(c, arg, depth+1) {
					return 0, fmt.Errorf("i32 arguments require explicit i32 expressions")
				}
				integerExpr = l.exprI32
			} else if p.VarType == "u32" {
				if !l.isU32Expr(c, arg, depth+1) {
					return 0, fmt.Errorf("u32 arguments require explicit u32 expressions")
				}
				integerExpr = l.exprU32
			} else if p.VarType == "u64" {
				if !l.isU64Expr(c, arg, depth+1) {
					return 0, fmt.Errorf("u64 arguments require explicit u64 expressions")
				}
				integerExpr = l.exprU64
			}
			v, err := integerExpr(c, arg, depth+1)
			if err != nil {
				return 0, err
			}
			argv[pos] = v
		}
	}
	if words > 0 {
		if refs == nil {
			refs = make(map[int]CellRef, words)
		}
		for i := 0; i < resultLanes; i++ {
			pos := argumentWords + i
			argv[pos] = -1
			refs[pos] = CellRef{Index: outBase + i}
		}
	}
	b := &l.flow.Blocks[c.block]
	j := len(b.Values)
	if j+b.Params >= 256 {
		return 0, fmt.Errorf("bridge value limit reached")
	}
	if b.Calls == nil {
		b.Calls = make(map[int]DirectCall)
	}
	b.Calls[j] = DirectCall{Callee: callee, Args: argv, Refs: refs, Slices: borrowed, Texts: texts, SliceOut: sliceOut[0], SliceOut2: sliceOut[1], SliceOut3: sliceOut[2], SliceOut4: sliceOut[3], TextOut: textOut, PackedRecordWords: packedWords}
	b.Values = append(b.Values, Inst{Op: Call})
	return b.Params + j, nil
}
