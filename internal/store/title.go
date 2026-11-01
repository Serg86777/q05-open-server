package store

import "unicode"

// ValidTitle is a car name of 1 to 10 letters or digits.
// Letters are Latin or Cyrillic. Spaces and other signs are rejected.
func ValidTitle(name string) bool {
	count := 0
	for _, r := range name {
		count++
		if count > 10 {
			return false
		}
		switch {
		case r >= '0' && r <= '9', r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
		case unicode.Is(unicode.Cyrillic, r) && unicode.IsLetter(r):
		default:
			return false
		}
	}
	return count >= 1
}
