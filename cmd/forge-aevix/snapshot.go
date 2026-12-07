package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func localFrontendEnv(env []string) []string {
	clean := make([]string, 0, len(env))
	for _, value := range env {
		if strings.HasPrefix(value, "AEVIX_PATH=") || strings.HasPrefix(value, "AEVIX_STDLIB=") {
			continue
		}
		clean = append(clean, value)
	}
	return clean
}

func localImportName(spec string) (string, error) {
	path := strings.TrimPrefix(strings.Trim(spec, " "), "./")
	if path == "" || len(path) > 240 || strings.HasPrefix(path, "/") {
		return "", fmt.Errorf("nonlocal import %q", spec)
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("nonlocal import %q", spec)
		}
		for _, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.') {
				return "", fmt.Errorf("unsupported local import %q", spec)
			}
		}
	}
	return filepath.FromSlash(path), nil
}

func localStat(root *os.Root, rel string) (os.FileInfo, error) {
	parts := strings.Split(rel, string(filepath.Separator))
	name := ""
	var info os.FileInfo
	for _, part := range parts {
		name = filepath.Join(name, part)
		st, err := root.Lstat(name)
		if err != nil {
			return nil, err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("symlink not allowed in source snapshot: %s", name)
		}
		info = st
	}
	return info, nil
}

func localTarget(root *os.Root, importer, spec string) (string, error) {
	name, err := localImportName(spec)
	if err != nil {
		return "", err
	}
	raw := filepath.Join(filepath.Dir(importer), name)
	candidates := []string{raw}
	if !strings.HasSuffix(name, ".aev") {
		candidates = append(candidates, raw+".aev")
	}
	candidates = append(candidates, filepath.Join(raw, "lib.aev"))
	for _, p := range candidates {
		st, err := localStat(root, p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if st.Mode().IsRegular() {
			if filepath.Ext(p) != ".aev" {
				return "", fmt.Errorf("import must point to a .aev file: %s", p)
			}
			return p, nil
		}
		if !st.IsDir() {
			return "", fmt.Errorf("invalid local import file: %s", p)
		}
	}
	return "", fmt.Errorf("local import %q missing beside %s", spec, importer)
}

// Parse-only discovers imports from bytes already copied into a bounded,
// private snapshot. Only the native resolver combines declarations/aliases.
// Neither its project/lib fallback nor its environment search is used.
func snapshotLocalSources(dir, fe, source string, call func(string, ...string) error) (string, error) {
	return snapshotSources(dir, fe, source, "", call)
}

func snapshotSources(dir, fe, source, stdlib string, call func(string, ...string) error) (string, error) {
	return snapshotWorkspace(dir, fe, source, stdlib, "", call)
}

func snapshotWorkspace(dir, fe, source, stdlib, workspace string, call func(string, ...string) error) (string, error) {
	abs, err := filepath.Abs(source)
	if err != nil {
		return "", err
	}
	rootPath, entry := filepath.Dir(abs), filepath.Base(abs)
	if workspace != "" {
		if !filepath.IsAbs(workspace) {
			return "", fmt.Errorf("package workspace source path must be absolute")
		}
		rootPath = filepath.Clean(workspace)
		entry, err = filepath.Rel(rootPath, abs)
		if err != nil || !filepath.IsLocal(entry) || entry == "." {
			return "", fmt.Errorf("entry source must be inside the package workspace")
		}
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if filepath.Ext(entry) != ".aev" {
		return "", fmt.Errorf("expected a .aev source file")
	}
	var stdRoot *os.Root
	if stdlib != "" {
		if !filepath.IsAbs(stdlib) {
			return "", fmt.Errorf("standard-library source path must be absolute")
		}
		st, err := os.Lstat(stdlib)
		if err != nil {
			return "", fmt.Errorf("standard-library source directory: %w", err)
		}
		if !st.IsDir() {
			return "", fmt.Errorf("standard-library source path must be a regular directory")
		}
		stdRoot, err = os.OpenRoot(stdlib)
		if err != nil {
			return "", fmt.Errorf("open standard-library source directory: %w", err)
		}
		defer stdRoot.Close()
	}
	sourceTree := filepath.Join(dir, "source")
	stdTree := filepath.Join(dir, "stdlib")
	packages := packageSnapshots{root: root, tree: sourceTree}
	preflight := filepath.Join(dir, "imports.json")
	type sourceKey struct {
		rel string
		std bool
	}
	states := make(map[sourceKey]uint8)
	total := 0
	var visit func(sourceKey, int) error
	visit = func(key sourceKey, depth int) error {
		rel := key.rel
		input, tree := root, sourceTree
		if key.std {
			input, tree = stdRoot, stdTree
		}
		switch states[key] {
		case 1:
			return fmt.Errorf("cyclic local import: %s", rel)
		case 2:
			return nil
		}
		if depth > 12 || len(states) >= 24 {
			return fmt.Errorf("local import graph exceeds depth or file limit")
		}
		states[key] = 1
		st, err := localStat(input, rel)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("source path is not a regular file: %s", rel)
		}
		in, err := input.Open(rel)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(in, (64<<10)+1))
		_ = in.Close()
		if err != nil {
			return err
		}
		total += len(data)
		if len(data) > 64<<10 || total > 256<<10 {
			return fmt.Errorf("local source snapshot exceeds byte limits")
		}
		out := filepath.Join(tree, rel)
		if err := os.MkdirAll(filepath.Dir(out), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(out, data, 0600); err != nil {
			return err
		}
		if err := call(fe, out, "--parse-only", "-o", preflight); err != nil {
			return fmt.Errorf("native frontend parse-only %s: %w", rel, err)
		}
		raw, err := readBounded(preflight, 256<<10)
		if err != nil {
			return err
		}
		var ast struct {
			Type          string
			SchemaVersion int
			Body          []struct{ Type, Spec string }
		}
		if err := json.Unmarshal(raw, &ast); err != nil {
			return fmt.Errorf("read imports for %s: %w", rel, err)
		}
		if ast.Type != "Program" || ast.SchemaVersion != 7 {
			return fmt.Errorf("unsupported frontend schema for %s", rel)
		}
		for _, stmt := range ast.Body {
			if stmt.Type != "Import" {
				continue
			}
			next := sourceKey{std: key.std}
			spec := strings.Trim(stmt.Spec, " ")
			if module, std := strings.CutPrefix(spec, "std:"); std && stdRoot != nil {
				if !validStandardModule(module) {
					return fmt.Errorf("unsupported standard import %q", spec)
				}
				next.std = true
				next.rel, err = localTarget(stdRoot, "root.aev", module)
			} else if _, qualified := strings.CutPrefix(spec, "std:"); !qualified && workspace != "" && !key.std && strings.Contains(spec, ":") {
				next.rel, err = packages.resolve(rel, spec)
			} else {
				next.rel, err = localTarget(input, rel, spec)
			}
			if err != nil {
				return err
			}
			if err := visit(next, depth+1); err != nil {
				return err
			}
		}
		states[key] = 2
		return nil
	}
	if err := visit(sourceKey{rel: entry}, 0); err != nil {
		return "", err
	}
	if err := packages.flush(); err != nil {
		return "", err
	}
	return filepath.Join(sourceTree, entry), nil
}
