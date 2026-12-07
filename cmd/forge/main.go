package main

import (
	"aevixforge/internal/forge"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	flags := flag.NewFlagSet("forge", flag.ContinueOnError)
	optimize := flags.Bool("opt", false, "optimize Forge IR v0")
	target := flags.String("target", "darwin-arm64", "target: darwin-arm64 or linux-x86_64")
	if err := flags.Parse(os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(2)
	}
	if flags.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: forge [--opt] [--target target] input.fir")
		os.Exit(2)
	}
	if err := run(flags.Arg(0), *optimize, *target); err != nil {
		fmt.Fprintf(os.Stderr, "forge: %v\n", err)
		os.Exit(1)
	}
}

func run(path string, optimize bool, target string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return compileTarget(file, os.Stdout, optimize, target)
}

func compile(in io.Reader, out io.Writer, optimize bool) error {
	return compileTarget(in, out, optimize, "darwin-arm64")
}

func compileTarget(in io.Reader, out io.Writer, optimize bool, target string) error {
	if target != "darwin-arm64" && target != "linux-x86_64" {
		return fmt.Errorf("unknown target %q", target)
	}
	const limit = 64 << 10
	src, err := io.ReadAll(io.LimitReader(in, limit+1))
	if err != nil {
		return err
	}
	if len(src) > limit {
		return fmt.Errorf("IR exceeds %d bytes", limit)
	}
	for rest := src; len(rest) > 0; {
		line, tail, _ := bytes.Cut(rest, []byte("\n"))
		rest = tail
		line, _, _ = bytes.Cut(line, []byte("#"))
		fields := bytes.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) == 2 && string(fields[0]) == "forge-ir" && string(fields[1]) == "1" {
			if optimize {
				return fmt.Errorf("--opt supports Forge IR v0 only")
			}
			f, err := forge.ParseFlow(src)
			if err != nil {
				return err
			}
			if target == "linux-x86_64" {
				return fmt.Errorf("linux-x86_64 currently supports Forge IR v0 only")
			}
			return forge.EmitDarwinARM64Flow(out, f)
		}
		break
	}
	p, err := forge.Parse(bytes.NewReader(src))
	if err != nil {
		return err
	}
	if optimize {
		p, err = forge.Optimize(p)
		if err != nil {
			return err
		}
	}
	if target == "linux-x86_64" {
		return forge.EmitLinuxX8664(out, p)
	}
	return forge.EmitDarwinARM64(out, p)
}
