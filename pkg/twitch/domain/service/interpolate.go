package service

import "strings"

// interpolate replaces $name tokens in template using resolve. A token is '$'
// followed by ASCII letters, digits or underscores. Unknown tokens (resolve
// returns false) are left untouched so a typo is visible rather than silently
// blank. Use "$$" for a literal '$'.
func interpolate(template string, resolve func(name string) (string, bool)) string {
	var b strings.Builder
	for i := 0; i < len(template); {
		if template[i] != '$' {
			b.WriteByte(template[i])
			i++
			continue
		}
		// Escaped literal: "$$" -> "$".
		if i+1 < len(template) && template[i+1] == '$' {
			b.WriteByte('$')
			i += 2
			continue
		}
		j := i + 1
		for j < len(template) && isVarChar(template[j]) {
			j++
		}
		if name := template[i+1 : j]; name == "" {
			b.WriteByte('$')
			i++
		} else if val, ok := resolve(name); ok {
			b.WriteString(val)
			i = j
		} else {
			b.WriteString(template[i:j]) // leave "$name" untouched
			i = j
		}
	}
	return b.String()
}

func isVarChar(c byte) bool {
	return c == '_' ||
		(c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9')
}
