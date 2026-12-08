package forge

// darwinBlockTemps gives a few block-local SSA results caller-saved homes.
// ABI parameters and edge destinations remain stack slots. A whitelist
// prevents values from straddling a call; checked div/rem only call on the
// nonreturning trap path, as does checked indexing. x13-x15 are disjoint from instruction and edge
// scratch registers. Until there is a cross-block allocator, overflow falls
// back to the existing stack slot for the full lifetime.
func darwinBlockTemps(b Block, void bool) (regs [256]int) {
	var last [256]int
	for j, v := range b.Values {
		at := j + 1
		switch v.Op {
		case Const, LoadCell, CopyArray, LenSlice, ArgCount:
		case StoreCell, SignI32, CheckI32, ZeroU32, CheckU32, CheckU8, CheckNonnegative, CheckIndex, LoadElement, CheckSliceIndex, LoadSliceElement:
			last[v.A] = at
		case StoreElement, StoreSliceElement, Add, Sub, Mul, Eq, Ult, Slt, SDiv, SRem, SDiv32, SRem32, UDiv32, UDiv64, URem32, Slt32:
			last[v.A], last[v.B] = at, at
		default:
			return regs
		}
	}
	end := len(b.Values) + 1
	if b.End.Op == Branch || b.End.Op == Exit || (b.End.Op == Ret && !void) {
		last[b.End.Value] = end
	}
	if b.End.Op == Jump || b.End.Op == Branch {
		for _, v := range b.End.Yes.Args {
			last[v] = end
		}
	}
	if b.End.Op == Branch {
		for _, v := range b.End.No.Args {
			last[v] = end
		}
	}
	var busyUntil [3]int
	for j := range b.Values {
		id, at := b.Params+j, j+1
		if last[id] <= at {
			continue
		}
		for r, until := range busyUntil {
			// Operands are read before the destination is written.
			if until <= at {
				regs[id] = 13 + r
				busyUntil[r] = last[id]
				break
			}
		}
	}
	return regs
}
