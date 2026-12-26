// Package translate rewrites legacy search commands into the preferred
// tooling when the mapping is safe and complete.
package translate

import (
	"path/filepath"
	"strconv"
	"strings"
)

// pythonToUv routes python and pip invocations through uv: plain scripts
// and -c become `uv run python …`, pip becomes `uv pip`, venv creation
// becomes `uv venv`. Commands already prefixed with uv are left alone.
func pythonToUv(command string) (string, bool) {
	fields, ok := splitShellWords(command)
	if !ok || len(fields) < 2 {
		return "", false
	}
	prog := filepath.Base(fields[0])
	rest := strings.Join(fields[1:], " ")
	switch prog {
	case "python", "python3":
		if fields[1] == "-m" && len(fields) > 2 && fields[2] == "venv" {
			return "uv venv " + strings.Join(fields[3:], " "), true
		}
		return "uv run " + command, true
	case "pip", "pip3":
		return "uv pip " + rest, true
	default:
		return "", false
	}
}

// For rewrites command into the tool named by target; ok is false whenever
// the mapping is uncertain — the caller should fall back to blocking.
func For(target, command string) (string, bool) {
	switch target {
	case "rg":
		return grepToRipgrep(command)
	case "fd":
		return findToFd(command)
	case "uv":
		return pythonToUv(command)
	default:
		return "", false
	}
}

// splitShellWords splits respecting quotes; ok is false on unterminated quotes.
func splitShellWords(s string) ([]string, bool) {
	var out []string
	var cur strings.Builder
	inWord := false
	var quote byte
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
		case quote == '"':
			if c == '"' {
				quote = 0
			} else if c == '\\' && i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
			} else {
				cur.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote = c
			inWord = true
		case c == '\\' && i+1 < len(s):
			i++
			cur.WriteByte(s[i])
		case c == ' ' || c == '\t':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteByte(c)
			inWord = true
		}
		i++
	}
	if quote != 0 {
		return nil, false
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out, true
}

// quoteOut re-adds shell quoting for operands that need it.
func quoteOut(s string) string {
	if strings.ContainsAny(s, " \t'\"\\$*?[](){}|&;<>&") {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return s
}

func grepToRipgrep(command string) (string, bool) {
	fields, ok := splitShellWords(command)
	if !ok || len(fields) < 2 {
		return "", false
	}
	prog := filepath.Base(fields[0])
	i := 1
	if prog == "git" {
		if filepath.Base(fields[1]) != "grep" {
			return "", false
		}
		i = 2
	} else if prog != "grep" && prog != "egrep" && prog != "fgrep" {
		return "", false
	}

	fixed := prog == "fgrep"
	noVal := map[string]bool{}
	var valued []string
	var pattern string
	var paths []string
	sawPattern := false
	explicitPattern := false

	for ; i < len(fields); i++ {
		f := fields[i]
		switch {
		case f == "--":
			rest := fields[i+1:]
			if !sawPattern {
				if len(rest) == 0 {
					return "", false
				}
				pattern = rest[0]
				sawPattern = true
				paths = append(paths, rest[1:]...)
			} else {
				paths = append(paths, rest...)
			}
			i = len(fields)
		case strings.HasPrefix(f, "--"):
			name, val, hasVal := strings.Cut(f, "=")
			switch name {
			case "--include":
				if !hasVal {
					return "", false
				}
				valued = append(valued, "-g", quoteOut(val))
			case "--exclude":
				if !hasVal {
					return "", false
				}
				valued = append(valued, "-g", quoteOut("!"+val))
			case "--ignore-case":
				noVal["i"] = true
			case "--fixed-strings":
				fixed = true
			case "--recursive", "--color", "--colour":
				// no-op: rg is recursive by default, colors are cosmetic
			default:
				return "", false
			}
		case strings.HasPrefix(f, "-") && len(f) > 1:
			for j := 1; j < len(f); j++ {
				c := f[j]
				switch c {
				case 'r', 'R', 'H':
					// no-op: rg is recursive and prints filenames by default
				case 'n', 'i', 'w', 'l', 'c', 'v':
					noVal[string(c)] = true
				case 'h':
					noVal["I"] = true
				case 'F':
					fixed = true
				case 'E', 'P', 'G':
					return "", false
				case 'e', 'm', 'A', 'B', 'C':
					var val string
					if rest := f[j+1:]; rest != "" {
						val = rest
					} else {
						i++
						if i >= len(fields) {
							return "", false
						}
						val = fields[i]
					}
					switch c {
					case 'e':
						valued = append(valued, "-e", quoteOut(val))
						explicitPattern = true
					case 'm':
						valued = append(valued, "-m", val)
					default:
						if _, err := strconv.Atoi(val); err != nil {
							return "", false
						}
						valued = append(valued, "-"+string(c), val)
					}
					j = len(f)
				default:
					return "", false
				}
			}
		default:
			if !sawPattern && !explicitPattern {
				pattern = f
				sawPattern = true
			} else {
				paths = append(paths, f)
			}
		}
	}
	if !sawPattern && !explicitPattern {
		return "", false
	}
	if sawPattern && pattern == "" {
		return "", false
	}
	if !fixed {
		// BRE escape sequences do not survive a BRE-to-rust-regex rewrite.
		for _, esc := range []string{`\(`, `\)`, `\{`, `\}`, `\+`, `\?`} {
			if strings.Contains(pattern, esc) {
				return "", false
			}
		}
	}
	if fixed {
		noVal["F"] = true
	}

	// Emit no-value flags in a fixed canonical order, valued ones in the
	// order they appeared.
	args := []string{"rg"}
	for _, p := range []string{"n", "i", "w", "l", "c", "v", "I", "F"} {
		if noVal[p] {
			args = append(args, "-"+p)
		}
	}
	args = append(args, valued...)
	args = append(args, "--")
	if sawPattern {
		args = append(args, quoteOut(pattern))
	}
	for _, p := range paths {
		args = append(args, quoteOut(p))
	}
	return strings.Join(args, " "), true
}

// findToFd translates the name/path subset of find into fd. Boolean
// expressions (-o/!), -exec and size/time predicates fall back to blocking.
func findToFd(command string) (string, bool) {
	fields, ok := splitShellWords(command)
	if !ok || len(fields) < 2 {
		return "", false
	}
	if filepath.Base(fields[0]) != "find" {
		return "", false
	}
	i := 1
	for i < len(fields) && (fields[i] == "-H" || fields[i] == "-L" || fields[i] == "-P") {
		i++
	}
	var paths []string
	for i < len(fields) && !strings.HasPrefix(fields[i], "-") && fields[i] != "!" && fields[i] != "(" && fields[i] != ")" {
		paths = append(paths, fields[i])
		i++
	}
	if len(paths) == 0 {
		paths = []string{"."}
	}

	caseFlag := ""
	var typeFlags []string
	var depthFlags []string
	var globKind string
	var globPattern string
	var fullPath bool

	for ; i < len(fields); i++ {
		f := fields[i]
		switch f {
		case "-name", "-iname", "-path", "-ipath", "-regex":
			i++
			if i >= len(fields) {
				return "", false
			}
			insensitive := f == "-iname" || f == "-ipath"
			sensitive := f == "-name" || f == "-path"
			if insensitive && caseFlag == "-s" {
				return "", false
			}
			if sensitive && caseFlag == "-i" {
				return "", false
			}
			if insensitive {
				caseFlag = "-i"
			}
			if sensitive {
				caseFlag = "-s"
			}
			if globKind != "" {
				return "", false // two patterns imply a boolean expression
			}
			if f == "-regex" {
				globKind = "--regex"
			} else {
				globKind = "-g"
			}
			globPattern = fields[i]
			fullPath = f == "-path" || f == "-ipath" || f == "-regex"
		case "-type":
			i++
			if i >= len(fields) {
				return "", false
			}
			if fields[i] != "f" && fields[i] != "d" && fields[i] != "l" {
				return "", false
			}
			typeFlags = append(typeFlags, "--type", fields[i])
		case "-maxdepth", "-mindepth":
			i++
			if i >= len(fields) {
				return "", false
			}
			if _, err := strconv.Atoi(fields[i]); err != nil {
				return "", false
			}
			depthFlags = append(depthFlags, "--max-depth", fields[i])
			if f == "-mindepth" {
				depthFlags[len(depthFlags)-2] = "--min-depth"
			}
		case "-o", "-or", "-a", "-and", "!", "(", ")":
			return "", false
		default:
			return "", false
		}
	}
	if globKind == "" {
		return "", false
	}

	args := []string{"fd"}
	args = append(args, depthFlags...)
	args = append(args, typeFlags...)
	if caseFlag != "" {
		args = append(args, caseFlag)
	}
	if fullPath {
		args = append(args, "-p")
	}
	args = append(args, globKind, quoteOut(globPattern))
	for _, p := range paths {
		args = append(args, quoteOut(p))
	}
	return strings.Join(args, " "), true
}
