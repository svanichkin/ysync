package profile

import (
	"strings"
	"unicode"
)

// Clean replaces control characters in device names and displayed paths.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
