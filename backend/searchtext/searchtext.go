package searchtext

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Keep this file the same as frontend/src/lib/search-text.ts

// Letters and punctuation that don't split into a plain character and an accent
var plainCharacters = strings.NewReplacer(
	"ß", "ss", "æ", "ae", "œ", "oe", "ø", "o", "đ", "d", "ð", "d", "ł", "l", "ħ", "h", "ı", "i", "þ", "th", "×", "x",
	"‘", "'", "’", "'", "‛", "'", "ʻ", "'", "ʼ", "'", "“", `"`, "”", `"`, "„", `"`,
	"‐", "-", "‑", "-", "‒", "-", "–", "-", "—", "-", "―", "-", "−", "-", "·", "-",
)

// Fold returns the text in lower case with plain characters, so "Shōgun" becomes "shogun"
func Fold(s string) string {
	if isASCII(s) {
		return strings.ToLower(s)
	}
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		// Skip the accents
		if r >= 0x0300 && r <= 0x036F {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return plainCharacters.Replace(b.String())
}

// Normalize is Fold without punctuation, only letters, numbers, underscores and spaces
func Normalize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r) || r == '_' || unicode.IsSpace(r) {
			return r
		}
		return -1
	}, Fold(s))
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
