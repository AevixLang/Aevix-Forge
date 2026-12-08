// forge-aevix is an experimental isolated-function bridge, not the Aevix CLI.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"aevixforge/internal/forge"
)

func main() {
	fe := flag.String("frontend", "", "absolute path to the trusted native Aevix frontend")
	sema := flag.String("sema", "", "absolute path to the matching trusted Aevix semantic checker")
	fn := flag.String("function", "", "name of the exported entry function")
	program := flag.Bool("program", false, "emit a standalone program entry instead of an exported function")
	fpCellRegs := flag.Bool("experiment-fp-cell-regs", false, "experiment only: keep Darwin floating cells in callee-saved FP registers")
	fpCellForward := flag.Bool("experiment-fp-cell-forwarding", false, "experiment only: remove redundant loads from promoted Darwin floating cells")
	disable := flag.String("no-opt", "", "experiment only: comma-separated cell-regs,word-temps,reciprocal-i64,hoist-reciprocal-i64,byte-equality,byte-match,bool-ranges")
	enableRanges := flag.Bool("experimental-bool-ranges", false, "opt in to research-only signed range inlining")
	out := flag.String("o", "", "link executable to this path (requires -program)")
	workspace := flag.String("workspace", "", "absolute root for locally pinned packages; no registry or Git fetches")
	manifest := flag.String("native-manifest", "", "explicit root aevix.toml for trusted native integer libraries")
	stdlib := flag.String("stdlib", "", "absolute path to standard-library source from the matching Aevix toolchain")
	target := flag.String("target", "darwin-arm64", "target: darwin-arm64 or scalar linux-x86_64 function module")
	profile := flag.Bool("timings", false, "report compiler phase wall times as JSON on stderr")
	flag.Parse()
	if flag.NArg() != 1 || !filepath.IsAbs(*fe) || !filepath.IsAbs(*sema) || (*program == (*fn != "")) || (*out != "" && !*program) || (*stdlib != "" && !filepath.IsAbs(*stdlib)) || (*workspace != "" && !filepath.IsAbs(*workspace)) {
		fmt.Fprintln(os.Stderr, "usage: forge-aevix [-target target] [-stdlib /path] [-workspace /path] -frontend /path -sema /path (-function name | -program [-o executable]) input.aev")
		os.Exit(2)
	}
	if *target != "darwin-arm64" && *target != "linux-x86_64" {
		fmt.Fprintf(os.Stderr, "forge-aevix: unknown target %q\n", *target)
		os.Exit(2)
	}
	if *fpCellForward && !*fpCellRegs {
		fmt.Fprintln(os.Stderr, "forge-aevix: floating cell forwarding requires -experiment-fp-cell-regs")
		os.Exit(2)
	}
	if *target == "linux-x86_64" && (*disable != "" || *fpCellRegs) {
		fmt.Fprintln(os.Stderr, "forge-aevix: linux-x86_64 does not use Darwin optimization switches")
		os.Exit(2)
	}
	opts, err := parseDisabledOptimizations(*disable)
	opts.EnableFloatCellRegisters = *fpCellRegs
	opts.EnableFloatCellForwarding = *fpCellForward
	if err != nil {
		fmt.Fprintln(os.Stderr, "forge-aevix:", err)
		os.Exit(2)
	}
	opts.EnableBoolRanges = *enableRanges && !opts.DisableBoolRanges
	var timings compileTimings
	if *profile {
		timings = make(compileTimings)
	}
	var native *nativeBuild
	if *manifest != "" {
		if !*program || !filepath.IsAbs(*manifest) {
			fmt.Fprintln(os.Stderr, "forge-aevix: native manifest requires -program and an absolute path")
			os.Exit(2)
		}
		native, err = loadNativeBuild(*manifest, flag.Arg(0))
		if err != nil {
			fmt.Fprintln(os.Stderr, "forge-aevix:", err)
			os.Exit(1)
		}
	}
	done := timings.track("total")
	if *out != "" {
		err = buildExecutableWithWorkspace(*fe, *sema, flag.Arg(0), *out, *target, *stdlib, *workspace, opts, timings, native)
	} else {
		err = runTargetWithWorkspace(*fe, *sema, *fn, flag.Arg(0), *target, *stdlib, *workspace, os.Stdout, opts, timings, nil, native)
	}
	done()
	if timings != nil {
		timings.write(os.Stderr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "forge-aevix:", err)
		os.Exit(1)
	}
}

func parseDisabledOptimizations(raw string) (forge.DarwinOptions, error) {
	var opts forge.DarwinOptions
	if raw == "" {
		return opts, nil
	}
	for _, name := range strings.Split(raw, ",") {
		switch name {
		case "bool-ranges":
			opts.DisableBoolRanges = true
		case "byte-match":
			opts.DisableByteOrdinalMatch = true
		case "byte-equality":
			opts.DisableByteEquality = true
		case "cell-regs":
			opts.DisableCellRegisters = true
		case "word-temps":
			opts.DisableWordTemps = true
		case "reciprocal-i64":
			opts.DisableReciprocalI64 = true
		case "hoist-reciprocal-i64":
			opts.DisableReciprocalHoisting = true
		default:
			return forge.DarwinOptions{}, fmt.Errorf("unknown optimization %q", name)
		}
	}
	return opts, nil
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
	return runWithOptions(fe, sema, fn, source, out, forge.DarwinOptions{})
}

func runWithOptions(fe, sema, fn, source string, out io.Writer, opts forge.DarwinOptions) error {
	return runProfile(fe, sema, fn, source, out, opts, nil)
}

func runProfile(fe, sema, fn, source string, out io.Writer, opts forge.DarwinOptions, timings compileTimings) error {
	return runTargetProfile(fe, sema, fn, source, "darwin-arm64", out, opts, timings)
}

func runTargetProfile(fe, sema, fn, source, target string, out io.Writer, opts forge.DarwinOptions, timings compileTimings) error {
	return runTargetWithLinkPlan(fe, sema, fn, source, target, out, opts, timings, nil)
}

type linuxLinkPlan struct {
	requireRuntime bool
	requireMath    bool
}

func runTargetWithLinkPlan(fe, sema, fn, source, target string, out io.Writer, opts forge.DarwinOptions, timings compileTimings, plan *linuxLinkPlan) error {
	return runTargetWithSources(fe, sema, fn, source, target, "", out, opts, timings, plan)
}

func runTargetWithSources(fe, sema, fn, source, target, stdlib string, out io.Writer, opts forge.DarwinOptions, timings compileTimings, plan *linuxLinkPlan) error {
	return runTargetWithWorkspace(fe, sema, fn, source, target, stdlib, "", out, opts, timings, plan)
}

func runTargetWithWorkspace(fe, sema, fn, source, target, stdlib, workspace string, out io.Writer, opts forge.DarwinOptions, timings compileTimings, plan *linuxLinkPlan, build ...*nativeBuild) error {

	if target != "darwin-arm64" && target != "linux-x86_64" {
		return fmt.Errorf("unknown target %q", target)
	}
	if target == "linux-x86_64" && opts != (forge.DarwinOptions{}) {
		return fmt.Errorf("linux-x86_64 does not use Darwin optimization switches")
	}

	dir, err := os.MkdirTemp("", "forge-aevix-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	ast := filepath.Join(dir, "ast.json")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	call := func(exe string, args ...string) error {
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = dir
		cmd.Env = localFrontendEnv(os.Environ())
		if stdlib != "" {
			cmd.Env = append(cmd.Env, "AEVIX_STDLIB="+filepath.Join(dir, "stdlib"))
		}
		cmd.Stdout = os.Stderr
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	done := timings.track("snapshot")
	snapshot, err := snapshotWorkspace(dir, fe, source, stdlib, workspace, call)
	done()
	if err != nil {
		return err
	}
	done = timings.track("frontend")
	err = call(fe, snapshot, "-o", ast)
	done()
	if err != nil {
		return fmt.Errorf("native frontend: %w", err)
	}
	if stdlib != "" || workspace != "" {
		if err := verifyFrozenSourceMap(dir, ast); err != nil {
			return err
		}
	}
	var native map[string]forge.NativeSignature
	semaArgs := []string{ast, snapshot}
	if len(build) > 0 && build[0] != nil {
		if fn != "" {
			return fmt.Errorf("native calls require a standalone program")
		}
		native = build[0].signatures
		flags, err := writeNativeSemaInputs(dir, native)
		if err != nil {
			return err
		}
		semaArgs = append(semaArgs, flags...)
	}
	done = timings.track("semantic_check")
	err = call(sema, semaArgs...)
	done()
	if err != nil {
		return fmt.Errorf("native sema: %w", err)
	}
	done = timings.track("lower_ir")
	checked, err := readBounded(ast, forge.MaxCheckedAevixBytes)
	if err != nil {
		done()
		return err
	}
	var flow forge.Module
	if fn == "" {
		flow, err = forge.LowerCheckedAevixProgramWithOptions(checked, forge.AevixLowerOptions{DisableByteEquality: opts.DisableByteEquality, DisableByteOrdinalMatch: opts.DisableByteOrdinalMatch, EnableBoolRanges: opts.EnableBoolRanges, NativeSignatures: native})
	} else {
		flow, err = forge.LowerCheckedAevix(checked, fn)
	}
	done()
	if err != nil {
		return err
	}
	done = timings.track("emit_assembly")
	defer done()
	if target == "linux-x86_64" {
		if plan != nil {
			plan.requireRuntime = forge.LinuxX8664NeedsRuntime(flow)
			plan.requireMath = forge.LinuxX8664NeedsMathLibrary(flow)
		}
		return forge.EmitLinuxX8664Module(out, flow)
	}
	return forge.EmitDarwinARM64ModuleWithOptions(out, flow, opts)
}
