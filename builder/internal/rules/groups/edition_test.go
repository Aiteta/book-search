package groups

import "testing"

func TestEditionNumber(t *testing.T) {
	for s, want := range map[string]int{"5th ed.": 5, "2nd edition, revised": 2, "Third Edition": 3, "3e éd.": 3, "12. Aufl.": 12, "7th international ed.": 7,
		"Edition 9": 9, "1st ed.": 1, "2005 ed.": 0, "Rev. ed.": 0, "": 0, "Large print ed.": 0, "Calculus, 4th Edition": 4, "Deuxième édition": 2, "100 editions": 0} {
		if got := EditionNumber(s); got != want {
			t.Errorf("%q: got %d, want %d", s, got, want)
		}
	}
}
