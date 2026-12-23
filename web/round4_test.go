package web

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Aiteta/book-search/web/webtest"
)

// Replays of live answers recorded in round 4 (testdata/round4, listed in
// index.tsv; served by webtest.Replay).
func newReplay(t *testing.T, mod func(*Config)) (*Client, *webtest.Replay) {
	t.Helper()
	rp := webtest.New(t, "testdata/round4")
	cfg := Config{
		UserAgent:   "olsearch-test/1.0 (+https://example.org)",
		OLBase:      rp.URL + "/ol",
		BnFBase:     rp.URL + "/bnf",
		OLInterval:  time.Millisecond,
		BnFInterval: time.Millisecond,
	}
	if mod != nil {
		mod(&cfg)
	}
	return New(cfg), rp
}

// A French novel both sources hold: one row, the BnF's large-print title is
// cleaned, its other book ("Un marché noir") is dropped as irrelevant.
func TestReplayFrenchNovel(t *testing.T) {
	c, _ := newReplay(t, nil)
	res := c.Search(context.Background(), Query{Q: "La petite bonne Pichat"})
	if len(res.Books) == 0 {
		t.Fatalf("no books: %+v", res.Sources)
	}
	b := res.Books[0]
	if b.Title != "La petite bonne" || len(b.Authors) == 0 || !strings.Contains(b.Authors[0], "Pichat") {
		t.Errorf("first row %q %v", b.Title, b.Authors)
	}
	if !contains(b.Sources, "ol") || !contains(b.Sources, "bnf") {
		t.Errorf("sources %v, want ol and bnf", b.Sources)
	}
	for _, x := range res.Books {
		if strings.Contains(x.Title, "caractères") || strings.Contains(x.Title, "marché") {
			t.Errorf("row %q should not be shown", x.Title)
		}
	}
	if res.Filtered == 0 {
		t.Errorf("Filtered = 0, want the unrelated BnF record dropped")
	}
	if !contains(b.Missing, "cover") {
		t.Errorf("missing %v, want cover (neither source has one)", b.Missing)
	}
}

// Open Library's work is titled in Japanese; the best-matching edition gives
// the English title the user typed.
func TestReplayEditionTitle(t *testing.T) {
	c, _ := newReplay(t, nil)
	res := c.Search(context.Background(), Query{Q: "Kafka on the Shore Murakami"})
	if len(res.Books) == 0 || res.Books[0].Title != "Kafka on the Shore" || res.Books[0].WorkTitle != "海辺のカフカ" {
		t.Fatalf("got %+v", res.Books)
	}
	if res.Books[0].EditionKey != "/books/OL8363016M" || res.Books[0].CoverID != 15266440 {
		t.Errorf("edition key %q cover %d", res.Books[0].EditionKey, res.Books[0].CoverID)
	}

	// Work titles only (the first live run): the novel's row fails the
	// relevance filter and only the study guide is left.
	c, _ = newReplay(t, func(cfg *Config) { cfg.OLWorkTitlesOnly = true })
	res = c.Search(context.Background(), Query{Q: "Kafka on the Shore Murakami"})
	for _, b := range res.Books {
		if b.Key == "/works/OL2625431W" {
			t.Errorf("work-title mode kept the novel as %q", b.Title)
		}
	}
}

// The English book is in both; the BnF's French translation does not match
// the typed words and is dropped. A local copy (by ISBN) removes the row.
func TestReplayTranslationAndLocal(t *testing.T) {
	c, _ := newReplay(t, nil)
	res := c.Search(context.Background(), Query{Q: "The Emperor of Gladness Vuong"})
	if len(res.Books) != 1 {
		for _, b := range res.Books {
			t.Logf("%q %v", b.Title, b.Sources)
		}
		t.Fatalf("%d rows, want 1", len(res.Books))
	}
	b := res.Books[0]
	if b.Pages != 416 || b.Year != 2025 || b.CoverURL == "" || len(b.Missing) != 0 {
		t.Errorf("row %+v", b)
	}
	var ls LocalSet
	ls.Add("", "", nil, []string{"9781787335400"}) // the BnF's ISBN only
	res.DropLocal(&ls)
	if len(res.Books) != 0 || res.DroppedLocal != 1 {
		t.Errorf("after DropLocal: %d rows, dropped %d", len(res.Books), res.DroppedLocal)
	}
}

// Neither source has the play: an empty list and "none" from both.
func TestReplayNotFound(t *testing.T) {
	c, _ := newReplay(t, nil)
	res := c.Search(context.Background(), Query{Q: "John Proctor Is the Villain Belflower"})
	if len(res.Books) != 0 || res.Sources["ol"].Status != "none" || res.Sources["bnf"].Status != "none" {
		t.Errorf("books %d, sources %+v", len(res.Books), res.Sources)
	}
}

// ISBN path: Open Library's search has the book but no page count; its
// edition record (fetched by key, no /isbn redirect) has none either; the
// BnF gives the pages.
func TestReplayISBNPagesFromBnF(t *testing.T) {
	c, rp := newReplay(t, nil)
	res := c.ISBN(context.Background(), "978-2-348-09078-3")
	if len(res.Books) != 1 {
		t.Fatalf("%d rows", len(res.Books))
	}
	b := res.Books[0]
	if b.Title != "Coluche" || b.Pages != 127 || b.PagesSource != "bnf" || b.CoverURL == "" || len(b.Missing) != 0 {
		t.Errorf("row %+v", b)
	}
	if rp.Count("ol path /isbn/") != 0 || rp.Count("ol path /books/OL62385347M.json") != 1 {
		t.Errorf("requests %v", rp.Requests())
	}
}

// ISBN path when the search index has the page count: one request.
func TestReplayISBNOneRequest(t *testing.T) {
	c, rp := newReplay(t, nil)
	res := c.ISBN(context.Background(), "9781645243366")
	if len(res.Books) != 1 || res.Books[0].Title != "Tales from the Territory" || res.Books[0].Pages != 224 {
		t.Fatalf("got %+v", res.Books)
	}
	if n := rp.Count("ol "); n != 1 {
		t.Errorf("%d Open Library requests, want 1: %v", n, rp.Requests())
	}
}
