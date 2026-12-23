package web

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Aiteta/book-search/search"
)

// Book is one online result, with the fields the app needs normalised.
// Fields a source lacks are empty and listed in Missing.
type Book struct {
	Source       string   `json:"source"`            // "ol", "bnf" or "google": where the row comes from
	Sources      []string `json:"sources,omitempty"` // when another source's data was merged in ("ol", "bnf")
	Key          string   `json:"key,omitempty"`     // OL work key, BnF ark, or Google volume id
	EditionKey   string   `json:"edition_key,omitempty"`
	Link         string   `json:"link,omitempty"` // the record's page at its source
	Title        string   `json:"title"`
	Subtitle     string   `json:"subtitle,omitempty"`
	WorkTitle    string   `json:"work_title,omitempty"` // Open Library's work title when an edition's title is shown instead
	Authors      []string `json:"authors"`
	Year         int      `json:"year,omitempty"`
	YearKind     string   `json:"year_kind,omitempty"` // "first" (first published) or "edition"
	CoverID      int64    `json:"cover_id,omitempty"`
	CoverURL     string   `json:"cover_url,omitempty"`
	Pages        int      `json:"pages,omitempty"`
	PagesSource  string   `json:"pages_source,omitempty"` // "ol-median", "ol-edition", "bnf", "google"
	ISBNs        []string `json:"isbns,omitempty"`        // ISBN-13 only, at most 20 shown
	Languages    []string `json:"languages,omitempty"`
	Publisher    string   `json:"publisher,omitempty"`
	EditionCount int      `json:"edition_count,omitempty"`
	Categories   []string `json:"categories,omitempty"` // Google only, as given
	Also         []string `json:"also,omitempty"`       // duplicate records merged into this row
	LocalKey     string   `json:"local_key,omitempty"`  // set by the server: the same book is in the local file (not among the rows shown, or see Fixes)
	Fixes        []string `json:"fixes,omitempty"`      // set by the server: the row is the local work LocalKey, shown because it fixes these of its fields ("authors")
	Missing      []string `json:"missing"`              // of "authors", "year", "cover", "pages", "isbn"
	Match        float64  `json:"match,omitempty"`      // share of the query's words found in title + authors (text searches)

	allISBNs []string
	creators []string // every name the source gave (BnF translators too), for Match
}

// GoogleList is Google Books' answer, kept apart: Google's terms forbid
// mixing its results with others, reordering them or storing them
// permanently, and require a "powered by Google" mark and a link per result.
type GoogleList struct {
	Attribution string `json:"attribution"`
	Notice      string `json:"notice"`
	Books       []Book `json:"books"`
}

// SourceStatus says what one source did for this lookup.
type SourceStatus struct {
	Status string  `json:"status"` // "ok" (results), "none" (no results), "error", "late" (still running at return), "cancelled"
	Books  int     `json:"books"`  // rows before merging and filtering
	MS     float64 `json:"ms"`     // time until this source answered (0 when late)
	Cached bool    `json:"cached,omitempty"`
	Error  string  `json:"error,omitempty"`
}

// Results of an online lookup.
type Results struct {
	Query   string                  `json:"query"`
	Kind    string                  `json:"kind"`  // "text" or "isbn"
	Books   []Book                  `json:"books"` // Open Library rows first, then BnF-only rows; merged by ISBN and title+author
	Google  *GoogleList             `json:"google,omitempty"`
	Sources map[string]SourceStatus `json:"sources"`
	Late    []string                `json:"late,omitempty"`   // sources still running when the answer was sent (cached for next time)
	Errors  map[string]string       `json:"errors,omitempty"` // per source
	Cached  map[string]bool         `json:"cached,omitempty"` // per source: answered from the cache
	// Set by the server: online rows dropped because the member already sees
	// the same book in the local results (same OL key, ISBN or title+author).
	DroppedLocal int     `json:"dropped_local,omitempty"`
	Filtered     int     `json:"filtered,omitempty"` // rows dropped as poor matches for the query
	TookMS       float64 `json:"took_ms"`
}

// Query for an online search. Title and Author, when given, are used as
// fielded queries; otherwise Q is free text.
type Query struct {
	Q, Title, Author string
	Lang             string // "en" or "fr": a hint (Open Library) or a restriction (Google)
	Limit            int    // per source, default 10
	// Sources restricts the lookup ("ol", "bnf", "google"); empty = all enabled.
	Sources []string
}

func (q Query) text() string {
	if q.Q != "" {
		return q.Q
	}
	return strings.TrimSpace(q.Title + " " + q.Author)
}

func (q Query) wants(src string) bool {
	if len(q.Sources) == 0 {
		return true
	}
	for _, s := range q.Sources {
		if s == src {
			return true
		}
	}
	return false
}

// normQ: the cache key and the remote query use one spelling of the text
// (lower case, single spaces), so "Klara and the Sun " and "klara and the
// sun" share one cached answer. Accents are kept: both services fold them.
func normQ(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

type job struct {
	name string
	run  func(ctx context.Context) ([]Book, bool, error)
}

type jobResult struct {
	name  string
	books []Book
	hit   bool
	err   error
	ms    float64
}

// gather runs the jobs in parallel and returns when all have answered, when
// deadline passes, or Grace after the first answer with results, whichever
// comes first. Jobs still running are reported late and keep running in the
// background (on their own context, bounded by each source's timeout): a
// request still queued for its rate-limit turn is still sent, and its answer
// fills the cache for the client's re-fetch. Only the caller going away
// while gather waits (the member typed on) stops them; a request then still
// queued is never sent.
func (c *Client) gather(parent context.Context, res *Results, jobs []job, deadline time.Duration) map[string][]Book {
	jctx, jcancel := context.WithTimeout(context.WithoutCancel(parent), deadline+lateBackstop)
	wait, cancel := context.WithTimeout(parent, deadline)
	defer cancel()
	t0 := time.Now()
	ch := make(chan jobResult, len(jobs))
	for _, j := range jobs {
		go func(j job) {
			bs, hit, err := j.run(jctx)
			ch <- jobResult{j.name, bs, hit, err, ms(time.Since(t0))}
		}(j)
	}
	out := map[string][]Book{}
	res.Sources = map[string]SourceStatus{}
	pending := map[string]bool{}
	for _, j := range jobs {
		pending[j.name] = true
	}
	// background: the answer goes out; the jobs still running finish alone.
	background := func() {
		n := len(pending)
		go func() {
			for i := 0; i < n; i++ {
				<-ch
			}
			jcancel()
		}()
	}
	var grace <-chan time.Time
	for len(pending) > 0 {
		select {
		case r := <-ch:
			delete(pending, r.name)
			st := SourceStatus{Status: "none", Books: len(r.books), MS: r.ms, Cached: r.hit}
			if r.hit {
				if res.Cached == nil {
					res.Cached = map[string]bool{}
				}
				res.Cached[r.name] = true
			}
			if r.err != nil {
				st.Status, st.Error = "error", r.err.Error()
				if res.Errors == nil {
					res.Errors = map[string]string{}
				}
				res.Errors[r.name] = r.err.Error()
			} else if len(r.books) > 0 {
				st.Status = "ok"
				if grace == nil && r.name != "google" {
					grace = time.After(c.cfg.Grace)
				}
			}
			res.Sources[r.name] = st
			out[r.name] = r.books
		case <-grace:
			background()
			return c.late(res, pending, out, nil)
		case <-wait.Done():
			if err := parent.Err(); err != nil {
				jcancel() // the caller left: drop what is still queued
				return c.late(res, pending, out, err)
			}
			background()
			return c.late(res, pending, out, nil)
		}
	}
	jcancel()
	return out
}

// lateBackstop bounds a late job after the deadline. Each request is already
// bounded by its source's timeout; an ISBN lookup may make two in a row.
const lateBackstop = 20 * time.Second

// late records the sources still running: "late" when the deadline or the
// grace period ended the wait, "cancelled" when the caller went away.
func (c *Client) late(res *Results, pending map[string]bool, out map[string][]Book, cancelled error) map[string][]Book {
	for name := range pending {
		if cancelled != nil {
			res.Sources[name] = SourceStatus{Status: "cancelled", Error: cancelled.Error()}
			if res.Errors == nil {
				res.Errors = map[string]string{}
			}
			res.Errors[name] = cancelled.Error()
			continue
		}
		res.Late = append(res.Late, name)
		res.Sources[name] = SourceStatus{Status: "late"}
	}
	sort.Strings(res.Late)
	return out
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// Search runs every enabled source in parallel. Call it after a typing pause
// on a weak local result (see Decide) or on "Search online", never per
// keystroke. Cancelling ctx (the member typed on) drops requests still
// waiting for their rate-limit slot.
func (c *Client) Search(ctx context.Context, q Query) *Results {
	t0 := time.Now()
	if q.Limit <= 0 || q.Limit > 20 {
		q.Limit = 10
	}
	q.Q, q.Title, q.Author = normQ(q.Q), normQ(q.Title), normQ(q.Author)
	res := &Results{Query: q.text(), Kind: "text", Books: []Book{}}
	var jobs []job
	if !c.cfg.DisableOL && q.wants("ol") {
		jobs = append(jobs, job{"ol", func(ctx context.Context) ([]Book, bool, error) { return c.olSearch(ctx, q) }})
	}
	if !c.cfg.DisableBnF && q.wants("bnf") {
		jobs = append(jobs, job{"bnf", func(ctx context.Context) ([]Book, bool, error) { return c.bnfSearch(ctx, q, "") }})
	}
	if c.GoogleEnabled() && q.wants("google") {
		jobs = append(jobs, job{"google", func(ctx context.Context) ([]Book, bool, error) { return c.googleSearch(ctx, q, "") }})
	}
	got := c.gather(ctx, res, jobs, c.cfg.Deadline)
	if bs, ok := got["google"]; ok || c.GoogleEnabled() && q.wants("google") {
		res.Google = googleList(bs)
	}
	qt := search.Tokens(res.Query)
	var ol, bnf []Book
	ol, res.Filtered = relevant(got["ol"], qt)
	var nf int
	bnf, nf = relevant(got["bnf"], qt)
	res.Filtered += nf
	res.Books = finish(merge(ol, bnf))
	if res.Google != nil {
		res.Google.Books = finish(res.Google.Books)
	}
	res.TookMS = ms(time.Since(t0))
	return res
}

// ISBN looks one ISBN up online (after a local miss): Open Library's search
// index by ISBN (one request; the edition record only when pages are still
// missing) and the BnF, in parallel.
func (c *Client) ISBN(ctx context.Context, isbn string) *Results {
	t0 := time.Now()
	res := &Results{Query: isbn, Kind: "isbn", Books: []Book{}, Sources: map[string]SourceStatus{}}
	n, ok := search.NormalizeISBN(isbn)
	if !ok {
		res.Errors = map[string]string{"isbn": search.ErrBadISBN.Error()}
		return res
	}
	res.Query = n
	var jobs []job
	if !c.cfg.DisableOL {
		jobs = append(jobs, job{"ol", func(ctx context.Context) ([]Book, bool, error) {
			b, hit, err := c.olISBN(ctx, n)
			if b == nil {
				return nil, hit, err
			}
			return []Book{*b}, hit, err
		}})
	}
	if !c.cfg.DisableBnF {
		jobs = append(jobs, job{"bnf", func(ctx context.Context) ([]Book, bool, error) { return c.bnfSearch(ctx, Query{Limit: 3}, n) }})
	}
	if c.GoogleEnabled() {
		jobs = append(jobs, job{"google", func(ctx context.Context) ([]Book, bool, error) { return c.googleSearch(ctx, Query{Limit: 3}, n) }})
	}
	got := c.gather(ctx, res, jobs, c.cfg.ISBNDeadline)
	if c.GoogleEnabled() {
		res.Google = googleList(got["google"])
		res.Google.Books = finish(res.Google.Books)
	}
	// Keep only BnF records that carry this ISBN (bib.isbn also matches
	// other editions' notes).
	var bnf []Book
	for _, b := range got["bnf"] {
		for _, s := range b.allISBNs {
			if s == n {
				bnf = append(bnf, b)
				break
			}
		}
	}
	res.Books = finish(merge(got["ol"], bnf))
	res.TookMS = ms(time.Since(t0))
	return res
}

func googleList(bs []Book) *GoogleList {
	if bs == nil {
		bs = []Book{}
	}
	return &GoogleList{
		Attribution: "Powered by Google",
		Notice:      "Google Books results: shown as returned, not mixed with other results, not stored permanently; each links to its Google Books page.",
		Books:       bs,
	}
}

// finish fills Missing and makes nil lists empty.
func finish(bs []Book) []Book {
	if bs == nil {
		return []Book{}
	}
	for i := range bs {
		b := &bs[i]
		if b.Authors == nil {
			b.Authors = []string{}
		}
		b.Missing = []string{}
		if len(b.Authors) == 0 {
			b.Missing = append(b.Missing, "authors")
		}
		if b.Year == 0 {
			b.Missing = append(b.Missing, "year")
		}
		if b.CoverURL == "" {
			b.Missing = append(b.Missing, "cover")
		}
		if b.Pages == 0 {
			b.Missing = append(b.Missing, "pages")
		}
		if len(b.ISBNs) == 0 {
			b.Missing = append(b.Missing, "isbn")
		}
	}
	return bs
}

func isbn13s(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if n, ok := search.NormalizeISBN(s); ok && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func shown(all []string) []string {
	if len(all) > 20 {
		return all[:20]
	}
	return all
}

// ---- Open Library -----------------------------------------------------------

const olFields = "key,title,subtitle,author_name,first_publish_year,cover_i,cover_edition_key,number_of_pages_median,language,edition_count,isbn"

// olISBNFields adds the matching edition (Open Library's search index
// returns the editions that matched the query under "editions").
const olISBNFields = olFields + ",editions,editions.key,editions.title,editions.subtitle,editions.cover_i,editions.publish_date,editions.publisher,editions.language,editions.isbn"

// olTextEditionFields: the best-matching edition's title and cover for a
// text search (unless Config.OLWorkTitlesOnly).
const olTextEditionFields = olFields + ",editions,editions.key,editions.title,editions.subtitle,editions.cover_i,editions.language"

type olDoc struct {
	Key          string   `json:"key"`
	Title        string   `json:"title"`
	Subtitle     string   `json:"subtitle"`
	AuthorName   []string `json:"author_name"`
	FirstYear    int      `json:"first_publish_year"`
	CoverI       int64    `json:"cover_i"`
	CoverEdition string   `json:"cover_edition_key"`
	PagesMedian  int      `json:"number_of_pages_median"`
	Language     []string `json:"language"`
	EditionCount int      `json:"edition_count"`
	ISBN         []string `json:"isbn"`
	Editions     struct {
		Docs []struct {
			Key         string   `json:"key"`
			Title       string   `json:"title"`
			Subtitle    string   `json:"subtitle"`
			CoverI      int64    `json:"cover_i"`
			PublishDate []string `json:"publish_date"`
			Publisher   []string `json:"publisher"`
			Language    []string `json:"language"`
			ISBN        []string `json:"isbn"`
		} `json:"docs"`
	} `json:"editions"`
}

func (d olDoc) book(base string) Book {
	b := Book{Source: "ol", Key: d.Key, Link: base + d.Key, Title: d.Title, Subtitle: d.Subtitle, Authors: d.AuthorName,
		Year: d.FirstYear, CoverID: d.CoverI, Pages: d.PagesMedian, Languages: d.Language, EditionCount: d.EditionCount}
	if b.Year > 0 {
		b.YearKind = "first"
	}
	if b.Pages > 0 {
		b.PagesSource = "ol-median"
	}
	if b.CoverID > 0 {
		b.CoverURL = search.CoverURL(b.CoverID, "M")
	}
	b.allISBNs = isbn13s(d.ISBN)
	b.ISBNs = shown(b.allISBNs)
	return b
}

func (c *Client) olSearchURL(v url.Values, fields string) string {
	v.Set("fields", fields)
	return c.cfg.OLBase + "/search.json?" + v.Encode()
}

func (c *Client) olSearch(ctx context.Context, q Query) ([]Book, bool, error) {
	v := url.Values{}
	if q.Title != "" || q.Author != "" {
		if q.Title != "" {
			v.Set("title", q.Title)
		}
		if q.Author != "" {
			v.Set("author", q.Author)
		}
		if q.Q != "" {
			v.Set("q", q.Q)
		}
	} else {
		v.Set("q", q.Q)
	}
	if l := iso1(q.Lang); l != "" {
		v.Set("lang", l)
	}
	v.Set("limit", strconv.Itoa(q.Limit))
	fields := olFields
	if !c.cfg.OLWorkTitlesOnly {
		fields = olTextEditionFields
	}
	u := c.olSearchURL(v, fields)
	body, hit, err := c.get(ctx, c.ol, u, u, "application/json", c.cfg.CacheTTL)
	if err != nil {
		return nil, hit, err
	}
	var r struct {
		Docs []olDoc `json:"docs"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, hit, err
	}
	qt := search.Tokens(q.text())
	out := make([]Book, 0, len(r.Docs))
	for _, d := range r.Docs {
		b := d.book(c.cfg.OLBase)
		if len(d.Editions.Docs) > 0 && len(qt) > 0 {
			e := d.Editions.Docs[0]
			eb := Book{Title: e.Title, Subtitle: e.Subtitle, Authors: b.Authors}
			if e.Title != "" && matchShare(qt, eb) > matchShare(qt, b) {
				b.WorkTitle = b.Title
				b.Title, b.Subtitle, b.EditionKey = e.Title, e.Subtitle, e.Key
				if e.CoverI > 0 {
					b.CoverID, b.CoverURL = e.CoverI, search.CoverURL(e.CoverI, "M")
				}
			}
		}
		out = append(out, b)
	}
	return out, hit, nil
}

type olEdition struct {
	Key           string   `json:"key"`
	Title         string   `json:"title"`
	Subtitle      string   `json:"subtitle"`
	NumberOfPages int      `json:"number_of_pages"`
	Pagination    string   `json:"pagination"`
	Covers        []int64  `json:"covers"`
	PublishDate   string   `json:"publish_date"`
	Publishers    []string `json:"publishers"`
	ISBN13        []string `json:"isbn_13"`
	ISBN10        []string `json:"isbn_10"`
	Works         []struct {
		Key string `json:"key"`
	} `json:"works"`
	Languages []struct {
		Key string `json:"key"`
	} `json:"languages"`
}

// olISBN: one request to the search index by ISBN, which gives the work
// (authors' names, first year, median pages) and the matching edition (its
// cover, date, publisher). The edition record (/isbn/{isbn}.json) is asked
// only when that found nothing or no page count: it has the edition's own
// pages, and it exists for editions the search index has not caught up with.
func (c *Client) olISBN(ctx context.Context, isbn string) (*Book, bool, error) {
	su := c.olSearchURL(url.Values{"q": {"isbn:" + isbn}, "limit": {"1"}}, olISBNFields)
	sbody, hit, serr := c.get(ctx, c.ol, su, su, "application/json", c.cfg.CacheTTL)
	var doc *olDoc
	if serr == nil {
		var r struct {
			Docs []olDoc `json:"docs"`
		}
		if json.Unmarshal(sbody, &r) == nil && len(r.Docs) > 0 {
			doc = &r.Docs[0]
		}
	} else if !isNotFound(serr) && ctx.Err() != nil {
		return nil, hit, serr
	}
	var b Book
	if doc != nil {
		b = doc.book(c.cfg.OLBase)
		if len(doc.Editions.Docs) > 0 {
			e := doc.Editions.Docs[0]
			b.EditionKey = e.Key
			if e.CoverI > 0 {
				b.CoverID, b.CoverURL = e.CoverI, search.CoverURL(e.CoverI, "M")
			}
			if len(e.Publisher) > 0 {
				b.Publisher = e.Publisher[0]
			}
			if len(e.Language) > 0 {
				b.Languages = e.Language
			}
		}
		b.allISBNs = isbn13s(append([]string{isbn}, b.allISBNs...))
		b.ISBNs = shown(b.allISBNs)
		if b.Pages > 0 {
			return &b, hit, nil
		}
	}
	// Edition record: pages, or the whole book when the index lacks it. The
	// edition key from the index saves /isbn/'s redirect.
	u := c.cfg.OLBase + "/isbn/" + isbn + ".json"
	if b.EditionKey != "" && strings.HasPrefix(b.EditionKey, "/books/") {
		u = c.cfg.OLBase + b.EditionKey + ".json"
	}
	body, hit2, err := c.get(ctx, c.ol, u, u, "application/json", c.cfg.CacheTTL)
	hit = hit && hit2
	var ed *olEdition
	switch {
	case err == nil:
		ed = &olEdition{}
		if json.Unmarshal(body, ed) != nil {
			ed = nil
		}
	case isNotFound(err):
	default:
		if doc != nil {
			return &b, hit, nil // keep what the index gave
		}
		if serr != nil {
			return nil, hit, serr
		}
		return nil, hit, err
	}
	if doc == nil && ed == nil {
		return nil, hit, nil
	}
	if doc == nil {
		b = Book{Source: "ol", Authors: []string{}}
	}
	if ed != nil {
		if len(ed.Works) > 0 && b.Key == "" {
			b.Key, b.Link = ed.Works[0].Key, c.cfg.OLBase+ed.Works[0].Key
		}
		if b.EditionKey == "" {
			b.EditionKey = ed.Key
		}
		if b.Title == "" {
			b.Title, b.Subtitle = ed.Title, ed.Subtitle
		}
		if p := ed.NumberOfPages; p > 0 {
			b.Pages, b.PagesSource = p, "ol-edition"
		} else if p := search.ParsePages(ed.Pagination); p > 0 {
			b.Pages, b.PagesSource = p, "ol-edition"
		}
		if len(ed.Covers) > 0 && ed.Covers[0] > 0 && b.CoverURL == "" {
			b.CoverID, b.CoverURL = ed.Covers[0], search.CoverURL(ed.Covers[0], "M")
		}
		if b.Year == 0 {
			if y := year(ed.PublishDate); y > 0 {
				b.Year, b.YearKind = y, "edition"
			}
		}
		if b.Publisher == "" && len(ed.Publishers) > 0 {
			b.Publisher = ed.Publishers[0]
		}
		if len(b.Languages) == 0 {
			for _, l := range ed.Languages {
				b.Languages = append(b.Languages, strings.TrimPrefix(l.Key, "/languages/"))
			}
		}
		b.allISBNs = isbn13s(append(append([]string{isbn}, ed.ISBN13...), append(ed.ISBN10, b.allISBNs...)...))
	} else {
		b.allISBNs = isbn13s(append([]string{isbn}, b.allISBNs...))
	}
	b.ISBNs = shown(b.allISBNs)
	return &b, hit, nil
}

// ---- BnF (SRU, Dublin Core) -----------------------------------------------

type sruResponse struct {
	Number  int `xml:"numberOfRecords"`
	Records []struct {
		ID string   `xml:"recordIdentifier"`
		DC dcRecord `xml:"recordData>dc"`
	} `xml:"records>record"`
	Diagnostics []struct {
		Message string `xml:"message"`
	} `xml:"diagnostics>diagnostic"`
}

type dcRecord struct {
	Title       []string `xml:"title"`
	Creator     []string `xml:"creator"`
	Publisher   []string `xml:"publisher"`
	Date        []string `xml:"date"`
	Identifier  []string `xml:"identifier"`
	Format      []string `xml:"format"`
	Language    []string `xml:"language"`
	Type        []string `xml:"type"`
	Description []string `xml:"description"`
}

func cqlQuote(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' {
			return ' '
		}
		return r
	}, s)
	return `"` + strings.Join(strings.Fields(s), " ") + `"`
}

func (c *Client) bnfSearch(ctx context.Context, q Query, isbn string) ([]Book, bool, error) {
	var cql string
	switch {
	case isbn != "":
		cql = "bib.isbn all " + cqlQuote(isbn)
	case q.Title != "" && q.Author != "":
		cql = "bib.title all " + cqlQuote(q.Title) + " and bib.author all " + cqlQuote(q.Author)
	case q.Title != "":
		cql = "bib.title all " + cqlQuote(q.Title)
	default:
		cql = "bib.anywhere all " + cqlQuote(q.text())
	}
	v := url.Values{"version": {"1.2"}, "operation": {"searchRetrieve"}, "query": {cql},
		"recordSchema": {"dublincore"}, "maximumRecords": {strconv.Itoa(max(q.Limit, 1))}}
	u := c.cfg.BnFBase + "?" + v.Encode()
	body, hit, err := c.get(ctx, c.bnf, u, u, "application/xml", c.cfg.CacheTTL)
	if err != nil {
		return nil, hit, err
	}
	bs, err := parseBnF(body)
	return bs, hit, err
}

func parseBnF(body []byte) ([]Book, error) {
	var r sruResponse
	if err := xml.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	out := []Book{}
	for _, rec := range r.Records {
		d := rec.DC
		if len(d.Title) == 0 || !printed(d.Type) {
			continue
		}
		b := Book{Source: "bnf", Key: rec.ID, Authors: []string{}, creators: d.Creator}
		title := d.Title[0]
		if i := strings.Index(title, " / "); i > 0 {
			title = title[:i]
		}
		// "La petite bonne ([Éd. en gros caractères]) Bérénice Pichat" and
		// "La nuit au coeur (Éd. en gros caractères) Nathacha Appanah": when
		// there is no " / ", a parenthesis followed by more text is an
		// edition note, then the author.
		if !strings.Contains(d.Title[0], " / ") {
			if i := strings.Index(title, " ("); i > 0 {
				if j := strings.Index(title[i:], ")"); j > 0 && strings.TrimSpace(title[i+j+1:]) != "" {
					title = title[:i]
				}
			}
		}
		title = strings.TrimSpace(bracket.ReplaceAllString(title, ""))
		if i := strings.Index(title, " : "); i > 0 {
			b.Subtitle = strings.TrimSpace(title[i+3:])
			title = strings.TrimSpace(title[:i])
		}
		b.Title = title
		for _, cr := range d.Creator {
			if a := bnfAuthor(cr); a != "" {
				b.Authors = append(b.Authors, a)
			}
		}
		for _, dt := range d.Date {
			if y := year(dt); y > 0 {
				b.Year, b.YearKind = y, "edition"
				break
			}
		}
		for _, f := range d.Format {
			if p := search.ParsePages(f); p > 0 {
				b.Pages, b.PagesSource = p, "bnf"
				break
			}
		}
		var isbns []string
		for _, id := range d.Identifier {
			switch {
			case strings.HasPrefix(id, "ISBN "):
				isbns = append(isbns, strings.TrimSpace(strings.TrimPrefix(id, "ISBN ")))
			case strings.HasPrefix(id, "http"):
				b.Link = id
			}
		}
		b.allISBNs = isbn13s(isbns)
		b.ISBNs = shown(b.allISBNs)
		b.Languages = d.Language
		if len(d.Publisher) > 0 {
			b.Publisher = d.Publisher[0]
		}
		out = append(out, b)
	}
	return out, nil
}

var bracket = regexp.MustCompile(`\[[^\]]*\]`)

func printed(types []string) bool {
	if len(types) == 0 {
		return true
	}
	for _, t := range types {
		t = strings.ToLower(t)
		if strings.Contains(t, "texte imprimé") || t == "printed text" || t == "text" {
			return true
		}
	}
	return false
}

// bnfAuthor: "Mauvignier, Laurent (1967-....). Auteur du texte" -> "Laurent Mauvignier".
// Contributors other than authors (translators, illustrators) are skipped.
func bnfAuthor(s string) string {
	role := ""
	if i := strings.LastIndex(s, ". "); i > 0 {
		role = strings.ToLower(s[i+2:])
		s = s[:i]
	}
	if role != "" && !strings.Contains(role, "auteur") && !strings.Contains(role, "author") {
		return ""
	}
	s = strings.TrimSpace(paren.ReplaceAllString(s, ""))
	if last, first, ok := strings.Cut(s, ", "); ok {
		s = strings.TrimSpace(first) + " " + strings.TrimSpace(last)
	}
	return strings.TrimSpace(s)
}

var paren = regexp.MustCompile(`\([^)]*\)`)

var yearRe = regexp.MustCompile(`\b(1[5-9]\d\d|20\d\d)\b`)

func year(s string) int {
	if m := yearRe.FindString(s); m != "" {
		y, _ := strconv.Atoi(m)
		return y
	}
	return 0
}

// ---- Google Books (opt-in) ------------------------------------------------

type gbVolume struct {
	ID         string `json:"id"`
	VolumeInfo struct {
		Title               string   `json:"title"`
		Subtitle            string   `json:"subtitle"`
		Authors             []string `json:"authors"`
		Publisher           string   `json:"publisher"`
		PublishedDate       string   `json:"publishedDate"`
		PageCount           int      `json:"pageCount"`
		Categories          []string `json:"categories"`
		Language            string   `json:"language"`
		InfoLink            string   `json:"infoLink"`
		CanonicalVolumeLink string   `json:"canonicalVolumeLink"`
		IndustryIdentifiers []struct {
			Type       string `json:"type"`
			Identifier string `json:"identifier"`
		} `json:"industryIdentifiers"`
		ImageLinks struct {
			Thumbnail string `json:"thumbnail"`
		} `json:"imageLinks"`
	} `json:"volumeInfo"`
}

const gbFields = "items(id,volumeInfo(title,subtitle,authors,publisher,publishedDate,pageCount,categories,language,infoLink,canonicalVolumeLink,industryIdentifiers,imageLinks/thumbnail))"

func (c *Client) googleSearch(ctx context.Context, q Query, isbn string) ([]Book, bool, error) {
	var gq string
	switch {
	case isbn != "":
		gq = "isbn:" + isbn
	case q.Title != "" || q.Author != "":
		var p []string
		if q.Title != "" {
			p = append(p, "intitle:"+q.Title)
		}
		if q.Author != "" {
			p = append(p, "inauthor:"+q.Author)
		}
		gq = strings.Join(p, " ")
	default:
		gq = q.Q
	}
	v := url.Values{"q": {gq}, "maxResults": {strconv.Itoa(max(q.Limit, 1))}, "printType": {"books"}, "fields": {gbFields}}
	if l := iso1(q.Lang); l != "" {
		v.Set("langRestrict", l)
	}
	key := c.cfg.GoogleBase + "/volumes?" + v.Encode() // cache key without the API key
	v.Set("key", c.cfg.GoogleKey)
	u := c.cfg.GoogleBase + "/volumes?" + v.Encode()
	body, hit, err := c.get(ctx, c.gb, u, key, "application/json", -1)
	if err != nil {
		return nil, hit, redactKey(err, c.cfg.GoogleKey)
	}
	var r struct {
		Items []gbVolume `json:"items"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, hit, err
	}
	out := make([]Book, 0, len(r.Items))
	for _, it := range r.Items {
		vi := it.VolumeInfo
		b := Book{Source: "google", Key: it.ID, Title: vi.Title, Subtitle: vi.Subtitle, Authors: vi.Authors,
			Publisher: vi.Publisher, Categories: vi.Categories, Link: vi.InfoLink}
		if b.Link == "" {
			b.Link = vi.CanonicalVolumeLink
		}
		if b.Authors == nil {
			b.Authors = []string{}
		}
		if y := year(vi.PublishedDate); y > 0 {
			b.Year, b.YearKind = y, "edition" // an edition date, not first publication
		}
		if vi.PageCount > 0 {
			b.Pages, b.PagesSource = vi.PageCount, "google"
		}
		if vi.Language != "" {
			b.Languages = []string{vi.Language}
		}
		if t := vi.ImageLinks.Thumbnail; t != "" {
			b.CoverURL = strings.Replace(t, "http://", "https://", 1)
		}
		var ids []string
		for _, id := range vi.IndustryIdentifiers {
			if strings.HasPrefix(id.Type, "ISBN") {
				ids = append(ids, id.Identifier)
			}
		}
		b.allISBNs = isbn13s(ids)
		b.ISBNs = shown(b.allISBNs)
		out = append(out, b)
	}
	return out, hit, nil
}

type redacted struct{ msg string }

func (r redacted) Error() string { return r.msg }

func redactKey(err error, key string) error {
	if key == "" || !strings.Contains(err.Error(), key) {
		return err
	}
	return redacted{strings.ReplaceAll(err.Error(), key, "<key>")}
}

func iso1(l string) string {
	switch strings.ToLower(l) {
	case "en", "eng", "english":
		return "en"
	case "fr", "fre", "fra", "french":
		return "fr"
	}
	return ""
}
