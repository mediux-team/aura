package database

import (
	"slices"
	"testing"
)

func TestIgnoredStandaloneRoundTrip(t *testing.T) {
	saved := WithIgnoredStandalone("101,102", []string{"a", "b"})
	sets, standalone, recorded := splitIgnored(saved)
	if !slices.Equal(sets, []string{"101", "102"}) || !slices.Equal(standalone, []string{"a", "b"}) || !recorded {
		t.Errorf("split(%q) = %v, %v, %v", saved, sets, standalone, recorded)
	}

	// Recorded without any standalone images or sets
	sets, standalone, recorded = splitIgnored(WithIgnoredStandalone("", nil))
	if len(sets) != 0 || len(standalone) != 0 || !recorded {
		t.Errorf("none = %v, %v, %v", sets, standalone, recorded)
	}

	// Ignored before 1.1.0
	sets, standalone, recorded = splitIgnored("101")
	if !slices.Equal(sets, []string{"101"}) || len(standalone) != 0 || recorded {
		t.Errorf("old = %v, %v, %v", sets, standalone, recorded)
	}
	if sets, _, _ = splitIgnored(""); len(sets) != 0 {
		t.Errorf("empty = %v", sets)
	}
}
