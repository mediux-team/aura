package searchtext

import "testing"

func TestFold(t *testing.T) {
	for text, want := range map[string]string{
		"The Matrix":      "the matrix",
		"Shōgun":          "shogun",
		"Sho\u0304gun":    "shogun",
		"Amélie":          "amelie",
		"Æon Flux":        "aeon flux",
		"Straße":          "strasse",
		"Smørrebrød":      "smorrebrod",
		"HUNTER × HUNTER": "hunter x hunter",
		"Alien³":          "alien3",
		"Schitt’s Creek":  "schitt's creek",
		"Spider–Man":      "spider-man",
		"WALL·E":          "wall-e",
		"100% Wolf":       "100% wolf",
		"":                "",
	} {
		if got := Fold(text); got != want {
			t.Errorf("Fold(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestNormalize(t *testing.T) {
	for text, want := range map[string]string{
		"Shōgun":        "shogun",
		"Spider-Man":    "spiderman",
		"WALL·E":        "walle",
		"Mission: Fast": "mission fast",
		"進撃の巨人":         "進撃の巨人",
	} {
		if got := Normalize(text); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", text, got, want)
		}
	}
}
