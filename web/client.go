// Package web looks books up online when the local file has no match:
// Open Library's live API, the BnF catalogue (SRU) and, only when the host
// configured a key, Google Books.
//
// Rules (research/web/10-fallback-apis.md, 08-10-review.md and, for when to
// call it, research/online/REPORT.md):
//   - server-side only, with a configurable contact User-Agent;
//   - never per keystroke: call it after a typing pause when the local
//     results are weak (Decide, the /search "web" hint), on an explicit
//     "search online", or on an ISBN that missed locally;
//   - 4 s timeout per request (8 s for the BnF); one answer within Deadline
//     (3 s; 6 s for an ISBN), or Grace (600 ms) after the first source with
//     results; a source still running then keeps going and fills the cache;
//     a per-source rate limit (on average 1 request/second; Open Library may
//     send 2 back to back);
//     memory and optional disk caches; identical requests in flight are
//     shared, and one nobody waits for any more is dropped before it is sent;
//   - Google Books results are returned as a separate list, in Google's
//     order, never merged with or re-ranked among other results, and only
//     cached for as long as Google's cache headers allow (Google APIs ToS).
package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultUserAgent is used when the host sets none. Open Library asks for an
// app name plus a contact (URL or email); hosts should set their own.
const DefaultUserAgent = "book-search/0.1 (no contact configured)"

// Config for the online lookups. Zero values get defaults.
type Config struct {
	UserAgent string        // contact User-Agent, e.g. "BookClub/1.0 (+https://club.example; admin@club.example)"
	Timeout   time.Duration // per request (default 4 s)
	// BnFTimeout: per BnF request (default 8 s). The BnF answers 5% of text
	// searches in 4-8 s; the member is answered at Deadline anyway, and the
	// late answer still fills the cache for the re-fetch.
	BnFTimeout time.Duration

	CacheDir      string        // "" disables the cache
	CacheTTL      time.Duration // Open Library and BnF answers (default 30 days)
	NegativeTTL   time.Duration // "not found" answers (default 1 day)
	CacheMaxBytes int64         // default 64 MB; oldest files are removed beyond it

	OLBase     string // default https://openlibrary.org
	BnFBase    string // default https://catalogue.bnf.fr/api/SRU
	GoogleBase string // default https://www.googleapis.com/books/v1
	GoogleKey  string // "" disables Google Books

	OLInterval     time.Duration // one request per interval on average (default 1 s)
	OLBurst        int           // requests that may go back to back (default 2: an ISBN lookup's search + edition)
	BnFInterval    time.Duration // default 1 s
	GoogleInterval time.Duration // default 1 s

	DisableOL  bool
	DisableBnF bool

	// Open Library's text search also returns the edition that best matches
	// the query; its title (and cover) is shown when it matches the typed
	// words better than the work's title: "Kafka on the Shore" rather than
	// the work's "海辺のカフカ". Same single request. OLWorkTitlesOnly turns
	// that off (the round-4 measurement ran both ways).
	OLWorkTitlesOnly bool

	// Deadline caps one Search call (default 3 s), ISBNDeadline one ISBN
	// call (default 6 s: the member scanned one book and has nothing else
	// to look at; the BnF takes 4-6 s for 1 ISBN in 12). Grace: once one
	// source has answered with results, wait at most this long for the
	// others (default 600 ms). A source still running when the answer goes
	// out keeps going in the background, even one still queued for its
	// rate-limit turn, and fills the cache: asking again a moment later
	// joins that request or reads its answer, without a new remote request.
	Deadline     time.Duration
	ISBNDeadline time.Duration
	Grace        time.Duration

	MemEntries int // in-memory cache size in answers (default 2000), always on

	HTTP *http.Client // optional; tests and the recorder inject one
}

// Defaults for Config.Deadline and Config.Grace (research/online/REPORT.md).
const (
	DefaultDeadline     = 3 * time.Second
	DefaultISBNDeadline = 6 * time.Second
	DefaultGrace        = 600 * time.Millisecond
)

// Client does the online lookups. Safe for concurrent use.
type Client struct {
	cfg   Config
	hc    *http.Client
	ol    *source
	bnf   *source
	gb    *source
	cache *diskCache
	mem   *memCache

	mu      sync.Mutex
	flights map[string]*flight
	sent    map[string]int // requests actually sent, per source (for /health and tests)
}

// source is one remote service with its own rate limit: a token bucket that
// refills one request per interval and holds at most burst requests.
type source struct {
	name     string
	interval time.Duration
	timeout  time.Duration // per request, and for the rate-limit wait
	burst    float64
	mu       sync.Mutex
	tokens   float64
	last     time.Time
}

func newSource(name string, interval, timeout time.Duration, burst int) *source {
	if burst < 1 {
		burst = 1
	}
	return &source{name: name, interval: interval, timeout: timeout, burst: float64(burst), tokens: float64(burst), last: time.Now()}
}

func (s *source) refill(now time.Time) {
	s.tokens += float64(now.Sub(s.last)) / float64(s.interval)
	if s.tokens > s.burst {
		s.tokens = s.burst
	}
	s.last = now
}

// wait blocks until the source may be called (or ctx ends). Nothing is
// reserved while waiting: a caller that gives up (a stale keystroke, a
// timeout) does not use up a request, so a cancelled search never delays the
// next one. Waiters are not served in strict order.
func (s *source) wait(ctx context.Context) error {
	for {
		s.mu.Lock()
		now := time.Now()
		s.refill(now)
		if s.tokens >= 1 {
			s.tokens--
			s.mu.Unlock()
			return nil
		}
		d := time.Duration((1 - s.tokens) * float64(s.interval))
		s.mu.Unlock()
		t := time.NewTimer(d)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		}
	}
}

// New makes a client.
func New(cfg Config) *Client {
	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 4 * time.Second
	}
	if cfg.BnFTimeout <= 0 {
		cfg.BnFTimeout = max(cfg.Timeout, 8*time.Second)
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = 30 * 24 * time.Hour
	}
	if cfg.NegativeTTL <= 0 {
		cfg.NegativeTTL = 24 * time.Hour
	}
	if cfg.CacheMaxBytes <= 0 {
		cfg.CacheMaxBytes = 64 << 20
	}
	if cfg.MemEntries <= 0 {
		cfg.MemEntries = 2000
	}
	def := func(s *string, v string) {
		if *s == "" {
			*s = v
		}
		*s = strings.TrimRight(*s, "/")
	}
	def(&cfg.OLBase, "https://openlibrary.org")
	def(&cfg.BnFBase, "https://catalogue.bnf.fr/api/SRU")
	def(&cfg.GoogleBase, "https://www.googleapis.com/books/v1")
	defI := func(d *time.Duration) {
		if *d <= 0 {
			*d = time.Second
		}
	}
	defI(&cfg.OLInterval)
	if cfg.OLBurst <= 0 {
		cfg.OLBurst = 2
	}
	defI(&cfg.BnFInterval)
	defI(&cfg.GoogleInterval)
	if cfg.Deadline <= 0 {
		cfg.Deadline = DefaultDeadline
	}
	if cfg.ISBNDeadline <= 0 {
		cfg.ISBNDeadline = max(cfg.Deadline, DefaultISBNDeadline)
	}
	if cfg.Grace <= 0 {
		cfg.Grace = DefaultGrace
	}
	hc := cfg.HTTP
	if hc == nil {
		hc = &http.Client{
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("too many redirects")
				}
				return nil
			},
		}
	}
	c := &Client{cfg: cfg, hc: hc,
		ol:      newSource("ol", cfg.OLInterval, cfg.Timeout, cfg.OLBurst),
		bnf:     newSource("bnf", cfg.BnFInterval, cfg.BnFTimeout, 1),
		gb:      newSource("google", cfg.GoogleInterval, cfg.Timeout, 1),
		mem:     newMemCache(cfg.MemEntries),
		flights: map[string]*flight{},
		sent:    map[string]int{},
	}
	if cfg.CacheDir != "" {
		c.cache = &diskCache{dir: cfg.CacheDir, max: cfg.CacheMaxBytes}
	}
	return c
}

// Sent returns how many requests were actually sent to each source.
func (c *Client) Sent() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]int, len(c.sent))
	for k, v := range c.sent {
		out[k] = v
	}
	return out
}

// GoogleEnabled reports whether a Google Books key is configured.
func (c *Client) GoogleEnabled() bool { return c.cfg.GoogleKey != "" }

// Sources lists the enabled sources.
func (c *Client) Sources() []string {
	var s []string
	if !c.cfg.DisableOL {
		s = append(s, "ol")
	}
	if !c.cfg.DisableBnF {
		s = append(s, "bnf")
	}
	if c.GoogleEnabled() {
		s = append(s, "google")
	}
	return s
}

// errStatus is a non-200 HTTP answer.
type errStatus struct {
	code int
	body string
}

func (e *errStatus) Error() string { return fmt.Sprintf("HTTP %d: %s", e.code, e.body) }

func isNotFound(err error) bool {
	var es *errStatus
	return errors.As(err, &es) && es.code == http.StatusNotFound
}

// flight is one fetch shared by every caller asking for the same URL at the
// same time (two members, or a pause and a click on "Search online").
type flight struct {
	done    chan struct{}
	body    []byte
	err     error
	waiters int
	sent    bool               // the request has left: it finishes and fills the cache
	cancel  context.CancelFunc // gives up the rate-limit wait
}

// get fetches url from src, through the caches. cacheKey must not contain
// secrets (the Google key is stripped by the caller). ttl < 0 means: use the
// response's Cache-Control max-age (Google), never longer than CacheTTL.
//
// Cancellation: when every caller waiting for a fetch has gone (the member
// typed on, the client aborted /web), a fetch still waiting for its
// rate-limit slot is dropped and never reaches the remote service. A request
// already sent is left to finish (bounded by the source's timeout) and its
// answer cached. (A source that is merely late when the answer goes out is
// not a caller gone: gather keeps waiting for it in the background.)
func (c *Client) get(ctx context.Context, src *source, url, cacheKey, accept string, ttl time.Duration) ([]byte, bool, error) {
	if body, status, ok := c.cacheGet(src.name, cacheKey); ok {
		if status == http.StatusNotFound {
			return nil, true, &errStatus{code: status, body: "cached not found"}
		}
		return body, true, nil
	}
	key := src.name + "\x00" + cacheKey
	c.mu.Lock()
	f := c.flights[key]
	if f == nil {
		wctx, cancel := context.WithTimeout(context.Background(), src.timeout)
		f = &flight{done: make(chan struct{}), cancel: cancel}
		c.flights[key] = f
		go c.fetch(wctx, f, key, src, url, cacheKey, accept, ttl)
	}
	f.waiters++
	c.mu.Unlock()
	select {
	case <-f.done:
		c.leave(f)
		return f.body, false, f.err
	case <-ctx.Done():
		c.leave(f)
		return nil, false, fmt.Errorf("%s: %w", src.name, ctx.Err())
	}
}

func (c *Client) leave(f *flight) {
	c.mu.Lock()
	f.waiters--
	if f.waiters == 0 && !f.sent {
		f.cancel()
	}
	c.mu.Unlock()
}

func (c *Client) fetch(wctx context.Context, f *flight, key string, src *source, url, cacheKey, accept string, ttl time.Duration) {
	defer func() {
		c.mu.Lock()
		delete(c.flights, key)
		c.mu.Unlock()
		f.cancel()
		close(f.done)
	}()
	if err := src.wait(wctx); err != nil {
		f.err = fmt.Errorf("%s: rate limit wait: %w", src.name, err)
		return
	}
	c.mu.Lock()
	if f.waiters == 0 { // everyone left while the slot came free
		c.mu.Unlock()
		f.err = fmt.Errorf("%s: %w", src.name, context.Canceled)
		src.giveBack()
		return
	}
	f.sent = true
	c.sent[src.name]++
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), src.timeout)
	defer cancel()
	f.body, f.err = c.do(ctx, src, url, cacheKey, accept, ttl)
}

// giveBack returns a request taken by a fetch nobody wants any more.
func (s *source) giveBack() {
	s.mu.Lock()
	s.tokens++
	if s.tokens > s.burst {
		s.tokens = s.burst
	}
	s.mu.Unlock()
}

func (c *Client) cacheGet(src, key string) ([]byte, int, bool) {
	if body, status, ok := c.mem.get(src, key); ok {
		return body, status, true
	}
	if c.cache != nil {
		if body, status, ok := c.cache.get(src, key); ok {
			c.mem.put(src, key, status, body, time.Hour)
			return body, status, true
		}
	}
	return nil, 0, false
}

func (c *Client) cachePut(src, key string, status int, body []byte, ttl time.Duration) {
	c.mem.put(src, key, status, body, ttl)
	if c.cache != nil {
		c.cache.put(src, key, status, body, ttl)
	}
}

// do sends one request and caches the answer.
func (c *Client) do(ctx context.Context, src *source, url, cacheKey, accept string, ttl time.Duration) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", src.name, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", src.name, err)
	}
	if ttl < 0 {
		ttl = maxAge(resp.Header.Get("Cache-Control"))
		if ttl > c.cfg.CacheTTL {
			ttl = c.cfg.CacheTTL
		}
	}
	switch resp.StatusCode {
	case http.StatusOK:
		if ttl > 0 {
			if emptyAnswer(body) {
				// "Nothing found" is kept no longer than a 404: the book the
				// member looked for may be catalogued tomorrow.
				ttl = min(ttl, c.cfg.NegativeTTL)
			}
			c.cachePut(src.name, cacheKey, http.StatusOK, body, ttl)
		}
		return body, nil
	case http.StatusNotFound:
		if ttl > 0 {
			c.cachePut(src.name, cacheKey, http.StatusNotFound, nil, min(ttl, c.cfg.NegativeTTL))
		}
	}
	snip := string(body)
	if len(snip) > 200 {
		snip = snip[:200]
	}
	return nil, &errStatus{code: resp.StatusCode, body: snip}
}

// emptyAnswer reports a search answer with no records: Open Library's
// "numFound": 0, the BnF's <srw:numberOfRecords>0<, Google's "totalItems": 0.
func emptyAnswer(body []byte) bool {
	if len(body) > 0 && body[0] == '{' {
		var n struct {
			NumFound   *int `json:"numFound"`
			TotalItems *int `json:"totalItems"`
		}
		if json.Unmarshal(body, &n) != nil {
			return false
		}
		return (n.NumFound != nil && *n.NumFound == 0) || (n.TotalItems != nil && *n.TotalItems == 0)
	}
	return bytes.Contains(body, []byte("numberOfRecords>0<"))
}

func maxAge(cc string) time.Duration {
	for _, p := range strings.Split(cc, ",") {
		p = strings.TrimSpace(strings.ToLower(p))
		if p == "no-store" || p == "no-cache" {
			return 0
		}
		if v, ok := strings.CutPrefix(p, "max-age="); ok {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				return time.Duration(n) * time.Second
			}
		}
	}
	return 0
}

// ---- in-memory cache ---------------------------------------------------------

// memCache keeps recent answers in memory (always on, even without a disk
// cache), so a repeated pause or a second member asking the same thing costs
// nothing. When full, the entry closest to expiry is dropped.
type memCache struct {
	mu  sync.Mutex
	max int
	m   map[string]cacheEntry
}

func newMemCache(n int) *memCache { return &memCache{max: n, m: map[string]cacheEntry{}} }

func (m *memCache) get(src, key string) ([]byte, int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.m[src+"\x00"+key]
	if !ok || time.Now().After(e.Expires) {
		return nil, 0, false
	}
	return e.Body, e.Status, true
}

func (m *memCache) put(src, key string, status int, body []byte, ttl time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.m) >= m.max {
		now := time.Now()
		var victim string
		var at time.Time
		for k, e := range m.m {
			if now.After(e.Expires) {
				delete(m.m, k)
				continue
			}
			if victim == "" || e.Expires.Before(at) {
				victim, at = k, e.Expires
			}
		}
		if len(m.m) >= m.max && victim != "" {
			delete(m.m, victim)
		}
	}
	m.m[src+"\x00"+key] = cacheEntry{Expires: time.Now().Add(ttl), Status: status, Body: body}
}

// ---- on-disk cache ----------------------------------------------------------

type diskCache struct {
	dir    string
	max    int64
	mu     sync.Mutex
	writes int
}

type cacheEntry struct {
	Expires time.Time `json:"expires"`
	Status  int       `json:"status"`
	Body    []byte    `json:"body"`
}

func (d *diskCache) path(src, key string) string {
	h := sha256.Sum256([]byte(src + "\x00" + key))
	return filepath.Join(d.dir, src, hex.EncodeToString(h[:16])+".json")
}

func (d *diskCache) get(src, key string) ([]byte, int, bool) {
	b, err := os.ReadFile(d.path(src, key))
	if err != nil {
		return nil, 0, false
	}
	var e cacheEntry
	if json.Unmarshal(b, &e) != nil || time.Now().After(e.Expires) {
		return nil, 0, false
	}
	return e.Body, e.Status, true
}

func (d *diskCache) put(src, key string, status int, body []byte, ttl time.Duration) {
	p := d.path(src, key)
	os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.Marshal(cacheEntry{Expires: time.Now().Add(ttl), Status: status, Body: body})
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, p)
	}
	d.mu.Lock()
	d.writes++
	trim := d.writes%50 == 1
	d.mu.Unlock()
	if trim {
		d.trim()
	}
}

// trim removes the oldest files while the cache is over its size cap.
func (d *diskCache) trim() {
	type fi struct {
		path string
		size int64
		mod  time.Time
	}
	var files []fi
	var total int64
	filepath.WalkDir(d.dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(p, ".json") {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return nil
		}
		files = append(files, fi{p, info.Size(), info.ModTime()})
		total += info.Size()
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	for _, f := range files {
		if total <= d.max {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}
