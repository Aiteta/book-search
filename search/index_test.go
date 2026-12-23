package search

import (
	"context"
	"os"
	"sync"
	"testing"
)

var (
	testIx   *Index
	testOnce sync.Once
	testErr  error
)

func realIndex(t *testing.T) *Index {
	path := os.Getenv("OLSEARCH_DB")
	if path == "" {
		path = "../../work/v2_1000000.db"
	}
	if _, err := os.Stat(path); err != nil || testing.Short() {
		t.Skip("prototype file not available")
	}
	testOnce.Do(func() { testIx, testErr = Open(path, OpenOptions{}) })
	if testErr != nil {
		t.Fatal(testErr)
	}
	return testIx
}

func TestVocabMatchesNormaliser(t *testing.T) {
	ix := realIndex(t)
	bad := 0
	for _, es := range ix.vocab.byFirst {
		for _, e := range es {
			if tk := Tokens(e.w); len(tk) != 1 || tk[0] != e.w {
				if bad < 5 {
					t.Errorf("vocab term %q tokenizes to %q", e.w, tk)
				}
				bad++
			}
		}
	}
	t.Logf("%d vocabulary terms, %d not reproduced; load %.0f ms (vocab %.0f, maps %.0f)", ix.vocab.Len(), bad, ix.stats.LoadMS, ix.stats.VocabMS, ix.stats.MapsMS)
}

func top(t *testing.T, ix *Index, q string, o Options) *Result {
	t.Helper()
	r, err := ix.Search(context.Background(), q, o)
	if err != nil {
		t.Fatalf("Search(%q): %v", q, err)
	}
	return r
}

func TestSearchReal(t *testing.T) {
	ix := realIndex(t)
	cases := []struct {
		q, key, stage string
	}{
		{"klara and the sun", "/works/OL20883297W", "exact"},
		{"klara and the s", "/works/OL20883297W", "exact"},
		{"klara and teh sun", "/works/OL20883297W", ""},
		{"frankestein", "", "typo"},
		{"I Who Have Never Known Men", "/works/OL102360W", "exact"},
		{"qui a tue mon pere", "/works/OL20666448W", "exact"},
		{"9780571364879", "/works/OL20883297W", "isbn"},
	}
	for _, c := range cases {
		r := top(t, ix, c.q, Options{})
		if len(r.Works) == 0 {
			t.Errorf("%q: no result (stage %s)", c.q, r.Stage)
			continue
		}
		if c.key != "" && r.Works[0].Key != c.key {
			t.Errorf("%q: top %s %q, want %s", c.q, r.Works[0].Key, r.Works[0].Title, c.key)
		}
		if c.stage != "" && r.Stage != c.stage {
			t.Errorf("%q: stage %s, want %s", c.q, r.Stage, c.stage)
		}
		t.Logf("%-28q -> %s %q by %v (%s, %.2f ms, isbns %d, also %v)", c.q, r.Works[0].Key, r.Works[0].Title, r.Works[0].Authors, r.Stage, r.TookMS, r.Works[0].ISBNCount, r.Works[0].Also)
	}
	// Stage C drops the unknown short word, not the rightmost word.
	r := top(t, ix, "teh metamorphosis", Options{})
	if !r.Partial || r.Dropped != "teh" {
		t.Errorf("teh metamorphosis: partial %v dropped %q", r.Partial, r.Dropped)
	}
	// A language filter on a file without languages is reported, not fatal.
	r = top(t, ix, "dune", Options{Lang: "fr"})
	if len(r.Ignored) == 0 && !ix.feat.Langs {
		t.Errorf("lang filter silently ignored")
	}
	// The English title of a French work is reported as the matched title.
	r = top(t, ix, "I Who Have Never Known Men", Options{})
	if len(r.Works) > 0 && r.Works[0].Match.MatchedTitle == "" {
		t.Logf("no matched_title for the English title (work title %q)", r.Works[0].Title)
	}
}

func TestISBNReal(t *testing.T) {
	ix := realIndex(t)
	r, err := ix.ISBN(context.Background(), "0-571-36487-X")
	if err != nil || r == nil {
		t.Fatalf("ISBN: %v %v", r, err)
	}
	if r.Work.Key != "/works/OL20883297W" || r.Edition.Pages == 0 {
		t.Errorf("ISBN result %+v", r)
	}
	if r, _ := ix.ISBN(context.Background(), "9790000000001"); r != nil {
		t.Errorf("unexpected hit %+v", r)
	}
	if _, err := ix.ISBN(context.Background(), "123"); err != ErrBadISBN {
		t.Errorf("bad ISBN error = %v", err)
	}
	d, err := ix.Work(context.Background(), "OL20883297W")
	if err != nil || d == nil || len(d.ISBNs) == 0 {
		t.Fatalf("Work: %v %v", d, err)
	}
	t.Logf("Klara: %d ISBNs locally, isbn_count %d", len(d.ISBNs), d.ISBNCount)
}
