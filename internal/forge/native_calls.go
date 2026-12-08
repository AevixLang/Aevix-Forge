package forge

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// NativeSignature describes the explicitly authorized scalar subset
// of the platform C ABI supported by this bridge. No pointer crosses it.
type NativeSignature struct {
	Params []string `json:"params"`
	Result string   `json:"result"`
}
type NativeThunk struct {
	Name      string
	Signature NativeSignature
}

var nativeName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,62}$`)

func ValidateNativeSignature(name string, s NativeSignature) error {
	// The pinned semantic checker additionally guards its full builtin list.
	if !nativeName.MatchString(name) || strings.HasPrefix(name, "aevix_") || strings.HasPrefix(name, "llvm_") || slices.Contains([]string{"main", "printf", "strlen", "memcpy", "memmove", "memcmp", "memset", "exit"}, name) {
		return fmt.Errorf("invalid or reserved native symbol %q", name)
	}
	scalar := func(typ string) bool {
		return typ == "i32" || typ == "u32" || typ == "i64" || typ == "u64" || typ == "f32" || typ == "f64"
	}
	if s.Result != "void" && !scalar(s.Result) {
		return fmt.Errorf("unsupported native result type %q", s.Result)
	}
	if len(s.Params) > 6 {
		return fmt.Errorf("native call supports up to six scalar arguments")
	}
	for _, typ := range s.Params {
		if !scalar(typ) {
			return fmt.Errorf("unsupported native parameter type %q", typ)
		}
	}
	return nil
}

func nativeThunkFlow(s NativeSignature) Flow {
	f := Flow{I32Result: s.Result == "i32", U32Result: s.Result == "u32", U64Result: s.Result == "u64", Void: s.Result == "void",
		FloatResult: aevFloatWidth(s.Result), Blocks: []Block{{Params: len(s.Params)}}}
	for i, typ := range s.Params {
		switch typ {
		case "i32":
			f.I32Args |= 1 << i
		case "u32":
			f.U32Args |= 1 << i
		case "u64":
			f.U64Args |= 1 << i
		case "f32":
			f.F32Args |= 1 << i
		case "f64":
			f.F64Args |= 1 << i
		}
	}
	return f
}

func appendNativeDeclarations(input map[string]NativeSignature, program bool, decls *[]aevNode, symbols map[string]int, structs map[string]structLayout, enums map[string][]string) (map[int]NativeThunk, error) {
	if len(input) == 0 {
		return nil, nil
	}
	if !program || len(input) > 32 {
		return nil, fmt.Errorf("up to 32 native entries require a standalone program")
	}
	names := make([]string, 0, len(input))
	for name := range input {
		names = append(names, name)
	}
	slices.Sort(names)
	native := make(map[int]NativeThunk, len(input))
	for _, name := range names {
		spec := input[name]
		if err := ValidateNativeSignature(name, spec); err != nil {
			return nil, err
		}
		_, arg := symbols[name]
		_, record := structs[name]
		_, enum := enums[name]
		if arg || record || enum {
			return nil, fmt.Errorf("native symbol %q collides with a checked declaration", name)
		}
		encoded, _ := json.Marshal(name)
		fn := aevNode{Type: "FuncDecl", Name: encoded, ReturnType: spec.Result}
		for i, typ := range spec.Params {
			paramName, _ := json.Marshal(fmt.Sprintf("native_arg_%d", i))
			fn.Params = append(fn.Params, aevNode{Type: "Param", Name: paramName, VarType: typ})
		}
		id := len(*decls)
		*decls = append(*decls, fn)
		symbols[name] = id
		native[id] = NativeThunk{Name: name, Signature: NativeSignature{Params: slices.Clone(spec.Params), Result: spec.Result}}
	}
	return native, nil
}

func (m Module) verifyNativeThunks() error {
	if len(m.Native) > 32 {
		return fmt.Errorf("too many native function entries")
	}
	seen := make(map[string]bool, len(m.Native))
	for index, spec := range m.Native {
		if !m.Program || index < 0 || index >= len(m.Functions) || index == m.Entry || seen[spec.Name] {
			return fmt.Errorf("invalid or duplicate native adapter at %d", index)
		}
		if err := ValidateNativeSignature(spec.Name, spec.Signature); err != nil {
			return err
		}
		if !reflect.DeepEqual(m.Functions[index], nativeThunkFlow(spec.Signature)) {
			return fmt.Errorf("native adapter %q must have the verified scalar signature", spec.Name)
		}
		seen[spec.Name] = true
	}
	return nil
}

func emitDarwinNativeThunk(out *strings.Builder, index int, thunk NativeThunk) {
	fmt.Fprintf(out, ".p2align 2\nLforge_function_%d:\n\tstp x29, x30, [sp, #-16]!\n\tmov x29, sp\n", index)
	// Forge passes float bits in GP registers. C has separate FP and GP
	// sequences. A forward pass only overwrites an already consumed lane.
	word, fp := 0, 0
	for i, typ := range thunk.Signature.Params {
		switch typ {
		case "f32":
			fmt.Fprintf(out, "\tfmov s%d, w%d\n", fp, i)
			fp++
		case "f64":
			fmt.Fprintf(out, "\tfmov d%d, x%d\n", fp, i)
			fp++
		default:
			if word != i {
				fmt.Fprintf(out, "\tmov x%d, x%d\n", word, i)
			}
			word++
		}
	}
	fmt.Fprintf(out, "\tbl _%s\n", thunk.Name)
	switch thunk.Signature.Result {
	case "i32":
		out.WriteString("\tsxtw x0, w0\n")
	case "u32":
		out.WriteString("\tmov w0, w0\n")
	case "f32":
		out.WriteString("\tfmov w0, s0\n")
	case "f64":
		out.WriteString("\tfmov x0, d0\n")
	}
	out.WriteString("\tldp x29, x30, [sp], #16\n\tret\n")
}

// Forge's private SysV caller already uses the C register banks.
func emitLinuxNativeThunk(out *strings.Builder, index int, thunk NativeThunk) {
	fmt.Fprintf(out, ".p2align 4\n.Lforge_linux_func_%d:\n\tsubq $8, %%rsp\n\tcall %s@PLT\n\taddq $8, %%rsp\n", index, thunk.Name)
	switch thunk.Signature.Result {
	case "i32":
		out.WriteString("\tmovslq %eax, %rax\n")
	case "u32":
		out.WriteString("\tmovl %eax, %eax\n")
	}
	out.WriteString("\tret\n")
}
