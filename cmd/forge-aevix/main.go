// forge-aevix is an experimental isolated-function bridge, not the Aevix CLI.
package main

import (
	"aevixforge/internal/forge"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func main() {
	fe := flag.String("frontend", "", "absolute path to the trusted native Aevix frontend")
	sema := flag.String("sema", "", "absolute path to the matching trusted Aevix semantic checker")
	fn := flag.String("function", "", "name of the exported entry function")
	program := flag.Bool("program", false, "emit a standalone program entry instead of an exported function")
	out := flag.String("o", "", "link executable to this path (requires -program)")
	flag.Parse()
	if flag.NArg() != 1 || !filepath.IsAbs(*fe) || !filepath.IsAbs(*sema) || (*program == (*fn != "")) || (*out != "" && !*program) {
		fmt.Fprintln(os.Stderr, "usage: forge-aevix -frontend /path -sema /path (-function name | -program [-o executable]) input.aev")
		os.Exit(2)
	}
	var err error
	if *out != "" {
		err = buildExecutable(*fe, *sema, flag.Arg(0), *out)
	} else {
		err = run(*fe, *sema, *fn, flag.Arg(0), os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "forge-aevix:", err)
		os.Exit(1)
	}
}

func readBounded(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if int64(len(b)) > max {
		return nil, fmt.Errorf("bridge input exceeds %d bytes", max)
	}
	return b, err
}

func run(fe, sema, fn, source string, out io.Writer) error {
	data, err := readBounded(source, 64<<10)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "forge-aevix-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	snapshot := filepath.Join(dir, "input.aev")
	ast := filepath.Join(dir, "ast.json")
	if err := os.WriteFile(snapshot, data, 0600); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	call := func(exe string, args ...string) error {
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = dir
		cmd.Stdout = os.Stderr
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	if err := call(fe, snapshot, "-o", ast); err != nil {
		return fmt.Errorf("native frontend: %w", err)
	}
	if err := call(sema, ast, snapshot); err != nil {
		return fmt.Errorf("native sema: %w", err)
	}
	checked, err := readBounded(ast, 256<<10)
	if err != nil {
		return err
	}
	var flow forge.Module
	if fn == "" {
		flow, err = forge.LowerCheckedAevixProgram(checked)
	} else {
		flow, err = forge.LowerCheckedAevix(checked, fn)
	}
	if err != nil {
		return err
	}
	return forge.EmitDarwinARM64Module(out, flow)
}
