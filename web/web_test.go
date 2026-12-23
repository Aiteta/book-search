package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fixture server: answers like Open Library, the BnF and Google from the
// recorded responses in testdata/. No network.
type fixtures struct {
	hits   atomic.Int64
	mu     sync.Mutex
	times  map[string][]time.Time
	agents []string
	slow   time.Duration
	slowBy map[string]time.Duration // per source ("ol", "bnf", "google")
}

func (f *fixtures) handler(t *testing.T) http.Handler {
	f.times = map[string][]time.Time{}
	file := func(w http.ResponseWriter, name, ctype string) {
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", ctype)
		w.Write(b)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		src := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)[0]
		f.mu.Lock()
		f.times[src] = append(f.times[src], time.Now())
		f.agents = append(f.agents, r.UserAgent())
		f.mu.Unlock()
		if f.slow > 0 {
			time.Sleep(f.slow)
		}
		if d := f.slowBy[src]; d > 0 {
			time.Sleep(d)
		}
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/ol/search.json":
			switch {
			case q.Get("q") == "klara and the sun":
				file(w, "ol_klara.json", "application/json")
			case q.Get("title") == "la maison vide", q.Get("q") == "isbn:9782707356741":
				file(w, "ol_maison.json", "application/json")
			default:
				file(w, "ol_typo.json", "application/json") // numFound 0
			}
		case r.URL.Path == "/ol/isbn/9782707356741.json":
			file(w, "ol_isbn_maison.json", "application/json")
		case strings.HasPrefix(r.URL.Path, "/ol/isbn/"):
			http.NotFound(w, r)
		case r.URL.Path == "/bnf":
			if strings.Contains(q.Get("query"), "maison") || strings.Contains(q.Get("query"), "9782707356741") {
				file(w, "bnf_maison.xml", "application/xml")
				return
			}
			w.Write([]byte(`<?xml version="1.0"?><srw:searchRetrieveResponse xmlns:srw="http://www.loc.gov/zing/srw/"><srw:numberOfRecords>0</srw:numberOfRecords></srw:searchRetrieveResponse>`))
		case r.URL.Path == "/google/volumes":
			if q.Get("key") == "" || q.Get("key") == "bad" {
				w.WriteHeader(http.StatusTooManyRequests)
				file(w, "gb_quota_error.json", "application/json")
				return
			}
			w.Header().Set("Cache-Control", "private, max-age=300")
			file(w, "gb_synthetic_klara.json", "application/json")
		default:
			http.NotFound(w, r)
		}
	})
}

func newTest(t *testing.T, mod func(*Config)) (*Client, *fixtures) {
	f := &fixtures{}
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	cfg := Config{
		UserAgent:      "olsearch-test/1.0 (+https://example.org)",
		OLBase:         srv.URL + "/ol",
		BnFBase:        srv.URL + "/bnf",
		GoogleBase:     srv.URL + "/google",
		CacheDir:       t.TempDir(),
		OLInterval:     20 * time.Millisecond,
		OLBurst:        1,
		BnFInterval:    20 * time.Millisecond,
		GoogleInterval: 20 * time.Millisecond,
	}
	if mod != nil {
		mod(&cfg)
	}
	return New(cfg), f
}

func TestSearchMergesBnFIntoOpenLibrary(t *testing.T) {
	c, f := newTest(t, nil)
	r := c.Search(context.Background(), Query{Title: "la maison vide", Author: "mauvignier"})
	if len(r.Errors) > 0 {
		t.Fatalf("errors: %v", r.Errors)
	}
	if r.Google != nil {
		t.Errorf("Google called without a key")
	}
	// Open Library returns two works sharing ISBN 9782707356741: they become
	// one row (cover from the second), and the BnF record (743 p.) merges in.
	if len(r.Books) != 1 {
		t.Fatalf("books = %d: %+v", len(r.Books), r.Books)
	}
	b := r.Books[0]
	if b.Source != "ol" || b.Pages != 743 || b.PagesSource != "bnf" || strings.Join(b.Sources, ",") != "ol,bnf" {
		t.Errorf("merged book = %+v", b)
	}
	if b.CoverID != 15153530 || len(b.Also) != 1 || b.Also[0] != "/works/OL44641893W" {
		t.Errorf("duplicate works not merged: %+v", b)
	}
	if b.Year != 2025 || b.YearKind != "first" || b.Authors[0] != "Laurent Mauvignier" {
		t.Errorf("year/authors = %+v", b)
	}
	for _, ua := range f.agents {
		if ua != "olsearch-test/1.0 (+https://example.org)" {
			t.Errorf("User-Agent %q", ua)
		}
	}
	// Second identical search: served from the disk cache, no request.
	n := f.hits.Load()
	r2 := c.Search(context.Background(), Query{Title: "la maison vide", Author: "mauvignier"})
	if f.hits.Load() != n || !r2.Cached["ol"] || !r2.Cached["bnf"] {
		t.Errorf("cache miss: hits %d -> %d, cached %v", n, f.hits.Load(), r2.Cached)
	}
	if r2.Books[0].Pages != 743 {
		t.Errorf("cached merge lost pages")
	}
}

func TestOpenLibraryFreeText(t *testing.T) {
	c, _ := newTest(t, func(c *Config) { c.DisableBnF = true })
	r := c.Search(context.Background(), Query{Q: "klara and the sun"})
	if len(r.Books) == 0 || r.Books[0].Key != "/works/OL20883297W" || r.Books[0].Pages != 330 || r.Books[0].CoverID != 10648686 {
		t.Fatalf("books = %+v", r.Books)
	}
	if r.Books[0].CoverURL != "https://covers.openlibrary.org/b/id/10648686-M.jpg" {
		t.Errorf("cover url %q", r.Books[0].CoverURL)
	}
	if len(r.Books[0].ISBNs) > 20 {
		t.Errorf("isbn list not capped: %d", len(r.Books[0].ISBNs))
	}
	r = c.Search(context.Background(), Query{Q: "klara and teh sun"})
	if len(r.Books) != 0 || len(r.Errors) != 0 {
		t.Errorf("typo query: %+v %v", r.Books, r.Errors)
	}
}

func TestISBNLookup(t *testing.T) {
	c, _ := newTest(t, nil)
	r := c.ISBN(context.Background(), "2707356743") // ISBN-10 of La Maison vide
	if len(r.Errors) > 0 {
		t.Fatalf("errors: %v", r.Errors)
	}
	if len(r.Books) != 1 {
		t.Fatalf("books = %+v", r.Books)
	}
	b := r.Books[0]
	// The edition record has a cover but no pages and no ISBN-13; BnF supplies the pages.
	if b.EditionKey != "/books/OL60978447M" || b.CoverID != 15153530 || b.Pages != 743 || b.PagesSource != "bnf" {
		t.Errorf("book = %+v", b)
	}
	if b.ISBNs[0] != "9782707356741" {
		t.Errorf("isbns = %v", b.ISBNs)
	}
	// Unknown ISBN: Open Library 404 (negative-cached), BnF none, no error.
	r = c.ISBN(context.Background(), "9780000000002")
	if len(r.Books) != 0 || len(r.Errors) != 0 {
		t.Errorf("unknown isbn: %+v %v", r.Books, r.Errors)
	}
	r = c.ISBN(context.Background(), "12345")
	if r.Errors["isbn"] == "" {
		t.Errorf("bad isbn accepted")
	}
}

func TestGoogleIsSeparateAndKeyNeverLeaks(t *testing.T) {
	c, _ := newTest(t, func(c *Config) { c.GoogleKey = "SECRETKEY" })
	r := c.Search(context.Background(), Query{Q: "klara and the sun"})
	if r.Google == nil || len(r.Google.Books) != 2 || r.Google.Attribution != "Powered by Google" {
		t.Fatalf("google = %+v", r.Google)
	}
	// Google's order is kept, and nothing of Google's is in the merged list.
	if r.Google.Books[0].Key != "SYNTH0001" || r.Google.Books[1].Key != "SYNTH0002" {
		t.Errorf("order changed: %+v", r.Google.Books)
	}
	for _, b := range r.Books {
		if b.Source == "google" {
			t.Errorf("google result merged: %+v", b)
		}
	}
	g := r.Google.Books[0]
	if g.Pages != 303 || g.YearKind != "edition" || !strings.HasPrefix(g.CoverURL, "https://") || g.ISBNs[0] != "9780593318171" {
		t.Errorf("google book = %+v", g)
	}
	// The key is in no cache file.
	filepath.WalkDir(c.cfg.CacheDir, func(p string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			b, _ := os.ReadFile(p)
			if strings.Contains(string(b), "SECRETKEY") || strings.Contains(p, "SECRETKEY") {
				t.Errorf("key in cache file %s", p)
			}
		}
		return nil
	})

	c2, _ := newTest(t, func(c *Config) { c.GoogleKey = "bad"; c.DisableBnF = true; c.DisableOL = true })
	r = c2.Search(context.Background(), Query{Q: "klara"})
	if !strings.Contains(r.Errors["google"], "429") || r.Google == nil || len(r.Google.Books) != 0 {
		t.Errorf("429 not reported: %v %+v", r.Errors, r.Google)
	}
}

func TestRateLimitAndTimeout(t *testing.T) {
	c, f := newTest(t, func(c *Config) { c.OLInterval = 150 * time.Millisecond; c.CacheDir = ""; c.DisableBnF = true })
	for _, q := range []string{"a", "b", "c"} {
		c.Search(context.Background(), Query{Q: q})
	}
	ts := f.times["ol"]
	for i := 1; i < len(ts); i++ {
		if gap := ts[i].Sub(ts[i-1]); gap < 140*time.Millisecond {
			t.Errorf("requests %v apart, want ≥150ms", gap)
		}
	}
	c, f = newTest(t, func(c *Config) { c.Timeout, c.BnFTimeout = 100*time.Millisecond, 100*time.Millisecond; c.CacheDir = "" })
	f.slow = 400 * time.Millisecond
	t0 := time.Now()
	r := c.Search(context.Background(), Query{Q: "klara and the sun"})
	if time.Since(t0) > 350*time.Millisecond || r.Errors["ol"] == "" || r.Errors["bnf"] == "" {
		t.Errorf("timeout not applied: %v %v", time.Since(t0), r.Errors)
	}
}

func TestBnFParsing(t *testing.T) {
	b, _ := os.ReadFile("testdata/bnf_maison.xml")
	bs, err := parseBnF(b)
	if err != nil || len(bs) != 1 {
		t.Fatalf("%v %+v", err, bs)
	}
	x := bs[0]
	if x.Title != "La maison vide" || x.Authors[0] != "Laurent Mauvignier" || x.Pages != 743 || x.Year != 2025 ||
		x.ISBNs[0] != "9782707356741" || x.Link != "http://catalogue.bnf.fr/ark:/12148/cb485850605" || x.Languages[0] != "fre" {
		t.Errorf("parsed %+v", x)
	}
	for in, want := range map[string]string{
		"Mauvignier, Laurent (1967-....). Auteur du texte": "Laurent Mauvignier",
		"Camus, Albert (1913-1960)":                        "Albert Camus",
		"Dupont, Jean (1950-....). Traducteur":             "",
		"Hugo, Victor (1802-1885). Author of text":         "Victor Hugo",
	} {
		if got := bnfAuthor(in); got != want {
			t.Errorf("bnfAuthor(%q) = %q, want %q", in, got, want)
		}
	}
}
