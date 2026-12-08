package forge

import "testing"

func TestReusableOutputTextScratch(t *testing.T) {
	l := aevLower{allowPrint: true}
	root, err := l.newBlock(nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	original, err := l.newTextCell(root)
	if err != nil {
		t.Fatal(err)
	}
	literal := aevNode{Type: "String", Value: []byte(`"piece"`)}
	text := aevNode{Type: "Add", Left: &literal, Right: &literal}
	for _, op := range []Op{PrintTextCell, StderrLine, StdoutPut} {
		if _, err := l.consumeText(root, &text, op, 0); err != nil {
			t.Fatal(err)
		}
	}
	if l.flow.Cells != 4 || len(l.textScratch[0]) != 3 || l.textScratch[0][0] == original {
		t.Fatalf("want 3 distinct scratch slots disjoint from original, got %v total %d", l.textScratch[0], l.flow.Cells)
	}
	child, err := l.newBlock(nil, nil, []int{1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.consumeText(child, &text, StderrLine, 0); err != nil {
		t.Fatal(err)
	}
	if l.flow.Cells != 7 || len(l.textScratch[1]) != 3 {
		t.Fatalf("expected a disjoint epoch scratch pool, got %v total %d", l.textScratch[1], l.flow.Cells)
	}
	for _, slot := range l.textScratch[1] {
		if l.flow.TextOwners[slot] != 1 {
			t.Fatalf("incorrect epoch owner for %d", slot)
		}
	}
	last, err := l.newTextCell(root)
	if err != nil || last != 7 {
		t.Fatalf("lexical slot must not take over a scratch lease: %d %v", last, err)
	}
}
