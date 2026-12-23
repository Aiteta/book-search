package search

// The search pipeline, adopted from research/fuzzy-real (config "H3", with
// that report's recommended settings):
//
//	A  every word exact, the last word as a prefix (a 1-letter last word, or a
//	   last word followed by a space, is matched as a whole word); FTS returns
//	   rowids in popularity order; pool 200.
//	B  when A finds fewer than 3 works: vocabulary typo correction (first letter
//	   kept; 4+ letters one typo, 8+ two; up to 12 alternatives per word), plus
//	   glued French elisions ("letranger" -> "etranger").
//	C  when A and B find nothing: drop one word, starting with words that are
//	   not in the vocabulary (shortest first), then the rarest word. Results
//	   are flagged partial.
//	R  re-rank in Go: words matched, then typos, then 25·exact + 10·starts +
//	   5·coverage + 5·title-and-author + 40·popularity. Round 4: a surname
//	   that also appears in an edition title ("… by Jane Austen") no longer
//	   costs the exact-title bonus, and the authors' alternative surnames
//	   (Wikidata, as indexed by FTS) count as author words. Fix round 1: a
//	   query that spells an author's full name scores like an exact title
//	   for that author's works; an exact title loses its 25 points when a
//	   work 20x more popular starts with the typed words (ExactRatio); "&"
//	   in a title also reads as "and"/"et", and "and"/"et" are optional in
//	   the FTS query.
//	G  collapse duplicate works: by work.grp when the file has it, otherwise
//	   by (main title, first author surname).

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Settings adopted from research/fuzzy-real/REPORT.md.
const (
	PoolSize  = 200 // FTS candidates per stage
	TypoGate  = 3   // run stage B when stage A finds fewer works than this
	MaxCorr   = 12  // corrections per word
	PopWeight = 40
	// DefaultRecentBoost: new books have few readers yet, so popularity buries
	// them. 5 points was the best of 0/5/10/20 on the test set (api/REPORT.md).
	DefaultRecentBoost = 5
	CoverWeight        = 5
	maxTokens          = 12
	rareShort          = 50 // stage C: a known word of 4 letters or fewer in fewer works than this is suspect
)

// Options for one search.
type Options struct {
	Limit int    // results returned (default 10, max 50)
	Lang  string // "en"/"eng" or "fr"/"fre": keep works with an edition in that language (needs work.langs)
	// NoGroup turns off collapsing of duplicate works.
	NoGroup bool
	// NoISBN turns off treating an ISBN-looking query as an ISBN lookup.
	NoISBN bool
	// RecentBoost adds this many ranking points (popularity is worth up to 40)
	// to works first published in RecentFrom or later. 0 means the default
	// (DefaultRecentBoost), a negative value turns it off. RecentFrom 0 means
	// three years before the current year.
	RecentBoost float64
	RecentFrom  int
	// Exclude hides works from the results as if the file did not have them
	// (used by research replays to simulate books missing from the file).
	Exclude func(id int64) bool
}

// Match explains why a work matched.
type Match struct {
	Words       int `json:"words"`        // query words matched (title or author)
	TitleWords  int `json:"title_words"`  // of which in a title
	AuthorWords int `json:"author_words"` // of which in the authors
	// AltAuthorWords: of the author words, those that matched only an
	// alternative name of an author ("dostoevsky" for "Fiódor Dostoievski").
	AltAuthorWords int    `json:"alt_author_words,omitempty"`
	Typos          int    `json:"typos"`                   // edit distance spent
	Exact          bool   `json:"exact"`                   // title words equal the main title
	Starts         bool   `json:"starts"`                  // title words start the main title
	MatchedTitle   string `json:"matched_title,omitempty"` // an edition title that matched better than the work title
	// Author: "exact" when the typed words are one of the shown authors'
	// names, "starts" when they begin it; the work then ranks as if its
	// title matched that way (fix round 1). "surname": the one typed word is
	// an author's surname; the work ranks like a title starting with it
	// (fix round 3).
	Author string `json:"author,omitempty"`
	ISBN   bool   `json:"isbn,omitempty"` // found by ISBN
}

// Work is one search result.
type Work struct {
	Rank     int64  `json:"rank"` // popularity rank in this file (1 = most popular); changes every build
	Key      string `json:"key"`  // "/works/OL123W" (or "ark:/12148/…" for a BnF-only work): the stable id to store
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	// DisplayTitle is what a result row should show: the title, plus ":
	// subtitle" when another row of the same answer has the same title
	// (the books of a series: "Dog Man: A Tale of Two Kitties"). Fix round 3.
	DisplayTitle string   `json:"display_title"`
	TitleEN      string   `json:"title_en,omitempty"` // English title when it differs from title (round-4 files)
	TitleFR      string   `json:"title_fr,omitempty"` // French title when it differs from title (round-4 files)
	Authors      []string `json:"authors"`
	Year         int      `json:"year,omitempty"`
	YearKind     string   `json:"year_kind,omitempty"` // "ancient" (author's death year) or "french_edition"; empty = from editions
	CoverID      int64    `json:"cover_id,omitempty"`
	CoverURL     string   `json:"cover_url,omitempty"`
	Pages        int      `json:"pages,omitempty"`   // typical page count across editions
	PagesN       int      `json:"pages_n,omitempty"` // editions that gave a page count
	// BestISBN is the ISBN-13 to store when the member does not pick an
	// edition (the builder's preferred edition: most read, with a cover and pages).
	BestISBN  string `json:"best_isbn,omitempty"`
	ISBNCount int    `json:"isbn_count"` // -1 when unknown
	// Genres, best first (by the builder's score), when the file has genres.
	Genres []string `json:"genres,omitempty"`
	// GenreScores holds the builder's score of each genre, in the order of
	// Genres, when the file has scores (higher = stronger evidence).
	GenreScores []int `json:"genre_scores,omitempty"`
	// GenreSource says where the genres come from: "work" (the work's
	// subjects), "editions" (its editions' subjects), "author" (the author's
	// other works: show them as suggestions, see GenreSuggested) or "bnf"
	// (BnF classification).
	GenreSource    string   `json:"genre_source,omitempty"`
	GenreSuggested bool     `json:"genre_suggested,omitempty"` // genres are a guess from the author's other books
	Themes         []string `json:"themes,omitempty"`          // separate tag type, when the file has themes
	Audience       string   `json:"audience,omitempty"`        // "kids" (Kids & YA, one combined tag) or empty
	Langs          []string `json:"langs,omitempty"`           // when the file has languages
	Also           []string `json:"also,omitempty"`            // duplicate works collapsed into this one
	Score          float64  `json:"score"`
	Match          Match    `json:"match"`

	id, grp   int64
	langMask  int
	isbnN     int
	alts      []string
	authors   string
	authorTok []string // folded surnames of every indexed author name (display + alternative names)
	ark       string
	genreSrc  int
	// For the exact-title check across candidates (demoteExact).
	titleExact bool // the score holds the exact-title bonus
	startsLike bool // the typed words begin this work's title, or spell its author's name
	// For the recent-book boost check across candidates (unboostRecent).
	boosted  bool // the score holds the recent-book boost
	litExact bool // the typed title words are the whole title, the last one not completed

	// Round 5 (search5.go).
	p5        *prep5
	allWords  bool    // every typed word matched
	asTyped   bool    // the text as typed starts a title of the work, or its author's name
	connected bool    // read as TITLE by AUTHOR, or a number written another way
	soft      bool    // ... with only the start of the title, or no author yet
	litScore  float64 // the score of the text as typed
	loose     bool    // read another way: connected, or "&" as a word, or without a glued l'
	fileAlts  int     // alts[:fileAlts] are in the file, the rest are made (ampAlts)

	diary []string // matched as the start of its title, then its author's name (rule diary): that name, as typed (namesAuthorOf)
}

// Result of a search.
type Result struct {
	Query       string              `json:"query"`
	Tokens      []string            `json:"tokens"`
	Works       []Work              `json:"works"`
	Stage       string              `json:"stage"`                 // "exact", "typo", "partial", "isbn" or "none"
	Partial     bool                `json:"partial"`               // stage C: a word was ignored; results are a guess
	Dropped     string              `json:"dropped,omitempty"`     // the ignored word
	Corrections map[string][]string `json:"corrections,omitempty"` // stage B alternatives per word
	Candidates  int                 `json:"candidates"`
	Ignored     []string            `json:"ignored,omitempty"` // options the file cannot honour
	TookMS      float64             `json:"took_ms"`
}

func ftsQuote(t string) string { return `"` + strings.ReplaceAll(t, `"`, `""`) + `"` }

func (ix *Index) run(ctx context.Context, q string, into map[int64]bool) error {
	rows, err := ix.db.QueryContext(ctx, "SELECT rowid FROM work_fts WHERE work_fts MATCH ? LIMIT ?", q, PoolSize)
	if err != nil {
		return fmt.Errorf("fts %q: %w", q, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		into[id] = true
	}
	return rows.Err()
}

func langMask(l string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(l)) {
	case "":
		return 0, true
	case "en", "eng", "english":
		return 1, true
	case "fr", "fre", "fra", "french":
		return 2, true
	}
	return 0, false
}

// Search runs one as-you-type query.
func (ix *Index) Search(ctx context.Context, q string, o Options) (*Result, error) {
	t0 := time.Now()
	if o.Limit <= 0 {
		o.Limit = 10
	}
	if o.Limit > 50 {
		o.Limit = 50
	}
	if o.RecentBoost == 0 {
		o.RecentBoost = DefaultRecentBoost
	}
	if o.RecentFrom == 0 {
		o.RecentFrom = time.Now().Year() - 3
	}
	res := &Result{Query: q, Works: []Work{}, Stage: "none"}
	defer func() { res.TookMS = ms(time.Since(t0)) }()
	mask, ok := langMask(o.Lang)
	if !ok {
		res.Ignored = append(res.Ignored, "lang: unknown value")
		mask = 0
	} else if mask != 0 && !ix.feat.Langs {
		res.Ignored = append(res.Ignored, "lang: this file has no languages")
		mask = 0
	}

	// An ISBN typed or pasted into the box: exact lookup first.
	if !o.NoISBN {
		if isbn, ok := NormalizeISBN(q); ok {
			if r, err := ix.ISBN(ctx, isbn); err == nil && r != nil {
				w := r.Work
				w.Match.ISBN = true
				res.Works = append(res.Works, w)
				SetDisplayTitles(res.Works)
				res.Stage = "isbn"
				res.Tokens = []string{isbn}
				return res, nil
			}
		}
	}

	qt := Tokens(q)
	if len(qt) > maxTokens {
		qt = qt[:maxTokens]
	}
	res.Tokens = qt
	if len(qt) == 0 {
		return res, nil
	}
	lastDone := EndsWithSeparator(q) // the last word is finished: match it whole
	if ix.rules.On() {
		return ix.searchRules(ctx, q, qt, lastDone, mask, o, res)
	}
	cands := map[int64]bool{}
	run := func(fq string) error {
		// A stale keystroke: the client aborted this request (the HTTP
		// server cancels r.Context()), so stop before the next FTS query.
		if err := ctx.Err(); err != nil {
			return err
		}
		err := ix.run(ctx, fq, cands)
		if o.Exclude != nil {
			for id := range cands {
				if o.Exclude(id) {
					delete(cands, id)
				}
			}
		}
		return err
	}

	// Stage A.
	parts := make([]string, len(qt))
	for i, t := range qt {
		parts[i] = ftsQuote(t)
		if i == len(qt)-1 && !lastDone && len([]rune(t)) >= 2 {
			parts[i] += "*"
		}
	}
	if err := run(strings.Join(parts, " AND ")); err != nil {
		return nil, err
	}
	// A 1-letter last word has no prefix index ("a"* scans ~40 ms): match it
	// as a whole word above, and also fetch the most popular works for the
	// words before it; the re-ranker then checks the letter as a prefix.
	if n := len(qt); n > 1 && !lastDone && len([]rune(qt[n-1])) == 1 {
		if err := run(strings.Join(parts[:n-1], " AND ")); err != nil {
			return nil, err
		}
	}
	// A leading article is optional: Open Library often files it apart
	// (title_prefix), so "The Summer War" is the work "Summer War".
	if n := len(qt); n > 1 && articles[qt[0]] && !(n == 2 && len([]rune(qt[1])) == 1 && !lastDone) {
		if err := run(strings.Join(parts[1:], " AND ")); err != nil {
			return nil, err
		}
	}
	// "and"/"et" are optional too: "angels and demons" is the work "Angels &
	// Demons" (the ranker reads "&" as "and"/"et", see ampAlts).
	// While "and" is typed ("angels an", "angels and"), the half-typed last
	// word is optional too, and so is a 1-letter last word after a dropped
	// "and" ("angels and d" has no prefix index for "d"; fix round 2).
	if n := len(qt); n > 1 {
		var keep []string
		dropped := false
		for i, t := range qt {
			if isAndWord(t, i == n-1 && !lastDone) {
				dropped = true
				continue
			}
			keep = append(keep, parts[i])
		}
		if dropped && len(keep) > 0 {
			if err := run(strings.Join(keep, " AND ")); err != nil {
				return nil, err
			}
			if !lastDone && len([]rune(qt[n-1])) == 1 && len(keep) > 1 {
				if err := run(strings.Join(keep[:len(keep)-1], " AND ")); err != nil {
					return nil, err
				}
			}
		}
	}
	// letterOnly: stage A found works and stage B also ran without a
	// 1-letter last word; when the best result then has no typo, the stage
	// stays "exact" ("klara and the s").
	letterOnly := false
	stage := "exact"
	if len(cands) == 0 {
		stage = "none"
	}

	// Stage B.
	if len(cands) < TypoGate {
		groups := make([]string, len(qt))
		alts := make([][]string, len(qt))
		changed := false
		for i, t := range qt {
			last := i == len(qt)-1 && !lastDone
			a := []string{parts[i]}
			var shown []string
			for _, c := range ix.vocab.Correct(t, last, MaxCorr) {
				s := ftsQuote(c.w)
				if c.prefix {
					s += "*"
				}
				a = append(a, s)
				shown = append(shown, c.w)
			}
			if last && len(t) >= minLen1 { // a finished word with a typo
				for _, c := range ix.vocab.Correct(t, false, (MaxCorr+1)/2) {
					a = append(a, ftsQuote(c.w))
					shown = append(shown, c.w)
				}
			}
			if !ix.vocab.Has(t) {
				if rest := SplitElision(t, ix.vocab.Has); rest != "" {
					a = append(a, ftsQuote(rest))
					shown = append(shown, rest)
				}
			}
			if len(a) > 1 {
				changed = true
				if res.Corrections == nil {
					res.Corrections = map[string][]string{}
				}
				res.Corrections[t] = dedupeStrings(shown)
			}
			alts[i] = a
			groups[i] = "(" + strings.Join(a, " OR ") + ")"
		}
		before := len(cands)
		if changed {
			if err := run(strings.Join(groups, " AND ")); err != nil {
				return nil, err
			}
			// A 1-letter last word after a typo ("the grat g"): as in stage A,
			// it has no prefix index and is quoted as a whole word above, so
			// also run the corrected words without it; the re-ranker checks
			// the letter as a prefix (fix round 3).
			if n := len(qt); n > 1 && !lastDone && len([]rune(qt[n-1])) == 1 && changedBefore(alts[:n-1]) {
				if err := run(strings.Join(groups[:n-1], " AND ")); err != nil {
					return nil, err
				}
				letterOnly = before > 0
			}
			if len(cands) > before {
				stage = "typo"
			}
		}
		// Stage C (fixed): drop the most suspicious word.
		if len(cands) == 0 && len(groups) > 1 {
			for _, drop := range ix.dropOrder(qt, alts, lastDone) {
				g := append(append([]string{}, groups[:drop]...), groups[drop+1:]...)
				if err := run(strings.Join(g, " AND ")); err != nil {
					return nil, err
				}
				if len(cands) > 0 {
					stage = "partial"
					res.Partial = true
					res.Dropped = qt[drop]
					qt = append(append([]string{}, qt[:drop]...), qt[drop+1:]...)
					break
				}
			}
		}
	}
	res.Stage = stage
	res.Candidates = len(cands)
	if len(cands) == 0 {
		return res, nil
	}

	ids := make([]int64, 0, len(cands))
	for id := range cands {
		ids = append(ids, id)
	}
	works, err := ix.fetch(ctx, ids, true)
	if err != nil {
		return nil, err
	}
	scored := make([]*Work, 0, len(works))
	for i, w := range works {
		if i&63 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if mask != 0 && w.langMask&mask == 0 {
			continue
		}
		ix.score(qt, lastDone, w, o)
		scored = append(scored, w)
	}
	demoteExact(scored)
	unboostRecent(scored, o.RecentBoost)
	sort.Slice(scored, func(i, j int) bool {
		a, b := scored[i], scored[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		return a.id < b.id
	})
	out := ix.group(scored, o)
	if len(out) > o.Limit {
		out = out[:o.Limit]
	}
	if letterOnly && res.Stage == "typo" && len(out) > 0 && out[0].Match.Typos == 0 {
		res.Stage = "exact"
	}
	if err := ix.finish(ctx, qt, lastDone, out); err != nil {
		return nil, err
	}
	for _, w := range out {
		res.Works = append(res.Works, *w)
	}
	SetDisplayTitles(res.Works)
	return res, nil
}

// SetDisplayTitles fills DisplayTitle: the title, with ": subtitle" when
// another of these works has the same title (folded, so "Dog Man" and "DOG
// MAN" count as the same) and this one has a subtitle that is not already in
// its title.
func SetDisplayTitles(ws []Work) {
	n := map[string]int{}
	keys := make([]string, len(ws))
	for i := range ws {
		keys[i] = strings.Join(Tokens(ws[i].Title), " ")
		n[keys[i]]++
	}
	for i := range ws {
		w := &ws[i]
		w.DisplayTitle = w.Title
		sub := strings.TrimSpace(w.Subtitle)
		if n[keys[i]] > 1 && sub != "" && !strings.Contains(strings.ToLower(w.Title), strings.ToLower(sub)) {
			w.DisplayTitle = strings.TrimRight(w.Title, " :") + ": " + sub
		}
	}
}

// isAndWord: t is "and" or "et" (the ranker reads "&" as either, see
// ampAlts), or, while it is still being typed (partial), "an".
func isAndWord(t string, partial bool) bool {
	return t == "and" || t == "et" || (partial && t == "an")
}

// changedBefore: some word got a stage-B alternative.
func changedBefore(alts [][]string) bool {
	for _, a := range alts {
		if len(a) > 1 {
			return true
		}
	}
	return false
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// dropOrder: which word to drop first in stage C.
//  1. words not in the vocabulary that got no correction, shortest first ("teh");
//  2. words not in the vocabulary that did get corrections ("mormal");
//  3. known short words (4 letters or fewer) found in fewer than 50 works, rarest first;
//  4. other known words, right to left (the word being typed goes first).
func (ix *Index) dropOrder(qt []string, alts [][]string, lastDone bool) []int {
	class := func(i int) int {
		t := qt[i]
		last := i == len(qt)-1 && !lastDone
		if ix.vocab.Has(t) || (last && ix.vocab.HasPrefix(t)) {
			if len(t) <= 4 && !last && ix.vocab.DF(t) < rareShort {
				return 2 // a rare short word is likely a typo that exists somewhere ("teh": 11 works)
			}
			return 3
		}
		if len(alts[i]) > 1 {
			return 1
		}
		return 0
	}
	out := make([]int, len(qt))
	for i := range out {
		out[i] = i
	}
	sort.SliceStable(out, func(a, b int) bool {
		x, y := out[a], out[b]
		cx, cy := class(x), class(y)
		if cx != cy {
			return cx < cy
		}
		if cx == 0 && len(qt[x]) != len(qt[y]) {
			return len(qt[x]) < len(qt[y])
		}
		if cx == 2 {
			return ix.vocab.DF(qt[x]) < ix.vocab.DF(qt[y])
		}
		return x > y
	})
	return out
}

// ---- reading rows ------------------------------------------------------------

func joinIDs(ids []int64) string {
	b := make([]byte, 0, len(ids)*8)
	for i, id := range ids {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendInt(b, id, 10)
	}
	return string(b)
}

// fetch reads work rows (and their edition titles when alts is true).
func (ix *Index) fetch(ctx context.Context, ids []int64, alts bool) ([]*Work, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	in := joinIDs(ids)
	rows, err := ix.db.QueryContext(ctx, "SELECT "+ix.workCols+" FROM work WHERE id IN ("+in+")")
	if err != nil {
		return nil, err
	}
	byID := map[int64]*Work{}
	var out []*Work
	for rows.Next() {
		w := &Work{}
		var ol, best int64
		var yk int
		if err := rows.Scan(&w.id, &ol, &w.Title, &w.authors, &w.Year, &w.CoverID, &w.Pages, &w.PagesN, &w.grp, &w.langMask, &w.isbnN, &w.ark,
			&w.Subtitle, &best, &w.Audience, &w.genreSrc, &yk, &w.TitleEN, &w.TitleFR); err != nil {
			rows.Close()
			return nil, err
		}
		if best > 0 {
			w.BestISBN = strconv.FormatInt(best, 10)
		}
		w.Audience = audience(w.Audience)
		w.YearKind = yearKind(yk)
		w.Rank = w.id
		w.Key = WorkKey(ol, w.ark)
		w.Authors = SplitAuthors(w.authors)
		if w.CoverID > 0 {
			w.CoverURL = CoverURL(w.CoverID, "M")
		}
		byID[w.id] = w
		out = append(out, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if alts && ix.feat.AltTitles {
		rows, err := ix.db.QueryContext(ctx, "SELECT work, title FROM alt_title WHERE work IN ("+in+")")
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var t string
			rows.Scan(&id, &t)
			if w := byID[id]; w != nil {
				w.alts = append(w.alts, t)
			}
		}
		rows.Close()
	}
	if alts {
		for _, w := range out {
			w.fileAlts = len(w.alts)
			w.alts = append(w.alts, ampAlts(w.Title, w.alts)...)
		}
	}
	if alts && ix.feat.AuthorAlt {
		if err := ix.authorTokens(ctx, in, byID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// audience maps the file's audience to the API's one combined tag (owner,
// after round 3: "Kids & YA"). Round-3 files say "children" or "ya", round-4
// files "kids".
func audience(a string) string {
	switch a {
	case "kids", "children", "ya":
		return "kids"
	}
	return ""
}

func yearKind(k int) string {
	switch k {
	case 1:
		return "ancient"
	case 2:
		return "french_edition"
	}
	return ""
}

// genreSource names work.genre_src (the builder's meta "schema" line).
func genreSource(src int) string {
	switch src {
	case 1:
		return "work"
	case 2:
		return "editions"
	case 3:
		return "author"
	case 4:
		return "bnf"
	}
	return ""
}

// shownAuthors: authors shown per work (the builder's display string).
const shownAuthors = 3

// maxAuthCache bounds the author-token cache (entries); it is simply emptied
// when full.
const maxAuthCache = 200000

// authorTokens gives each work the folded surnames of every author name the
// FTS index holds for it: the authors' names and their alternative names
// (Wikidata), so "dostoevsky" is not charged as typos against the display
// name "Fiódor Dostoievski" (REVIEW H2). Tokens are cached per author.
func (ix *Index) authorTokens(ctx context.Context, in string, byID map[int64]*Work) error {
	// Only the shown authors (the file lists up to 5 and shows 3): a 4th or
	// 5th contributor's names would pull anthologies up for an author's name.
	rows, err := ix.db.QueryContext(ctx, "SELECT work, author FROM work_author WHERE work IN ("+in+") AND pos <= "+strconv.Itoa(shownAuthors))
	if err != nil {
		return err
	}
	byWork := map[int64][]int64{}
	got := map[int64][]string{}
	var need []int64
	ix.authMu.Lock()
	for rows.Next() {
		var w, a int64
		if rows.Scan(&w, &a) != nil {
			continue
		}
		byWork[w] = append(byWork[w], a)
		if _, ok := got[a]; ok {
			continue
		}
		if t, ok := ix.authTok[a]; ok {
			got[a] = t
		} else {
			got[a] = nil
			need = append(need, a)
		}
	}
	ix.authMu.Unlock()
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(need) > 0 {
		names := map[int64][]string{}
		ain := joinIDs(need)
		rows, err := ix.db.QueryContext(ctx, "SELECT id, coalesce(name,'') FROM author WHERE id IN ("+ain+") UNION ALL SELECT author, name FROM author_alt WHERE author IN ("+ain+")")
		if err != nil {
			return err
		}
		for rows.Next() {
			var a int64
			var n string
			if rows.Scan(&a, &n) == nil {
				names[a] = append(names[a], n)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, a := range need {
			seen := map[string]bool{}
			toks := []string{}
			for _, n := range names[a] {
				// Only surnames: first names ("anne", "paul", "john") of
				// alternative names would match title words of other books.
				if t := surname(n); t != "" && !seen[t] {
					seen[t] = true
					toks = append(toks, t)
				}
			}
			got[a] = toks
		}
		ix.authMu.Lock()
		if len(ix.authTok)+len(need) > maxAuthCache {
			ix.authTok = map[int64][]string{}
		}
		for _, a := range need {
			ix.authTok[a] = got[a]
		}
		ix.authMu.Unlock()
	}
	for wid, as := range byWork {
		if w := byID[wid]; w != nil {
			for _, a := range as {
				w.authorTok = append(w.authorTok, got[a]...)
			}
		}
	}
	return nil
}

// CoverURL links an Open Library cover id (size S, M or L). Covers are never copied.
func CoverURL(id int64, size string) string {
	return "https://covers.openlibrary.org/b/id/" + strconv.FormatInt(id, 10) + "-" + size + ".jpg"
}

// SplitAuthors splits the file's "A & B" author string.
func SplitAuthors(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range strings.Split(s, " & ") {
		a = strings.TrimSpace(a)
		if a != "" && !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// surname: "Mauvignier, Laurent" -> "mauvignier", "Kazuo Ishiguro" -> "ishiguro".
func surname(author string) string {
	if i := strings.Index(author, ","); i > 0 {
		rest := strings.TrimSpace(author[i+1:])
		if t := Tokens(rest); len(t) > 0 && t[0] != "jr" && t[0] != "sr" {
			if s := Tokens(author[:i]); len(s) > 0 {
				return s[len(s)-1]
			}
		}
		author = author[:i]
	}
	t := Tokens(author)
	if len(t) == 0 {
		return ""
	}
	return t[len(t)-1]
}

// ---- ranking ------------------------------------------------------------------

type docToks struct {
	title, author []string
	// authorAlt: every indexed author name (alternative names included).
	// These count only as whole words, never as prefixes or with typos:
	// alternative names are many and noisy ("Author of Sense and
	// sensibility"), and as prefixes they let half-typed title words match
	// unrelated authors.
	authorAlt []string
	key       []string
}

// minAltLen: alternative author surnames count only for typed words of at
// least this many bytes ("liu", "eco"), and never for an article.
const minAltLen = 3

// authorDist: matchTok over the display authors, then an exact whole-word
// match over every indexed author surname; alt says the word matched only
// through an alternative name.
func (dt *docToks) authorDist(q string, last bool) (d int, alt bool) {
	d, _ = matchTok(q, last, dt.author)
	if d > 0 && len(q) >= minAltLen && !articles[q] {
		for _, t := range dt.authorAlt {
			if t == q {
				return 0, true
			}
		}
	}
	return d, false
}

// ampAlts: titles with "&" also as typed with "and" or "et" ("Angels &
// Demons" is "angels and demons"). The round-4 files cut most alternative
// titles, including the "and" spellings round 3 had.
func ampAlts(title string, alts []string) []string {
	var out []string
	for _, t := range append([]string{title}, alts...) {
		if strings.Contains(t, "&") {
			out = append(out, strings.Join(strings.Fields(strings.ReplaceAll(t, "&", " and ")), " "),
				strings.Join(strings.Fields(strings.ReplaceAll(t, "&", " et ")), " "))
		}
	}
	return out
}

func docTokens(w *Work) docToks {
	t := Tokens(w.Title)
	alt := append(Joined(w.Title), NumberAlts(t)...)
	for _, at := range w.alts {
		alt = append(alt, Tokens(at)...)
	}
	a := Tokens(w.authors)
	a = append(a, Joined(w.authors)...)
	return docToks{title: append(t, alt...), author: a, authorAlt: w.authorTok, key: MainKey(w.Title)}
}

// matchTok: best (distance, matched doc token) of q against doc tokens.
func matchTok(q string, last bool, toks []string) (int, string) {
	bd, bt := 99, ""
	md := maxTypos(len(q))
	for _, t := range toks {
		if t == q {
			return 0, t
		}
		if last && strings.HasPrefix(t, q) {
			if bd > 0 || len(t) < len(bt) {
				bd, bt = 0, t // prefer the shortest completion
			}
			continue
		}
		if md > 0 && t[0] == q[0] {
			d := osa(q, t, md)
			if last {
				if pd, _ := prefixDist(q, t, md); pd < d {
					d = pd
				}
			}
			if d <= md && d < bd {
				bd, bt = d, t
			}
		}
	}
	return bd, bt
}

// titleMatch compares the query's title words with a title key.
func titleMatch(qTitle, key []string) (exact, starts bool, cover float64) {
	if len(qTitle) > 1 && articles[qTitle[0]] {
		qTitle = qTitle[1:]
	}
	if len(qTitle) == 0 || len(key) == 0 {
		return
	}
	eq := len(qTitle) == len(key)
	st := len(qTitle) <= len(key)
	for i := range qTitle {
		if i >= len(key) || qTitle[i] != key[i] {
			eq = false
			if i < len(key) && i == len(qTitle)-1 && strings.HasPrefix(key[i], qTitle[i]) {
				continue
			}
			st = false
		}
	}
	return eq, st, math.Min(1, float64(len(qTitle))/float64(len(key)))
}

// titleFit is how well some query words fit a work's titles.
type titleFit struct {
	exact, starts bool
	cover         float64
	matched       string // edition title that gave the fit, if not the work title
}

func (f titleFit) points() float64 {
	return 25*b2f(f.exact) + 10*b2f(f.starts) + CoverWeight*f.cover
}

// fitTitle compares the query's title words with the work title, then with
// its edition titles (e.g. the English title of a French work).
func fitTitle(qTitle []string, key []string, alts []string) titleFit {
	var f titleFit
	f.exact, f.starts, f.cover = titleMatch(qTitle, key)
	if !f.exact {
		for _, at := range alts {
			if e, s, c := titleMatch(qTitle, MainKey(at)); e || (s && !f.starts) {
				f.exact, f.starts, f.cover = e, s, c
				f.matched = at
				if e {
					break
				}
			}
		}
	}
	return f
}

func (ix *Index) score(qt []string, lastDone bool, w *Work, o Options) {
	dt := docTokens(w)
	var m Match
	// Each word goes to the title or the authors, whichever it matches with
	// fewer typos. Words at either end of the query that match both equally
	// well ("austen" when an edition is titled "Pride and Prejudice by Jane
	// Austen") are also tried as author words, and the way that fits a title
	// better wins (REVIEW H1): typing the surname must not cost the main work
	// its exact-title bonus. Author words include the surnames of every
	// indexed author name (REVIEW H2, see authorDist).
	type word struct {
		tok       string // matched title token
		both, alt bool   // also matches an author (alt: only an alternative name)
	}
	var tw []word
	lastInTitle := false // the half-typed last word is a title word, typed without typos
	for i, q := range qt {
		last := i == len(qt)-1 && !lastDone
		d1, t1 := matchTok(q, last, dt.title)
		d2, alt := dt.authorDist(q, last)
		switch {
		case d1 <= d2 && d1 < 99:
			m.Words++
			m.TitleWords++
			m.Typos += d1
			tw = append(tw, word{t1, d1 == d2, alt})
			lastInTitle = last && d1 == 0
		case d2 < 99:
			m.Words++
			m.AuthorWords++
			m.Typos += d2
			if alt {
				m.AltAuthorWords++
			}
		}
	}
	// An unmatched leading article costs half a word (see Search): enough to
	// keep "Summer War" (filed without its "The") near the top, while works
	// that do have the article still win.
	words := float64(m.Words)
	if len(qt) > 1 && articles[qt[0]] {
		if d1, _ := matchTok(qt[0], false, dt.title); d1 != 0 {
			if d2, _ := dt.authorDist(qt[0], false); d2 != 0 {
				words += 0.5
			}
		}
	}
	qTitle := make([]string, 0, len(tw))
	nBoth := 0
	for _, x := range tw {
		qTitle = append(qTitle, x.tok)
		if x.both {
			nBoth++
		}
	}
	fit := fitTitle(qTitle, dt.key, w.alts)
	// The half-typed last word was completed with the shortest title token
	// that starts with it, from any of the work's titles: "pre" became
	// "prejuges" (from "Orgueil et préjugés") and "mo" became "mocking" (from
	// "To kill a Mocking Bird"), so "pride and pre" lost the exact title
	// "Pride and Prejudice" to a less popular duplicate (fix round 2). Try
	// every completion and keep the one that fits a title best.
	if n := len(tw); lastInTitle && !fit.exact && tw[n-1].tok != qt[len(qt)-1] {
		q := qt[len(qt)-1]
		best := fit.points()
		for _, t := range dt.title {
			if t == tw[n-1].tok || !strings.HasPrefix(t, q) {
				continue
			}
			qTitle[n-1] = t
			if f2 := fitTitle(qTitle, dt.key, w.alts); f2.points() > best {
				best, fit, tw[n-1].tok = f2.points(), f2, t
				if f2.exact {
					break
				}
			}
		}
		qTitle[n-1] = tw[n-1].tok
	}
	bothBonus := 5 * b2f(m.AuthorWords > 0 && m.TitleWords > 0)
	if nBoth > 0 && !fit.exact {
		// The other ways: the surname is typed after the title ("dune
		// herbert") or before it ("herbert dune"), so try giving the last k,
		// or the first k, of the words that match both to the authors, as
		// long as they form a run at that end of the title words (after the
		// title, only when the rest is then the exact title). A word
		// inside the title ("and" in "pride and prejudice", which an
		// alternative name "Author of Sense and sensibility" also has) stays
		// a title word.
		type cut struct{ from, to int } // tw[from:to] moves to the authors
		var cuts []cut
		// A surname still being typed needs 3 letters ("gone g" is not yet
		// "Gone" by G…).
		shortLast := !lastDone && len(qt) > 0 && len([]rune(qt[len(qt)-1])) < 3
		for k := 1; k <= len(tw) && tw[len(tw)-k].both && !shortLast; k++ {
			cuts = append(cuts, cut{len(tw) - k, len(tw)})
		}
		for k := 1; k <= len(tw) && tw[k-1].both; k++ {
			cuts = append(cuts, cut{0, k})
		}
		best, bestN, bestCut := fit.points()+bothBonus, 0, cut{}
		for _, c := range cuts {
			n := c.to - c.from
			if n >= len(tw) {
				continue // no title words left
			}
			rest := make([]string, 0, len(tw)-n)
			for i, x := range tw {
				if i < c.from || i >= c.to {
					rest = append(rest, x.tok)
				}
			}
			f2 := fitTitle(rest, dt.key, w.alts)
			if c.to == len(tw) && c.from > 0 && !f2.exact {
				// A trailing surname must make the title exact: otherwise
				// "malcolm gladwell" would rank "Malcolm Gladwell Collected"
				// up as the title "Malcolm" by Gladwell.
				continue
			}
			p := f2.points() + 5
			if p > best || (p == best && bestN > 0 && n < bestN) {
				best, bestN, bestCut, fit = p, n, c, f2
			}
		}
		if bestN > 0 {
			bothBonus = 5
			m.TitleWords -= bestN
			m.AuthorWords += bestN
			for _, x := range tw[bestCut.from:bestCut.to] {
				if x.alt {
					m.AltAuthorWords++
				}
			}
		}
	}
	m.Exact, m.Starts, m.MatchedTitle = fit.exact, fit.starts, fit.matched
	bonus := fit.points() + bothBonus
	w.titleExact = fit.exact
	w.startsLike = fit.starts
	// The whole query spells one of the authors' names: rank the work as if
	// its title matched that well, so "stephen king" shows It before the
	// books titled "Stephen King" (fix round 1). Popularity then decides.
	if af := authorFit(qt, lastDone, w.Authors); af.exact || af.starts {
		w.startsLike = true
		if p := af.points(); p > bonus {
			bonus = p
			w.titleExact = false
			m.Author = "starts"
			if af.exact {
				m.Author = "exact"
			}
			m.TitleWords, m.AuthorWords = 0, m.Words
			m.Exact, m.Starts, m.MatchedTitle = false, false, ""
		}
	}
	// The one typed word is an author's surname ("tolkien"): no points, but
	// the work may take the exact-title bonus from a book titled with the
	// surname that is ExactRatio times less popular (demoteExact; fix round
	// 3). It then still needs to be about 150 times as popular to come first
	// (the title keeps 10 + 5 points for starting with the word).
	if !w.startsLike && len(qt) == 1 && m.AuthorWords == 1 && isSurnameOf(qt[0], w.Authors) {
		w.startsLike = true
		m.Author = "surname"
	}
	pop := 1 - math.Log(float64(w.id))/math.Log(float64(max(ix.n, 2)))
	w.boosted = o.RecentBoost > 0 && w.Year >= o.RecentFrom
	if w.boosted {
		pop += o.RecentBoost / PopWeight
	}
	// The typed title words are the whole title as typed: "wild" is Wild,
	// while Wildfire is only exact by completing the half-typed "wild".
	w.litExact = w.titleExact && (lastDone || !lastInTitle || len(tw) == 0 || tw[len(tw)-1].tok == qt[len(qt)-1])
	add := bonus + PopWeight*pop
	// Words matched first, then fewer typos, then the additive part (< 100).
	w.Score = math.Round((1000*words/float64(len(qt))-100*float64(m.Typos)+add)*100) / 100
	w.Match = m
}

// authorFit: how well the whole query spells one of the shown authors'
// names, with two or more typed words. exact: the typed words are the name
// ("stephen king"; initials may be typed joined or left out: "jrr tolkien",
// "ursula le guin"). starts: they begin the name, the last one while it is
// being typed ("stephen ki"). Only words spelled as in the name count; typos
// never do.
func authorFit(qt []string, lastDone bool, authors []string) titleFit {
	var best titleFit
	n := len(qt)
	if n < 2 {
		return best
	}
	for i, a := range authors {
		if i >= shownAuthors {
			break
		}
		for _, v := range nameVariants(a) {
			var f titleFit
			if n <= len(v) {
				ok := true
				for j := 0; j < n-1 && ok; j++ {
					ok = qt[j] == v[j]
				}
				if !ok {
					continue
				}
				switch {
				case qt[n-1] == v[n-1]:
					f = titleFit{exact: n == len(v), starts: true, cover: float64(n) / float64(len(v))}
				case !lastDone && strings.HasPrefix(v[n-1], qt[n-1]):
					f = titleFit{starts: true, cover: float64(n) / float64(len(v))}
				}
			}
			if f.points() > best.points() {
				best = f
			}
		}
	}
	return best
}

// minSurname: a one-word query counts as an author's surname only from this
// many letters on.
const minSurname = 4

// isSurnameOf: q is the surname of one of the shown authors ("tolkien",
// "orwell", "dickens"). Such a work gets no ranking points for it (fix round
// 1 gave the surname alone an exact title's points, which cost 0.4 points of
// "first after the title" in the replay; a title's points also let "ende" and
// "rosen" put Michael Ende and Michael Rosen before Ender's Game and
// Rosencrantz): it only lets the author's popular books take the exact-title
// bonus from a much less popular book titled with the surname (fix round 3).
func isSurnameOf(q string, authors []string) bool {
	if len(q) < minSurname || articles[q] {
		return false
	}
	for i, a := range authors {
		if i >= shownAuthors {
			break
		}
		for _, v := range nameVariants(a) {
			if len(v) > 1 && v[len(v)-1] == q {
				return true
			}
		}
	}
	return false
}

// nameVariants: the folded words of an author name ("Tolkien, J. R. R." is
// read as "J. R. R. Tolkien"), also with its initials joined ("jrr tolkien")
// and left out ("tolkien"; "ursula le guin").
func nameVariants(name string) [][]string {
	if i := strings.Index(name, ","); i > 0 {
		if rest := Tokens(name[i+1:]); len(rest) > 0 && rest[0] != "jr" && rest[0] != "sr" {
			name = name[i+1:] + " " + name[:i]
		}
	}
	t := Tokens(name)
	if len(t) == 0 {
		return nil
	}
	out := [][]string{t}
	var joined, bare []string
	ini := ""
	for _, x := range t {
		if len([]rune(x)) == 1 {
			ini += x
			continue
		}
		if ini != "" {
			joined = append(joined, ini)
			ini = ""
		}
		joined = append(joined, x)
		bare = append(bare, x)
	}
	if ini != "" {
		joined = append(joined, ini)
	}
	if len(joined) < len(t) {
		out = append(out, joined)
	}
	if len(bare) > 0 && len(bare) < len(t) {
		out = append(out, bare)
	}
	return out
}

// ExactRatio: an exact title match keeps its bonus only when no candidate
// that matched as many typed words with no more typos, and whose title
// starts with the typed words (or whose author's name they spell), is more
// than this many times as popular (fix round 1). Otherwise a box set titled
// "Harry Potter" (rank 982) or a play titled "The Diary of Anne Frank" (rank
// 2,196) beats the book itself (rank 1, rank 109): the 25-point exact bonus
// is worth a popularity ratio of about 4,000. 20 was chosen on the strict
// replay among 5, 10, 20, 50 and 100 (research/api-eval/fix1/experiments.txt).
var ExactRatio int64 = 20

// demoteExact removes the exact-title bonus where ExactRatio says so, and
// where it is a version by others of a better known book that the rule diary
// recognises (namesAuthorOf).
func demoteExact(ws []*Work) {
	if ExactRatio <= 0 {
		return
	}
	type tier struct{ words, typos int }
	best := map[tier]int64{}
	for _, w := range ws {
		if !w.startsLike {
			continue
		}
		t := tier{w.Match.Words, w.Match.Typos}
		if b, ok := best[t]; !ok || w.id < b {
			best[t] = w.id
		}
	}
	for _, w := range ws {
		if !w.titleExact {
			continue
		}
		for t, id := range best {
			if t.words >= w.Match.Words && t.typos <= w.Match.Typos && id*ExactRatio < w.id {
				w.Score = math.Round((w.Score-25)*100) / 100
				w.titleExact = false
				break
			}
		}
		if w.titleExact && namesAuthorOf(w, ws) {
			w.Score = math.Round((w.Score-25)*100) / 100
			w.titleExact = false
		}
	}
}

// namesAuthorOf: the exact title w ends with the name of the author of a better
// known candidate, and the file credits that author on w, but not first: the
// play "The Diary of Anne Frank" by Goodrich, Hackett and Anne Frank beside "The
// Diary of a Young Girl" by Anne Frank. The candidate must be one the rule diary
// recognises, by two words of the name or more (the whole name once w's whole
// title is typed), and match the typed words as well. How many times better
// known it is does not matter: with ExactRatio alone the order hung on the exact
// rank of the play (2,186 in one file, 2,175 in the next, the limit 20 x 109 =
// 2,180). The exact title stays first when it is the author's own ("Letters of
// Sigmund Freud") or a book about the author ("Tales of Mark Twain" by Peg Hall).
func namesAuthorOf(w *Work, ws []*Work) bool {
	if w.p5 == nil || len(w.p5.authors) < 2 { // nil: the rules of round 5 are off
		return false
	}
	for _, d := range ws {
		if len(d.diary) > 1 && d.id < w.id && d.Match.Words >= w.Match.Words && d.Match.Typos <= w.Match.Typos &&
			(!w.litExact || authorFit(d.diary, false, d.p5.authors).exact) &&
			!spellsAuthor(d.diary, false, w.p5.authors[:1]) && spellsAuthor(d.diary, false, w.p5.authors[1:]) {
			return true
		}
	}
	return false
}

// unboostRecent removes the recent-book boost from a work that ranks above
// another candidate only because of the boost, when that candidate matches
// the typed words as well (as many words, no more typos) and should come
// first (fix round 3; review 4: "le mage du kremlin", "wild", "boy", "we",
// "choke"):
//   - its title is exactly the typed title and the boosted work's is not
//     ("wild": Wild before Wildfire, 2023);
//   - or it is the most popular candidate with the same main title and is
//     not recent itself (the novel Le mage du Kremlin, 2022, before the 2026
//     comic; Elon Musk by Vance, 2015, before Isaacson's, 2023).
//
// The boost then only orders works that match equally well. A recent work
// that ranks below the original anyway keeps its boost ("heir": Heir, 2024,
// stays above older books named The Heir that are less popular than Kiera
// Cass's).
func unboostRecent(ws []*Work, boost float64) {
	if boost <= 0 {
		return
	}
	var exact []*Work
	first := map[string]*Work{} // main title -> most popular candidate
	keys := map[*Work]string{}
	hasBoost := false
	for _, w := range ws {
		if w.boosted {
			hasBoost = true
		}
		if w.litExact && w.titleExact {
			exact = append(exact, w)
		}
		k := strings.Join(MainKey(w.Title), " ")
		keys[w] = k
		if f := first[k]; k != "" && (f == nil || w.id < f.id) {
			first[k] = w
		}
	}
	if !hasBoost {
		return
	}
	asGood := func(x, w *Work) bool {
		return x != w && x.Match.Words >= w.Match.Words && x.Match.Typos <= w.Match.Typos
	}
	// above: a ranks above b with score sa (the sort in Search).
	above := func(sa float64, a, b *Work) bool {
		return sa > b.Score || (sa == b.Score && a.id < b.id)
	}
	onlyByBoost := func(w, x *Work) bool {
		return above(w.Score, w, x) && !above(w.Score-boost, w, x)
	}
	for _, w := range ws {
		if !w.boosted {
			continue
		}
		drop := false
		if !w.litExact {
			for _, x := range exact {
				if asGood(x, w) && onlyByBoost(w, x) {
					drop = true
					break
				}
			}
		}
		if x := first[keys[w]]; !drop && x != nil && x != w && !x.boosted && asGood(x, w) && onlyByBoost(w, x) {
			drop = true
		}
		if drop {
			w.boosted = false
			w.Score = math.Round((w.Score-boost)*100) / 100
		}
	}
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// group collapses duplicate works. The row sits where the group's best
// score puts it and shows the group's most popular work (lowest rank) among
// those that match the typed words as well as the best-scored one (as many
// words, no more typos), with that best score (fix round 2): a reader
// edition or a graphic novel scored a little higher must not stand in for
// Pride and Prejudice or To Kill a Mockingbird. A member that matches more
// words ("to kill a mockingbird graphic novel") keeps the row.
func (ix *Index) group(ws []*Work, o Options) []*Work {
	if o.NoGroup {
		return ws
	}
	type slot struct {
		i    int   // position in out
		head *Work // best-scored member
	}
	keep := map[string]slot{}
	var out []*Work
	for _, w := range ws {
		var k string
		if ix.feat.Groups {
			// The builder's grp joins titles by MainKey, which drops a
			// trailing volume number, so "Monstress, Vol. 1" and "Vol. 8"
			// share a group. Separate books of a series stay separate
			// (owner, after round 3): split the group by volume number.
			k = "g" + strconv.FormatInt(w.grp, 10)
			if v := VolumeOf(w.Title); v != "" {
				k += "|v" + v
			}
		} else {
			t := Tokens(MainTitle(w.Title))
			if len(t) > 1 && articles[t[0]] {
				t = t[1:]
			}
			s := ""
			if len(w.Authors) > 0 {
				s = surname(w.Authors[0])
			}
			if len(t) == 0 || s == "" {
				out = append(out, w)
				continue
			}
			k = strings.Join(t, " ") + "|" + s
		}
		if sl, ok := keep[k]; ok {
			cur := out[sl.i]
			if w.id < cur.id && w.Match.Words >= sl.head.Match.Words && w.Match.Typos <= sl.head.Match.Typos {
				w.Also = append(cur.Also, cur.Key)
				cur.Also = nil
				w.Score = sl.head.Score
				out[sl.i] = w
			} else {
				cur.Also = append(cur.Also, w.Key)
			}
			continue
		}
		keep[k] = slot{len(out), w}
		out = append(out, w)
	}
	return out
}

// finish fills ISBN counts, languages, genres (best first) and themes of the
// returned works.
func (ix *Index) finish(ctx context.Context, qt []string, lastDone bool, ws []*Work) error {
	for _, w := range ws {
		switch {
		case ix.feat.ISBNCount == "column":
			w.ISBNCount = w.isbnN
		default:
			w.ISBNCount = ix.isbnCount(ctx, w.id)
		}
		if ix.feat.Langs {
			if w.langMask&1 != 0 {
				w.Langs = append(w.Langs, "eng")
			}
			if w.langMask&2 != 0 {
				w.Langs = append(w.Langs, "fre")
			}
		}
	}
	if len(ws) == 0 {
		return nil
	}
	ids := make([]int64, len(ws))
	byID := map[int64]*Work{}
	for i, w := range ws {
		ids[i] = w.id
		byID[w.id] = w
	}
	if ix.feat.Genres {
		ix.genres(ctx, joinIDs(ids), byID)
		for _, w := range ws {
			if len(w.Genres) > 0 {
				w.GenreSource = genreSource(w.genreSrc)
				w.GenreSuggested = w.genreSrc == 3
			}
		}
	}
	if ix.feat.Themes {
		rows, err := ix.db.QueryContext(ctx, "SELECT wt.work, t.name FROM work_theme wt JOIN theme t ON t.id = wt.theme WHERE wt.work IN ("+joinIDs(ids)+") ORDER BY wt.work, t.id")
		if err == nil {
			for rows.Next() {
				var id int64
				var name sql.NullString
				if rows.Scan(&id, &name) == nil && name.Valid {
					if w := byID[id]; w != nil {
						w.Themes = append(w.Themes, name.String)
					}
				}
			}
			rows.Close()
		}
	}
	return ctx.Err()
}

// genres reads work_genre, best score first when the file has scores. An
// unexpected layout degrades to no genres; it must not break search.
func (ix *Index) genres(ctx context.Context, in string, byID map[int64]*Work) {
	kind := "'genre'"
	if ix.feat.GenreKind {
		kind = "coalesce(wg.kind,'genre')"
	}
	order := " ORDER BY wg.work, wg.genre"
	score := "-1"
	if ix.feat.GenreScore {
		order = " ORDER BY wg.work, wg.score DESC, wg.genre"
		score = "coalesce(wg.score,0)"
	}
	q := "SELECT wg.work, wg.genre, " + kind + ", " + score + " FROM work_genre wg WHERE wg.work IN (" + in + ")" + order
	if ix.feat.GenreTable {
		q = "SELECT wg.work, g.name, " + kind + ", " + score + " FROM work_genre wg JOIN genre g ON g.id = wg.genre WHERE wg.work IN (" + in + ")" + order
	}
	rows, err := ix.db.QueryContext(ctx, q)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name, k sql.NullString
		var sc int
		if rows.Scan(&id, &name, &k, &sc) != nil || !name.Valid {
			continue
		}
		if w := byID[id]; w != nil {
			if k.String == "theme" {
				w.Themes = append(w.Themes, name.String)
			} else {
				w.Genres = append(w.Genres, name.String)
				if sc >= 0 {
					w.GenreScores = append(w.GenreScores, sc)
				}
			}
		}
	}
}
