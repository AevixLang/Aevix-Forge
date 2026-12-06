package main

import (
	"aevixforge/internal/forge"
	"bytes"
	"fmt"
	"io"
	"os"
)

func main() {
	args := os.Args[1:]
	optimize := len(args) == 2 && args[0] == "--opt"
	if optimize {
		args = args[1:]
	}
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: forge [--opt] input.fir")
		os.Exit(2)
	}
	if err := run(args[0], optimize); err != nil {
		fmt.Fprintf(os.Stderr, "forge: %v\n", err)
		os.Exit(1)
	}
}

func run(path string, optimize bool) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return compile(file, os.Stdout, optimize)
}

func compile(in io.Reader, out io.Writer, optimize bool) error {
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
	return forge.EmitDarwinARM64(out, p)
}
