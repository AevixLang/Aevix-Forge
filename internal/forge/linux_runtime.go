package forge

func linuxRuntimeName(op Op) string {
	switch op {
	case FileOpen:
		return "__aevix_file_open"
	case FileOpenChecked:
		return "__aevix_file_open_checked"
	case FileStatus:
		return "__aevix_file_status"
	case FileClose:
		return "__aevix_file_close"
	case FileStdin:
		return "__aevix_file_stdin"
	case FileContents:
		return "__aevix_file_contents"
	case FileNext:
		return "__aevix_file_next"
	case DirOpen:
		return "__aevix_dir_open"
	case DirStatus:
		return "__aevix_dir_status"
	case DirClose:
		return "__aevix_dir_close"
	case DirNext:
		return "__aevix_dir_next"
	case StderrLine:
		return "__aevix_stderr_line"
	case SDiv, SRem, SDiv32, SRem32, UDiv32, UDiv64, URem32:
		return "__aevix_invalid_integer_arithmetic"
	case CheckI32, CheckU32, CheckU8, CheckNonnegative, FloatToI32, FloatToU32:
		return "__aevix_invalid_numeric_conversion"
	case BytesToText:
		return "__aevix_string_from_bytes"
	case CharAtText:
		return "__aevix_char_at"
	case JoinText:
		return "__aevix_join"
	case SplitText:
		return "__aevix_split"
	case SubstrText:
		return "__aevix_substr"
	case StdoutPut:
		return "__aevix_stdout_put"
	case AllocSlice:
		return "__aevix_alloc"
	case EpochBegin:
		return "__aevix_epoch_begin"
	case EpochEnd:
		return "__aevix_epoch_end"
	case ConcatText:
		return "__aevix_alloc"
	case FormatIntegerText:
		return "__aevix_int_to_str"
	case FileAtomicOpen:
		return "__aevix_file_atomic_open"
	case FilePut:
		return "__aevix_file_put"
	case FileAtomicCommit:
		return "__aevix_file_atomic_commit"
	case FileReplace:
		return "__aevix_file_replace"
	case StartsText:
		return "__aevix_startswith"
	case ContainsText:
		return "__aevix_contains"
	case EndsText:
		return "__aevix_endswith"
	case StringHash:
		return "__aevix_str_hash"
	case ParseTextI32:
		return "__aevix_parse_int"
	default:
		return ""
	}
}

// LinuxX8664NeedsRuntime reports whether the linked Linux executable must
// include the matching Aevix runtime object rather than just libc.
func LinuxX8664NeedsRuntime(m Module) bool {
	for _, f := range m.Functions {
		for _, b := range f.Blocks {
			for _, v := range b.Values {
				if linuxRuntimeName(v.Op) != "" {
					return true
				}
			}
		}
	}
	return false
}

// LinuxX8664NeedsMathLibrary identifies standalone calls to libm that do
// not require the Aevix runtime object.
func LinuxX8664NeedsMathLibrary(m Module) bool {
	for _, f := range m.Functions {
		for _, b := range f.Blocks {
			for _, v := range b.Values {
				if v.Op == FloorF64 || v.Op == CeilF64 || v.Op == MathUnaryF64 || v.Op == PowF64 {
					return true
				}
			}
		}
	}
	return false
}
