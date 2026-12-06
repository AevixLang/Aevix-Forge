package forge

// Optimize folds two-constant integer operations and removes unused values.
// This IR has no effects or traps; these rules must be reconsidered when it gains either.
func Optimize(p Program) (Program, error) {
	if err := p.Verify(); err != nil {
		return Program{}, err
	}
	folded := append([]Inst(nil), p.Values...)
	for i, v := range folded {
		if v.Op != Add && v.Op != Sub && v.Op != Mul {
			continue
		}
		a, b := folded[v.A], folded[v.B]
		if a.Op != Const || b.Op != Const {
			continue
		}
		var n int64
		switch v.Op {
		case Add:
			n = a.Imm + b.Imm
		case Sub:
			n = a.Imm - b.Imm
		case Mul:
			n = a.Imm * b.Imm
		}
		folded[i] = Inst{Op: Const, Imm: n}
	}
	live := make([]bool, len(folded))
	live[p.Result] = true
	for i := len(folded) - 1; i >= 0; i-- {
		v := folded[i]
		if live[i] && (v.Op == Add || v.Op == Sub || v.Op == Mul) {
			live[v.A], live[v.B] = true, true
		}
	}
	indexes := make([]int, len(folded))
	result := Program{Arity: p.Arity}
	for i, v := range folded {
		if !live[i] {
			continue
		}
		indexes[i] = len(result.Values)
		if v.Op == Add || v.Op == Sub || v.Op == Mul {
			v.A, v.B = indexes[v.A], indexes[v.B]
		}
		result.Values = append(result.Values, v)
	}
	result.Result = indexes[p.Result]
	if err := result.Verify(); err != nil {
		return Program{}, err
	}
	return result, nil
}
