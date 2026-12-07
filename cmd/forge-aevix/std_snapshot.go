package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func validStandardModule(module string) bool {
	if len(module) == 0 || len(module) > 40 || module[0] < 'a' || module[0] > 'z' {
		return false
	}
	for _, c := range module {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

// The native frontend may have its own fallback paths. Refuse all of them:
// sema and lowering see only declarations from the private snapshots.
func verifyFrozenSourceMap(dir, ast string) error {
	data, err := readBounded(ast+".sources.json", 256<<10)
	if err != nil {
		return fmt.Errorf("read frozen source map: %w", err)
	}
	var sources struct {
		Version int
		Sources []string
	}
	if err := json.Unmarshal(data, &sources); err != nil || sources.Version != 1 || len(sources.Sources) == 0 {
		return fmt.Errorf("invalid frozen source map")
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	for _, source := range sources.Sources {
		if !filepath.IsAbs(source) {
			return fmt.Errorf("native frontend returned a non-absolute source path")
		}
		canonical, err := filepath.EvalSymlinks(source)
		if err != nil {
			return fmt.Errorf("resolve frozen source: %w", err)
		}
		inTree := false
		for _, name := range []string{"source", "stdlib"} {
			root := filepath.Join(dir, name)
			rel, err := filepath.Rel(root, canonical)
			if err == nil && rel != "." && filepath.IsLocal(rel) && filepath.Ext(rel) == ".aev" {
				inTree = true
				break
			}
		}
		if !inTree {
			return fmt.Errorf("native frontend read outside the frozen source trees")
		}
		st, err := os.Stat(canonical)
		if err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("native frontend source is not a regular file")
		}
	}
	return nil
}
