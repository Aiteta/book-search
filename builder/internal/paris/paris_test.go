package paris

import (
	"os"
	"testing"
)

// testdata/sample.csv: the first 3 rows of the 2026-12-07 export (2 books, 1 DVD), 2 comics with
// loans, Soleil amer (Hassaine), an audio book, and a made-up second record of Soleil amer
// (notice 9999999) to test aggregation by ISBN.
func TestLoad(t *testing.T) {
	f, err := os.Open("testdata/sample.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, st, err := Load(f)
	if err != nil {
		t.Fatal(err)
	}
	if st.Rows != 8 || st.Books != 6 || st.ISBNs != 5 {
		t.Errorf("stats %+v", st)
	}
	r := rows["9782841877102"] // from ISBN-10 2-84187-710-8
	if r == nil || r.Pages != 518 || r.Copies != 2 || r.Year != 2005 || r.Author != "Douglas Preston" || r.Title != "Les croassements de la nuit" {
		t.Errorf("Preston: %+v", r)
	}
	r = rows["9782505113461"]
	if r == nil || r.Loans2024 != 1 || r.Loans2025 != 2 || r.Type != "Bande dessinée adulte" || r.Pages != 189 {
		t.Errorf("Kawakami: %+v", r)
	}
	r = rows["9791039100953"]
	if r == nil || r.Pages != 112 {
		t.Errorf("Starbrand pages (\"non paginé [ca 112] p.\"): %+v", r)
	}
	r = rows["9782072952173"]
	if r == nil || r.Notices != 2 || r.Copies != 85 || r.Loans2025 != 7 || r.Pages != 160 || r.Type != "Livre en gros caractères" {
		t.Errorf("Soleil amer aggregate: %+v", r)
	}
	if _, ok := rows["3530941026281"]; ok {
		t.Error("DVD EAN kept")
	}
}

func TestIsBook(t *testing.T) {
	for in, want := range map[string]bool{"Livre adulte": true, "Bande dessinée jeunesse": true, "Livre sonore adulte": false,
		"DVD tous publics": false, "BD adulte non réservable": true, "Nouveauté musique": false, "Méthode de langue": false} {
		if IsBook(in) != want {
			t.Errorf("IsBook(%q) != %v", in, want)
		}
	}
}
