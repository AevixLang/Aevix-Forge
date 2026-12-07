package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type pinnedPackage struct {
	Path    string
	Version string
}

type packageLock struct {
	Dependencies map[string]pinnedPackage
}

type packageSnapshots struct {
	root      *os.Root
	tree      string
	originals map[string]packageLock
	selected  map[string]packageLock
}

func (p *packageSnapshots) lockFor(importer string) (string, packageLock, error) {
	for dir := filepath.Dir(importer); ; dir = filepath.Dir(dir) {
		rel := filepath.Join(dir, "aevix.lock")
		if cached, ok := p.originals[rel]; ok {
			return rel, cached, nil
		}
		st, err := localStat(p.root, rel)
		if err == nil {
			if !st.Mode().IsRegular() {
				return "", packageLock{}, fmt.Errorf("package lock is not a regular file")
			}
			f, err := p.root.Open(rel)
			if err != nil {
				return "", packageLock{}, err
			}
			data, err := io.ReadAll(io.LimitReader(f, (32<<10)+1))
			_ = f.Close()
			if err != nil || len(data) > 32<<10 {
				return "", packageLock{}, fmt.Errorf("unreadable or oversized package lock")
			}
			var lock packageLock
			if err := json.Unmarshal(data, &lock); err != nil {
				return "", packageLock{}, fmt.Errorf("invalid package lock: %w", err)
			}
			if p.originals == nil {
				p.originals = make(map[string]packageLock)
			}
			p.originals[rel] = lock
			return rel, lock, nil
		}
		if !os.IsNotExist(err) {
			return "", packageLock{}, err
		}
		if dir == "." {
			break
		}
	}
	return "", packageLock{}, fmt.Errorf("no aevix.lock inside the selected workspace for %s", importer)
}

func (p *packageSnapshots) resolve(importer, spec string) (string, error) {
	name, rawModule, _ := strings.Cut(spec, ":")
	checked, err := localImportName(name)
	if err != nil || checked != name || filepath.Base(name) != name {
		return "", fmt.Errorf("unsupported local package name %q", name)
	}
	module, err := localImportName(rawModule)
	if err != nil || module != rawModule {
		return "", fmt.Errorf("unsupported package module %q", rawModule)
	}
	lockPath, lock, err := p.lockFor(importer)
	if err != nil {
		return "", err
	}
	dependency := lock.Dependencies[name]
	if dependency.Path == "" || filepath.IsAbs(dependency.Path) {
		return "", fmt.Errorf("package %q is not pinned to a relative local path", name)
	}
	lockedDir := filepath.Dir(lockPath)
	pkgDir := filepath.Join(lockedDir, filepath.FromSlash(dependency.Path))
	if !filepath.IsLocal(pkgDir) {
		return "", fmt.Errorf("package %q escapes the selected workspace", name)
	}
	if pkgDir != "." {
		st, err := localStat(p.root, pkgDir)
		if err != nil {
			return "", err
		}
		if !st.IsDir() {
			return "", fmt.Errorf("package path is not a directory")
		}
	}
	target, err := localTarget(p.root, filepath.Join(pkgDir, "root.aev"), module)
	if err != nil {
		return "", err
	}
	canned, err := filepath.Rel(lockedDir, pkgDir)
	if err != nil {
		return "", err
	}
	dependency.Path = filepath.ToSlash(canned)
	if p.selected == nil {
		p.selected = make(map[string]packageLock)
	}
	selected, ok := p.selected[lockPath]
	if !ok {
		selected.Dependencies = make(map[string]pinnedPackage)
	}
	selected.Dependencies[name] = dependency
	p.selected[lockPath] = selected
	return target, nil
}

func (p *packageSnapshots) flush() error {
	// The pinned frontend expects lowercase JSON property names.
	for rel, lock := range p.selected {
		deps := make(map[string]map[string]string, len(lock.Dependencies))
		for name, dep := range lock.Dependencies {
			deps[name] = map[string]string{"path": dep.Path, "version": dep.Version}
		}
		payload, err := json.Marshal(map[string]any{"dependencies": deps})
		if err != nil {
			return err
		}
		path := filepath.Join(p.tree, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(path, payload, 0600); err != nil {
			return err
		}
	}
	return nil
}
