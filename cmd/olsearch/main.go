// Command olsearch serves the lookup file over HTTP (JSON).
//
//	GET /search?q=&limit=&lang=   search as you type (local only, never calls the web); the
//	                              answer's "web" hint says whether to search online after a pause
//	GET /isbn/{isbn}?online=0|1   exact ISBN lookup; on a local miss it asks the web (unless online=0);
//	                              404 = nobody has it, 504 + incomplete = a source was late or failed
//	                              (re-fetch once after retry_after_ms when set)
//	GET /work/{key}               one work with all its ISBNs; key = OL key ("OL123W", "123"),
//	                              a key merged into another work (answer has requested_key),
//	                              or a BnF ark ("ark:/12148/cb…") for a BnF-only work
//	GET /web?q=&local=&sources=   search online (Open Library + BnF merged, Google apart if keyed),
//	                              without the books in local= (keys shown locally); also title=&author=&lang=
//	GET /health                   file, features, sources, and about (licence, credits, dump date):
//	                              the app must show the credit (README "Using the file")
//
// Example:
//
//	olsearch -db openlibrary.db -addr :8080 \
//	  -contact "BookClub/1.0 (+https://club.example; admin@club.example)" \
//	  -cache /var/cache/olsearch
//
// Client contract (api/REPORT.md, "Client contract"): call /search on every
// keystroke with at most one request in flight, aborting the previous one (the
// server stops a search whose request was aborted); drop answers whose
// "query" is not the current text; call /web only when the hint says so,
// after hint.after_ms without typing (or at once on a tap of "Search online"),
// and abort it on the next keystroke; show online rows below the local ones,
// never re-sorting them. Store "key" (and "best_isbn"); /work answers with
// requested_key when a stored key was merged into another work.
//
// The Google Books key is read from OLSEARCH_GOOGLE_KEY (never from flags, to
// keep it out of process listings). -offline turns every online lookup off.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Aiteta/book-search/search"
	"github.com/Aiteta/book-search/web"
)

type server struct {
	ix         *search.Index
	web        *web.Client // nil when offline
	isbnOnline bool
	trigger    web.TriggerConfig
	started    time.Time
	queries    atomic.Int64
	webCalls   atomic.Int64
	// downloadURL: where members can get the database (ODbL 4.6), shown in
	// /health → about.download_url.
	downloadURL string
}

func main() {
	dbPath := flag.String("db", "openlibrary.db", "lookup file (opened read-only)")
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	contact := flag.String("contact", "", "User-Agent for online lookups: app name plus a contact URL or email (required by Open Library's policy)")
	cacheDir := flag.String("cache", "", "directory for the online-lookup cache (empty = no cache)")
	timeout := flag.Duration("timeout", 4*time.Second, "per-request timeout for online lookups")
	rate := flag.Duration("rate", time.Second, "one request per this interval to each online source (Open Library may send 2 back to back)")
	offline := flag.Bool("offline", false, "never call online APIs (no queries leave this server)")
	noBnF := flag.Bool("no-bnf", false, "do not use the BnF catalogue")
	isbnOnline := flag.Bool("isbn-online", true, "on a local ISBN miss, look the ISBN up online")
	deadline := flag.Duration("web-deadline", web.DefaultDeadline, "longest wait for an online search")
	grace := flag.Duration("web-grace", web.DefaultGrace, "once one source answered with results, how long to wait for the others")
	pause := flag.Int("pause-ms", web.DefaultTrigger.PauseMS, "typing pause (ms) before a weak text search goes online")
	minChars := flag.Int("min-chars", web.DefaultTrigger.MinChars, "letters and digits needed before a text search may go online")
	few := flag.Int("few", web.DefaultTrigger.FewResults, "fewer local results than this is weak")
	downloadURL := flag.String("download-url", "", "where the lookup file can be downloaded (shown in /health for the ODbL notice)")
	searchRules := flag.String("search-rules", search.DefaultRules, "how typed text is read: api, or none (the search before round 5), or a comma list of the switches in search/rules5.go")
	workTitles := flag.Bool("ol-work-titles-only", false, "show Open Library work titles, not the best-matching edition's (replays the first round-4 recording)")
	flag.Parse()

	rules, err := search.ParseRules(*searchRules)
	if err != nil {
		log.Fatal(err)
	}
	ix, err := search.Open(*dbPath, search.OpenOptions{Rules: &rules})
	if err != nil {
		log.Fatal(err)
	}
	st := ix.Stats()
	log.Printf("opened %s: %d works, %d ISBNs, %d vocabulary terms in %.0f ms; search rules %s; features %+v", *dbPath, st.Works, st.ISBNs, st.VocabTerms, st.LoadMS, *searchRules, st.Features)

	s := &server{ix: ix, isbnOnline: *isbnOnline, started: time.Now(), downloadURL: *downloadURL,
		trigger: web.TriggerConfig{PauseMS: *pause, MinChars: *minChars, FewResults: *few}}
	if !*offline {
		if *contact == "" {
			log.Printf("warning: no -contact set; online lookups use %q. Open Library asks for an app name and a contact.", web.DefaultUserAgent)
		}
		s.web = web.New(web.Config{
			UserAgent: *contact, Timeout: *timeout, CacheDir: *cacheDir,
			OLInterval: *rate, BnFInterval: *rate, GoogleInterval: *rate,
			DisableBnF: *noBnF, GoogleKey: os.Getenv("OLSEARCH_GOOGLE_KEY"),
			Deadline: *deadline, Grace: *grace, OLWorkTitlesOnly: *workTitles,
		})
		log.Printf("online sources: %v", s.web.Sources())
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /search", s.search)
	mux.HandleFunc("GET /isbn/{isbn}", s.isbn)
	mux.HandleFunc("GET /work/{key...}", s.work)
	mux.HandleFunc("GET /web", s.webSearch)
	mux.HandleFunc("GET /health", s.health)
	srv := &http.Server{Addr: *addr, Handler: logRequests(mux), ReadHeaderTimeout: 5 * time.Second}

	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
		<-ch
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()
	log.Printf("listening on %s", *addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	ix.Close()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// searchResponse is a search result plus the online-search hint.
type searchResponse struct {
	*search.Result
	Web web.Hint `json:"web"`
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	o := search.Options{Lang: q.Get("lang")}
	if l, err := strconv.Atoi(q.Get("limit")); err == nil {
		o.Limit = l
	}
	if q.Get("group") == "0" {
		o.NoGroup = true
	}
	text := q.Get("q")
	if len(text) > 300 {
		text = text[:300]
	}
	s.queries.Add(1)
	res, err := s.ix.Search(r.Context(), text, o)
	if err != nil {
		if r.Context().Err() != nil {
			return // the client moved on to the next keystroke
		}
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Server-Timing", fmt.Sprintf("search;dur=%.2f", res.TookMS))
	writeJSON(w, http.StatusOK, searchResponse{Result: res, Web: s.hint(text, res, o.Limit)})
}

func (s *server) hint(q string, res *search.Result, limit int) web.Hint {
	if s.web == nil {
		return web.Offline()
	}
	h := web.Decide(q, res, limit, s.trigger)
	if h.Reason == web.ReasonISBNMiss && !s.isbnOnline {
		h.Suggest = false
	}
	return h
}

type isbnResponse struct {
	ISBN   string             `json:"isbn"`
	Found  bool               `json:"found"`
	Source string             `json:"source"` // "local", "web" or "none"
	Local  *search.ISBNResult `json:"local,omitempty"`
	Web    *web.Results       `json:"web,omitempty"`
	// Incomplete: not found, but an online source was late, failed or was
	// cancelled, so "nobody has it" is not known (HTTP 504, not 404). When
	// RetryAfterMS is set (a source was late: it keeps running and caches its
	// answer), ask again once after that many ms.
	Incomplete   bool `json:"incomplete,omitempty"`
	RetryAfterMS int  `json:"retry_after_ms,omitempty"`
}

// ISBNRetryMS: when to ask /isbn again after a late source (estimate: the
// sources' timeout is 4 s and the web deadline about 2-6 s).
const ISBNRetryMS = 1500

// incomplete says whether an online lookup could not ask every source, and
// whether a re-fetch may help (a source was still running).
func incomplete(res *web.Results) (inc, retry bool) {
	if res == nil {
		return false, false
	}
	if len(res.Late) > 0 {
		inc, retry = true, true
	}
	for _, st := range res.Sources {
		switch st.Status {
		case "late":
			inc, retry = true, true
		case "error", "cancelled":
			inc = true
		}
	}
	return inc, retry
}

func (s *server) isbn(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("isbn")
	isbn, ok := search.NormalizeISBN(raw)
	if !ok {
		fail(w, http.StatusBadRequest, search.ErrBadISBN.Error())
		return
	}
	resp := isbnResponse{ISBN: isbn, Source: "none"}
	loc, err := s.ix.ISBN(r.Context(), isbn)
	if err != nil {
		if r.Context().Err() != nil {
			return // aborted by the client
		}
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if loc != nil {
		resp.Found, resp.Source, resp.Local = true, "local", loc
		writeJSON(w, http.StatusOK, resp)
		return
	}
	online := s.isbnOnline
	if v := r.URL.Query().Get("online"); v != "" {
		online = v == "1" || v == "true"
	}
	if online && s.web != nil {
		res := s.web.ISBN(r.Context(), isbn)
		s.markLocal(r.Context(), res)
		resp.Web = res
		if len(res.Books) > 0 || (res.Google != nil && len(res.Google.Books) > 0) {
			resp.Found, resp.Source = true, "web"
		}
	}
	status := http.StatusOK
	if !resp.Found {
		status = http.StatusNotFound
		if inc, retry := incomplete(resp.Web); inc {
			// Some source could not be asked: not "nobody has it".
			status, resp.Incomplete = http.StatusGatewayTimeout, true
			if retry {
				resp.RetryAfterMS = ISBNRetryMS
				w.Header().Set("Retry-After", "2")
			}
		}
	}
	writeJSON(w, status, resp)
}

func (s *server) work(w http.ResponseWriter, r *http.Request) {
	d, err := s.ix.Work(r.Context(), r.PathValue("key"))
	if err != nil {
		if r.Context().Err() != nil {
			return // aborted by the client
		}
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if d == nil {
		fail(w, http.StatusNotFound, "work not in this file")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *server) webSearch(w http.ResponseWriter, r *http.Request) {
	if s.web == nil {
		fail(w, http.StatusServiceUnavailable, "online lookups are turned off on this server")
		return
	}
	q := r.URL.Query()
	wq := web.Query{Q: strings.TrimSpace(q.Get("q")), Title: strings.TrimSpace(q.Get("title")), Author: strings.TrimSpace(q.Get("author")), Lang: q.Get("lang")}
	if wq.Q == "" && wq.Title == "" && wq.Author == "" {
		fail(w, http.StatusBadRequest, "q, or title and/or author, required")
		return
	}
	if len(wq.Q) > 300 {
		wq.Q = wq.Q[:300]
	}
	if l, err := strconv.Atoi(q.Get("limit")); err == nil {
		wq.Limit = l
	}
	if v := q.Get("sources"); v != "" {
		wq.Sources = strings.Split(v, ",")
	}
	s.webCalls.Add(1)
	var res *web.Results
	if isbn, ok := search.NormalizeISBN(wq.Q); ok {
		res = s.web.ISBN(r.Context(), isbn)
	} else {
		res = s.web.Search(r.Context(), wq)
		local := s.localSet(r, wq)
		res.DropLocal(local)
	}
	if r.Context().Err() != nil {
		return // aborted by the client (the member typed on)
	}
	s.markLocal(r.Context(), res)
	writeJSON(w, http.StatusOK, res)
}

// localSet: the books the member already sees, from local= (comma-separated
// work keys as returned by /search, "also" keys included), or, when the
// client sends none, the server's own first 10 local results for q.
func (s *server) localSet(r *http.Request, wq web.Query) *web.LocalSet {
	var keys []string
	if v, ok := r.URL.Query()["local"]; ok {
		for _, x := range v {
			for _, k := range strings.Split(x, ",") {
				if k = strings.TrimSpace(k); k != "" {
					keys = append(keys, k)
				}
			}
		}
	} else if wq.Q != "" {
		if res, err := s.ix.Search(r.Context(), wq.Q, search.Options{Limit: 10}); err == nil {
			for _, w := range res.Works {
				keys = append(keys, w.Key)
				keys = append(keys, w.Also...)
			}
		}
	}
	l := &web.LocalSet{Query: wq.Q}
	if len(keys) > 60 {
		keys = keys[:60]
	}
	for _, k := range keys {
		d, err := s.ix.Work(r.Context(), k)
		if err != nil || d == nil {
			l.Add(k, "", nil, nil) // unknown here: still drop rows with that key
			continue
		}
		l.Add(d.Key, d.Title, d.Authors, d.ISBNs)
		if d.RequestedKey != "" { // a merged key the client still holds
			l.Add(d.RequestedKey, d.Title, d.Authors, nil)
		}
	}
	return l
}

// markLocal flags online results that the local file has although the
// member was not shown them (same OL work, or one of their ISBNs), so the
// client can use the local row (/work/{local_key}). Google results are left
// untouched (they may not be altered).
func (s *server) markLocal(ctx context.Context, res *web.Results) {
	for i := range res.Books {
		b := &res.Books[i]
		if b.LocalKey != "" {
			continue // set by DropLocal: the row fixes that local work
		}
		if b.Source == "ol" {
			if k := s.ix.LocalKey(b.Key); k != "" { // the key itself, or the work it was merged into
				b.LocalKey = k
				continue
			}
		}
		for _, isbn := range b.ISBNs {
			if key, ok := s.ix.HasISBN(ctx, isbn); ok {
				b.LocalKey = key
				break
			}
		}
	}
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	var sources []string
	var sent map[string]int
	if s.web != nil {
		sources, sent = s.web.Sources(), s.web.Sent()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		// What the app must show: the file is a produced work of an ODbL
		// database (ODbL 4.3) with BnF data (Licence Ouverte: credit the
		// source). See README "Using the file".
		"about":          s.about(r.Context()),
		"attribution":    Attribution,
		"file":           s.ix.Stats(),
		"online_sources": sources,
		"uptime_s":       int(time.Since(s.started).Seconds()),
		"searches":       s.queries.Load(),
		"web_searches":   s.webCalls.Load(),
		"online_sent":    sent,
	})
}

// Attribution is a short credit line an app can show next to search results
// (README "Using the file"). The full credits are in about.credits.
const Attribution = "Book data: Open Library (openlibrary.org), Bibliothèque nationale de France, " +
	"Ville de Paris and Wikidata. Database available under the Open Database License (ODbL 1.0)."

type aboutResponse struct {
	search.About
	DownloadURL string `json:"download_url,omitempty"` // where the file can be downloaded (-download-url)
}

func (s *server) about(ctx context.Context) aboutResponse {
	return aboutResponse{About: s.ix.About(ctx), DownloadURL: s.downloadURL}
}

func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := time.Now()
		h.ServeHTTP(w, r)
		// Only the route is logged, never the query or ISBN (members' reading
		// interests), and keystroke searches not at all.
		if r.Pattern != "GET /search" {
			log.Printf("%s %.1f ms", r.Pattern, float64(time.Since(t).Microseconds())/1000)
		}
	})
}
