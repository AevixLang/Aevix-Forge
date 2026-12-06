package forge

import (
	"encoding/json"
	"fmt"
)

type aevNode struct {
	Callee                 string
	Args                   []aevNode
	Type                   string
	Name                   string
	VarType                string `json:"var_type"`
	ReturnType             string `json:"return_type"`
	IsRef                  bool   `json:"is_ref"`
	Op                     string
	Value                  json.RawMessage
	Left, Right, Condition *aevNode
	Params, Body           []aevNode
	ThenBody               []aevNode `json:"then_body"`
	ElseBody               []aevNode `json:"else_body"`
}

// LowerCheckedAevix decodes the schema-7 output after the native checker
// has accepted the exact source snapshot. It recognizes only scalar modules.
func LowerCheckedAevix(data []byte, name string) (Module, error) {
	if len(data) > 256<<10 {
		return Module{}, fmt.Errorf("AST exceeds bridge limit")
	}
	var ast struct {
		Type          string
		SchemaVersion int
		Body          []aevNode
	}
	if err := json.Unmarshal(data, &ast); err != nil {
		return Module{}, fmt.Errorf("read checked AST: %w", err)
	}
	if ast.SchemaVersion != 7 || ast.Type != "Program" || len(ast.Body) < 1 || len(ast.Body) > 32 {
		return Module{}, fmt.Errorf("unsupported Aevix module: expected schema 7 and 1 to 32 functions")
	}
	symbols := make(map[string]int, len(ast.Body))
	for i, fn := range ast.Body {
		_, duplicate := symbols[fn.Name]
		if duplicate || fn.Type != "FuncDecl" || fn.Name == "" || fn.ReturnType != "i64" || len(fn.Params) > 8 || len(fn.Body) != 1 {
			return Module{}, fmt.Errorf("unsupported Aevix function shape: expected one statement and scalar i64 ABI")
		}
		symbols[fn.Name] = i
	}
	entry, ok := symbols[name]
	if !ok {
		return Module{}, fmt.Errorf("entry function %q not found", name)
	}
	m := Module{Entry: entry, Functions: make([]Flow, len(ast.Body))}
	for i, fn := range ast.Body {
		flow, err := lowerAevixFunction(fn, symbols, ast.Body)
		if err != nil {
			return Module{}, fmt.Errorf("%s: %w", fn.Name, err)
		}
		m.Functions[i] = flow
	}
	return m, m.Verify()
}

func lowerAevixFunction(fn aevNode, symbols map[string]int, decls []aevNode) (Flow, error) {
	locals := make(map[string]int, len(fn.Params))
	for i, p := range fn.Params {
		_, duplicate := locals[p.Name]
		if p.Type != "Param" || p.Name == "" || p.VarType != "i64" || p.IsRef || duplicate {
			return Flow{}, fmt.Errorf("unsupported Aevix parameter: expected distinct by-value i64")
		}
		locals[p.Name] = i
	}
	unary := func(b *Block, n *aevNode, depth int, recur func(*Block, *aevNode, int) (int, error)) (int, error) {
		if n == nil || depth > 32 || len(b.Values)+b.Params >= 256 {
			return 0, fmt.Errorf("missing expression or bridge limit reached")
		}
		if n.Type == "Variable" {
			var id string
			if err := json.Unmarshal(n.Value, &id); err != nil {
				return 0, fmt.Errorf("invalid variable")
			}
			if v, ok := locals[id]; ok {
				return v, nil
			}
			return 0, fmt.Errorf("unsupported variable %q", id)
		}
		if n.Type == "Call" {
			callee, ok := symbols[n.Callee]
			if !ok || len(n.Args) != len(decls[callee].Params) {
				return 0, fmt.Errorf("unsupported Aevix call to %q", n.Callee)
			}
			argv := make([]int, len(n.Args))
			for i := range n.Args {
				v, err := recur(b, &n.Args[i], depth+1)
				if err != nil {
					return 0, err
				}
				argv[i] = v
			}
			j := len(b.Values)
			if j+b.Params >= 256 {
				return 0, fmt.Errorf("bridge value limit reached")
			}
			if b.Calls == nil {
				b.Calls = make(map[int]DirectCall)
			}
			b.Calls[j] = DirectCall{Callee: callee, Args: argv}
			b.Values = append(b.Values, Inst{Op: Call})
			return b.Params + j, nil
		}
		var op Op
		switch n.Type {
		case "Add":
			op = Add
		case "Sub":
			op = Sub
		case "Mul":
			op = Mul
		default:
			return 0, fmt.Errorf("unsupported Aevix expression %q", n.Type)
		}
		a, err := recur(b, n.Left, depth+1)
		if err != nil {
			return 0, err
		}
		c, err := recur(b, n.Right, depth+1)
		if err != nil {
			return 0, err
		}
		if len(b.Values)+b.Params >= 256 {
			return 0, fmt.Errorf("bridge value limit reached")
		}
		id := b.Params + len(b.Values)
		b.Values = append(b.Values, Inst{Op: op, A: a, B: c})
		return id, nil
	}
	var expr func(*Block, *aevNode, int) (int, error)
	expr = func(b *Block, n *aevNode, depth int) (int, error) { return unary(b, n, depth, expr) }
	emitReturn := func(body []aevNode) (Block, error) {
		b := Block{Params: len(fn.Params)}
		if len(body) != 1 || body[0].Type != "Return" {
			return b, fmt.Errorf("unsupported branch: expected a single return")
		}
		var n aevNode
		if err := json.Unmarshal(body[0].Value, &n); err != nil {
			return b, fmt.Errorf("return requires an expression")
		}
		v, err := expr(&b, &n, 0)
		b.End = Term{Op: Ret, Value: v}
		return b, err
	}
	if fn.Body[0].Type == "Return" {
		ret, err := emitReturn(fn.Body)
		if err != nil {
			return Flow{}, err
		}
		f := Flow{Blocks: []Block{ret}}
		return f, nil
	}
	cond := fn.Body[0].Condition
	if fn.Body[0].Type != "If" || cond == nil || cond.Type != "CmpOp" || (cond.Op != "<" && cond.Op != "==") {
		return Flow{}, fmt.Errorf("unsupported Aevix statement or comparison")
	}
	b := Block{Params: len(fn.Params)}
	a, err := expr(&b, cond.Left, 0)
	if err != nil {
		return Flow{}, err
	}
	c, err := expr(&b, cond.Right, 0)
	if err != nil {
		return Flow{}, err
	}
	op := Slt
	if cond.Op == "==" {
		op = Eq
	}
	v := b.Params + len(b.Values)
	b.Values = append(b.Values, Inst{Op: op, A: a, B: c})
	args := make([]int, b.Params)
	for i := range args {
		args[i] = i
	}
	b.End = Term{Op: Branch, Value: v, Yes: Edge{To: 1, Args: args}, No: Edge{To: 2, Args: args}}
	yes, err := emitReturn(fn.Body[0].ThenBody)
	if err != nil {
		return Flow{}, err
	}
	no, err := emitReturn(fn.Body[0].ElseBody)
	if err != nil {
		return Flow{}, err
	}
	f := Flow{Blocks: []Block{b, yes, no}}
	return f, nil
}
