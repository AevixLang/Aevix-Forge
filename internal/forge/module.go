package forge

import "fmt"

// Keep the direct two-word transport for small signatures. The wide path
// creates caller-owned (pointer,length) pairs that the callee snapshots.
const maxPrivateArgumentLanes = 9

func (f Flow) packedTextArguments() bool {
	return f.Blocks[0].Params+len(f.TextParams) > maxPrivateArgumentLanes
}

const maxModuleFunctions = 128

// DirectCall identifies a module-local function and its checked operands.
type DirectCall struct {
	PackedRecordWords int // span passed in the last hidden local reference, or zero
	Callee            int
	Args              []int // -1 at positions supplied by Refs, Slices or Texts
	Refs              map[int]CellRef
	Slices            map[int]int // argument position to caller-owned descriptor
	Texts             map[int]int // argument position to caller-owned string slot
	TextOut           int         // one-based caller text destination, or zero
	SliceOut2         int         // second result, one-based; zero when absent
	SliceOut4         int         // fourth result, one-based; zero when absent
	SliceOut3         int         // third result, one-based; zero when absent
	SliceOut          int         // zero or one plus the caller-owned returned descriptor
}

func (c DirectCall) sliceOutputs() [maxPrivateSliceResults]int {
	return [...]int{c.SliceOut, c.SliceOut2, c.SliceOut3, c.SliceOut4}
}

// Module has one exported entry, bounded functions, and no undefined/imported
// symbols. Private signatures may borrow checked slice and string descriptors.
// CellRef selects either a Forge-owned zeroed i64 frame slot or the
// pointee of a checked incoming reference. It is not a word value.
type CellRef struct {
	Field    int // word offset; only valid on the final packed record result reference
	Index    int
	Incoming bool
}
type callSig struct {
	packedRecordWords int
	arity             int
	refs              uint8
	slices            [8]uint8 // one-based element kind at each borrowed argument
	sliceRefs         uint8    // logical positions receiving writable descriptor addresses
	mutableText       uint8    // logical positions receiving writable borrowed string slices
	texts             uint8
	void              bool
	f32, f64          uint8
	floatResult       int
	sliceResult       uint8
	textResult        bool
	sliceResult2      uint8
	sliceResult4      uint8
	sliceResult3      uint8
}

type Module struct {
	Native    map[int]NativeThunk // verifier-owned C ABI adapter slots
	Functions []Flow
	Entry     int
	Program   bool
}

func (m Module) Verify() error {
	if len(m.Functions) < 1 || len(m.Functions) > maxModuleFunctions || m.Entry < 0 || m.Entry >= len(m.Functions) {
		return fmt.Errorf("expected 1 to %d functions with a valid module entry", maxModuleFunctions)
	}
	if err := m.verifyNativeThunks(); err != nil {
		return err
	}
	var signatures [maxModuleFunctions]callSig
	if f := m.Functions[m.Entry]; f.TextResult || f.SliceResult != 0 || f.Void || f.RefMask != 0 || len(f.SliceParams) != 0 || len(f.TextParams) != 0 || f.I32Args != 0 || f.I32Result || f.U32Args != 0 || f.U32Result || f.U64Args != 0 || f.U64Result || f.F32Args|f.F64Args != 0 || f.FloatResult != 0 {
		return fmt.Errorf("exported entry requires word return and by-value word parameters")
	}
	for i, f := range m.Functions {
		if len(f.Blocks) == 0 || f.Blocks[0].Params < 0 || f.Blocks[0].Params > 8 {
			return fmt.Errorf("function %d: invalid entry parameters", i)
		}
		arity := f.Blocks[0].Params
		if w := f.PackedRecordWords; w != 0 &&
			(w < 2 || w > maxPrivateRecordWords || !m.Program || i == m.Entry || arity == 0 ||
				f.RefMask&(1<<(arity-1)) == 0 || !(f.Void || f.TextResult || f.SliceResult != 0)) {
			return fmt.Errorf("function %d: invalid packed record destination signature", i)
		}
		if uint16(f.RefMask)>>arity != 0 {
			return fmt.Errorf("function %d: reference mask exceeds signature", i)
		}
		narrow := f.I32Args | f.U32Args
		if uint16(narrow)>>arity != 0 || narrow&f.RefMask != 0 || f.I32Args&f.U32Args != 0 ||
			(f.I32Result && f.U32Result) || (f.Void && (f.I32Result || f.U32Result)) {
			return fmt.Errorf("function %d: invalid 32-bit call boundary", i)
		}
		floats := f.F32Args | f.F64Args
		if uint16(floats)>>arity != 0 || floats&(narrow|f.RefMask) != 0 || f.F32Args&f.F64Args != 0 ||
			(f.FloatResult != 0 && (f.Void || f.I32Result || f.U32Result || (f.FloatResult != 32 && f.FloatResult != 64))) {
			return fmt.Errorf("function %d: invalid floating call boundary", i)
		}
		if uint16(f.U64Args)>>arity != 0 || f.U64Args&(narrow|floats|f.RefMask) != 0 ||
			(f.U64Result && (f.Void || f.I32Result || f.U32Result || f.FloatResult != 0)) {
			return fmt.Errorf("function %d: invalid unsigned 64-bit call boundary", i)
		}
		if m.Program && i == m.Entry && arity != 0 {
			return fmt.Errorf("program entry must take no arguments")
		}
		if f.SliceResult > sliceBool || f.SliceResult2 > sliceBool || f.SliceResult3 > sliceBool || f.SliceResult4 > sliceBool {
			return fmt.Errorf("function %d: invalid slice result element kind", i)
		}
		if f.SliceResult2 != 0 && f.SliceResult == 0 {
			return fmt.Errorf("function %d: second slice requires a first result", i)
		}
		if f.SliceResult3 != 0 && f.SliceResult2 == 0 {
			return fmt.Errorf("function %d: third slice requires a second result", i)
		}
		if f.SliceResult4 != 0 && (f.SliceResult3 == 0 || f.TextResult) {
			return fmt.Errorf("function %d: fourth slice requires three earlier outputs and no text output", i)
		}
		if f.SliceResult != 0 && (!m.Program || f.Void || f.I32Result || f.U32Result || f.U64Result || f.FloatResult != 0) {
			return fmt.Errorf("function %d: incompatible private slice return", i)
		}
		if f.TextResult && (!m.Program || f.Void || f.I32Result || f.U32Result || f.U64Result || f.FloatResult != 0) {
			return fmt.Errorf("function %d: incompatible private string result", i)
		}
		sig := callSig{arity: arity, packedRecordWords: f.PackedRecordWords, refs: f.RefMask, void: f.Void, f32: f.F32Args, f64: f.F64Args, floatResult: f.FloatResult, sliceResult: f.SliceResult, sliceResult2: f.SliceResult2, sliceResult3: f.SliceResult3, sliceResult4: f.SliceResult4, textResult: f.TextResult}
		var borrowed uint8
		for pos, descriptor := range f.SliceParams {
			if pos < 0 || pos >= arity || (f.RefMask|narrow|floats|f.U64Args)&(1<<pos) != 0 ||
				descriptor < 0 || descriptor >= f.Slices || descriptor >= 8 ||
				borrowed&(1<<descriptor) != 0 || f.SliceOwners[descriptor] != 0 || (!m.Program && f.isTextSlice(descriptor)) {
				return fmt.Errorf("function %d: invalid borrowed slice parameter", i)
			}
			borrowed |= 1 << descriptor
			sig.slices[pos] = f.sliceKind(descriptor)
			if f.isSliceRef(descriptor) {
				sig.sliceRefs |= 1 << pos
			}
			if f.MutableTextParams&(1<<descriptor) != 0 {
				sig.mutableText |= 1 << pos
			}
		}
		if f.SliceRefParams&^borrowed != 0 || f.SliceRefParams&f.SliceViews != 0 || f.SliceRefParams&f.SliceText&^f.MutableTextParams != 0 {
			return fmt.Errorf("function %d: slice reference must be a writable incoming descriptor", i)
		}
		if f.MutableTextParams&^(borrowed&f.SliceText) != 0 {
			return fmt.Errorf("function %d: writable text slice must be an incoming string descriptor", i)
		}
		var textSlots uint64
		for pos, slot := range f.TextParams {
			if _, slice := f.SliceParams[pos]; !m.Program || pos < 0 || pos >= arity || slice ||
				(f.RefMask|narrow|floats|f.U64Args)&(1<<pos) != 0 || slot < 0 || slot >= f.Cells || slot >= 64 ||
				f.TextCells&(uint64(1)<<slot) == 0 || f.TextOwners[slot] != 0 || textSlots&(uint64(1)<<slot) != 0 {
				return fmt.Errorf("function %d: invalid borrowed string parameter", i)
			}
			textSlots |= uint64(1) << slot
			sig.texts |= 1 << pos
		}
		signatures[i] = sig
	}
	for i, f := range m.Functions {
		if _, ok := m.Native[i]; ok {
			continue
		}
		if err := f.verify(signatures[:len(m.Functions)], m.Program); err != nil {
			return fmt.Errorf("function %d: %w", i, err)
		}
	}
	return nil
}
