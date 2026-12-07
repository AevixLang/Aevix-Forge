package forge

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Only standalone code has one closed entry. In exported-function mode keep
// the previous full-module contract. Native sema has already checked the
// complete source snapshot; this only decides which private bodies need
// machine code. Top-level statements, enum types and other declarations stay.
func reachableAevixDeclarations(raw []json.RawMessage, nodes []aevNode, program bool) (map[string]bool, error) {
	if !program {
		return nil, nil
	}
	funcs := make(map[string]int)
	structs := make(map[string]int)
	used := make(map[string]bool)
	var pending []int
	for i, n := range nodes {
		if n.Type == "StructDecl" {
			name := n.name()
			if _, duplicate := structs[name]; name == "" || duplicate {
				return nil, fmt.Errorf("invalid or duplicate checked structure name %q", name)
			}
			structs[name] = i
			continue
		}
		if n.Type != "FuncDecl" {
			pending = append(pending, i)
			continue
		}
		name := n.name()
		if _, dup := funcs[name]; name == "" || dup {
			return nil, fmt.Errorf("invalid or duplicate checked function name %q", name)
		}
		funcs[name] = i
	}
	for len(pending) != 0 {
		i := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		var node any
		if err := json.Unmarshal(raw[i], &node); err != nil {
			return nil, fmt.Errorf("scan checked call graph: %w", err)
		}
		// Scan raw nested AST nodes rather than duplicating the lowering
		// walk; calls in expressions, match defaults or defer are included.
		// Over-approximate by retaining any known callee named by the AST.
		work := []any{node}
		for len(work) != 0 {
			n := work[len(work)-1]
			work = work[:len(work)-1]
			switch x := n.(type) {
			case map[string]any:
				if target, ok := x["callee"].(string); ok {
					if j, private := funcs[target]; private && !used["function:"+target] {
						used["function:"+target] = true
						pending = append(pending, j)
					}
				}
				for _, value := range x {
					work = append(work, value)
				}
			case string:
				// Preserve both exact names and a named element type in
				// array spellings. Counting strings outside type positions
				// is a conservative false positive, never a missed type.
				name, _, _ := strings.Cut(x, "[")
				if j, decl := structs[name]; decl && !used["structure:"+name] {
					used["structure:"+name] = true
					pending = append(pending, j)
				}
			case []any:
				work = append(work, x...)
			}
		}
	}
	return used, nil
}
