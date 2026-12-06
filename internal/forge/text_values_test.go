package forge

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func textFixture() Module {
	return Module{Program: true, Functions: []Flow{{
		Texts: []string{"", "é%", "other"}, Cells: 2, TextCells: 3,
		Blocks: []Block{
			{Values: []Inst{{Op: PrintTextCell, A: 0}, {Op: PrintLine}, {Op: SetText, A: 0, Imm: 1}, {Op: SetText, A: 1, Imm: 2}, {Op: CopyText, A: 1, B: 0}, {Op: EqText, A: 0, B: 1}},
				End: Term{Op: Branch, Value: 5, Yes: Edge{To: 1}, No: Edge{To: 2}}},
			{Values: []Inst{{Op: PrintTextCell, A: 1}, {Op: PrintSpace}, {Op: LenText, A: 1}, {Op: PrintWord, A: 2}, {Op: PrintLine}, {Op: Const}},
				End: Term{Op: Ret, Value: 5}},
			{Values: []Inst{{Op: Const, Imm: 1}}, End: Term{Op: Ret, Value: 0}},
		},
	}}}
}

func TestTextVerification(t *testing.T) {
	if err := textFixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for label, edit := range map[string]func(*Flow){
		"duplicate":     func(f *Flow) { f.Texts[2] = f.Texts[1] },
		"empty-default": func(f *Flow) { f.Texts[0] = "wrong" },
		"invalid-mask":  func(f *Flow) { f.TextCells = 4 },
		"out-of-range":  func(f *Flow) { f.Blocks[0].Values[2].Imm = 3 },
		"ordinary-store": func(f *Flow) {
			f.Blocks[0].Values[2] = Inst{Op: LoadCell}
			f.Blocks[0].Memory = map[int]CellRef{2: {Index: 0}}
		},
	} {
		t.Run(label, func(t *testing.T) {
			m := textFixture()
			edit(&m.Functions[0])
			if err := m.Verify(); err == nil {
				t.Fatal("accepted invalid text module")
			}
		})
	}
}

func TestDarwinTextNative(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64")
	}
	var asm bytes.Buffer
	if err := EmitDarwinARM64Module(&asm, textFixture()); err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "program.s"), asm.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("xcrun", "clang", "-arch", "arm64", "-Wl,-dead_strip", "program.s", "-o", "native")
	cmd.Dir = d
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	if b, err := exec.Command(filepath.Join(d, "native")).Output(); err != nil || string(b) != "\né% 3\n" {
		t.Fatalf("output %q: %v", b, err)
	}
	if strings.Contains(asm.String(), ".asciz \"é%\"") {
		t.Fatal("program text should only be emitted as bytes")
	}
}
