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
	LoadCell
	StoreCell
	SDiv
	SRem
	PrintWord
	PrintU64
	ArgCount
	ArgText
	FileOpen
	FileNext
	FileStatus
	FileClose
	StderrLine
	PrintText
	PrintTextCell
	SetText
	CopyText
	LenText
	ByteAt
	EqText
	ConcatText
	EpochBegin
	EpochEnd
	PrintSpace
	PrintLine
	SignI32
	CheckI32
	SDiv32
	SRem32
	Slt32
	ZeroU32
	CheckU32
	UDiv32
	UDiv64
	URem32
	CheckIndex        // A: word index interpreted as i32; Imm: array ID
	LoadElement       // A: checked index for the array in Imm
	StoreElement      // A: checked index, B: word value, Imm: array ID
	CopyArray         // A: destination array ID, B: source array ID
	AllocSlice        // A: full-width length word; Imm: private descriptor ID
	LenSlice          // Imm: descriptor ID
	CheckSliceIndex   // A: index word interpreted as i32; Imm: descriptor ID
	LoadSliceElement  // A: checked slice index; Imm: descriptor ID
	StoreSliceElement // A: checked slice index; B: word value; Imm: descriptor ID
	F64Const          // Imm: IEEE 754 bits
	LoadF64           // A: private floating cell
	StoreF64          // A: private floating cell, B: floating SSA operand
	AddF64
	SubF64
	MulF64
	DivF64
	NegF64
	CmpF64 // Imm: ordered comparison predicate
	PrintF64
	// Keep the binary32 instruction family in the same order as binary64.
	F32Const
	LoadF32
	StoreF32
	AddF32
	SubF32
	MulF32
	DivF32
	NegF32
	CmpF32
	PrintF32
	WidenF32
	NarrowF64
	SignedToF32
	SignedToF64
	UnsignedToF32
	UnsignedToF64
	FloatToI32 // truncate toward zero, then range-check; Imm is source width
	FloatToU32
	CheckNonnegative      // signed word must be in [0, MaxInt64]
	StringHash            // A: live byte string; returns a nonnegative i32 hash
	ParseTextI32          // A: live string slot containing a decimal prefix
	FormatIntegerText     // A: destination string slot; B: word; Imm: text integer format
	EqCharAtText          // A: source string, B: comparator, Imm: prior word index
	CharAtText            // A: destination string slot; B: source; Imm: prior index word
	SubstrText            // A: destination, B: source, Imm: packed start and count value IDs
	FileAtomicOpen        // A: live path string slot; returns an i32 handle or zero
	FilePut               // A: i32 handle; B: live payload string slot
	FileAtomicCommit      // A: i32 handle; consumes the staged writer
	FileReplace           // A: live path string slot; B: live payload string slot
	StdoutPut             // A: live payload string slot, without newline
	FileOpenChecked       // A: live path slot; positive handle or negated status
	LoadTextElement       // A: checked index, B: destination text slot, Imm: array ID
	StoreTextElement      // A: checked index, B: source text slot, Imm: array ID
	LoadTextSliceElement  // A: checked slice index; B: destination text slot; Imm: descriptor
	StoreTextSliceElement // A: checked slice index; B: source text slot; Imm: descriptor
	DirOpen               // A: live path string slot; B: word entry limit
	DirStatus             // A: word handle
	DirClose              // A: word handle
	DirNext               // A: arena text destination; B: word handle
	ConditionWord         // A: earlier boolean condition; Imm: 1 to invert
	StartsText            // A and B: live text slots; condition result
	ContainsText          // A and B: live text slots; condition result
	EndsText              // A and B: live text slots; condition result
	InitEmptySlice        // Imm: descriptor initialized to an empty typed slice
	InitSliceView         // A: source descriptor; Imm: fresh frame view descriptor
	RebindSliceView       // A: source descriptor; Imm: initialized frame view descriptor
	FileStdin             // no operands; returns a borrowed stdin stream handle
	FileContents          // A: arena text destination, B: handle value, Imm: byte limit value
	BytesToText           // A: destination string slot; B: u8[] descriptor; Imm: count value ID
	CheckU8               // A: prior word; guard unsigned byte range
	JoinText              // A: result string slot, B: separator slot, Imm: live string slice descriptor
	SplitText             // A: source string slot, B: separator slot, Imm: fresh string slice descriptor
	SqrtF64               // A: f64 operand; correctly rounded square root
	SelectTextLiteral     // A: live destination, B: ordinal, Imm: choice table id
	FloorF64              // A: f64 operand; round toward negative infinity
	CeilF64               // A: f64 operand; round toward positive infinity
	MathUnaryF64          // A: f64 operand; Imm indexes the approved unary libm functions
	PowF64                // A: f64 base; B: f64 exponent
	PrintTextIndex        // A: live text slot; B: signed i32 index, traps on bounds
	CopyFixedToSlice      // A: fixed array; Imm: immediately allocated numeric destination
)

// Both native emitters use these fixed symbols, never input-derived names.
var unaryMathSymbols = [...]string{"sin", "cos", "tan", "log", "exp"}

func fpWidthOp(op Op) (Op, bool) {
	if op >= F32Const && op <= PrintF32 {
		return op - (F32Const - F64Const), true
	}
	return op, false
}

const (
	fpEQ int64 = iota
	fpNE
	fpLT
	fpLE
	fpGT
	fpGE
)

// The Aevix arena allocator takes a signed 32-bit byte count.
func maxSliceLength(bytes int) int { return (1<<31 - 1) / bytes }

type TermOp uint8

const (
	Ret TermOp = iota + 1
	Jump
	Branch
	Exit
)

type Edge struct {
	To   int
	Args []int
}
type Term struct {
	Op      TermOp
	Value   int
	Text    int // mixed record text result cell, one-based
	Slice2  int // second returned descriptor, one-based; zero when absent
	Slice4  int // fourth returned descriptor, one-based; zero when absent
	Slice3  int // third returned descriptor, one-based; zero when absent
	Yes, No Edge
}
type Block struct {
	Params int
	Values []Inst
	Memory map[int]CellRef    // indexed by instruction position
	Calls  map[int]DirectCall // indexed by instruction position, not value ID
	End    Term
}
type Flow struct {
	PackedRecordWords int   // width of the final hidden result span
	I32Args           uint8 // private call boundary: arguments sign-extended from low 32 bits
	I32Result         bool  // returned word is sign-extended from low 32 bits
	U32Args           uint8 // private call boundary: arguments zero-extended from low 32 bits
	U32Result         bool  // returned word is zero-extended from low 32 bits
	U64Args           uint8 // private call boundary: unsigned machine words, without extension
	U64Result         bool
	Void              bool
	TextResult        bool     // Ret.Value refers to a root text cell, not a word
	SliceResult2      uint8    // a second owned descriptor in Term.Slice2
	SliceResult4      uint8    // a fourth owned descriptor in Term.Slice4
	SliceResult3      uint8    // a third owned descriptor in Term.Slice3
	SliceResult       uint8    // element kind of the owned descriptor returned in Ret.Value, or zero
	Texts             []string // function-local interned UTF-8 bytes, for program modules
	TextChoiceTables  [][]int  // each table maps finite ordinals to interned literal IDs
	TextCells         uint64
	TextParams        map[int]int // logical entry parameter to incoming string slot
	F64Cells          uint64      // floating cells have no word or reference access
	F32Args, F64Args  uint8       // private call boundary: checked floating bits
	FloatResult       int         // zero for non-floating signatures, otherwise 32 or 64
	F32Cells          uint64
	Epochs            int         // syntactic epoch sites, numbered from one
	TextOwners        map[int]int // cell to owner site; missing means root
	Blocks            []Block
	Cells             int
	TextArrayBases    map[int]int // array id to first of its consecutive text slots
	Arrays            []int       // lengths of fixed arrays
	F64Arrays         uint64      // fixed arrays whose slots contain verified f64 values
	Slices            int         // separately stored, non-addressable i64 slice descriptors
	SliceParams       map[int]int // logical entry parameter to incoming descriptor
	SliceOwners       map[int]int // descriptor to local epoch site; missing means root
	SliceRefParams    uint8       // borrowed descriptors passed by address, not backing storage
	SliceInitViews    uint8       // views first initialized by their own anonymous allocation
	SliceViews        uint8       // writable root descriptors; backing allocations stay owned
	SliceNarrow       uint8       // descriptors with 32-bit elements
	MutableTextParams uint8       // borrowed string descriptors allowed to receive caller-lifetime strings
	SliceText         uint8       // descriptors with pointer/length pairs; local only
	SliceScratch      uint8       // nested root u8 buffers restricted to nonescaping operations
	SliceBool         uint8       // packed one-byte canonical booleans
	SliceByte         uint8       // packed one-byte unsigned elements
	SliceUnsigned     uint8       // unsigned subset of the 32-bit elements
	RefMask           uint8
}

const (
	sliceI64 uint8 = iota + 1
	sliceI32
	sliceU32
	sliceString
	sliceU8
	sliceBool
)

func (f Flow) sliceKind(id int) uint8 {
	if f.SliceBool&(1<<id) != 0 {
		return sliceBool
	}
	if f.SliceByte&(1<<id) != 0 {
		return sliceU8
	}
	if f.isTextSlice(id) {
		return sliceString
	}
	if f.SliceUnsigned&(1<<id) != 0 {
		return sliceU32
	}
	if f.SliceNarrow&(1<<id) != 0 {
		return sliceI32
	}
	return sliceI64
}

func (f Flow) isBorrowedSlice(id int) bool {
	for _, param := range f.SliceParams {
		if param == id {
			return true
		}
	}
	return false
}

func (f Flow) isSliceRef(id int) bool { return f.SliceRefParams&(1<<id) != 0 }

func (f Flow) canRebindSlice(id int) bool {
	return (f.SliceRefParams|f.SliceViews)&(1<<id) != 0
}

func (f Flow) canWriteTextSlice(id int) bool {
	return !f.isBorrowedSlice(id) || f.MutableTextParams&(1<<id) != 0
}

func (f Flow) isTextSlice(id int) bool { return f.SliceText&(1<<id) != 0 }

func (f Flow) sliceElementBytes(id int) int {
	if (f.SliceByte|f.SliceBool)&(1<<id) != 0 {
		return 1
	}
	if f.isTextSlice(id) {
		return 16
	}
	if f.SliceNarrow&(1<<id) != 0 {
		return 4
	}
	return 8
}

// Verify uses block-local SSA namespaces. A reference can only see a block's
// parameters and prior definitions. Passing a value to another block must go
// through an explicit edge, so definition dominance holds by construction.
func (f Flow) Verify() error {
	if f.PackedRecordWords != 0 || f.SliceRefParams != 0 || f.MutableTextParams != 0 || f.TextResult || f.SliceResult != 0 || f.SliceResult2 != 0 || f.SliceResult3 != 0 || f.SliceResult4 != 0 || f.Void || f.RefMask != 0 || len(f.SliceParams) != 0 || len(f.TextParams) != 0 || f.I32Args != 0 || f.I32Result || f.U32Args != 0 || f.U32Result || f.U64Args != 0 || f.U64Result || f.F32Args|f.F64Args != 0 || f.FloatResult != 0 {
		return fmt.Errorf("standalone flow requires word return and by-value parameters")
	}
	return f.verify(nil, false)
}

const (
	maxNativeBlocks = 256
	maxNativeValues = 2048
)

func (f Flow) verify(signatures []callSig, allowPrint bool) error {
	// The text IR v1 limits are stable. Modules lowered from checked Aevix
	// have a separate, still bounded budget; block-local still fits 256 IDs.
	blockLimit, valueLimit := 64, 256
	if len(signatures) != 0 {
		blockLimit, valueLimit = maxNativeBlocks, maxNativeValues
	}
	if len(f.Blocks) < 1 || len(f.Blocks) > blockLimit {
		return fmt.Errorf("expected 1 to %d blocks", blockLimit)
	}
	if f.Epochs < 0 || f.Epochs > 16 {
		return fmt.Errorf("invalid epoch site count")
	}
	if f.Cells < 0 || f.Cells > 64 {
		return fmt.Errorf("invalid number of local cells")
	}
	if f.Slices < 0 || f.Slices > 8 {
		return fmt.Errorf("expected at most eight slice descriptors")
	}
	if (f.SliceNarrow|f.SliceByte|f.SliceBool|f.SliceText|f.SliceViews|f.SliceRefParams)>>f.Slices != 0 || f.SliceBool&(f.SliceByte|f.SliceText|f.SliceNarrow) != 0 || f.SliceByte&(f.SliceText|f.SliceNarrow) != 0 || f.SliceInitViews&^f.SliceViews != 0 || f.SliceInitViews&(f.SliceRefParams|f.SliceScratch) != 0 || f.SliceScratch&^f.SliceByte != 0 || f.SliceScratch&(f.SliceRefParams|f.SliceViews) != 0 || f.SliceUnsigned&^f.SliceNarrow != 0 || f.SliceText&f.SliceNarrow != 0 || (!allowPrint && f.SliceText != 0) {
		return fmt.Errorf("invalid slice element widths")
	}
	validSlice := func(id int64) bool { return id >= 0 && id < int64(f.Slices) }
	words := 0
	if len(f.Arrays) > 64 || f.F64Arrays>>len(f.Arrays) != 0 {
		return fmt.Errorf("too many local arrays")
	}
	for _, size := range f.Arrays {
		if size < 1 || size > 64 || words+size > 64 {
			return fmt.Errorf("local arrays exceed 64 elements per function")
		}
		words += size
	}
	if len(f.Texts) > 64 || (!allowPrint && len(f.Texts) != 0) {
		return fmt.Errorf("invalid program text table")
	}
	if len(f.TextChoiceTables) > 32 || (!allowPrint && len(f.TextChoiceTables) > 0) {
		return fmt.Errorf("invalid literal choice tables")
	}
	for _, table := range f.TextChoiceTables {
		if len(table) == 0 || len(table) > maxTextChoices {
			return fmt.Errorf("invalid literal choice table size")
		}
		for _, index := range table {
			if index < 0 || index >= len(f.Texts) {
				return fmt.Errorf("invalid literal choice table index")
			}
		}
	}
	if f.TextCells>>f.Cells != 0 || (f.TextCells != 0 && (len(f.Texts) == 0 || f.Texts[0] != "")) {
		return fmt.Errorf("invalid text cell declaration or missing empty string")
	}
	var arrayTextCells uint64
	for id, base := range f.TextArrayBases {
		if id < 0 || id >= len(f.Arrays) || f.F64Arrays&(1<<id) != 0 || base < 0 || base > f.Cells || f.Arrays[id] > f.Cells-base {
			return fmt.Errorf("invalid local text array range")
		}
		for cell := base; cell < base+f.Arrays[id]; cell++ {
			bit := uint64(1) << cell
			if f.TextCells&bit == 0 || arrayTextCells&bit != 0 || f.TextOwners[base] != f.TextOwners[cell] {
				return fmt.Errorf("overlapping or invalid local text array slot")
			}
			arrayTextCells |= bit
		}
	}
	if f.F64Cells>>f.Cells != 0 || f.F64Cells&f.TextCells != 0 {
		return fmt.Errorf("invalid f64 cells")
	}
	if f.F32Cells>>f.Cells != 0 || f.F32Cells&(f.F64Cells|f.TextCells) != 0 {
		return fmt.Errorf("invalid f32 cells")
	}
	fpCells := f.F64Cells | f.F32Cells
	unique := make(map[string]bool, len(f.Texts))
	textBytes := 0
	for _, str := range f.Texts {
		if unique[str] {
			return fmt.Errorf("duplicate program string; handles must be canonical")
		}
		unique[str] = true
		if len(str) > 64<<10 {
			return fmt.Errorf("program string exceeds size limit")
		}
		textBytes += len(str)
		if textBytes > 64<<10 {
			return fmt.Errorf("program text table exceeds byte limit")
		}
	}
	textCell := func(i int) bool { return i >= 0 && i < f.Cells && f.TextCells&(uint64(1)<<i) != 0 }
	packedIncoming := func(ref CellRef) bool {
		return f.PackedRecordWords != 0 && ref.Incoming && ref.Index == f.Blocks[0].Params-1
	}
	cellOK := func(ref CellRef) bool {
		if ref.Field != 0 || packedIncoming(ref) {
			return false
		}
		if ref.Incoming {
			return ref.Index >= 0 && ref.Index < 8 && f.RefMask&(1<<ref.Index) != 0
		}
		return ref.Index >= 0 && ref.Index < f.Cells && !textCell(ref.Index) && fpCells&(1<<ref.Index) == 0
	}
	total := 0
	for i, b := range f.Blocks {
		if b.Params < 0 || b.Params > 8 {
			return fmt.Errorf("block %d: expected 0 to 8 word parameters", i)
		}
		total += len(b.Values)
		if b.Params+len(b.Values) > 256 || total > valueLimit {
			return fmt.Errorf("block %d: value limit exceeded", i)
		}
		const word, condition, unavailable, checkedIndex, checkedSliceIndex, floating64, floating32 = 0, 1, 2, 3, 4, 5, 6
		var kinds [256]uint8
		var arrayFor [256]int64
		if i == 0 {
			for p := 0; p < b.Params; p++ {
				_, slice := f.SliceParams[p]
				_, text := f.TextParams[p]
				if slice || text || f.RefMask&(1<<p) != 0 {
					kinds[p] = unavailable
				} else if f.F32Args&(1<<p) != 0 {
					kinds[p] = floating32
				} else if f.F64Args&(1<<p) != 0 {
					kinds[p] = floating64
				}
			}
		}
		callCount, memoryCount := 0, 0
		isWord := func(v, before int) bool { return v >= 0 && v < before && kinds[v] == word }
		isFP := func(v, before int, kind uint8) bool { return v >= 0 && v < before && kinds[v] == kind }
		for j, v := range b.Values {
			here := b.Params + j
			op, narrow := fpWidthOp(v.Op)
			fpKind, fpMask := uint8(floating64), f.F64Cells
			if narrow {
				fpKind, fpMask = floating32, f.F32Cells
			}
			switch op {
			case Const:
			case F64Const:
				if v.A != 0 || v.B != 0 || (narrow && uint64(v.Imm)>>32 != 0) {
					return fmt.Errorf("invalid floating constant")
				}
				kinds[here] = fpKind
			case LoadF64, StoreF64:
				if v.A < 0 || v.A >= f.Cells || fpMask&(1<<v.A) == 0 || v.Imm != 0 ||
					(op == LoadF64 && v.B != 0) || (op == StoreF64 && !isFP(v.B, here, fpKind)) {
					return fmt.Errorf("invalid floating cell access")
				}
				kinds[here] = fpKind
				if op == StoreF64 {
					kinds[here] = unavailable
				}
			case AddF64, SubF64, MulF64, DivF64, CmpF64:
				if !isFP(v.A, here, fpKind) || !isFP(v.B, here, fpKind) ||
					(op != CmpF64 && v.Imm != 0) || (op == CmpF64 && (v.Imm < fpEQ || v.Imm > fpGE)) {
					return fmt.Errorf("invalid floating binary operation")
				}
				kinds[here] = fpKind
				if op == CmpF64 {
					kinds[here] = condition
				}
			case NegF64, SqrtF64, FloorF64, CeilF64, PrintF64:
				if !isFP(v.A, here, fpKind) || v.B != 0 || v.Imm != 0 || (op == PrintF64 && !allowPrint) {
					return fmt.Errorf("invalid floating unary operation")
				}
				kinds[here] = fpKind
				if op == PrintF64 {
					kinds[here] = unavailable
				}
			case MathUnaryF64:
				if !isFP(v.A, here, floating64) || v.B != 0 || uint64(v.Imm) >= uint64(len(unaryMathSymbols)) {
					return fmt.Errorf("invalid unary floating math operation")
				}
				kinds[here] = floating64
			case PowF64:
				if !isFP(v.A, here, floating64) || !isFP(v.B, here, floating64) || v.Imm != 0 {
					return fmt.Errorf("invalid floating power operation")
				}
				kinds[here] = floating64
			case WidenF32, NarrowF64, SignedToF32, SignedToF64, UnsignedToF32, UnsignedToF64:
				if v.B != 0 || v.Imm != 0 ||
					(op == WidenF32 && !isFP(v.A, here, floating32)) ||
					(op == NarrowF64 && !isFP(v.A, here, floating64)) ||
					(op != WidenF32 && op != NarrowF64 && !isWord(v.A, here)) {
					return fmt.Errorf("invalid conversion to floating value")
				}
				kinds[here] = floating64
				if op == NarrowF64 || op == SignedToF32 || op == UnsignedToF32 {
					kinds[here] = floating32
				}
			case FloatToI32, FloatToU32:
				kind := uint8(floating64)
				if v.Imm == 32 {
					kind = floating32
				}
				if (v.Imm != 32 && v.Imm != 64) || v.B != 0 || !isFP(v.A, here, kind) {
					return fmt.Errorf("invalid checked conversion from floating value")
				}
			case InitEmptySlice:
				id := int(v.Imm)
				if !allowPrint || !validSlice(v.Imm) || v.A != 0 || v.B != 0 || f.SliceOwners[id] != 0 || f.isBorrowedSlice(id) {
					return fmt.Errorf("block %d value %d: empty slice requires a local root descriptor", i, here)
				}
				kinds[here] = unavailable
			case AllocSlice:
				if !validSlice(v.Imm) || (f.SliceViews&^f.SliceInitViews)&(1<<v.Imm) != 0 || !isWord(v.A, here) || v.B != 0 {
					return fmt.Errorf("block %d value %d: slice allocation requires a valid descriptor and a prior length word", i, here)
				}
				kinds[here] = unavailable
				// Repeated allocation reinitializes this descriptor; an
				// old index proof must not cross its allocation site.
				for id := range kinds[:here] {
					if kinds[id] == checkedSliceIndex && arrayFor[id] == v.Imm {
						kinds[id] = unavailable
					}
				}
			case JoinText:
				if !allowPrint || !validSlice(v.Imm) || !f.isTextSlice(int(v.Imm)) ||
					!textCell(v.A) || !textCell(v.B) || v.A == v.B ||
					arrayTextCells&((uint64(1)<<v.A)|(uint64(1)<<v.B)) != 0 {
					return fmt.Errorf("block %d value %d: join needs a text destination, separator and live string slice", i, here)
				}
				kinds[here] = unavailable
			case SplitText:
				id := int(v.Imm)
				if !allowPrint || !validSlice(v.Imm) || !f.isTextSlice(id) || f.isBorrowedSlice(id) ||
					f.canRebindSlice(id) || !textCell(v.A) || !textCell(v.B) ||
					arrayTextCells&((uint64(1)<<v.A)|(uint64(1)<<v.B)) != 0 {
					return fmt.Errorf("block %d value %d: split needs live strings and a fresh local text slice", i, here)
				}
				kinds[here] = unavailable
				for at := range kinds[:here] {
					if kinds[at] == checkedSliceIndex && arrayFor[at] == v.Imm {
						kinds[at] = unavailable
					}
				}
			case InitSliceView, RebindSliceView:
				target, source := int(v.Imm), v.A
				if !allowPrint || !validSlice(v.Imm) || !validSlice(int64(source)) || v.B != 0 || target == source ||
					!f.canRebindSlice(target) || f.sliceKind(target) != f.sliceKind(source) ||
					f.SliceOwners[target] != 0 || f.SliceOwners[source] != 0 ||
					(f.isBorrowedSlice(target) && (v.Op == InitSliceView || !f.isSliceRef(target))) ||
					(f.isBorrowedSlice(source) && !f.isSliceRef(source)) {
					return fmt.Errorf("block %d value %d: slice view needs distinct root descriptors of the same kind", i, here)
				}
				kinds[here] = unavailable
				// Rebinding can shorten a view. No old bounds proof survives.
				for id := range kinds[:here] {
					if kinds[id] == checkedSliceIndex && (arrayFor[id] == v.Imm || f.isSliceRef(target)) {
						kinds[id] = unavailable
					}
				}
			case LenSlice, CheckSliceIndex:
				if !validSlice(v.Imm) || v.B != 0 ||
					(v.Op == LenSlice && v.A != 0) || (v.Op == CheckSliceIndex && !isWord(v.A, here)) {
					return fmt.Errorf("block %d value %d: slice operation has invalid descriptor or operands", i, here)
				}
				if v.Op == CheckSliceIndex {
					kinds[here], arrayFor[here] = checkedSliceIndex, v.Imm
				}
			case LoadSliceElement, StoreSliceElement:
				if !validSlice(v.Imm) || f.isTextSlice(int(v.Imm)) || v.A < 0 || v.A >= here ||
					kinds[v.A] != checkedSliceIndex || arrayFor[v.A] != v.Imm ||
					(v.Op == StoreSliceElement && !isWord(v.B, here)) || (v.Op == LoadSliceElement && v.B != 0) {
					return fmt.Errorf("block %d value %d: access needs a prior checked index for the same slice", i, here)
				}
				if v.Op == StoreSliceElement {
					kinds[here] = unavailable
				}
			case LoadTextSliceElement, StoreTextSliceElement:
				if !validSlice(v.Imm) || !f.isTextSlice(int(v.Imm)) || v.A < 0 || v.A >= here ||
					kinds[v.A] != checkedSliceIndex || arrayFor[v.A] != v.Imm || !textCell(v.B) || arrayTextCells&(uint64(1)<<v.B) != 0 || (v.Op == StoreTextSliceElement && !f.canWriteTextSlice(int(v.Imm))) {
					return fmt.Errorf("block %d value %d: text slice access needs a prior checked index and a text cell", i, here)
				}
				kinds[here] = unavailable
			case CheckIndex:
				if v.Imm < 0 || v.Imm >= int64(len(f.Arrays)) || !isWord(v.A, here) || v.B != 0 {
					return fmt.Errorf("block %d value %d: index check needs a prior word and valid array", i, here)
				}
				kinds[here], arrayFor[here] = checkedIndex, v.Imm
			case LoadElement, StoreElement:
				if v.A < 0 || v.A >= here || kinds[v.A] != checkedIndex || arrayFor[v.A] != v.Imm || f.isTextArray(int(v.Imm)) ||
					(v.Op == LoadElement && v.B != 0) {
					return fmt.Errorf("block %d value %d: access needs a prior checked index for the same array", i, here)
				}
				fp := f.F64Arrays&(1<<v.Imm) != 0
				if v.Op == StoreElement {
					if !fp && !isWord(v.B, here) || fp && !isFP(v.B, here, floating64) {
						return fmt.Errorf("invalid fixed-array element type")
					}
					kinds[here] = unavailable
				} else if fp {
					kinds[here] = floating64
				}
			case LoadTextElement, StoreTextElement:
				if v.A < 0 || v.A >= here || kinds[v.A] != checkedIndex || arrayFor[v.A] != v.Imm || !f.isTextArray(int(v.Imm)) ||
					!textCell(v.B) || arrayTextCells&(uint64(1)<<v.B) != 0 {
					return fmt.Errorf("block %d value %d: text access needs a prior checked index and a separate text cell", i, here)
				}
				kinds[here] = unavailable
			case CopyFixedToSlice:
				if !allowPrint || j < 2 || v.A < 0 || v.A >= len(f.Arrays) || v.B != 0 ||
					!validSlice(v.Imm) || f.isTextArray(v.A) || f.F64Arrays&(1<<v.A) != 0 || f.isBorrowedSlice(int(v.Imm)) ||
					(f.sliceKind(int(v.Imm)) != sliceI32 && f.sliceKind(int(v.Imm)) != sliceI64) {
					return fmt.Errorf("invalid fixed-array slice copy")
				}
				size, alloc := b.Values[j-2], b.Values[j-1]
				if alloc.Op != AllocSlice || alloc.Imm != v.Imm || alloc.A != here-2 ||
					size.Op != Const || size.Imm != int64(f.Arrays[v.A]) {
					return fmt.Errorf("fixed-array slice copy requires a matching fresh allocation")
				}
				kinds[here] = unavailable
			case CopyArray:
				if v.A < 0 || v.A >= len(f.Arrays) || v.B < 0 || v.B >= len(f.Arrays) ||
					v.Imm != 0 || f.Arrays[v.A] != f.Arrays[v.B] || f.isTextArray(v.A) || f.isTextArray(v.B) ||
					(f.F64Arrays>>v.A)&1 != (f.F64Arrays>>v.B)&1 {
					return fmt.Errorf("block %d value %d: array copy requires equally sized arrays", i, here)
				}
				kinds[here] = unavailable
			case EpochBegin, EpochEnd:
				if v.Imm < 1 || v.Imm > int64(f.Epochs) {
					return fmt.Errorf("block %d value %d: invalid epoch site", i, here)
				}
				kinds[here] = unavailable
				if v.Op == EpochEnd && len(f.SliceOwners) != 0 {
					for id := range kinds[:here] {
						if kinds[id] == checkedSliceIndex && f.SliceOwners[int(arrayFor[id])] == int(v.Imm) {
							kinds[id] = unavailable
						}
					}
				}
			case PrintText:
				if !allowPrint || v.Imm < 0 || v.Imm >= int64(len(f.Texts)) {
					return fmt.Errorf("block %d value %d: invalid text reference", i, here)
				}
				kinds[here] = unavailable
			case SetText:
				if !textCell(v.A) || v.Imm < 0 || v.Imm >= int64(len(f.Texts)) {
					return fmt.Errorf("block %d value %d: invalid string assignment", i, here)
				}
				kinds[here] = unavailable
			case SelectTextLiteral:
				if !textCell(v.A) || !isWord(v.B, here) || v.Imm < 0 || v.Imm >= int64(len(f.TextChoiceTables)) {
					return fmt.Errorf("block %d value %d: invalid literal text choice", i, here)
				}
				kinds[here] = unavailable
			case CopyText, EqText, StartsText, EndsText, ContainsText:
				if !textCell(v.A) || !textCell(v.B) {
					return fmt.Errorf("block %d value %d: expected two string cells", i, here)
				}
				if v.Op != CopyText {
					kinds[here] = condition
				} else {
					kinds[here] = unavailable
				}
			case ConcatText:
				if v.Imm < 0 || v.Imm >= int64(f.Cells) || !textCell(v.A) || !textCell(v.B) || !textCell(int(v.Imm)) || v.A == v.B || int64(v.A) == v.Imm {
					return fmt.Errorf("block %d value %d: concat needs string operands and a distinct result cell", i, here)
				}
				kinds[here] = unavailable
			case ByteAt:
				if !textCell(v.A) || !isWord(v.B, here) || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: byte_at requires a text slot and word index", i, here)
				}
			case PrintTextIndex:
				if !allowPrint || !textCell(v.A) || !isWord(v.B, here) || v.Imm != 0 {
					return fmt.Errorf("invalid checked string byte output")
				}
				kinds[here] = unavailable
			case FormatIntegerText:
				if !allowPrint || !textCell(v.A) || !isWord(v.B, here) ||
					v.Imm < textSigned32 || v.Imm > textUnsigned64 {
					return fmt.Errorf("block %d value %d: integer formatting needs a string slot, word and format", i, here)
				}
				kinds[here] = unavailable
			case BytesToText:
				if !allowPrint || !textCell(v.A) || !validSlice(int64(v.B)) || f.sliceKind(v.B) != sliceU8 ||
					v.Imm < 0 || v.Imm >= int64(here) || !isWord(int(v.Imm), here) {
					return fmt.Errorf("block %d value %d: string_from_bytes requires text destination, byte slice and prior count", i, here)
				}
				kinds[here] = unavailable
			case EqCharAtText:
				if !allowPrint || !textCell(v.A) || !textCell(v.B) || v.Imm < 0 ||
					v.Imm >= int64(here) || !isWord(int(v.Imm), here) {
					return fmt.Errorf("block %d value %d: byte-string equality needs two live text slots and a word index", i, here)
				}
				kinds[here] = condition
			case CharAtText:
				if !allowPrint || !textCell(v.A) || !textCell(v.B) || v.A == v.B || v.Imm < 0 ||
					v.Imm >= int64(here) || !isWord(int(v.Imm), here) {
					return fmt.Errorf("block %d value %d: char_at needs two distinct text slots and a word index", i, here)
				}
				kinds[here] = unavailable
			case SubstrText:
				start, count := textRangeOperands(v.Imm)
				if !allowPrint || !textCell(v.A) || !textCell(v.B) || v.A == v.B ||
					v.Imm < 0 || v.Imm > 0xffff || !isWord(start, here) || !isWord(count, here) {
					return fmt.Errorf("block %d value %d: substring requires distinct string slots and two prior word indices", i, here)
				}
				kinds[here] = unavailable
			case ParseTextI32, StringHash:
				if !allowPrint || !textCell(v.A) || v.B != 0 || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: integer-producing text builtin needs one program text slot", i, here)
				}
			case LenText, PrintTextCell:
				if !textCell(v.A) {
					return fmt.Errorf("block %d value %d: expected a string cell", i, here)
				}
				if v.Op == PrintTextCell {
					kinds[here] = unavailable
				}
			case FileReplace:
				if !allowPrint || !textCell(v.A) || !textCell(v.B) || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: atomic output requires path and payload strings", i, here)
				}
				kinds[here] = condition
			case FileOpen, FileOpenChecked, FileAtomicOpen, StderrLine, StdoutPut:
				if !allowPrint || !textCell(v.A) || v.B != 0 || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: runtime text call requires one program text slot", i, here)
				}
				if v.Op == StderrLine || v.Op == StdoutPut {
					kinds[here] = condition
				}
			case DirOpen:
				if !allowPrint || !textCell(v.A) || !isWord(v.B, here) || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: directory open requires a path and entry limit", i, here)
				}
			case FileStatus, FileClose, FileAtomicCommit, DirStatus, DirClose:
				if !allowPrint || !isWord(v.A, here) || v.B != 0 || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: file operation requires one program handle", i, here)
				}
				if v.Op == FileClose || v.Op == FileAtomicCommit || v.Op == DirClose {
					kinds[here] = condition
				}
			case FilePut:
				if !allowPrint || !isWord(v.A, here) || !textCell(v.B) || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: stream write requires a handle and payload string", i, here)
				}
				kinds[here] = condition
			case FileStdin:
				if !allowPrint || v.A != 0 || v.B != 0 || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: stdin requires a standalone program and no operands", i, here)
				}
			case FileNext, FileContents:
				if !allowPrint || !textCell(v.A) || !isWord(v.B, here) || v.Imm < 0 ||
					v.Imm >= int64(here) || !isWord(int(v.Imm), here) {
					return fmt.Errorf("block %d value %d: file read requires a text slot, handle and limit", i, here)
				}
				kinds[here] = unavailable
			case DirNext:
				if !allowPrint || !textCell(v.A) || !isWord(v.B, here) || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: directory read requires a text slot and handle", i, here)
				}
				kinds[here] = unavailable
			case ArgText:
				if !allowPrint || !textCell(v.A) || !isWord(v.B, here) || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: argument text requires a program text slot and word index", i, here)
				}
				kinds[here] = unavailable
			case ArgCount:
				if !allowPrint || v.A != 0 || v.B != 0 || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: argument count requires a program and no operands", i, here)
				}
			case PrintWord, PrintU64, PrintSpace, PrintLine:
				if !allowPrint || ((v.Op == PrintWord || v.Op == PrintU64) && !isWord(v.A, here)) {
					return fmt.Errorf("block %d value %d: invalid program output operation", i, here)
				}
				kinds[here] = unavailable
			case LoadCell, StoreCell:
				addr, ok := b.Memory[j]
				packedStore := packedIncoming(addr) && v.Op == StoreCell && addr.Field >= 0 && addr.Field < f.PackedRecordWords
				if !ok || !(cellOK(addr) || packedStore) {
					return fmt.Errorf("block %d value %d: invalid cell", i, here)
				}
				if v.Op == StoreCell {
					if !isWord(v.A, here) {
						return fmt.Errorf("block %d value %d: store requires a prior word", i, here)
					}
					kinds[here] = unavailable
				}
				memoryCount++
			case Call:
				target, ok := b.Calls[j]
				if !ok || target.Callee < 0 || target.Callee >= len(signatures) {
					return fmt.Errorf("block %d value %d: call requires a resolved module target", i, here)
				}
				sig := signatures[target.Callee]
				if len(target.Args) != sig.arity {
					return fmt.Errorf("block %d value %d: call argument count mismatch", i, here)
				}
				if target.PackedRecordWords != sig.packedRecordWords {
					return fmt.Errorf("block %d value %d: packed record destination width disagrees with callee", i, here)
				}
				refs, borrowed, texts := 0, 0, 0
				var mutableDescriptors uint8
				var bound [8]CellRef
				for pos, arg := range target.Args {
					if sig.refs&(1<<pos) != 0 {
						address, ok := target.Refs[pos]
						if arg != -1 || !ok || !cellOK(address) {
							return fmt.Errorf("block %d value %d: reference argument requires an addressable cell", i, here)
						}
						if pos == sig.arity-1 && sig.packedRecordWords != 0 {
							if address.Incoming || address.Index > f.Cells-sig.packedRecordWords {
								return fmt.Errorf("packed record destination needs a complete local staging span")
							}
							for slot := address.Index; slot < address.Index+sig.packedRecordWords; slot++ {
								if !cellOK(CellRef{Index: slot}) {
									return fmt.Errorf("packed record destination overlaps a non-word cell")
								}
								for _, prev := range bound[:refs] {
									if !prev.Incoming && prev.Index == slot {
										return fmt.Errorf("packed record destination aliases a source reference")
									}
								}
							}
						}
						for _, prev := range bound[:refs] {
							if prev == address {
								return fmt.Errorf("block %d value %d: duplicate reference argument", i, here)
							}
						}
						bound[refs] = address
						refs++
					} else if kind := sig.slices[pos]; kind != 0 {
						id, ok := target.Slices[pos]
						if arg != -1 || !ok || !validSlice(int64(id)) || f.sliceKind(id) != kind {
							return fmt.Errorf("block %d value %d: borrowed slice argument requires a descriptor with matching element type", i, here)
						}
						if sig.mutableText&(1<<pos) != 0 && !f.canWriteTextSlice(id) {
							return fmt.Errorf("block %d value %d: writable text slice needs writable backing", i, here)
						}
						if sig.sliceRefs&(1<<pos) != 0 {
							mask := uint8(1) << id
							if mutableDescriptors&mask != 0 || !f.canRebindSlice(id) || f.SliceOwners[id] != 0 {
								return fmt.Errorf("block %d value %d: slice reference requires distinct writable root descriptor", i, here)
							}
							mutableDescriptors |= mask
						}
						borrowed++
					} else if sig.texts&(1<<pos) != 0 {
						slot, ok := target.Texts[pos]
						if arg != -1 || !ok || !textCell(slot) {
							return fmt.Errorf("block %d value %d: borrowed string argument needs a text slot", i, here)
						}
						texts++
					} else if (sig.f32|sig.f64)&(1<<pos) != 0 {
						kind := uint8(floating64)
						if sig.f32&(1<<pos) != 0 {
							kind = floating32
						}
						if !isFP(arg, here, kind) {
							return fmt.Errorf("block %d value %d: floating argument requires matching width", i, here)
						}
					} else if !isWord(arg, here) {
						return fmt.Errorf("block %d value %d: call needs prior word operands", i, here)
					}
				}
				if mutableDescriptors != 0 {
					for id := range kinds[:here] {
						if kinds[id] == checkedSliceIndex {
							kinds[id] = unavailable
						}
					}
				}
				if refs != len(target.Refs) {
					return fmt.Errorf("block %d value %d: extraneous reference argument", i, here)
				}
				if borrowed != len(target.Slices) {
					return fmt.Errorf("block %d value %d: extraneous slice argument", i, here)
				}
				if texts != len(target.Texts) {
					return fmt.Errorf("block %d value %d: extraneous borrowed string argument", i, here)
				}
				resultTypes := [...]uint8{sig.sliceResult, sig.sliceResult2, sig.sliceResult3, sig.sliceResult4}
				var resultCells uint8
				for pos, oneBased := range target.sliceOutputs() {
					kind := resultTypes[pos]
					if kind == 0 {
						if oneBased != 0 {
							return fmt.Errorf("unexpected slice result destination %d", pos+1)
						}
						continue
					}
					id := oneBased - 1
					if oneBased <= 0 || !validSlice(int64(id)) || f.sliceKind(id) != kind || f.isBorrowedSlice(id) || resultCells&(1<<id) != 0 {
						return fmt.Errorf("block %d value %d: slice result %d needs a distinct local descriptor", i, here, pos+1)
					}
					for _, arg := range target.Slices {
						if id == arg {
							return fmt.Errorf("slice result aliases a borrowed argument")
						}
					}
					resultCells |= 1 << id
				}
				if resultCells != 0 {
					for id := range kinds[:here] {
						if kinds[id] == checkedSliceIndex && resultCells&(1<<arrayFor[id]) != 0 {
							kinds[id] = unavailable
						}
					}
				}
				if sig.textResult {
					slot := target.TextOut - 1
					if target.TextOut <= 0 || !textCell(slot) || arrayTextCells&(uint64(1)<<slot) != 0 {
						return fmt.Errorf("block %d value %d: private string result needs a separate local text cell", i, here)
					}
					for _, arg := range target.Texts {
						if slot == arg {
							return fmt.Errorf("private string result aliases its argument slot")
						}
					}
					for _, param := range f.TextParams {
						if slot == param {
							return fmt.Errorf("private string result aliases an incoming text slot")
						}
					}
				} else if target.TextOut != 0 {
					return fmt.Errorf("unexpected private string result destination")
				}
				if sig.void || sig.textResult || sig.sliceResult != 0 {
					kinds[here] = unavailable
				} else if sig.floatResult == 32 {
					kinds[here] = floating32
				} else if sig.floatResult == 64 {
					kinds[here] = floating64
				}
				callCount++
			case ConditionWord:
				if v.A < 0 || v.A >= here || kinds[v.A] != condition || v.B != 0 || (v.Imm != 0 && v.Imm != 1) {
					return fmt.Errorf("block %d value %d: condition materialization needs a prior condition and inversion bit", i, here)
				}
			case SignI32, CheckI32, ZeroU32, CheckU32, CheckU8, CheckNonnegative:
				if !isWord(v.A, here) || v.B != 0 || v.Imm != 0 {
					return fmt.Errorf("block %d value %d: integer conversion requires one prior word", i, here)
				}
			case Add, Sub, Mul, Eq, Ult, Slt, SDiv, SRem, SDiv32, SRem32, UDiv32, UDiv64, URem32, Slt32:
				if !isWord(v.A, here) || !isWord(v.B, here) {
					return fmt.Errorf("block %d value %d: expected earlier word operands", i, here)
				}
				if v.Op == Eq || v.Op == Ult || v.Op == Slt || v.Op == Slt32 {
					kinds[here] = condition
				}
			default:
				return fmt.Errorf("block %d value %d: unsupported instruction", i, here)
			}
		}
		if callCount != len(b.Calls) || memoryCount != len(b.Memory) {
			return fmt.Errorf("block %d: extraneous operation descriptor", i)
		}
		limit := b.Params + len(b.Values)
		value := func(v int, isBool bool) bool {
			want := uint8(word)
			if isBool {
				want = condition
			}
			return v >= 0 && v < limit && kinds[v] == want
		}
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
		mixed := f.TextResult && f.SliceResult != 0
		if t.Text != 0 && (t.Op != Ret || !mixed) {
			return fmt.Errorf("block %d: unexpected mixed text result", i)
		}
		if t.Op == Ret && mixed && (t.Text <= 0 || !textCell(t.Text-1) || f.TextOwners[t.Text-1] != 0) {
			return fmt.Errorf("block %d: mixed text result requires a root text cell", i)
		}
		if t.Slice2 != 0 && (t.Op != Ret || f.SliceResult2 == 0) {
			return fmt.Errorf("block %d: unexpected second slice result", i)
		}
		if t.Slice3 != 0 && (t.Op != Ret || f.SliceResult3 == 0) {
			return fmt.Errorf("block %d: unexpected third slice result", i)
		}
		if t.Slice4 != 0 && (t.Op != Ret || f.SliceResult4 == 0) {
			return fmt.Errorf("block %d: unexpected fourth slice result", i)
		}
		switch t.Op {
		case Ret:
			if f.TextResult && !mixed {
				if !textCell(t.Value) || f.TextOwners[t.Value] != 0 {
					return fmt.Errorf("block %d: private string return needs a root text cell", i)
				}
			} else if f.SliceResult != 0 {
				if !validSlice(int64(t.Value)) || f.sliceKind(t.Value) != f.SliceResult || f.isBorrowedSlice(t.Value) || f.SliceOwners[t.Value] != 0 {
					return fmt.Errorf("block %d: return requires an owned root slice with matching element kind", i)
				}
				if f.SliceResult2 != 0 {
					second := t.Slice2 - 1
					if t.Slice2 <= 0 || !validSlice(int64(second)) || f.sliceKind(second) != f.SliceResult2 || f.isBorrowedSlice(second) || f.SliceOwners[second] != 0 {
						return fmt.Errorf("block %d: second return requires an owned root slice with matching element kind", i)
					}
				}
				if f.SliceResult3 != 0 {
					third := t.Slice3 - 1
					if t.Slice3 <= 0 || !validSlice(int64(third)) || f.sliceKind(third) != f.SliceResult3 || f.isBorrowedSlice(third) || f.SliceOwners[third] != 0 {
						return fmt.Errorf("block %d: third return requires an owned root slice with matching element kind", i)
					}
				}
				if f.SliceResult4 != 0 {
					fourth := t.Slice4 - 1
					if t.Slice4 <= 0 || !validSlice(int64(fourth)) || f.sliceKind(fourth) != f.SliceResult4 ||
						f.isBorrowedSlice(fourth) || f.SliceOwners[fourth] != 0 {
						return fmt.Errorf("block %d: fourth return requires an owned root slice with matching element kind", i)
					}
				}
			} else if f.Void {
				if t.Value != -1 {
					return fmt.Errorf("block %d: void return cannot carry a value", i)
				}
			} else if f.FloatResult != 0 {
				kind := uint8(floating64)
				if f.FloatResult == 32 {
					kind = floating32
				}
				if !isFP(t.Value, limit, kind) {
					return fmt.Errorf("block %d: ret requires matching floating value", i)
				}
			} else if !value(t.Value, false) {
				return fmt.Errorf("block %d: ret requires a word", i)
			}
		case Exit:
			if !allowPrint || !value(t.Value, false) || t.Yes.To != 0 || t.No.To != 0 ||
				len(t.Yes.Args) != 0 || len(t.No.Args) != 0 {
				return fmt.Errorf("block %d: exit requires a program and a word status", i)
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
	var seen [maxNativeBlocks]bool
	var queue [maxNativeBlocks]int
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
		if end.Op == Jump || end.Op == Branch {
			add(end.Yes.To)
		}
		if end.Op == Branch {
			add(end.No.To)
		}
	}
	if count != len(f.Blocks) {
		return fmt.Errorf("unreachable block")
	}
	if err := f.verifySliceLifetimes(); err != nil {
		return err
	}
	return f.verifyEpochs(signatures)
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
