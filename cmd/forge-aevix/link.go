package main

import (
	"context"
	"debug/macho"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"aevixforge/internal/forge"
)

// Build and verify in the destination directory, then rename in one operation
// so an existing executable remains usable if compilation or linking fails.
func buildExecutable(fe, sema, src, output string) error {
	return buildExecutableWithOptions(fe, sema, src, output, forge.DarwinOptions{})
}

func buildExecutableWithOptions(fe, sema, src, output string, opts forge.DarwinOptions) error {
	return buildExecutableProfile(fe, sema, src, output, opts, nil)
}

func buildExecutableProfile(fe, sema, src, output string, opts forge.DarwinOptions, timings compileTimings) error {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return fmt.Errorf("executable output currently requires macOS ARM64")
	}
	if filepath.Ext(output) == ".aev" {
		return fmt.Errorf("executable output cannot use the .aev extension")
	}
	resolvedSema, err := filepath.EvalSymlinks(sema)
	if err != nil {
		return fmt.Errorf("resolve semantic checker: %w", err)
	}
	runtimeObject := filepath.Join(filepath.Dir(resolvedSema), "runtime.o")
	output, err = filepath.Abs(output)
	if err != nil {
		return err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(output))
	if err != nil {
		return fmt.Errorf("resolve output directory: %w", err)
	}
	output = filepath.Join(dir, filepath.Base(output))
	initial, err := outputState(output)
	if err != nil {
		return err
	}
	for _, input := range []string{src, fe, sema, runtimeObject} {
		info, err := os.Stat(input)
		if err != nil {
			return fmt.Errorf("compiler input %s: %w", input, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("compiler input must be a regular file: %s", input)
		}
		if initial != nil && os.SameFile(initial, info) {
			return fmt.Errorf("output would overwrite compiler input: %s", input)
		}
	}
	tmp, err := os.MkdirTemp(dir, ".forge-link-")
	if err != nil {
		return fmt.Errorf("stage executable: %w", err)
	}
	defer os.RemoveAll(tmp)
	asm, err := os.OpenFile(filepath.Join(tmp, "program.s"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	genErr := runProfile(fe, sema, "", src, asm, opts, timings)
	closeErr := asm.Close()
	if genErr != nil {
		return genErr
	}
	if closeErr != nil {
		return closeErr
	}
	candidate := filepath.Join(tmp, "program")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/xcrun", "clang", "-arch", "arm64", "-Wl,-dead_strip", asm.Name(), runtimeObject, "-lm", "-o", candidate)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	done := timings.track("assemble_link")
	err = cmd.Run()
	done()
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("native link: %w", ctx.Err())
		}
		return fmt.Errorf("native link: %w", err)
	}
	done = timings.track("verify_publish")
	defer done()
	if err := verifyExecutable(candidate); err != nil {
		return err
	}
	current, err := outputState(output)
	if err != nil {
		return err
	}
	if (initial == nil) != (current == nil) ||
		(initial != nil && (!os.SameFile(initial, current) || initial.ModTime() != current.ModTime() || initial.Size() != current.Size())) {
		return fmt.Errorf("output changed during build; existing file kept")
	}
	if err := os.Rename(candidate, output); err != nil {
		return fmt.Errorf("publish executable: %w", err)
	}
	return nil
}

func outputState(path string) (os.FileInfo, error) {
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
		return nil, fmt.Errorf("refusing to overwrite non-executable or non-regular output: %s", path)
	}
	return st, nil
}

func verifyExecutable(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("missing linked executable: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return fmt.Errorf("linker did not produce an executable file")
	}
	file, err := macho.Open(path)
	if err != nil {
		return fmt.Errorf("read linked Mach-O: %w", err)
	}
	defer file.Close()
	if file.Cpu != macho.CpuArm64 || file.Type != macho.TypeExec {
		return fmt.Errorf("linker did not produce an ARM64 Mach-O executable")
	}
	return nil
}
