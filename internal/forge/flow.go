package forge

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	Eq Op = Mul + 1 + iota
	Ult
	Slt
	Call
)

type TermOp uint8

const (
	Ret TermOp = iota + 1
	Jump
	Branch
)

type Edge struct {
	To   int
	Args []int
}
type Term struct {
	Op      TermOp
	Value   int
	Yes, No Edge
}
type Block struct {
	Params int
	Values []Inst
	Calls  map[int]DirectCall // indexed by instruction position, not value ID
	End    Term
}
type Flow struct{ Blocks []Block }

// Verify uses block-local SSA namespaces. A reference can only see a block's
// parameters and prior definitions. Passing a value to another block must go
// through an explicit edge, so definition dominance holds by construction.
func (f Flow) Verify() error { return f.verify(nil) }

func (f Flow) verify(arities []int) error {
	if len(f.Blocks) < 1 || len(f.Blocks) > 64 {
		return fmt.Errorf("expected 1 to 64 blocks")
	}
	total := 0
	for i, b := range f.Blocks {
		if b.Params < 0 || b.Params > 8 {
			return fmt.Errorf("block %d: expected 0 to 8 word parameters", i)
		}
		total += len(b.Values)
		if b.Params+len(b.Values) > 256 || total > 256 {
			return fmt.Errorf("block %d: value limit exceeded", i)
		}
		var kinds [256]bool // false is a word, true is a comparison result
		callCount := 0
		for j, v := range b.Values {
			here := b.Params + j
			switch v.Op {
			case Const:
			case Call:
				target, ok := b.Calls[j]
				if !ok || target.Callee < 0 || target.Callee >= len(arities) {
					return fmt.Errorf("block %d value %d: call requires a resolved module target", i, here)
				}
				if len(target.Args) != arities[target.Callee] {
					return fmt.Errorf("block %d value %d: call argument count mismatch", i, here)
				}
				for _, arg := range target.Args {
					if arg < 0 || arg >= here || kinds[arg] {
						return fmt.Errorf("block %d value %d: call needs prior word operands", i, here)
					}
				}
				callCount++
			case Add, Sub, Mul, Eq, Ult, Slt:
				if v.A < 0 || v.B < 0 || v.A >= here || v.B >= here || kinds[v.A] || kinds[v.B] {
					return fmt.Errorf("block %d value %d: expected earlier word operands", i, here)
				}
				kinds[here] = v.Op >= Eq
			default:
				return fmt.Errorf("block %d value %d: unsupported instruction", i, here)
			}
		}
		if callCount != len(b.Calls) {
			return fmt.Errorf("block %d: extraneous call descriptor", i)
		}
		limit := b.Params + len(b.Values)
		value := func(v int, isBool bool) bool { return v >= 0 && v < limit && kinds[v] == isBool }
		check := func(e Edge) error {
			if e.To <= 0 || e.To >= len(f.Blocks) {
				return fmt.Errorf("block %d: invalid target %d (entry cannot be targeted)", i, e.To)
			}
			if len(e.Args) != f.Blocks[e.To].Params {
				return fmt.Errorf("block %d: arity mismatch for block %d", i, e.To)
			}
			for _, v := range e.Args {
				if !value(v, false) {
					return fmt.Errorf("block %d: edge argument must be a defined word", i)
				}
			}
			return nil
		}
		t := b.End
		switch t.Op {
		case Ret:
			if !value(t.Value, false) {
				return fmt.Errorf("block %d: ret requires a word", i)
			}
		case Jump:
			if err := check(t.Yes); err != nil {
				return err
			}
		case Branch:
			if !value(t.Value, true) {
				return fmt.Errorf("block %d: br requires a comparison result", i)
			}
			if err := check(t.Yes); err != nil {
				return err
			}
			if err := check(t.No); err != nil {
				return err
			}
		default:
			return fmt.Errorf("block %d: missing terminator", i)
		}
	}
	var seen [64]bool
	var queue [64]int
	count := 1
	seen[0] = true
	for i := 0; i < count; i++ {
		end := f.Blocks[queue[i]].End
		add := func(next int) {
			if !seen[next] {
				seen[next] = true
				queue[count] = next
				count++
			}
		}
		if end.Op != Ret {
			add(end.Yes.To)
		}
		if end.Op == Branch {
			add(end.No.To)
		}
	}
	if count != len(f.Blocks) {
		return fmt.Errorf("unreachable block")
	}
	return nil
}

// ParseFlow reads Forge IR v1. The input is capped before tokenization.
func ParseFlow(src []byte) (Flow, error) {
	if len(src) > 64<<10 {
		return Flow{}, fmt.Errorf("IR exceeds 65536 bytes")
	}
	var f Flow
	header := false
	total := 0
	for i, line := range strings.Split(string(src), "\n") {
		fields := strings.Fields(strings.SplitN(line, "#", 2)[0])
		if len(fields) == 0 {
			continue
		}
		err := func() error {
			if !header {
				if len(fields) != 2 || fields[0] != "forge-ir" || fields[1] != "1" {
					return fmt.Errorf("expected forge-ir 1")
				}
				header = true
				return nil
			}
			if fields[0] == "block" {
				if len(fields) != 3 || len(f.Blocks) >= 64 {
					return fmt.Errorf("expected block ID PARAMS; limit 64")
				}
				n, err := strconv.Atoi(fields[1])
				if err != nil || n != len(f.Blocks) {
					return fmt.Errorf("blocks must be numbered consecutively from zero")
				}
				argc, err := strconv.Atoi(fields[2])
				if err != nil || argc < 0 || argc > 8 {
					return fmt.Errorf("invalid block parameter count")
				}
				f.Blocks = append(f.Blocks, Block{Params: argc})
				return nil
			}
			if len(f.Blocks) == 0 {
				return fmt.Errorf("expected block")
			}
			b := &f.Blocks[len(f.Blocks)-1]
			if b.End.Op != 0 {
				return fmt.Errorf("unexpected instruction after terminator")
			}
			edge := func(a []string) (Edge, error) {
				if len(a) == 0 || len(a) > 9 {
					return Edge{}, fmt.Errorf("expected a target followed by up to eight arguments")
				}
				to, err := strconv.Atoi(a[0])
				if err != nil {
					return Edge{}, fmt.Errorf("invalid target")
				}
				e := Edge{To: to}
				for _, s := range a[1:] {
					v, err := id(s)
					if err != nil {
						return Edge{}, err
					}
					e.Args = append(e.Args, v)
				}
				return e, nil
			}
			switch fields[0] {
			case "ret":
				if len(fields) != 2 {
					return fmt.Errorf("expected ret %%N")
				}
				v, err := id(fields[1])
				if err != nil {
					return err
				}
				b.End = Term{Op: Ret, Value: v}
				return nil
			case "jmp":
				e, err := edge(fields[1:])
				if err != nil {
					return err
				}
				b.End = Term{Op: Jump, Yes: e}
				return nil
			case "br":
				if len(fields) < 5 {
					return fmt.Errorf("expected br %%COND TARGET ... else TARGET ...")
				}
				v, err := id(fields[1])
				if err != nil {
					return err
				}
				sep := -1
				for j := 2; j < len(fields); j++ {
					if fields[j] == "else" {
						sep = j
						break
					}
				}
				if sep < 0 {
					return fmt.Errorf("missing else")
				}
				yes, err := edge(fields[2:sep])
				if err != nil {
					return err
				}
				no, err := edge(fields[sep+1:])
				if err != nil {
					return err
				}
				b.End = Term{Op: Branch, Value: v, Yes: yes, No: no}
				return nil
			}
			if len(fields) < 4 || fields[1] != "=" || total >= 256 {
				return fmt.Errorf("expected a value definition (limit 256)")
			}
			n, err := id(fields[0])
			if err != nil || n != b.Params+len(b.Values) {
				return fmt.Errorf("expected next block-local definition %%%d", b.Params+len(b.Values))
			}
			var in Inst
			switch fields[2] {
			case "const":
				if len(fields) != 4 {
					return fmt.Errorf("expected const I64")
				}
				in.Op = Const
				in.Imm, err = strconv.ParseInt(fields[3], 10, 64)
				if err != nil {
					return fmt.Errorf("invalid constant")
				}
			default:
				if len(fields) != 5 {
					return fmt.Errorf("expected a binary operation")
				}
				switch fields[2] {
				case "add":
					in.Op = Add
				case "sub":
					in.Op = Sub
				case "mul":
					in.Op = Mul
				case "eq":
					in.Op = Eq
				case "ult":
					in.Op = Ult
				case "slt":
					in.Op = Slt
				default:
					return fmt.Errorf("unknown operation %q", fields[2])
				}
				in.A, err = id(fields[3])
				if err != nil {
					return err
				}
				in.B, err = id(fields[4])
				if err != nil {
					return err
				}
			}
			b.Values = append(b.Values, in)
			total++
			return nil
		}()
		if err != nil {
			return Flow{}, fmt.Errorf("line %d: %w", i+1, err)
		}
	}
	if !header {
		return Flow{}, fmt.Errorf("missing forge-ir 1 header")
	}
	if err := f.Verify(); err != nil {
		return Flow{}, err
	}
	return f, nil
}
