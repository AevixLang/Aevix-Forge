package forge

func linuxRuntimeName(op Op) string {
	switch op {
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
