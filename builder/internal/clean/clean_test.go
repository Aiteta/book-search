package clean

import "testing"

func TestPagination(t *testing.T) {
	cases := map[string]int{"xii, 320 p.": 320, "320": 320, "p. cm.": 0, "1 v.": 0, "[32] p.": 32,
		"xv, 1024 p. :": 1024, "2 v. (xii, 900 p.)": 900, "1 v. (unpaged) :": 0, "256 pages": 256,
		"ix, 245, [10] p.": 245, "12 leaves": 0, "vii,110p": 110, "5000 p.": 0}
	for s, want := range cases {
		if got := Pagination(s); got != want {
			t.Errorf("%q: got %d want %d", s, got, want)
		}
	}
}

func TestYear(t *testing.T) {
	cases := map[string]int{"c1998": 1998, "Spring 2003": 2003, "1998, c1997": 1997, "[19--]": 0,
		"1066": 0, "2031": 0, "March 3, 2005": 2005, "12345": 0, "1850-1860": 1850}
	for s, want := range cases {
		if got := Year(s, 2027); got != want {
			t.Errorf("%q: got %d want %d", s, got, want)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := map[string]int{"Paperback": FmtOK, "Hardcover": FmtOK, "Audio CD": FmtNoPages, "Kindle Edition": FmtNoPages,
		"Microform": FmtNoPages, "Large Print": FmtLargePrint, "ebook": FmtNoPages, "Mass Market Paperback": FmtOK}
	for s, want := range cases {
		if got := Format(s); got != want {
			t.Errorf("%q: got %d want %d", s, got, want)
		}
	}
}

func TestISBN(t *testing.T) {
	if ISBN13("0-14-118776-6") == 0 && ISBN13("0141187766") == 0 {
		t.Log("check values")
	}
	if got := ISBN13("9780141187761"); got != 9780141187761 {
		t.Errorf("isbn13: %d", got)
	}
	if got := ISBN13("9780141187762"); got != 0 {
		t.Errorf("bad checksum accepted")
	}
}
