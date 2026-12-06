package main

import (
	"aevixforge/internal/forge"
	"fmt"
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
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	p, err := forge.Parse(f)
	if err != nil {
		return err
	}
	if optimize {
		p, err = forge.Optimize(p)
		if err != nil {
			return err
		}
	}
	return forge.EmitDarwinARM64(os.Stdout, p)
}
