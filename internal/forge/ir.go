// Package forge verifies and lowers the initial scalar Forge IR.
package forge

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type Op uint8

const (
	Arg Op = iota + 1
	Const
	Add
	Sub
	Mul
)

type Inst struct {
	Op   Op
	Imm  int64
	A, B int
}

type Program struct {
	Arity  int
	Values []Inst
	Result int
}

// Verify enforces sequential SSA definitions and the currently supported ABI.
func (p Program) Verify() error {
	if p.Arity < 0 || p.Arity > 8 {
		return fmt.Errorf("arity must be in [0,8]")
	}
	if len(p.Values) == 0 || len(p.Values) > 256 {
		return fmt.Errorf("expected 1 to 256 values")
	}
	for i, v := range p.Values {
		switch v.Op {
		case Arg:
			if v.Imm < 0 || v.Imm >= int64(p.Arity) {
				return fmt.Errorf("value %d: argument out of range", i)
			}
		case Const:
		case Add, Sub, Mul:
			if v.A < 0 || v.A >= i || v.B < 0 || v.B >= i {
				return fmt.Errorf("value %d: use before definition", i)
			}
		default:
			return fmt.Errorf("value %d: unsupported operation", i)
		}
	}
	if p.Result < 0 || p.Result >= len(p.Values) {
		return fmt.Errorf("return references undefined value")
	}
	return nil
}

// Parse reads a line-oriented form: forge-ir 0, args N, ordered definitions,
// then ret %N. Comments start with #. Input size and value count are bounded.
func Parse(r io.Reader) (Program, error) {
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return Program{}, err
	}
	if len(data) > limit {
		return Program{}, fmt.Errorf("IR exceeds %d bytes", limit)
	}
	s := bufio.NewScanner(strings.NewReader(string(data)))
	p := Program{Result: -1}
	phase, line := 0, 0
	for s.Scan() {
		line++
		f := strings.Fields(strings.SplitN(s.Text(), "#", 2)[0])
		if len(f) == 0 {
			continue
		}
		if err := p.parseLine(&phase, f); err != nil {
			return Program{}, fmt.Errorf("line %d: %w", line, err)
		}
	}
	if err := s.Err(); err != nil {
		return Program{}, err
	}
	if phase != 3 {
		return Program{}, fmt.Errorf("incomplete IR: expected header, args, definitions and ret")
	}
	if err := p.Verify(); err != nil {
		return Program{}, err
	}
	return p, nil
}

func id(s string) (int, error) {
	if len(s) < 2 || s[0] != '%' {
		return 0, fmt.Errorf("expected value reference, got %q", s)
	}
	v, err := strconv.ParseUint(s[1:], 10, 8)
	if err != nil {
		return 0, fmt.Errorf("invalid value reference %q", s)
	}
	return int(v), nil
}

func (p *Program) parseLine(phase *int, f []string) error {
	switch *phase {
	case 0:
		if len(f) != 2 || f[0] != "forge-ir" || f[1] != "0" {
			return fmt.Errorf("expected forge-ir 0")
		}
		*phase = 1
		return nil
	case 1:
		if len(f) != 2 || f[0] != "args" {
			return fmt.Errorf("expected args N")
		}
		n, e := strconv.Atoi(f[1])
		if e != nil || n < 0 || n > 8 {
			return fmt.Errorf("invalid arity %q", f[1])
		}
		p.Arity = n
		*phase = 2
		return nil
	case 3:
		return fmt.Errorf("unexpected statement after ret")
	}
	if f[0] == "ret" {
		if len(f) != 2 {
			return fmt.Errorf("expected ret %%N")
		}
		v, e := id(f[1])
		if e != nil {
			return e
		}
		p.Result = v
		*phase = 3
		return nil
	}
	if len(f) < 4 || f[1] != "=" {
		return fmt.Errorf("expected %%N = operation operands")
	}
	n, e := id(f[0])
	if e != nil {
		return e
	}
	if n != len(p.Values) {
		return fmt.Errorf("expected next definition %%%d", len(p.Values))
	}
	var in Inst
	switch f[2] {
	case "arg", "const":
		if len(f) != 4 {
			return fmt.Errorf("expected one integer operand")
		}
		v, e := strconv.ParseInt(f[3], 10, 64)
		if e != nil {
			return fmt.Errorf("invalid integer %q", f[3])
		}
		in.Imm = v
		in.Op = Const
		if f[2] == "arg" {
			in.Op = Arg
		}
	case "add", "sub", "mul":
		if len(f) != 5 {
			return fmt.Errorf("expected two references")
		}
		a, e := id(f[3])
		if e != nil {
			return e
		}
		b, e := id(f[4])
		if e != nil {
			return e
		}
		in.A, in.B = a, b
		switch f[2] {
		case "add":
			in.Op = Add
		case "sub":
			in.Op = Sub
		case "mul":
			in.Op = Mul
		}
	default:
		return fmt.Errorf("unsupported operation %q", f[2])
	}
	p.Values = append(p.Values, in)
	return nil
}
