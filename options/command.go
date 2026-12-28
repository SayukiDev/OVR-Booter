package options

import (
	"path/filepath"
	"runtime"
	"strings"
)

// QuoteCommand is the command line that runs the program at path: the path
// itself, quoted for the shell where it holds what the shell would read
// otherwise.
func QuoteCommand(path string) string {
	return quoteCommand(path, runtime.GOOS == "windows")
}

func quoteCommand(path string, windows bool) string {
	if windows {
		if strings.ContainsAny(path, " \t&()^%!,;=") {
			return `"` + path + `"`
		}
		return path
	}
	plain := path != ""
	for _, r := range path {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("/._-+:@%,", r) || r > 0x7f) {
			plain = false
			break
		}
	}
	if plain {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// CommandPath is the program a command line runs, when the line names it by
// an absolute path, and "" when it does not: a name the shell looks up, a
// variable set first, or anything else of the shell's.
func CommandPath(line string) string {
	word := firstWord(strings.TrimSpace(line), runtime.GOOS == "windows")
	if !filepath.IsAbs(word) {
		return ""
	}
	return filepath.Clean(word)
}

// firstWord is the first word of a command line as the shell reads it, the
// quotes taken off.
func firstWord(line string, windows bool) string {
	var b strings.Builder
	quote := rune(0)
	escaped := false
	for _, r := range line {
		switch {
		case escaped:
			b.WriteRune(r)
			escaped = false
		case quote != 0:
			switch {
			case r == quote:
				quote = 0
			case r == '\\' && quote == '"' && !windows:
				escaped = true
			default:
				b.WriteRune(r)
			}
		case r == '"' || r == '\'' && !windows:
			quote = r
		case r == '\\' && !windows:
			escaped = true
		case r == ' ' || r == '\t':
			return b.String()
		case !windows && strings.ContainsRune(";&|<>()", r):
			return b.String()
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// SplitArgs splits arguments typed on one line into words, the quotes taken
// off, for a program that is run without a shell.
func SplitArgs(line string) []string {
	return splitArgs(line, runtime.GOOS == "windows")
}

func splitArgs(line string, windows bool) []string {
	var args []string
	var b strings.Builder
	quote := rune(0)
	// word says one has begun: a pair of quotes alone is an empty word.
	word, escaped := false, false
	for _, r := range line {
		switch {
		case escaped:
			// Within double quotes the shell keeps a backslash before
			// anything it does not escape there.
			if quote == '"' && !strings.ContainsRune("\"\\$`", r) {
				b.WriteRune('\\')
			}
			b.WriteRune(r)
			escaped = false
		case r == '\\' && !windows && quote != '\'':
			word, escaped = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '"' || r == '\'' && !windows:
			word, quote = true, r
		case r == ' ' || r == '\t':
			if word {
				args = append(args, b.String())
				b.Reset()
				word = false
			}
		default:
			word = true
			b.WriteRune(r)
		}
	}
	if escaped {
		b.WriteRune('\\')
	}
	if word {
		args = append(args, b.String())
	}
	return args
}
