// Package webtest serves recorded Open Library and BnF answers for tests,
// so nothing goes to the network.
package webtest

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Replay answers like Open Library (under /ol) and the BnF SRU (under /bnf)
// from the files listed in dir/index.tsv (columns source, by, value, file:
// "ol q <q>", "ol path <path>", "bnf query <cql>"). Requests the index does
// not hold get an empty answer, as the services give for books they lack.
type Replay struct {
	URL   string // set OLBase to URL+"/ol" and BnFBase to URL+"/bnf"
	mu    sync.Mutex
	dir   string
	files map[string]string
	reqs  []string
}

// New starts a replay server for the fixtures in dir; it stops with the test.
func New(t testing.TB, dir string) *Replay {
	t.Helper()
	rp := &Replay{dir: dir, files: map[string]string{}}
	f, err := os.Open(filepath.Join(dir, "index.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan() // header
	for sc.Scan() {
		c := strings.Split(sc.Text(), "\t")
		if len(c) == 4 {
			rp.files[c[0]+" "+c[1]+" "+c[2]] = c[3]
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { rp.serve(t, w, r) }))
	t.Cleanup(srv.Close)
	rp.URL = srv.URL
	return rp
}

func (rp *Replay) serve(t testing.TB, w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var key string
	switch {
	case r.URL.Path == "/ol/search.json":
		key = "ol q " + q.Get("q")
	case strings.HasPrefix(r.URL.Path, "/ol/"):
		key = "ol path " + strings.TrimPrefix(r.URL.Path, "/ol")
	case r.URL.Path == "/bnf":
		key = "bnf query " + q.Get("query")
	}
	rp.mu.Lock()
	rp.reqs = append(rp.reqs, key)
	name, ok := rp.files[key]
	rp.mu.Unlock()
	if !ok {
		switch {
		case r.URL.Path == "/ol/search.json":
			w.Write([]byte(`{"numFound":0,"docs":[]}`))
		case r.URL.Path == "/bnf":
			w.Write([]byte(`<?xml version="1.0"?><srw:searchRetrieveResponse xmlns:srw="http://www.loc.gov/zing/srw/"><srw:numberOfRecords>0</srw:numberOfRecords></srw:searchRetrieveResponse>`))
		default:
			http.NotFound(w, r)
		}
		return
	}
	b, err := os.ReadFile(filepath.Join(rp.dir, name))
	if err != nil {
		t.Error(err)
		return
	}
	// Open Library only sends the edition sub-documents when asked.
	if r.URL.Path == "/ol/search.json" && !strings.Contains(q.Get("fields"), "editions") {
		var d map[string]any
		if json.Unmarshal(b, &d) == nil {
			if docs, ok := d["docs"].([]any); ok {
				for _, doc := range docs {
					if m, ok := doc.(map[string]any); ok {
						delete(m, "editions")
					}
				}
			}
			b, _ = json.Marshal(d)
		}
	}
	w.Write(b)
}

// Count returns how many requests started with prefix ("ol ", "bnf ",
// "ol path /isbn/", ...).
func (rp *Replay) Count(prefix string) int {
	rp.mu.Lock()
	defer rp.mu.Unlock()
	n := 0
	for _, r := range rp.reqs {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

// Requests lists the requests seen, as index keys.
func (rp *Replay) Requests() []string {
	rp.mu.Lock()
	defer rp.mu.Unlock()
	return append([]string(nil), rp.reqs...)
}
