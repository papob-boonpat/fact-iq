// Package privacy implements PDPA masking of personal data.
package privacy

import "strings"

// MaskThaiName masks a person's name unless canViewPII is true. Each word keeps
// a short prefix; words of one or two characters are masked completely.
func MaskThaiName(name string, canViewPII bool) string {
	if canViewPII || name == "" {
		return name
	}
	parts := strings.Fields(name)
	masked := make([]string, 0, len(parts))
	for _, part := range parts {
		runes := []rune(part)
		n := len(runes)
		keep := 2
		switch {
		case n <= 2:
			keep = 0
		case n <= 4:
			keep = 1
		}
		masked = append(masked, string(runes[:keep])+strings.Repeat("*", n-keep))
	}
	return strings.Join(masked, " ")
}
