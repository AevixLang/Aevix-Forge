package forge

import (
	"encoding/json"
	"fmt"
)

func isFileI32(n *aevNode) bool {
	if len(n.RefArgs) != 0 {
		return false
	}
	switch n.Callee {
	case "file_stdin":
		return len(n.Args) == 0
	case "dir_open":
		return len(n.Args) == 2
	case "file_open", "file_open_checked", "file_atomic_open", "file_status", "dir_status":
		return len(n.Args) == 1
	default:
		return false
	}
}

func isRuntimeBool(n *aevNode) bool {
	if len(n.RefArgs) != 0 {
		return false
	}
	if n.Callee == "file_replace" || n.Callee == "file_put" || n.Callee == "startswith" || n.Callee == "endswith" || n.Callee == "contains" {
		return len(n.Args) == 2
	}
	return len(n.Args) == 1 && (n.Callee == "file_close" || n.Callee == "file_atomic_commit" || n.Callee == "dir_close" || n.Callee == "stderr_line" || n.Callee == "stdout_put")
}

func isFileNext(n *aevNode) bool {
	return n.Type == "Call" && len(n.RefArgs) == 0 &&
		((n.Callee == "file_next" || n.Callee == "file_contents") && len(n.Args) == 2 || n.Callee == "dir_next" && len(n.Args) == 1)
}

func (l *aevLower) i32Operand(c *aevCursor, n *aevNode, depth int) (int, error) {
	if depth > 32 {
		return 0, fmt.Errorf("integer operand exceeds bridge limits")
	}
	if n.Type == "Number" {
		var value int32
		if len(n.Value) == 0 || string(n.Value) == "null" || json.Unmarshal(n.Value, &value) != nil {
			return 0, fmt.Errorf("literal outside i32 range")
		}
		return l.append(c, Inst{Op: Const, Imm: int64(value)})
	}
	if !l.isI32Expr(c, n, depth) && !defaultIntLiteralTree(n, depth) {
		return 0, fmt.Errorf("expected a signed i32 expression")
	}
	return l.exprI32(c, n, depth)
}

func (l *aevLower) fileI32(c *aevCursor, n *aevNode, depth int) (int, error) {
	if !l.allowPrint {
		return 0, fmt.Errorf("file I/O requires an Aevix program")
	}
	if n.Callee == "file_stdin" {
		return l.append(c, Inst{Op: FileStdin})
	}
	if n.Callee == "dir_open" {
		path, err := l.textOperand(c, &n.Args[0])
		if err != nil {
			return 0, err
		}
		limit, err := l.i32Operand(c, &n.Args[1], depth)
		if err != nil {
			return 0, err
		}
		return l.append(c, Inst{Op: DirOpen, A: path, B: limit})
	}
	if n.Callee == "file_open" || n.Callee == "file_open_checked" || n.Callee == "file_atomic_open" {
		path, err := l.textOperand(c, &n.Args[0])
		if err != nil {
			return 0, err
		}
		op := FileOpen
		if n.Callee == "file_open_checked" {
			op = FileOpenChecked
		} else if n.Callee == "file_atomic_open" {
			op = FileAtomicOpen
		}
		return l.append(c, Inst{Op: op, A: path})
	}
	handle, err := l.i32Operand(c, &n.Args[0], depth)
	if err != nil {
		return 0, err
	}
	op := FileStatus
	if n.Callee == "dir_status" {
		op = DirStatus
	}
	return l.append(c, Inst{Op: op, A: handle})
}

func (l *aevLower) runtimeBool(c *aevCursor, n *aevNode) (int, error) {
	if !l.allowPrint {
		return 0, fmt.Errorf("file I/O requires an Aevix program")
	}
	if n.Callee == "file_replace" || n.Callee == "startswith" || n.Callee == "endswith" || n.Callee == "contains" {
		path, err := l.textOperand(c, &n.Args[0])
		if err != nil {
			return 0, err
		}
		payload, err := l.textOperand(c, &n.Args[1])
		if err != nil {
			return 0, err
		}
		op := FileReplace
		if n.Callee == "startswith" {
			op = StartsText
		}
		if n.Callee == "endswith" {
			op = EndsText
		} else if n.Callee == "contains" {
			op = ContainsText
		}
		return l.append(c, Inst{Op: op, A: path, B: payload})
	}
	if n.Callee == "file_put" {
		handle, err := l.i32Operand(c, &n.Args[0], 0)
		if err != nil {
			return 0, err
		}
		return l.consumeText(c, &n.Args[1], FilePut, handle)
	}
	if n.Callee == "stderr_line" || n.Callee == "stdout_put" {
		op := StderrLine
		if n.Callee == "stdout_put" {
			op = StdoutPut
		}
		return l.consumeText(c, &n.Args[0], op, 0)
	}
	handle, err := l.i32Operand(c, &n.Args[0], 0)
	if err != nil {
		return 0, err
	}
	op := FileClose
	if n.Callee == "dir_close" {
		op = DirClose
	} else if n.Callee == "file_atomic_commit" {
		op = FileAtomicCommit
	}
	return l.append(c, Inst{Op: op, A: handle})
}

func (l *aevLower) nextFileLine(c *aevCursor, n *aevNode) (int, error) {
	handle, err := l.i32Operand(c, &n.Args[0], 0)
	if err != nil {
		return 0, err
	}
	if n.Callee == "dir_next" {
		slot, err := l.newTextCell(c)
		if err != nil {
			return 0, err
		}
		_, err = l.append(c, Inst{Op: DirNext, A: slot, B: handle})
		return slot, err
	}
	limit, err := l.i32Operand(c, &n.Args[1], 0)
	if err != nil {
		return 0, err
	}
	slot, err := l.newTextCell(c)
	if err != nil {
		return 0, err
	}
	op := FileNext
	if n.Callee == "file_contents" {
		op = FileContents
	}
	_, err = l.append(c, Inst{Op: op, A: slot, B: handle, Imm: int64(limit)})
	return slot, err
}
