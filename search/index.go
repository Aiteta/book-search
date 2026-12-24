// Package search is the local, search-as-you-type lookup over the Open
// Library lookup file (a read-only SQLite file built by the monthly builder).
//
// The file is opened read-only and immutable. Start-up reads the FTS
// vocabulary (for typo correction), an OL-key -> row map and, when the file
// has no index for it, an ISBN-by-work list. Optional columns and tables that
// the builder may add later (duplicate-work groups, languages, genres) are
// detected at start-up; when they are missing the matching features degrade
// gracefully (see Features).
package search

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Features says which optional parts of the file were found.
type Features struct {
	AltTitles  bool   `json:"alt_titles"`  // table alt_title(work, title)
	Groups     bool   `json:"groups"`      // column work.grp: id of the group's main work (duplicate works)
	Langs      bool   `json:"langs"`       // column work.langs: bitmask 1=English, 2=French
	Genres     bool   `json:"genres"`      // table work_genre(work, genre[, kind])
	GenreTable bool   `json:"genre_table"` // table genre(id, name): work_genre.genre is an id
	GenreKind  bool   `json:"genre_kind"`  // column work_genre.kind ("genre", "theme", ...)
	ISBNCount  string `json:"isbn_count"`  // "column" (work.isbn_n), "index" (isbn.work index) or "memory"
	EditionKey bool   `json:"edition_key"` // column isbn.edition (OL edition number)
	GenreScore bool   `json:"genre_score"` // column work_genre.score: genres are returned best first
	Themes     bool   `json:"themes"`      // tables theme(id, name) and work_theme(work, theme)
	AuthorAlt  bool   `json:"author_alt"`  // tables work_author, author, author_alt: the ranker sees every indexed author name
	WorkAlias  bool   `json:"work_alias"`  // table work_alias(ol, work): merged OL keys resolve to their work (round-4 spec 4.8)
	ISBNLang   bool   `json:"isbn_lang"`   // column isbn.lang: an edition's languages (1=English, 2=French, 3=both)
	ISBNYear   bool   `json:"isbn_year"`   // column isbn.year: when an edition came out
	ISBNPart   bool   `json:"isbn_part"`   // column isbn.part ("2/3", "t.2") for one book sold in parts
	// Round-4 work columns (empty fields are omitted from answers when absent).
	TitleLangs bool `json:"title_langs"` // columns work.title_en, work.title_fr
	YearKind   bool `json:"year_kind"`   // column work.year_kind
	BestISBN   bool `json:"best_isbn"`   // column work.best_isbn
	Audience   bool `json:"audience"`    // column work.audience
	Arks       bool `json:"arks"`        // column work.ark: BnF-only works keyed by their ark
}

// Stats describes the loaded file.
type Stats struct {
	Path       string        `json:"path"`
	Works      int           `json:"works"`
	VocabTerms int           `json:"vocab_terms"`
	ISBNs      int           `json:"isbns"`
	Features   Features      `json:"features"`
	LoadTime   time.Duration `json:"-"`
	LoadMS     float64       `json:"load_ms"`
	VocabMS    float64       `json:"vocab_ms"`
	MapsMS     float64       `json:"maps_ms"`
}

// OpenOptions tune start-up.
type OpenOptions struct {
	DFFloor  int // vocabulary document-frequency floor (default 1: keep every term)
	MaxConns int // SQLite connections (default GOMAXPROCS)
	// Rules: the round-5 search rules (rules5.go); nil = the default (DefaultRules).
	Rules   *Rules
	NoISBNs bool // skip the in-memory ISBN-by-work list (counts and /work ISBN lists then empty)
}

// Index is an opened lookup file. Safe for concurrent use.
type Index struct {
	db    *sql.DB
	vocab *Vocab
	n     int // number of works (max rowid); rowid = popularity rank
	feat  Features
	stats Stats

	olKeys []int64 // sorted OL work numbers
	olIDs  []int32 // row id for olKeys[i]

	// ISBN-by-work list (CSR) when the file has no index for it.
	isbnOff []uint32 // len n+2; ISBNs of work id are isbnVal[isbnOff[id]:isbnOff[id+1]]
	isbnVal []int64

	workCols string

	arkIDs map[string]int32 // BnF ark -> row id, for BnF-only works (work.ol = 0)

	// Round 5 (rules5.go).
	rules    Rules
	special  []special
	initials map[string][]string

	authMu  sync.Mutex
	authTok map[int64][]string // author id -> folded tokens of its name and alternative names
}

// Open opens the lookup file read-only and loads the vocabulary and maps.
func Open(path string, o OpenOptions) (*Index, error) {
	t0 := time.Now()
	if o.DFFloor <= 0 {
		o.DFFloor = 1
	}
	if o.MaxConns <= 0 {
		o.MaxConns = runtime.GOMAXPROCS(0)
	}
	u := "file:" + (&url.URL{Path: path}).EscapedPath() + "?mode=ro&immutable=1"
	db, err := sql.Open("sqlite", u)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(o.MaxConns)
	db.SetMaxIdleConns(o.MaxConns)
	ix := &Index{db: db}
	if err := db.QueryRow("SELECT coalesce(max(id),0) FROM work").Scan(&ix.n); err != nil {
		db.Close()
		return nil, fmt.Errorf("not a lookup file (%s): %w", path, err)
	}
	if err := ix.detect(); err != nil {
		db.Close()
		return nil, err
	}
	var wg sync.WaitGroup
	var errV, errM error
	var tv, tm time.Duration
	wg.Add(2)
	go func() {
		defer wg.Done()
		t := time.Now()
		errV = ix.loadVocab(o.DFFloor)
		tv = time.Since(t)
	}()
	go func() {
		defer wg.Done()
		t := time.Now()
		errM = ix.loadMaps(!o.NoISBNs)
		tm = time.Since(t)
	}()
	wg.Wait()
	if errV != nil || errM != nil {
		db.Close()
		return nil, fmt.Errorf("load: %v %v", errV, errM)
	}
	if o.Rules != nil {
		ix.rules = *o.Rules
	} else if ix.rules, err = ParseRules(DefaultRules); err != nil {
		db.Close()
		return nil, err
	}
	if ix.rules.Letters {
		ix.special = specials(ix.vocab)
	}
	if ix.rules.Initials {
		if err := ix.loadInitials(); err != nil {
			db.Close()
			return nil, err
		}
	}
	ix.stats.Path = path
	ix.stats.Works = ix.n
	ix.stats.VocabTerms = ix.vocab.Len()
	ix.stats.Features = ix.feat
	ix.stats.LoadTime = time.Since(t0)
	ix.stats.LoadMS = ms(ix.stats.LoadTime)
	ix.stats.VocabMS = ms(tv)
	ix.stats.MapsMS = ms(tm)
	return ix, nil
}

// Close closes the file.
func (ix *Index) Close() error { return ix.db.Close() }

// Stats returns what was loaded.
func (ix *Index) Stats() Stats { return ix.stats }

// Vocab exposes the spelling vocabulary.
func (ix *Index) Vocab() *Vocab { return ix.vocab }

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func (ix *Index) columns(table string) (map[string]bool, error) {
	rows, err := ix.db.Query("SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, rows.Err()
}

func (ix *Index) detect() error {
	wc, err := ix.columns("work")
	if err != nil {
		return err
	}
	for _, c := range []string{"id", "ol", "title", "authors"} {
		if !wc[c] {
			return fmt.Errorf("work table lacks column %q", c)
		}
	}
	opt := func(c, expr, def string) string {
		if wc[c] {
			return expr
		}
		return def
	}
	ix.feat.Groups = wc["grp"]
	ix.feat.Langs = wc["langs"]
	ix.feat.TitleLangs = wc["title_en"] && wc["title_fr"]
	ix.feat.YearKind = wc["year_kind"]
	ix.feat.BestISBN = wc["best_isbn"]
	ix.feat.Audience = wc["audience"]
	ix.feat.Arks = wc["ark"]
	cols := []string{"id", "ol", "title", "coalesce(authors,'')",
		opt("year", "coalesce(year,0)", "0"),
		opt("cover", "coalesce(cover,0)", "0"),
		opt("pages", "coalesce(pages,0)", "0"),
		opt("pages_n", "coalesce(pages_n,0)", "0"),
		opt("grp", "coalesce(grp,id)", "id"),
		opt("langs", "coalesce(langs,0)", "0"),
		opt("isbn_n", "coalesce(isbn_n,0)", "-1"),
		opt("ark", "coalesce(ark,'')", "''"),
		opt("subtitle", "coalesce(subtitle,'')", "''"),
		opt("best_isbn", "coalesce(best_isbn,0)", "0"),
		opt("audience", "coalesce(audience,'')", "''"),
		opt("genre_src", "coalesce(genre_src,0)", "0"),
		opt("year_kind", "coalesce(year_kind,0)", "0"),
		opt("title_en", "coalesce(title_en,'')", "''"),
		opt("title_fr", "coalesce(title_fr,'')", "''"),
	}
	ix.workCols = strings.Join(cols, ", ")
	at, _ := ix.columns("alt_title")
	ix.feat.AltTitles = at["work"] && at["title"]
	wg, _ := ix.columns("work_genre")
	ix.feat.Genres = wg["work"] && wg["genre"]
	ix.feat.GenreKind = wg["kind"]
	ix.feat.GenreScore = wg["score"]
	th, _ := ix.columns("theme")
	wt, _ := ix.columns("work_theme")
	ix.feat.Themes = th["id"] && th["name"] && wt["work"] && wt["theme"]
	wa, _ := ix.columns("work_author")
	au, _ := ix.columns("author")
	aa, _ := ix.columns("author_alt")
	ix.feat.AuthorAlt = wa["work"] && wa["author"] && au["id"] && au["name"] && aa["author"] && aa["name"]
	ix.authTok = map[int64][]string{}
	al, _ := ix.columns("work_alias")
	ix.feat.WorkAlias = al["ol"] && al["work"]
	g, _ := ix.columns("genre")
	ix.feat.GenreTable = g["id"] && g["name"]
	ic, _ := ix.columns("isbn")
	ix.feat.EditionKey = ic["edition"]
	ix.feat.ISBNYear = ic["year"]
	ix.feat.ISBNPart = ic["part"]
	ix.feat.ISBNLang = ic["lang"]
	switch {
	case wc["isbn_n"]:
		ix.feat.ISBNCount = "column"
	default:
		ix.feat.ISBNCount = "memory"
		var n int
		// An index whose first column is isbn.work makes per-work queries cheap.
		ix.db.QueryRow(`SELECT count(*) FROM pragma_index_list('isbn') l
			WHERE (SELECT name FROM pragma_index_info(l.name) WHERE seqno=0)='work'`).Scan(&n)
		if n > 0 {
			ix.feat.ISBNCount = "index"
		}
	}
	return nil
}

func (ix *Index) loadVocab(floor int) error {
	ctx := context.Background()
	conn, err := ix.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "CREATE VIRTUAL TABLE IF NOT EXISTS temp.olsearch_vocab USING fts5vocab(main, work_fts, row)"); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT term, doc FROM temp.olsearch_vocab WHERE doc >= ?", floor)
	if err != nil {
		return err
	}
	var all []ventry
	for rows.Next() {
		var e ventry
		if err := rows.Scan(&e.w, &e.df); err != nil {
			rows.Close()
			return err
		}
		if e.w != "" {
			all = append(all, e)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	conn.ExecContext(ctx, "DROP TABLE temp.olsearch_vocab")
	ix.vocab = newVocab(all)
	return nil
}

func (ix *Index) loadMaps(isbns bool) error {
	rows, err := ix.db.Query("SELECT ol, id FROM work ORDER BY ol")
	if err != nil {
		return err
	}
	for rows.Next() {
		var ol, id int64
		if err := rows.Scan(&ol, &id); err != nil {
			rows.Close()
			return err
		}
		ix.olKeys = append(ix.olKeys, ol)
		ix.olIDs = append(ix.olIDs, int32(id))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// BnF-only works are looked up by ark (the file has no index on work.ark).
	ix.arkIDs = map[string]int32{}
	if rows, err := ix.db.Query("SELECT ark, id FROM work WHERE ol = 0 AND ark IS NOT NULL AND ark <> '' ORDER BY id"); err == nil {
		for rows.Next() {
			var ark string
			var id int64
			if rows.Scan(&ark, &id) == nil {
				if _, dup := ix.arkIDs[ark]; !dup { // keep the most popular work for an ark
					ix.arkIDs[ark] = int32(id)
				}
			}
		}
		rows.Close()
	}
	var count int
	ix.db.QueryRow("SELECT count(*) FROM isbn").Scan(&count)
	ix.stats.ISBNs = count
	if !isbns || ix.feat.ISBNCount == "index" {
		return nil
	}
	// Two passes over the ISBN table: counts, then values (no temporary pairs).
	off := make([]uint32, ix.n+2)
	rows, err = ix.db.Query("SELECT work FROM isbn")
	if err != nil {
		return err
	}
	for rows.Next() {
		var w int64
		rows.Scan(&w)
		if w >= 1 && w <= int64(ix.n) {
			off[w+1]++
		}
	}
	rows.Close()
	for i := 1; i < len(off); i++ {
		off[i] += off[i-1]
	}
	val := make([]int64, off[len(off)-1])
	fill := make([]uint32, ix.n+1)
	rows, err = ix.db.Query("SELECT work, isbn13 FROM isbn")
	if err != nil {
		return err
	}
	for rows.Next() {
		var w, isbn int64
		rows.Scan(&w, &isbn)
		if w >= 1 && w <= int64(ix.n) {
			val[off[w]+fill[w]] = isbn
			fill[w]++
		}
	}
	rows.Close()
	ix.isbnOff, ix.isbnVal = off, val
	return rows.Err()
}

// idForOL maps an OL work number (e.g. 20883297 for /works/OL20883297W) to
// the file's row id, or 0.
func (ix *Index) idForOL(ol int64) int64 {
	i := sort.Search(len(ix.olKeys), func(i int) bool { return ix.olKeys[i] >= ol })
	if i < len(ix.olKeys) && ix.olKeys[i] == ol {
		return int64(ix.olIDs[i])
	}
	return 0
}

// HasWork reports whether a work key ("/works/OL123W", "OL123W", "123", or
// a BnF ark for a BnF-only work) is in the file.
func (ix *Index) HasWork(key string) bool { return ix.RowID(key) > 0 }

// LocalKey returns the key the file stores for a work key: the key itself,
// the work a merged key now belongs to (work_alias), or "" when the file does
// not have it.
func (ix *Index) LocalKey(key string) string {
	id := ix.RowID(key)
	if id == 0 {
		return ""
	}
	var ol int64
	var ark string
	if ix.db.QueryRow("SELECT ol, coalesce(ark,'') FROM work WHERE id=?", id).Scan(&ol, &ark) != nil {
		return ""
	}
	return WorkKey(ol, ark)
}

// RowID returns the row id (popularity rank) of a work key, or 0. A key that
// was merged into another work (work_alias, round-4 spec 4.8) resolves to that
// work; a key the file does not have (dropped, unknown, or an OL redirect)
// returns 0, and the caller goes online.
func (ix *Index) RowID(key string) int64 {
	key = strings.TrimSpace(key)
	if strings.HasPrefix(key, "ark:/") {
		return int64(ix.arkIDs[key])
	}
	ol, ok := ParseWorkKey(key)
	if !ok {
		return 0
	}
	if id := ix.idForOL(ol); id > 0 {
		return id
	}
	if ix.feat.WorkAlias {
		var id int64
		ix.db.QueryRow("SELECT work FROM work_alias WHERE ol=?", ol).Scan(&id)
		return id
	}
	return 0
}

// WorkKey is the stable id of a work: its Open Library key, or its BnF ark
// for a work that is not in Open Library (work.ol = 0).
func WorkKey(ol int64, ark string) string {
	if ol == 0 && ark != "" {
		return ark
	}
	return "/works/OL" + strconv.FormatInt(ol, 10) + "W"
}

// ParseWorkKey accepts "/works/OL123W", "OL123W" or "123".
func ParseWorkKey(key string) (int64, bool) {
	k := strings.TrimPrefix(strings.TrimSpace(key), "/works/")
	k = strings.TrimSuffix(strings.TrimPrefix(k, "OL"), "W")
	if !isDigits(k) || len(k) > 12 {
		return 0, false
	}
	var n int64
	for i := 0; i < len(k); i++ {
		n = n*10 + int64(k[i]-'0')
	}
	return n, n > 0
}

func (ix *Index) isbnsOf(ctx context.Context, id int64) []int64 {
	if ix.feat.ISBNCount == "index" {
		rows, err := ix.db.QueryContext(ctx, "SELECT isbn13 FROM isbn WHERE work=? ORDER BY isbn13", id)
		if err != nil {
			return nil
		}
		defer rows.Close()
		var out []int64
		for rows.Next() {
			var v int64
			rows.Scan(&v)
			out = append(out, v)
		}
		return out
	}
	if ix.isbnOff == nil || id < 1 || id > int64(ix.n) {
		return nil
	}
	return ix.isbnVal[ix.isbnOff[id]:ix.isbnOff[id+1]]
}

func (ix *Index) isbnCount(ctx context.Context, id int64) int {
	if ix.feat.ISBNCount == "index" {
		var n int
		ix.db.QueryRowContext(ctx, "SELECT count(*) FROM isbn WHERE work=?", id).Scan(&n)
		return n
	}
	if ix.isbnOff == nil || id < 1 || id > int64(ix.n) {
		return -1
	}
	return int(ix.isbnOff[id+1] - ix.isbnOff[id])
}

// About is what the file says about itself (its meta table): the licence and
// credits an app must show (ODbL 4.3, Licence Ouverte attribution), the dump
// date and build. Fields are empty when the file has no meta table.
type About struct {
	Licence   string `json:"licence,omitempty"`
	Credits   string `json:"credits,omitempty"`
	DumpDate  string `json:"dump_date,omitempty"`
	BuildTime string `json:"build_time,omitempty"`
	Tier      string `json:"tier,omitempty"`
}

// About reads the file's meta table.
func (ix *Index) About(ctx context.Context) About {
	var a About
	rows, err := ix.db.QueryContext(ctx, "SELECT key, value FROM meta WHERE key IN ('licence','credits','dump_date','build_time','tier')")
	if err != nil {
		return a
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) != nil {
			continue
		}
		switch k {
		case "licence":
			a.Licence = v
		case "credits":
			a.Credits = v
		case "dump_date":
			a.DumpDate = v
		case "build_time":
			a.BuildTime = v
		case "tier":
			a.Tier = v
		}
	}
	return a
}
