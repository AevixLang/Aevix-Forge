package forge

import (
	"io"
	"strconv"
)

var x8664ArgRegs = [...]string{"%rdi", "%rsi", "%rdx", "%rcx", "%r8", "%r9"}
var x8664ArgRegs32 = [...]string{"%edi", "%esi", "%edx", "%ecx", "%r8d", "%r9d"}

// EmitLinuxX8664 emits a SysV ELF leaf function for verified scalar IR.
// The private spill frame leaves the six register arguments untouched until
// all uses have been lowered. The final two arguments use the caller's stack.
func EmitLinuxX8664(w io.Writer, p Program) error {
	if err := p.Verify(); err != nil {
		return err
	}
	out := make([]byte, 0, 256+len(p.Values)*87)
	add := func(s string) { out = append(out, s...) }
	num := func(n int) { out = strconv.AppendInt(out, int64(n), 10) }
	stack := func(n int) { num(n); add("(%rsp)") }
	frame := (len(p.Values)*8 + 15) &^ 15
	add(".text\n.p2align 4\n.globl aevix_forge_entry\n.type aevix_forge_entry,@function\naevix_forge_entry:\n\tsubq $")
	num(frame)
	add(", %rsp\n")
	for i, v := range p.Values {
		switch v.Op {
		case Arg:
			arg := int(v.Imm)
			add("\tmovq ")
			if arg < len(x8664ArgRegs) {
				add(x8664ArgRegs[arg])
			} else {
				stack(frame + 8 + 8*(arg-len(x8664ArgRegs)))
			}
			add(", %rax\n")
		case Const:
			add("\tmovabsq $0x")
			out = strconv.AppendUint(out, uint64(v.Imm), 16)
			add(", %rax\n")
		case Add, Sub, Mul:
			add("\tmovq ")
			stack(8 * v.A)
			add(", %rax\n")
			switch v.Op {
			case Add:
				add("\taddq ")
			case Sub:
				add("\tsubq ")
			case Mul:
				add("\timulq ")
			}
			stack(8 * v.B)
			add(", %rax\n")
		}
		add("\tmovq %rax, ")
		stack(8 * i)
		add("\n")
	}
	add("\tmovq ")
	stack(8 * p.Result)
	add(", %rax\n\taddq $")
	num(frame)
	add(", %rsp\n\tret\n.size aevix_forge_entry, .-aevix_forge_entry\n.section .note.GNU-stack,\"\",@progbits\n")
	n, err := w.Write(out)
	if err == nil && n != len(out) {
		return io.ErrShortWrite
	}
	return err
}
