package forge

import "fmt"

// DirectCall identifies a module-local function and its word operands.
type DirectCall struct {
	Callee int
	Args   []int // -1 at positions supplied by Refs
	Refs   map[int]CellRef
}

// Module has one exported entry, bounded functions, and no undefined/imported
// symbols. All signatures in this slice are (word, ...) -> word.
// CellRef selects either a Forge-owned zeroed i64 frame slot or the
// pointee of a checked incoming reference. It is not a word value.
type CellRef struct {
	Index    int
	Incoming bool
}
type callSig struct {
	arity int
	refs  uint8
}

type Module struct {
	Functions []Flow
	Entry     int
	Program   bool
}

func (m Module) Verify() error {
	if len(m.Functions) < 1 || len(m.Functions) > 32 || m.Entry < 0 || m.Entry >= len(m.Functions) {
		return fmt.Errorf("expected 1 to 32 functions with a valid module entry")
	}
	var signatures [32]callSig
	if m.Functions[m.Entry].RefMask != 0 {
		return fmt.Errorf("exported entry cannot currently take references")
	}
	for i, f := range m.Functions {
		if len(f.Blocks) == 0 || f.Blocks[0].Params < 0 || f.Blocks[0].Params > 8 {
			return fmt.Errorf("function %d: invalid entry parameters", i)
		}
		arity := f.Blocks[0].Params
		if uint16(f.RefMask)>>arity != 0 {
			return fmt.Errorf("function %d: reference mask exceeds signature", i)
		}
		if m.Program && i == m.Entry && arity != 0 {
			return fmt.Errorf("program entry must take no arguments")
		}
		signatures[i] = callSig{arity, f.RefMask}
	}
	for i, f := range m.Functions {
		if err := f.verify(signatures[:len(m.Functions)], m.Program && i == m.Entry); err != nil {
			return fmt.Errorf("function %d: %w", i, err)
		}
	}
	return nil
}
