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
		case NegF64, SqrtF64:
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
		case F64Const, LoadF64, AddF64, SubF64, MulF64, DivF64, NegF64, SqrtF64:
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
