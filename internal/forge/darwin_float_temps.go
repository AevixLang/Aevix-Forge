package forge

// Short-lived float SSA stays in v2-v7 in blocks without returning calls.
// v0/v1 are instruction scratch; call operands and returns keep stack
// homes. All float SSA is block local, including when a block has branches.
// Only verified instructions are accepted by the emitter.
func darwinFloatTemps(b Block, void bool) (regs [256]int) {
	var last [256]int
	for j, v := range b.Values {
		at := j + 1
		op, _ := fpWidthOp(v.Op)
		switch op {
		case StoreF64:
			last[v.B] = at
		case AddF64, SubF64, MulF64, DivF64, CmpF64:
			last[v.A], last[v.B] = at, at
		case NegF64, SqrtF64, FloorF64, CeilF64:
			last[v.A] = at
		case F64Const, LoadF64, Const, LoadCell, StoreCell,
			Add, Sub, Mul, Eq, Ult, Slt, SignI32, ZeroU32, Slt32:
			// No returning calls or floating operands.
		default:
			return regs
		}
	}
	var busy [6]int
	for j, v := range b.Values {
		id, at := b.Params+j, j+1
		if last[id] <= at || (!void && b.End.Op == Ret && b.End.Value == id) {
			continue
		}
		op, _ := fpWidthOp(v.Op)
		switch op {
		case F64Const, LoadF64, AddF64, SubF64, MulF64, DivF64, NegF64, SqrtF64, FloorF64, CeilF64:
			for reg, until := range busy {
				if until <= at {
					regs[id], busy[reg] = 2+reg, last[id]
					break
				}
			}
		}
	}
	return regs
}

// darwinForwardFloatLoads uses a native cell register as the loaded SSA value,
// only when the cell cannot be written between the load and its final read.
// The caller supplies the block-local FP temporaries, which the ordinary
// allocator leaves empty for blocks with calls or unrecognized operands.
func darwinForwardFloatLoads(b Block, regs *[256]int, cells *[64]int) {
	var last [256]int
	var nextStore [64]int
	for _, edge := range []Edge{b.End.Yes, b.End.No} {
		for _, arg := range edge.Args {
			last[arg] = len(b.Values) + 1
		}
	}
	if b.End.Op == Ret {
		last[b.End.Value] = len(b.Values) + 1
	}
	for j := len(b.Values) - 1; j >= 0; j-- {
		v := b.Values[j]
		id, at := b.Params+j, j+1
		mark := func(x int) {
			if last[x] == 0 {
				last[x] = at
			}
		}
		op, _ := fpWidthOp(v.Op)
		switch op {
		case StoreF64:
			mark(v.B)
			nextStore[v.A] = at
		case AddF64, SubF64, MulF64, DivF64, CmpF64:
			mark(v.A)
			mark(v.B)
		case NegF64, SqrtF64, FloorF64, CeilF64:
			mark(v.A)
		case LoadF64:
			if regs[id] != 0 && cells[v.A] != 0 && last[id] > at && last[id] <= len(b.Values) &&
				(nextStore[v.A] == 0 || nextStore[v.A] >= last[id]) {
				regs[id] = cells[v.A]
			}
		}
	}
}
