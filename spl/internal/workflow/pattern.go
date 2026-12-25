package workflow

import (
	"regexp"
	"strings"
)

// matches says if a name matches a pattern of Bash, where a star also matches a slash.
func matches(pattern, name string) bool {
	expression, err := regexp.Compile(`^(?s:` + translate(pattern) + `)$`)
	return err == nil && expression.MatchString(name)
}

var bracket = regexp.MustCompile(`^\[([!^]?)(\]?(?:\[:[a-z]+:\]|\\.|[^\]\\])*)\]`)

// translate writes a pattern of Bash as a regular expression.
func translate(pattern string) string {
	var out strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			out.WriteString(`.*`)
		case '?':
			out.WriteString(`.`)
		case '\\':
			if i+1 < len(pattern) {
				i++
			}
			out.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
		case '[':
			if match := bracket.FindStringSubmatch(pattern[i:]); match != nil {
				out.WriteString(set(match[1] != "", match[2]))
				i += len(match[0]) - 1
				continue
			}
			fallthrough
		default:
			out.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
		}
	}
	return out.String()
}

// set is a bracket expression. Inside it a regular expression needs a backslash before a bracket.
func set(not bool, characters string) string {
	sign := ""
	if not {
		sign = "^"
	}
	escaped := regexp.MustCompile(`\[:[a-z]+:\]|\\.|[\[\]^&~]`).ReplaceAllStringFunc(characters, func(part string) string {
		if len(part) > 1 {
			return part
		}
		return `\` + part
	})
	return "[" + sign + escaped + "]"
}
