package forge

import "fmt"

// DirectCall identifies a module-local function and its word operands.
type DirectCall struct {
	Callee int
	Args   []int
}

// Module has one exported entry, bounded functions, and no undefined/imported
// symbols. All signatures in this slice are (word, ...) -> word.
type Module struct {
	Functions []Flow
	Entry     int
}

func (m Module) Verify() error {
	if len(m.Functions) < 1 || len(m.Functions) > 32 || m.Entry < 0 || m.Entry >= len(m.Functions) {
		return fmt.Errorf("expected 1 to 32 functions with a valid module entry")
	}
	var arities [32]int
	for i, f := range m.Functions {
		if len(f.Blocks) == 0 || f.Blocks[0].Params < 0 || f.Blocks[0].Params > 8 {
			return fmt.Errorf("function %d: invalid entry parameters", i)
		}
		arities[i] = f.Blocks[0].Params
	}
	for i, f := range m.Functions {
		if err := f.verify(arities[:len(m.Functions)]); err != nil {
			return fmt.Errorf("function %d: %w", i, err)
		}
	}
	return nil
}
