package forge

import (
	"math"
	"reflect"
	"testing"
)

func TestOptimize(t *testing.T) {
	p := Program{Arity: 1, Values: []Inst{
		{Op: Arg},
		{Op: Const, Imm: math.MaxInt64},
		{Op: Const, Imm: 1},
		{Op: Add, A: 1, B: 2},
		{Op: Mul, A: 3, B: 2},
		{Op: Sub, A: 0, B: 4},
		{Op: Mul, A: 5, B: 0}, // Dead even though it depends on live values.
	}, Result: 5}
	want := Program{Arity: 1, Values: []Inst{{Op: Arg}, {Op: Const, Imm: math.MinInt64}, {Op: Sub, A: 0, B: 1}}, Result: 2}
	got, err := Optimize(p)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Optimize: %+v, %v; want %+v", got, err, want)
	}
	if p.Values[3].Op != Add {
		t.Fatal("modified original IR")
	}
	twice, err := Optimize(got)
	if err != nil || !reflect.DeepEqual(twice, got) {
		t.Fatal("optimization is not idempotent")
	}
}
