package cli

import "strings"

// reorderArgs moves flag arguments before positional ones so flags may be
// written after the subject (e.g. `docsorg doc show docs/spec --section x`).
// The standard flag package stops at the first non-flag argument, which
// otherwise silently ignores trailing flags. valueFlags lists the flags
// that consume the next argument.
func reorderArgs(args []string, valueFlags map[string]bool) []string {
	flags := make([]string, 0, len(args))
	pos := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if strings.ContainsRune(name, '=') {
				continue
			}
			if valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}
