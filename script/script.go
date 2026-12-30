// Package script divides SQL scripts into statements.
package script

import (
	"strings"
	"unicode"
)

// Dialect is what differs between the scripts of Apache Hive and Spark. In both
// a backslash escapes a quote.
type Dialect struct {
	// NestedComments says that a /* comment */ may have others in it.
	NestedComments bool
	// Blocks says that a script may be a block, from BEGIN to its END, which
	// is one statement.
	Blocks bool
}

// Split divides a script into its statements, without the semicolons. A part
// that has nothing but comments is left out.
func Split(script string, dialect Dialect) (statements []string) {
	start, first := 0, "" // where the statement starts, and its first word
	end := func(i int) {
		if first != "" {
			statements = append(statements, strings.TrimSpace(script[start:i]))
		}
		start, first = i+1, ""
	}
	for i := 0; i < len(script); {
		switch c := script[i]; {
		case strings.HasPrefix(script[i:], "--"):
			i = after(script, i, "\n")
		case strings.HasPrefix(script[i:], "/*"):
			i = comment(script, i, dialect.NestedComments)
		case c == ';':
			end(i)
			i++
		case c == '\'' || c == '"' || c == '`':
			i = quoted(script, i)
			first += "'"
		case unicode.IsSpace(rune(c)):
			i++
		default:
			from := i
			for i++; i < len(script) && isLetter(script[i]) && isLetter(c); i++ {
			}
			if first == "" {
				first = script[from:i]
				if dialect.Blocks && strings.EqualFold(first, "BEGIN") {
					i = len(script)
				}
			}
		}
	}
	end(len(script))
	for i, s := range statements {
		if strings.HasSuffix(s, ";") { // of a block
			statements[i] = strings.TrimSpace(strings.TrimSuffix(s, ";"))
		}
	}
	return statements
}

func isLetter(c byte) bool { return c == '_' || c|0x20 >= 'a' && c|0x20 <= 'z' }

// quoted is the place behind the text or name that starts at i.
func quoted(s string, i int) int {
	quote := s[i]
	for i++; i < len(s); i++ {
		switch {
		case s[i] == '\\' && quote != '`':
			i++
		case s[i] == quote:
			return i + 1 // a doubled quote starts the next text at once
		}
	}
	return len(s)
}

// comment is the place behind the comment that starts at i.
func comment(s string, i int, nested bool) int {
	if !nested {
		return after(s, i+2, "*/")
	}
	depth := 0
	for i < len(s) {
		switch {
		case strings.HasPrefix(s[i:], "/*"):
			depth, i = depth+1, i+2
		case strings.HasPrefix(s[i:], "*/"):
			depth, i = depth-1, i+2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return len(s)
}

// after is the place behind the next mark, or the end.
func after(s string, from int, mark string) int {
	if i := strings.Index(s[from:], mark); i >= 0 {
		return from + i + len(mark)
	}
	return len(s)
}
