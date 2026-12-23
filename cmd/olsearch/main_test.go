package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Aiteta/book-search/search"
	"github.com/Aiteta/book-search/web"
	"github.com/Aiteta/book-search/web/webtest"
)

// db256: the real 256 MB file; OLSEARCH_DB256 overrides the path, as in search/.
func db256() string {
	if p := os.Getenv("OLSEARCH_DB256"); p != "" {
		return p
	}
	return "../../../out/openlibrary-256mb.db"
}

func TestHandlers(t *testing.T) {
	path := "../../../work/v2_1000000.db"
	if _, err := os.Stat(path); err != nil || testing.Short() {
		t.Skip("prototype file not available")
	}
	ix, err := search.Open(path, search.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	s := &server{ix: ix} // offline: web == nil
	mux := http.NewServeMux()
	mux.HandleFunc("GET /search", s.search)
	mux.HandleFunc("GET /isbn/{isbn}", s.isbn)
	mux.HandleFunc("GET /work/{key...}", s.work)
	mux.HandleFunc("GET /web", s.webSearch)
	mux.HandleFunc("GET /health", s.health)
	get := func(u string, want int) map[string]any {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", u, nil))
		if rec.Code != want {
			t.Errorf("%s: status %d, want %d: %s", u, rec.Code, want, rec.Body.String())
		}
		var m map[string]any
		json.Unmarshal(rec.Body.Bytes(), &m)
		return m
	}
	m := get("/search?q=klara+and+the+su&limit=3", 200)
	works := m["works"].([]any)
	if len(works) == 0 || works[0].(map[string]any)["key"] != "/works/OL20883297W" {
		t.Errorf("search: %v", m)
	}
	m = get("/isbn/978-0-571-36487-9", 200)
	if m["source"] != "local" {
		t.Errorf("isbn: %v", m)
	}
	get("/isbn/9790000000001", 404) // miss, offline
	get("/isbn/nonsense", 400)
	m = get("/work/OL20883297W", 200)
	if len(m["isbns"].([]any)) == 0 {
		t.Errorf("work: %v", m)
	}
	get("/web?q=klara", 503)
	get("/health", 200)
}

// The default 256 MB file with online search backed by recorded answers
// (web/testdata/round4): the /search hint and /web's dedupe against the
// books shown locally.
func TestWebHandlers(t *testing.T) {
	path := db256()
	if _, err := os.Stat(path); err != nil || testing.Short() {
		t.Skip("256 MB file not available")
	}
	ix, err := search.Open(path, search.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	rp := webtest.New(t, "../../web/testdata/round4")
	newMux := func(s *server) *http.ServeMux {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /search", s.search)
		mux.HandleFunc("GET /isbn/{isbn}", s.isbn)
		mux.HandleFunc("GET /web", s.webSearch)
		return mux
	}
	get := func(mux *http.ServeMux, u string, want int) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", u, nil))
		if rec.Code != want {
			t.Errorf("%s: status %d, want %d: %s", u, rec.Code, want, rec.Body.String())
		}
		var m map[string]any
		json.Unmarshal(rec.Body.Bytes(), &m)
		return m
	}
	hint := func(m map[string]any) (bool, string, float64) {
		h, _ := m["web"].(map[string]any)
		s, _ := h["suggest"].(bool)
		r, _ := h["reason"].(string)
		a, _ := h["after_ms"].(float64)
		return s, r, a
	}
	books := func(m map[string]any) []map[string]any {
		var out []map[string]any
		bs, _ := m["books"].([]any)
		for _, b := range bs {
			out = append(out, b.(map[string]any))
		}
		return out
	}

	// Offline: the hint says so and /web is refused.
	off := newMux(&server{ix: ix, isbnOnline: true})
	if s, r, _ := hint(get(off, "/search?q=la+petite+bonne+pichat", 200)); s || r != web.ReasonOffline {
		t.Errorf("offline hint %v %q", s, r)
	}
	get(off, "/web?q=la+petite+bonne+pichat", 503)

	on := newMux(&server{ix: ix, isbnOnline: true, web: web.New(web.Config{
		UserAgent: "olsearch-test/1.0 (+https://example.org)",
		OLBase:    rp.URL + "/ol", BnFBase: rp.URL + "/bnf",
		OLInterval: time.Millisecond, BnFInterval: time.Millisecond,
	})})
	for _, c := range []struct {
		q       string
		suggest bool
		reason  string
		after   float64
	}{
		{"klara+and+the+sun", false, web.ReasonOK, 700},
		{"la+petite+bonne+pichat", true, web.ReasonPartial, 700}, // the file has the book without its author
		{"978-1-5062-8730-0", true, web.ReasonISBNMiss, 0},       // an exam book: such books are left out on purpose
		{"kla", false, web.ReasonTooShort, 700},
		// VERIFY.md, problem 1: an author's name with that author's books
		// on top is not weak.
		{"colleen+hoover", false, web.ReasonOK, 700},
		{"joel+dicker", false, web.ReasonOK, 700},
		{"guillaume+musso", false, web.ReasonOK, 700},
		{"hoover+it+ends", false, web.ReasonOK, 700}, // author first, then the title
		{"tolkien+the", false, web.ReasonOK, 700},    // surname, then the start of a title
		{"camus+la", false, web.ReasonOK, 700},
		// A title starting with a first name ("Timothy Goes to School"): not an
		// author, so the hint must fire. (Until round 5 this was "alexander
		// richardson"; the round-5 file has books by authors of both names.)
		{"timothy+richardson", true, web.ReasonPartial, 700},
		// Problem 2: one slip in a title the file has.
		{"harry+poter", false, web.ReasonOK, 700},
		{"the+hobit", false, web.ReasonOK, 700},
		{"lord+of+the+rigns", false, web.ReasonOK, 700},
		// Books the file lacks still fire.
		{"partita+kingsolver", true, web.ReasonPartial, 700},
		// An exam book is left out on purpose. (Until round 5 this was "alias
		// caracalla cordier"; the round-5 file has that book.)
		{"digital+sat+prep+plus+2024", true, web.ReasonNoResults, 700},
	} {
		if s, r, a := hint(get(on, "/search?q="+c.q, 200)); s != c.suggest || !oneOf(r, c.reason) || a != c.after {
			t.Errorf("%s: hint %v %q %v, want %v %q %v", c.q, s, r, a, c.suggest, c.reason, c.after)
		}
	}

	// The Emperor of Gladness is in the file: with no local= the server drops
	// it using its own local results; with an empty local= it is returned and
	// marked as local.
	m := get(on, "/web?q=the+emperor+of+gladness+vuong", 200)
	if len(books(m)) != 0 || m["dropped_local"].(float64) != 1 {
		t.Errorf("server-side dedupe: %v", m)
	}
	m = get(on, "/web?q=the+emperor+of+gladness+vuong&local=", 200)
	if bs := books(m); len(bs) != 1 || bs[0]["local_key"] != "/works/OL42394591W" {
		t.Errorf("no dedupe: %v", m)
	}
	m = get(on, "/web?q=the+emperor+of+gladness+vuong&local=/works/OL42394591W", 200)
	if len(books(m)) != 0 {
		t.Errorf("local= dedupe: %v", m)
	}
	// The file has La Petite Bonne without an author (VERIFY.md, problem 4):
	// the server's own dedupe keeps the online row as a fix of that work.
	m = get(on, "/web?q=la+petite+bonne+pichat", 200)
	if bs := books(m); len(bs) == 0 || bs[0]["local_key"] != "/works/OL44069657W" || fmt.Sprint(bs[0]["fixes"]) != "[authors]" {
		t.Errorf("petite bonne fix: %v", m)
	}
	// Not in the file: the online row comes back with what it lacks.
	m = get(on, "/web?q=la+petite+bonne+pichat&local=&sources=ol,bnf", 200)
	if bs := books(m); len(bs) == 0 || bs[0]["title"] != "La petite bonne" || !strings.Contains(bs[0]["link"].(string), "/works/") {
		t.Errorf("petite bonne: %v", m)
	}
	// sources=bnf asks the BnF only.
	before := rp.Count("ol ")
	get(on, "/web?q=kafka+on+the+shore+murakami&local=&sources=bnf", 200)
	if rp.Count("ol ") != before {
		t.Errorf("sources=bnf called Open Library")
	}
	// ISBN: through /web and through /isbn after a local miss.
	m = get(on, "/web?q=9781506287300", 200)
	if bs := books(m); len(bs) != 1 || bs[0]["title"] != "Digital SAT Prep Plus 2024" || bs[0]["pages"] != float64(800) {
		t.Errorf("web isbn: %v", m)
	}
	m = get(on, "/isbn/9781506287300", 200)
	if m["source"] != "web" {
		t.Errorf("isbn: %v", m)
	}
	get(on, "/isbn/9781506287300?online=0", 404)
}

// Round 4: the JSON fields the app needs, and a stale keystroke (the client
// aborted the request) gets no answer and no error.
func TestRound4Output(t *testing.T) {
	path := db256()
	if _, err := os.Stat(path); err != nil || testing.Short() {
		t.Skip("256 MB file not available")
	}
	ix, err := search.Open(path, search.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	s := &server{ix: ix}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /search", s.search)
	mux.HandleFunc("GET /work/{key...}", s.work)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/search?q=klara+and+the+sun+ishiguro&limit=1", nil))
	var m struct {
		Works []map[string]any `json:"works"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil || len(m.Works) == 0 {
		t.Fatalf("search: %v %s", err, rec.Body.String())
	}
	w := m.Works[0]
	for _, f := range []string{"key", "best_isbn", "genres", "genre_source", "themes"} {
		if _, ok := w[f]; !ok {
			t.Errorf("search result lacks %q: %v", f, w)
		}
	}
	if w["key"] != "/works/OL20883297W" || w["best_isbn"] != "9780593318171" {
		t.Errorf("klara: %v", w)
	}

	// /work takes OL keys and BnF arks (which contain slashes).
	var ark string
	for _, k := range []string{"OL20883297W", "20883297", "%2Fworks%2FOL20883297W"} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/work/"+k, nil))
		if rec.Code != 200 {
			t.Errorf("/work/%s: %d", k, rec.Code)
		}
	}
	r, _ := ix.Search(context.Background(), "tenir debout", search.Options{Limit: 1})
	if len(r.Works) > 0 && strings.HasPrefix(r.Works[0].Key, "ark:/") {
		ark = r.Works[0].Key
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/work/"+ark, nil))
		var d map[string]any
		json.Unmarshal(rec.Body.Bytes(), &d)
		if rec.Code != 200 || d["key"] != ark {
			t.Errorf("/work/%s: %d %v", ark, rec.Code, d)
		}
	} else {
		t.Errorf("tenir debout: no BnF-only work first: %+v", r)
	}

	// The client aborted: nothing is written (the server does not answer a
	// stale keystroke, and logs no error).
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/search?q=the+brothers+karamazov", nil).WithContext(ctx))
	if rec.Body.Len() != 0 {
		t.Errorf("aborted search answered: %d %s", rec.Code, rec.Body.String())
	}
}

// oneOf reports whether r is one of the "|"-separated reasons in want.
func oneOf(r, want string) bool {
	for _, w := range strings.Split(want, "|") {
		if r == w {
			return true
		}
	}
	return false
}

// Fix round 1: /isbn tells "nobody has it" (404) from "could not ask"
// (504, incomplete; retry_after_ms when a source was only late).
func TestISBNIncomplete(t *testing.T) {
	path := db256()
	if _, err := os.Stat(path); err != nil || testing.Short() {
		t.Skip("256 MB file not available")
	}
	ix, err := search.Open(path, search.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer hang.Close()
	refused := httptest.NewServer(http.NotFoundHandler())
	refusedURL := refused.URL
	refused.Close() // nothing listens there any more
	const miss = "/isbn/9798888888889"
	for _, c := range []struct {
		name  string
		base  string
		retry bool
	}{{"hanging", hang.URL, true}, {"refused", refusedURL, false}} {
		s := &server{ix: ix, isbnOnline: true, web: web.New(web.Config{
			UserAgent: "olsearch-test/1.0 (+https://example.org)",
			OLBase:    c.base, BnFBase: c.base,
			OLInterval: time.Millisecond, BnFInterval: time.Millisecond,
			Timeout: 2 * time.Second, BnFTimeout: 2 * time.Second,
			Deadline: 300 * time.Millisecond, ISBNDeadline: 300 * time.Millisecond, Grace: 100 * time.Millisecond,
		})}
		rec := httptest.NewRecorder()
		mux := http.NewServeMux()
		mux.HandleFunc("GET /isbn/{isbn}", s.isbn)
		t0 := time.Now()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", miss, nil))
		t.Logf("%s: %d in %v: %s", c.name, rec.Code, time.Since(t0).Round(time.Millisecond), rec.Body.String())
		var m map[string]any
		json.Unmarshal(rec.Body.Bytes(), &m)
		if rec.Code != http.StatusGatewayTimeout || m["incomplete"] != true || m["found"] != false {
			t.Errorf("%s: status %d body %s", c.name, rec.Code, rec.Body.String())
		}
		if _, ok := m["retry_after_ms"]; ok != c.retry {
			t.Errorf("%s: retry_after_ms present=%v, want %v: %s", c.name, ok, c.retry, rec.Body.String())
		}
	}
	// A real "none" from every source is a plain 404.
	if inc, _ := incomplete(&web.Results{Sources: map[string]web.SourceStatus{"ol": {Status: "none"}, "bnf": {Status: "none"}}}); inc {
		t.Error("none from every source must not be incomplete")
	}
	if inc, retry := incomplete(&web.Results{Sources: map[string]web.SourceStatus{"ol": {Status: "none"}, "bnf": {Status: "late"}}, Late: []string{"bnf"}}); !inc || !retry {
		t.Error("a late source must be incomplete with a retry")
	}
	// Offline: a plain 404.
	rec := httptest.NewRecorder()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /isbn/{isbn}", (&server{ix: ix}).isbn)
	mux.ServeHTTP(rec, httptest.NewRequest("GET", miss, nil))
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "incomplete") {
		t.Errorf("offline: %d %s", rec.Code, rec.Body.String())
	}
}

// Fix round 1: /health carries the licence, credits and a credit line.
func TestHealthAbout(t *testing.T) {
	path := db256()
	if _, err := os.Stat(path); err != nil || testing.Short() {
		t.Skip("256 MB file not available")
	}
	ix, err := search.Open(path, search.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	rec := httptest.NewRecorder()
	(&server{ix: ix, downloadURL: "https://example.org/openlibrary-256mb.db.gz"}).health(rec, httptest.NewRequest("GET", "/health", nil))
	var m struct {
		About struct {
			Licence     string `json:"licence"`
			Credits     string `json:"credits"`
			DumpDate    string `json:"dump_date"`
			DownloadURL string `json:"download_url"`
		} `json:"about"`
		Attribution string `json:"attribution"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	a := m.About
	if !strings.Contains(a.Licence, "ODbL") || !strings.Contains(a.Credits, "Ville de Paris") || !strings.Contains(a.Credits, "Bibliothèque nationale de France") || a.DumpDate == "" || a.DownloadURL == "" {
		t.Errorf("about: %+v", a)
	}
	if !strings.Contains(m.Attribution, "ODbL") || !strings.Contains(m.Attribution, "Bibliothèque nationale de France") {
		t.Errorf("attribution: %q", m.Attribution)
	}
}
