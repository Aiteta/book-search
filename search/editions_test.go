package search

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestEditions(t *testing.T) {
	ix := editionFile(t,
		`create table isbn(isbn13 integer primary key, work integer, pages integer, cover integer, lang integer, year integer, part text) without rowid`,
		`insert into work values (2, 20, 'Another book', 'Someone', 2000, null, 100, 1, null, null, null)`,
		`insert into isbn values
		  (9782070360420, 1, 279, 7, 2, 1972, null),
		  (9780075536499, 1, null, null, 1, null, null),
		  (9783499225000, 1, 350, 9, null, 1998, 't.2'),
		  (9780000000002, 2, 100, null, 1, 2000, null)`)
	got, err := ix.Editions(context.Background(), "/works/OL10W")
	if err != nil || len(got) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
	// By ISBN; what an edition doesn't say isn't filled in from the work.
	if e := got[0]; e.ISBN13 != "9780075536499" || e.Pages != 0 || e.CoverURL != "" || e.Year != 0 || strings.Join(e.Langs, ",") != "eng" {
		t.Errorf("a bare edition: %+v", e)
	}
	if e := got[1]; e.ISBN13 != "9782070360420" || e.Pages != 279 || e.CoverID != 7 || !strings.HasSuffix(e.CoverURL, "/7-M.jpg") ||
		e.Year != 1972 || strings.Join(e.Langs, ",") != "fre" {
		t.Errorf("a full edition: %+v", e)
	}
	if e := got[2]; e.Part != "t.2" || e.Langs != nil {
		t.Errorf("a part, in another language: %+v", e)
	}
	if got, err := ix.Editions(context.Background(), "/works/OL99W"); got != nil || err != nil {
		t.Errorf("an unknown work: %+v, %v", got, err)
	}
	got, err = ix.EditionsByISBN(context.Background(), "978-2-07-036042-0", "9780000000002", "9780307264886", "no")
	if err != nil || len(got) != 2 || got[0].Pages != 100 || got[1].Year != 1972 {
		t.Errorf("by ISBN: %+v, %v", got, err)
	}
	if got, err := ix.EditionsByISBN(context.Background()); len(got) != 0 || err != nil {
		t.Errorf("no ISBNs: %+v, %v", got, err)
	}
}

// An older file, without years, languages or parts, still lists them.
func TestEditionsOfAnOlderFile(t *testing.T) {
	ix := editionFile(t, `create table isbn(isbn13 integer primary key, work integer, pages integer, cover integer) without rowid`,
		`insert into isbn values (9780075536499, 1, 278, 8)`)
	got, err := ix.Editions(context.Background(), "/works/OL10W")
	if err != nil || len(got) != 1 || got[0].Pages != 278 || got[0].Year != 0 || got[0].Langs != nil {
		t.Errorf("%+v, %v", got, err)
	}
}

// OLSEARCH_DB=<file> go test -run TestEditionsRealFile -v ./search: how long
// the longest lists take.
func TestEditionsRealFile(t *testing.T) {
	path := os.Getenv("OLSEARCH_DB")
	if path == "" {
		t.Skip("set OLSEARCH_DB to a book file")
	}
	ix, err := Open(path, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	for _, q := range []string{"the holy bible", "pride and prejudice", "the hobbit", "klara and the sun"} {
		r, err := ix.Search(context.Background(), q, Options{Limit: 1})
		if err != nil || len(r.Works) == 0 {
			t.Fatalf("%s: %v", q, err)
		}
		w := r.Works[0]
		for range 3 {
			start := time.Now()
			list, err := ix.Editions(context.Background(), w.Key)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%-20s %5d editions in %v", w.Title, len(list), time.Since(start))
		}
	}
}
