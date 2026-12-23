package web

import (
	"context"
	"sync"
	"testing"
	"time"
)

// A search the member abandons while it waits for its rate-limit slot never
// reaches the remote service, and does not use up a slot.
func TestCancelledWhileQueuedIsNeverSent(t *testing.T) {
	c, f := newTest(t, func(c *Config) { c.OLInterval = 400 * time.Millisecond; c.CacheDir = ""; c.DisableBnF = true })
	c.Search(context.Background(), Query{Q: "klara and the sun"}) // takes the slot
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	r := c.Search(ctx, Query{Q: "stale keystroke text"})
	cancel()
	if r.Errors["ol"] == "" || r.Sources["ol"].Status != "cancelled" {
		t.Errorf("abandoned search: %+v", r)
	}
	time.Sleep(450 * time.Millisecond) // the abandoned one's slot would have come here
	if n := len(f.times["ol"]); n != 1 {
		t.Errorf("requests sent = %d, want 1", n)
	}
	t0 := time.Now()
	c.Search(context.Background(), Query{Q: "the next query"})
	if d := time.Since(t0); d > 200*time.Millisecond {
		t.Errorf("next query waited %v: the abandoned search kept its slot", d)
	}
	if n := c.Sent()["ol"]; n != 2 {
		t.Errorf("Sent = %d, want 2", n)
	}
}

// A request already sent finishes in the background and fills the cache, so
// asking again a moment later costs nothing.
func TestSentRequestFinishesAndIsCached(t *testing.T) {
	c, f := newTest(t, func(c *Config) { c.CacheDir = ""; c.DisableBnF = true })
	f.slowBy = map[string]time.Duration{"ol": 150 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	c.Search(ctx, Query{Q: "klara and the sun"})
	cancel()
	time.Sleep(250 * time.Millisecond)
	r := c.Search(context.Background(), Query{Q: "Klara  and the SUN"}) // same text, other spelling
	if !r.Cached["ol"] || len(r.Books) == 0 || f.hits.Load() != 1 {
		t.Errorf("not served from memory: cached %v, books %d, hits %d", r.Cached, len(r.Books), f.hits.Load())
	}
}

// Two members (or a pause and a click) asking the same thing at the same time
// share one request.
func TestSameQuerySharesOneRequest(t *testing.T) {
	c, f := newTest(t, func(c *Config) { c.CacheDir = ""; c.DisableBnF = true })
	f.slowBy = map[string]time.Duration{"ol": 100 * time.Millisecond}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := c.Search(context.Background(), Query{Q: "klara and the sun"}); len(r.Books) == 0 {
				t.Errorf("no books: %+v", r.Errors)
			}
		}()
	}
	wg.Wait()
	if n := f.hits.Load(); n != 1 {
		t.Errorf("requests = %d, want 1", n)
	}
}

// When one source has answered with results, a slow source gets Grace more,
// then is reported late; its answer is cached for the next ask.
func TestGraceThenLate(t *testing.T) {
	c, f := newTest(t, func(c *Config) { c.CacheDir = ""; c.Grace = 100 * time.Millisecond; c.Timeout = 2 * time.Second })
	f.slowBy = map[string]time.Duration{"bnf": 400 * time.Millisecond}
	t0 := time.Now()
	r := c.Search(context.Background(), Query{Q: "klara and the sun"})
	d := time.Since(t0)
	if d > 300*time.Millisecond || len(r.Late) != 1 || r.Late[0] != "bnf" || r.Sources["bnf"].Status != "late" || r.Sources["ol"].Status != "ok" {
		t.Errorf("took %v, late %v, sources %+v", d, r.Late, r.Sources)
	}
	time.Sleep(450 * time.Millisecond)
	r = c.Search(context.Background(), Query{Q: "klara and the sun"})
	if !r.Cached["bnf"] || len(r.Late) != 0 {
		t.Errorf("late answer not cached: %+v %v", r.Cached, r.Late)
	}
}

// With no source answering with results, the deadline caps the wait.
func TestDeadline(t *testing.T) {
	c, f := newTest(t, func(c *Config) { c.CacheDir = ""; c.Deadline = 150 * time.Millisecond; c.Timeout = 2 * time.Second })
	f.slow = 500 * time.Millisecond
	t0 := time.Now()
	r := c.Search(context.Background(), Query{Q: "klara and the sun"})
	if d := time.Since(t0); d > 350*time.Millisecond || len(r.Late) != 2 {
		t.Errorf("took %v, late %v", d, r.Late)
	}
}

func TestSourcesParameter(t *testing.T) {
	c, f := newTest(t, nil)
	r := c.Search(context.Background(), Query{Q: "klara and the sun", Sources: []string{"bnf"}})
	if _, ok := r.Sources["ol"]; ok || len(f.times["ol"]) != 0 || len(f.times["bnf"]) != 1 {
		t.Errorf("sources %+v, calls %v", r.Sources, f.times)
	}
}

// Open Library may take two requests back to back (an ISBN lookup's search
// and edition), then one per interval.
func TestBurst(t *testing.T) {
	c, f := newTest(t, func(c *Config) {
		c.OLInterval = 300 * time.Millisecond
		c.OLBurst = 2
		c.CacheDir = ""
		c.DisableBnF = true
	})
	t0 := time.Now()
	for _, q := range []string{"a", "b", "c"} {
		c.Search(context.Background(), Query{Q: q})
	}
	ts := f.times["ol"]
	if len(ts) != 3 || ts[1].Sub(ts[0]) > 100*time.Millisecond || ts[2].Sub(t0) < 250*time.Millisecond {
		t.Errorf("times %v", ts)
	}
}

func TestEmptyAnswer(t *testing.T) {
	for _, c := range []struct {
		body string
		want bool
	}{
		{`{"numFound": 0, "start": 0, "docs": []}`, true},
		{`{"numFound":3,"docs":[{}]}`, false},
		{`{"kind":"books#volumes","totalItems":0}`, true},
		{`{"key":"/books/OL1M","title":"x"}`, false}, // an edition record
		{`<srw:numberOfRecords>0</srw:numberOfRecords>`, true},
		{`<srw:numberOfRecords>10</srw:numberOfRecords>`, false},
	} {
		if got := emptyAnswer([]byte(c.body)); got != c.want {
			t.Errorf("%s: %v", c.body, got)
		}
	}
}

func (f *fixtures) count(src string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.times[src])
}

// A source still queued for its rate-limit turn when the answer goes out
// (grace over) is still sent, and its answer fills the cache, so the
// client's re-fetch costs no remote request (VERIFY.md, problem 6).
func TestLateQueuedIsStillSent(t *testing.T) {
	c, f := newTest(t, func(c *Config) {
		c.CacheDir = ""
		c.Grace = 50 * time.Millisecond
		c.BnFInterval = 400 * time.Millisecond
	})
	c.Search(context.Background(), Query{Q: "la maison vide"}) // takes the BnF turn
	r := c.Search(context.Background(), Query{Q: "klara and the sun"})
	if len(r.Late) != 1 || r.Late[0] != "bnf" || len(r.Books) == 0 {
		t.Fatalf("late %v, books %d, sources %+v", r.Late, len(r.Books), r.Sources)
	}
	time.Sleep(600 * time.Millisecond) // its turn comes after the answer
	if n := f.count("bnf"); n != 2 {
		t.Errorf("BnF requests = %d, want 2: the late one was dropped", n)
	}
	r = c.Search(context.Background(), Query{Q: "klara and the sun"})
	if !r.Cached["bnf"] || !r.Cached["ol"] || len(r.Late) != 0 || f.count("bnf") != 2 {
		t.Errorf("re-fetch: cached %v, late %v, BnF requests %d", r.Cached, r.Late, f.count("bnf"))
	}
}

// A re-fetch made while the late request is still on its way joins it.
func TestRefetchJoinsLateRequest(t *testing.T) {
	c, f := newTest(t, func(c *Config) { c.CacheDir = ""; c.Grace = 50 * time.Millisecond })
	f.slowBy = map[string]time.Duration{"bnf": 500 * time.Millisecond}
	r := c.Search(context.Background(), Query{Q: "klara and the sun"})
	if len(r.Late) != 1 {
		t.Fatalf("late %v", r.Late)
	}
	time.Sleep(100 * time.Millisecond)
	c.Search(context.Background(), Query{Q: "klara and the sun"}) // still late: joins
	time.Sleep(500 * time.Millisecond)
	if n := f.count("bnf"); n != 1 {
		t.Errorf("BnF requests = %d, want 1", n)
	}
}

// The caller going away while the answer is awaited still drops requests
// queued for their turn, even with late jobs now kept alive.
func TestCallerGoneStillDropsQueued(t *testing.T) {
	c, f := newTest(t, func(c *Config) { c.CacheDir = ""; c.DisableOL = true; c.BnFInterval = 400 * time.Millisecond })
	c.Search(context.Background(), Query{Q: "la maison vide"}) // takes the BnF turn
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	r := c.Search(ctx, Query{Q: "stale keystroke text"})
	cancel()
	if r.Sources["bnf"].Status != "cancelled" {
		t.Errorf("status %+v", r.Sources)
	}
	time.Sleep(500 * time.Millisecond)
	if n := f.count("bnf"); n != 1 {
		t.Errorf("BnF requests = %d, want 1", n)
	}
}

// ISBN lookups wait longer than text searches (ISBNDeadline), and the BnF
// gets its own, longer request timeout.
func TestISBNDeadlineAndBnFTimeout(t *testing.T) {
	c, f := newTest(t, func(c *Config) {
		c.CacheDir = ""
		c.DisableOL = true
		c.Deadline, c.ISBNDeadline = 100*time.Millisecond, 600*time.Millisecond
		c.Timeout = 150 * time.Millisecond // BnFTimeout defaults to at least 8 s
	})
	f.slowBy = map[string]time.Duration{"bnf": 300 * time.Millisecond}
	r := c.ISBN(context.Background(), "9782707356741")
	if len(r.Late) != 0 || r.Sources["bnf"].Status != "ok" || len(r.Books) != 1 {
		t.Errorf("ISBN: late %v, sources %+v, books %d", r.Late, r.Sources, len(r.Books))
	}
	r = c.Search(context.Background(), Query{Q: "la maison vide"})
	if len(r.Late) != 1 {
		t.Errorf("text search: late %v, sources %+v", r.Late, r.Sources)
	}
}
