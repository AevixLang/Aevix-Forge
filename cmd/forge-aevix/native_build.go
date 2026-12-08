package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"aevixforge/internal/forge"
)

const maxNativeObjectBytes = 16 << 20

type nativeBuild struct {
	manifest, root string
	signatures     map[string]forge.NativeSignature
	objects        []string
}

func parseNativeBuild(raw []byte) (map[string]forge.NativeSignature, []string, error) {
	signatures := map[string]forge.NativeSignature{}
	var objects []string
	var nativeSeen, buildSeen, linksSeen bool
	section := ""
	for i, rawLine := range strings.Split(string(raw), "\n") {
		// The supported native subset does not need '#' in its string
		// values; path/symbol validation below rejects it as well.
		line, _, _ := strings.Cut(rawLine, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"))
			if section == "native" {
				if nativeSeen {
					return nil, nil, fmt.Errorf("duplicate [native] section")
				}
				nativeSeen = true
			} else if section == "build" {
				if buildSeen {
					return nil, nil, fmt.Errorf("duplicate [build] section")
				}
				buildSeen = true
			}
			continue
		}
		key, text, found := strings.Cut(line, "=")
		key, text = strings.TrimSpace(key), strings.TrimSpace(text)
		if section == "build" && key == "link_files" {
			if !found || linksSeen || json.Unmarshal([]byte(text), &objects) != nil {
				return nil, nil, fmt.Errorf("invalid or duplicate link_files on line %d", i+1)
			}
			linksSeen = true
		}
		if section != "native" {
			continue
		}
		var decl string
		if !found || json.Unmarshal([]byte(text), &decl) != nil {
			return nil, nil, fmt.Errorf("native signature on line %d must be quoted", i+1)
		}
		if _, duplicate := signatures[key]; duplicate {
			return nil, nil, fmt.Errorf("duplicate native symbol %q", key)
		}
		ret, arguments, ok := strings.Cut(strings.TrimSpace(decl), "(")
		if !ok || !strings.HasSuffix(arguments, ")") {
			return nil, nil, fmt.Errorf("invalid signature for %q", key)
		}
		spec := forge.NativeSignature{Params: []string{}, Result: strings.TrimSpace(ret)}
		if inside := strings.TrimSpace(strings.TrimSuffix(arguments, ")")); inside != "" {
			for _, arg := range strings.Split(inside, ",") {
				spec.Params = append(spec.Params, strings.TrimSpace(arg))
			}
		}
		if err := forge.ValidateNativeSignature(key, spec); err != nil {
			return nil, nil, err
		}
		signatures[key] = spec
		if len(signatures) > 32 {
			return nil, nil, fmt.Errorf("native signature count exceeds limit")
		}
	}
	if len(signatures) == 0 || len(objects) == 0 || len(objects) > 16 {
		return nil, nil, fmt.Errorf("native manifest requires 1–32 signatures and 1–16 .o or .a link_files")
	}
	seen := map[string]bool{}
	for _, obj := range objects {
		ext := filepath.Ext(obj)
		local, err := localImportName(obj)
		if err != nil || local != obj || !filepath.IsLocal(obj) || strings.HasPrefix(obj, "-") || (ext != ".o" && ext != ".a") || seen[obj] {
			return nil, nil, fmt.Errorf("invalid native link file %q", obj)
		}
		seen[obj] = true
	}
	return signatures, objects, nil
}

func loadNativeBuild(path, source string) (*nativeBuild, error) {
	if filepath.Base(path) != "aevix.toml" {
		return nil, fmt.Errorf("native manifest must name aevix.toml")
	}
	real, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	src, err := filepath.EvalSymlinks(source)
	if err != nil {
		return nil, err
	}
	sourceAbs, err := filepath.Abs(src)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(real, sourceAbs)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("native manifest must be in the source project")
	}
	root, err := os.OpenRoot(real)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	st, err := localStat(root, "aevix.toml")
	if err != nil || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("native manifest must be a regular, non-symlink file")
	}
	file, err := root.Open("aevix.toml")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, (32<<10)+1))
	if err != nil || len(raw) > 32<<10 {
		return nil, fmt.Errorf("native manifest unreadable or oversized")
	}
	signatures, objects, err := parseNativeBuild(raw)
	if err != nil {
		return nil, err
	}
	return &nativeBuild{manifest: filepath.Join(real, "aevix.toml"), root: real, signatures: signatures, objects: objects}, nil
}

func writeNativeSemaInputs(dir string, entries map[string]forge.NativeSignature) ([]string, error) {
	data, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	output := filepath.Join(dir, "native-signatures.json")
	if err = os.WriteFile(output, data, 0600); err != nil {
		return nil, err
	}
	return []string{"--native-signatures", output}, nil
}

func (n nativeBuild) stageObjects(dir string) ([]string, error) {
	root, err := os.OpenRoot(n.root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	left := int64(maxNativeObjectBytes)
	copied := make([]string, 0, len(n.objects))
	for i, name := range n.objects {
		info, err := localStat(root, name)
		if err != nil || !info.Mode().IsRegular() || info.Size() < 4 || info.Size() > left {
			return nil, fmt.Errorf("native link input is missing, oversized or nonregular: %q", name)
		}
		f, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		openInfo, err := f.Stat()
		if err != nil || !openInfo.Mode().IsRegular() || !os.SameFile(info, openInfo) {
			f.Close()
			return nil, fmt.Errorf("native input changed before snapshot: %q", name)
		}
		data, readErr := io.ReadAll(io.LimitReader(f, left+1))
		after, statErr := f.Stat()
		f.Close()
		if readErr != nil || statErr != nil || int64(len(data)) != info.Size() || !after.ModTime().Equal(info.ModTime()) {
			return nil, fmt.Errorf("native input changed during snapshot: %q", name)
		}
		ext := filepath.Ext(name)
		if ext == ".a" && !strings.HasPrefix(string(data[:min(8, len(data))]), "!<arch>\n") {
			return nil, fmt.Errorf("only self-contained native archives are allowed: %q", name)
		}
		if ext == ".o" {
			magic := string(data[:4])
			if magic != "\x7fELF" && magic != "\xcf\xfa\xed\xfe" {
				return nil, fmt.Errorf("native object must be ELF or thin Mach-O object: %q", name)
			}
		}
		dest := filepath.Join(dir, fmt.Sprintf("native-%02d%s", i, ext))
		if err := os.WriteFile(dest, data, 0600); err != nil {
			return nil, err
		}
		copied = append(copied, dest)
		left -= int64(len(data))
	}
	return copied, nil
}
