package main

import (
	"context"
	"debug/elf"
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
	return buildExecutableTargetProfile(fe, sema, src, output, "darwin-arm64", opts, timings)
}

func buildExecutableTargetProfile(fe, sema, src, output, target string, opts forge.DarwinOptions, timings compileTimings) error {
	return buildExecutableWithSources(fe, sema, src, output, target, "", opts, timings)
}

func buildExecutableWithSources(fe, sema, src, output, target, stdlib string, opts forge.DarwinOptions, timings compileTimings) error {
	return buildExecutableWithWorkspace(fe, sema, src, output, target, stdlib, "", opts, timings)
}

func buildExecutableWithWorkspace(fe, sema, src, output, target, stdlib, workspace string, opts forge.DarwinOptions, timings compileTimings, build ...*nativeBuild) error {
	switch target {
	case "darwin-arm64":
		if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
			return fmt.Errorf("Darwin executable output requires macOS ARM64")
		}
	case "linux-x86_64":
		if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
			return fmt.Errorf("Linux executable output requires Linux x86-64; omit -o to emit assembly on this host")
		}
	default:
		return fmt.Errorf("unknown target %q", target)
	}
	if filepath.Ext(output) == ".aev" {
		return fmt.Errorf("executable output cannot use the .aev extension")
	}
	inputs := []string{src, fe, sema}
	var native *nativeBuild
	if len(build) > 0 && build[0] != nil {
		native = build[0]
		inputs = append(inputs, native.manifest)
		for _, name := range native.objects {
			inputs = append(inputs, filepath.Join(native.root, name))
		}
	}
	var runtimeObject string
	if target == "darwin-arm64" {
		resolvedSema, err := filepath.EvalSymlinks(sema)
		if err != nil {
			return fmt.Errorf("resolve semantic checker: %w", err)
		}
		runtimeObject = filepath.Join(filepath.Dir(resolvedSema), "runtime.o")
		inputs = append(inputs, runtimeObject)
	}
	output, err := filepath.Abs(output)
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
	for _, input := range inputs {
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
	var foreign []string
	if native != nil {
		foreign, err = native.stageObjects(tmp)
		if err != nil {
			return err
		}
	}
	asm, err := os.OpenFile(filepath.Join(tmp, "program.s"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	var plan linuxLinkPlan
	genErr := runTargetWithWorkspace(fe, sema, "", src, target, stdlib, workspace, asm, opts, timings, &plan, native)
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
	var cmd *exec.Cmd
	if target == "linux-x86_64" {
		args := []string{asm.Name()}
		if plan.requireRuntime {
			real, err := filepath.EvalSymlinks(sema)
			if err != nil {
				return fmt.Errorf("resolve semantic checker: %w", err)
			}
			obj := filepath.Join(filepath.Dir(real), "runtime.o")
			info, err := os.Stat(obj)
			if err != nil {
				return fmt.Errorf("Linux runtime object: %w", err)
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("Linux runtime.o must be a regular file")
			}
			if initial != nil && os.SameFile(initial, info) {
				return fmt.Errorf("output would overwrite Linux runtime.o")
			}
			if err := verifyLinuxRuntimeObject(obj); err != nil {
				return err
			}
			args = append(args, obj)
		}
		args = append(args, foreign...)
		if plan.requireRuntime || plan.requireMath {
			args = append(args, "-lm")
		}
		args = append(args, "-o", candidate)
		cmd = exec.CommandContext(ctx, "/usr/bin/cc", args...)
	} else {
		args := []string{"clang", "-arch", "arm64", "-Wl,-dead_strip", asm.Name(), runtimeObject}
		args = append(args, foreign...)
		args = append(args, "-lm", "-o", candidate)
		cmd = exec.CommandContext(ctx, "/usr/bin/xcrun", args...)
	}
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
	if target == "linux-x86_64" {
		err = verifyLinuxExecutable(candidate)
	} else {
		err = verifyExecutable(candidate)
	}
	if err != nil {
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

func verifyLinuxExecutable(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("missing linked executable: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return fmt.Errorf("linker did not produce an executable file")
	}
	file, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("read linked ELF: %w", err)
	}
	defer file.Close()
	if file.Class != elf.ELFCLASS64 || file.Data != elf.ELFDATA2LSB || file.Machine != elf.EM_X86_64 ||
		(file.Type != elf.ET_EXEC && file.Type != elf.ET_DYN) || file.Entry == 0 {
		return fmt.Errorf("linker did not produce an x86-64 ELF executable")
	}
	return nil
}

func verifyLinuxRuntimeObject(path string) error {
	file, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("read Linux runtime.o: %w", err)
	}
	defer file.Close()
	if file.Class != elf.ELFCLASS64 || file.Data != elf.ELFDATA2LSB ||
		file.Machine != elf.EM_X86_64 || file.Type != elf.ET_REL {
		return fmt.Errorf("Linux runtime.o must be an x86-64 ELF relocatable object")
	}
	return nil
}
