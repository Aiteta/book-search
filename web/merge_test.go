package web

import (
	"reflect"
	"strings"
	"testing"
)

func bk(src, key, title string, authors []string, year, pages int, cover string, isbns ...string) Book {
	b := Book{Source: src, Key: key, Title: title, Authors: authors, Year: year, Pages: pages, CoverURL: cover}
	if pages > 0 {
		b.PagesSource = src
	}
	b.allISBNs = isbn13s(isbns)
	b.ISBNs = shown(b.allISBNs)
	return b
}

func TestFuzzyKey(t *testing.T) {
	for _, c := range []struct {
		title   string
		authors []string
		want    string
	}{
		{"The Land and Its People: Stories", []string{"David Sedaris"}, "land and its people|sedaris"},
		{"La Maison vide", []string{"Mauvignier, Laurent"}, "maison vide|mauvignier"},
		{"L'Étranger", []string{"Albert Camus"}, "etranger|camus"},
		{"Untitled", nil, ""},
		{"", []string{"Someone"}, ""},
	} {
		if got := FuzzyKey(c.title, c.authors); got != c.want {
			t.Errorf("FuzzyKey(%q, %v) = %q, want %q", c.title, c.authors, got, c.want)
		}
	}
}

func TestMerge(t *testing.T) {
	ol := []Book{
		bk("ol", "/works/OL1W", "La Maison vide", []string{"Laurent Mauvignier"}, 2025, 0, "", "9782707356741"),
		bk("ol", "/works/OL2W", "La maison vide", []string{"Laurent Mauvignier"}, 0, 0, "https://covers/2.jpg", "9782707356741"),
		bk("ol", "/works/OL3W", "Histoires", []string{"Marie-Hélène Lafon"}, 2021, 0, "", "9782246826675"),
	}
	bnf := []Book{
		// Two editions of a book Open Library lacks: the earlier one leads.
		bk("bnf", "ark:/b2", "La petite bonne", []string{"Bérénice Pichat"}, 2026, 257, "", "9782253251798"),
		bk("bnf", "ark:/b1", "La petite bonne", []string{"Bérénice Pichat"}, 2024, 266, "", "9782383110293"),
		// Same ISBN as an Open Library row: fills its pages.
		bk("bnf", "ark:/b3", "La maison vide", []string{"Laurent Mauvignier"}, 2025, 743, "", "9782707356741"),
		// Same title and author, no shared ISBN: still one row.
		bk("bnf", "ark:/b4", "Histoires", []string{"Lafon, Marie-Hélène"}, 2020, 160, "", "9782246826002"),
	}
	out := finish(merge(ol, bnf))
	if len(out) != 3 {
		t.Fatalf("rows = %d: %+v", len(out), out)
	}
	m := out[0]
	if m.Key != "/works/OL1W" || !reflect.DeepEqual(m.Also, []string{"/works/OL2W"}) || m.CoverURL != "https://covers/2.jpg" ||
		m.Pages != 743 || m.PagesSource != "bnf" || !reflect.DeepEqual(m.Sources, []string{"ol", "bnf"}) {
		t.Errorf("maison vide row = %+v", m)
	}
	h := out[1]
	if h.Key != "/works/OL3W" || h.Pages != 160 || h.Year != 2021 || len(h.ISBNs) != 2 {
		t.Errorf("histoires row = %+v", h)
	}
	p := out[2]
	if p.Source != "bnf" || p.Key != "ark:/b1" || p.Year != 2024 || p.Pages != 266 || len(p.ISBNs) != 2 {
		t.Errorf("petite bonne row = %+v", p)
	}
	if strings.Join(p.Missing, ",") != "cover" || strings.Join(h.Missing, ",") != "cover" || len(m.Missing) != 0 {
		t.Errorf("missing = %v / %v / %v", p.Missing, h.Missing, m.Missing)
	}
	// Different books by the same author stay apart.
	out = merge([]Book{bk("ol", "/works/OL5W", "Kitchen", []string{"Banana Yoshimoto"}, 1988, 152, "")},
		[]Book{bk("bnf", "ark:/x", "Kitchen confidential", []string{"Anthony Bourdain"}, 2001, 300, "")})
	if len(out) != 2 {
		t.Errorf("different books merged: %+v", out)
	}
}

func TestRelevant(t *testing.T) {
	rows := []Book{
		bk("ol", "/works/OL1W", "The Land and Its Peoples", []string{"David Sedaris"}, 2026, 0, ""),
		bk("ol", "/works/OL2W", "The writer's presence -- eighth edition", []string{"Donald McQuade", "Robert Atwan"}, 2015, 917, ""),
	}
	q := []string{"the", "land", "and", "its", "people", "sedaris"}
	kept, dropped := relevant(rows, q)
	if dropped != 1 || len(kept) != 1 || kept[0].Key != "/works/OL1W" || kept[0].Match != 1 {
		t.Errorf("kept %+v, dropped %d", kept, dropped)
	}
	// A half-typed last word and a one-letter slip still match.
	b := bk("bnf", "ark:/1", "La petite bonne", []string{"Bérénice Pichat"}, 2024, 266, "")
	if s := matchShare([]string{"la", "petite", "bonne", "pich"}, b); s != 1 {
		t.Errorf("prefix: %v", s)
	}
	if s := matchShare([]string{"petite", "bonne", "pichet"}, b); s != 1 {
		t.Errorf("one letter off: %v", s)
	}
	// Translators count for the BnF (bib.anywhere matched them).
	b.creators = []string{"Dupont, Jean (1950-....). Traducteur"}
	if s := matchShare([]string{"bonne", "dupont"}, b); s != 1 {
		t.Errorf("creators: %v", s)
	}
}

func TestDropLocal(t *testing.T) {
	many := make([]string, 0, 30)
	for i := 0; i < 30; i++ {
		many = append(many, "9780000000"+string(rune('0'+i/10))+string(rune('0'+i%10)))
	}
	// Valid ISBN-13s: 9780000000002 style numbers need a right check digit.
	var valid []string
	for _, s := range many {
		for d := '0'; d <= '9'; d++ {
			if _, ok := isbnOK(s + string(d)); ok {
				valid = append(valid, s+string(d))
				break
			}
		}
	}
	far := bk("ol", "/works/OL9W", "Something", []string{"A. Writer"}, 2000, 100, "x", valid...)
	if len(far.ISBNs) != 20 || len(far.allISBNs) != 30 {
		t.Fatalf("setup: %d shown, %d all", len(far.ISBNs), len(far.allISBNs))
	}
	r := &Results{Books: []Book{
		bk("ol", "/works/OL1W", "Klara and the Sun", []string{"Kazuo Ishiguro"}, 2021, 303, "x", "9780571364879"),
		bk("ol", "/works/OL2W", "Klara And The Sun", []string{"Ishiguro, Kazuo"}, 2021, 303, "x", "9781111111113"),
		bk("bnf", "ark:/k", "Klara et le Soleil", []string{"Kazuo Ishiguro"}, 2021, 390, "", "9782070196449"),
		far,
		bk("ol", "/works/OL7W", "Never Let Me Go", []string{"Kazuo Ishiguro"}, 2005, 288, "x"),
	}, Google: &GoogleList{Books: []Book{bk("google", "g1", "Klara and the Sun", []string{"Kazuo Ishiguro"}, 2021, 303, "x", "9780571364879")}}}
	var l LocalSet
	l.Add("/works/OL20883297W", "Klara and the Sun", []string{"Kazuo Ishiguro"}, []string{"9780571364879"})
	l.Add("/works/OL5W", "Other", []string{"B. Writer"}, []string{valid[25]}) // only in the hidden part of far's list
	if n := r.DropLocal(&l); n != 3 {
		t.Errorf("dropped %d, want 3 (ISBN, title+author, hidden ISBN): %+v", n, r.Books)
	}
	var keys []string
	for _, b := range r.Books {
		keys = append(keys, b.Key)
	}
	if strings.Join(keys, " ") != "ark:/k /works/OL7W" || r.DroppedLocal != 3 {
		t.Errorf("kept %v", keys)
	}
	if len(r.Google.Books) != 1 {
		t.Errorf("Google list altered")
	}
	// By key alone.
	var l2 LocalSet
	l2.Add("/works/OL7W", "", nil, nil)
	if !l2.Has(bk("ol", "/works/OL7W", "x", nil, 0, 0, "")) || l2.Has(bk("ol", "/works/OL8W", "x", nil, 0, 0, "")) {
		t.Errorf("key match")
	}
	var empty *LocalSet
	if empty.Has(r.Books[0]) {
		t.Errorf("nil set")
	}
}

// A row that is a local work by key or ISBN but names the author the typed
// query asks for, which the local record lacks, is kept as a fix
// (VERIFY.md, problem 4: "Où on va, papa ?" credited to another writer in
// the file; "La Petite Bonne" with no author).
func TestDropLocalKeepsAuthorFix(t *testing.T) {
	wrong := bk("bnf", "ark:/12148/cb1", "Où on va, papa ?", []string{"Jean-Louis Fournier"}, 2008, 155, "", "9782234061484")
	noauth := bk("ol", "/works/OL2W", "La Petite Bonne", []string{"Bérénice Pichat"}, 2024, 224, "x")
	same := bk("ol", "/works/OL3W", "Klara and the Sun", []string{"Kazuo Ishiguro"}, 2021, 303, "x")
	r := &Results{Books: []Book{wrong, noauth, same}}
	l := LocalSet{Query: "où on va papa fournier"}
	l.Add("/works/OL1W", "Où on va, papa ?", []string{"Eugène de Mirecourt"}, []string{"9782234061484"})
	l.Add("/works/OL2W", "La Petite Bonne", nil, nil)
	l.Add("/works/OL3W", "Klara and the Sun", []string{"Kazuo Ishiguro"}, nil)
	if n := r.DropLocal(&l); n != 1 {
		t.Fatalf("dropped %d, want 1 (Klara): %+v", n, r.Books)
	}
	if len(r.Books) != 2 || r.Books[0].LocalKey != "/works/OL1W" || r.Books[1].LocalKey != "/works/OL2W" ||
		strings.Join(r.Books[0].Fixes, ",") != "authors" || strings.Join(r.Books[1].Fixes, ",") != "authors" {
		t.Errorf("kept %+v", r.Books)
	}
	// The typed author matches the local record: dropped as usual.
	r = &Results{Books: []Book{wrong}}
	l = LocalSet{Query: "où on va papa fournier"}
	l.Add("/works/OL1W", "Où on va, papa ?", []string{"Jean-Louis Fournier"}, []string{"9782234061484"})
	if n := r.DropLocal(&l); n != 1 {
		t.Errorf("right author: dropped %d, want 1", n)
	}
	// A work the caller could not look up (no title) never counts as authorless.
	r = &Results{Books: []Book{noauth}}
	l = LocalSet{Query: "la petite bonne pichat"}
	l.Add("/works/OL2W", "", nil, nil)
	if n := r.DropLocal(&l); n != 1 {
		t.Errorf("unknown work: dropped %d, want 1", n)
	}
}

func isbnOK(s string) (string, bool) {
	b := isbn13s([]string{s})
	if len(b) == 1 {
		return b[0], true
	}
	return "", false
}

func TestFinishMissing(t *testing.T) {
	out := finish([]Book{{Title: "Bare"}})
	if strings.Join(out[0].Missing, ",") != "authors,year,cover,pages,isbn" || out[0].Authors == nil {
		t.Errorf("missing = %v", out[0].Missing)
	}
	if finish(nil) == nil {
		t.Errorf("nil list")
	}
}
