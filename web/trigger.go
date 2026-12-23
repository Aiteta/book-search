package web

import (
	"strings"
	"unicode"

	"github.com/Aiteta/book-search/search"
)

// Hint tells the client whether to search online for the query it just
// showed local results for (research/online/REPORT.md). The client starts
// the online search only when Suggest is true AND the member has not typed
// anything for AfterMS milliseconds (0 = at once). Any keystroke resets the
// timer and aborts an online search already started for older text. The
// "Not here? Search online" row is shown whatever the hint says.
type Hint struct {
	Suggest bool   `json:"suggest"`
	Reason  string `json:"reason"`   // see the Reason* constants
	AfterMS int    `json:"after_ms"` // typing pause to wait before calling /web
}

// Reasons. Suggest is true for the first group.
const (
	ReasonISBNMiss   = "isbn_miss"   // a valid ISBN the file does not have: search at once
	ReasonNoResults  = "no_results"  // nothing local
	ReasonFewResults = "few_results" // fewer than FewResults local results
	ReasonPartial    = "partial"     // local results ignore one of the typed words
	ReasonTypo       = "typo"        // the best local result needed a spelling correction
	ReasonNoTitle    = "no_title"    // no top result's title starts with the typed title words
	ReasonObscure    = "obscure"     // every top result is an obscure work

	ReasonOK          = "ok"           // local results look right
	ReasonISBNHit     = "isbn_hit"     // the ISBN is in the file
	ReasonISBNPartial = "isbn_partial" // digits being typed: not a complete, valid ISBN yet
	ReasonTooShort    = "too_short"    // too few letters to be worth a web call
	ReasonOffline     = "offline"      // online lookups are off on this server
)

// TriggerConfig holds the thresholds. Zero values get the defaults, which
// were tuned on the typing replay (research/online/REPORT.md).
type TriggerConfig struct {
	PauseMS    int // typing pause before a text search goes online (default 700)
	MinChars   int // letters and digits needed before a text query may go online (default 4)
	FewResults int // fewer local results than this is weak (default 3)
	// TitleTop: when > 0, the query is also weak if none of the first
	// TitleTop results has a title that starts with (or equals) the typed
	// title words without a spelling correction (default 3). -1 turns it off.
	TitleTop int
	// NoTypo / NoPartial turn those two signals off (for the tuning grid).
	NoTypo, NoPartial bool
	// FewAlways counts few results as weak even when one of them has a title
	// that starts with the typed title words (the owner's first draft). Off
	// by default: a long, exact query naturally has few results, and the
	// book is then usually the first of them.
	FewAlways bool
	// ObscureRank: when > 0, the query is also weak if each of the first 3
	// results ranks below this in popularity (file row id; 1 = most
	// popular). Members mostly add books people read, so a list of obscure
	// works suggests the wanted book is missing.
	ObscureRank int64
	// NoAuthor turns the author exception off. With it on (the default),
	// few_results and no_title do not fire when one of the first TitleTop
	// results (3) matched every typed word in its authors' names without a
	// spelling correction: the member typed an author ("colleen hoover") and
	// sees that author's books.
	NoAuthor bool
	// NoAuthorFirst turns the author-first case of that exception off. With
	// it on (the default), the exception also holds when the member typed a
	// surname, then the start of a title: a top-3 result without a spelling
	// correction matched every typed word, the first typed word is the last
	// word of one of its authors' names (the surname), and at least one word
	// matched a title ("tolkien the", "camus la", "hannah the nightingale").
	// A title that starts with a first name ("Alexander", "John of John")
	// does not count.
	NoAuthorFirst bool
	// NoTypoTitle turns the one-typo title match off. With it on (the
	// default), a first result with exactly one spelling correction in its
	// title counts as a title match ("harry poter", "the hobit", "lord of
	// the rigns"): the typo, few_results and no_title signals stay quiet.
	// See typoTitle for when the correction counts. TypoTitleRank > 0 also
	// asks that the result be one of that many most popular works (default:
	// any rank; the file tiers share one popularity order).
	NoTypoTitle   bool
	TypoTitleRank int64
}

// DefaultTrigger is the tuned configuration.
var DefaultTrigger = TriggerConfig{PauseMS: 700, MinChars: 4, FewResults: 3, TitleTop: 3}

func (c TriggerConfig) withDefaults() TriggerConfig {
	if c.PauseMS <= 0 {
		c.PauseMS = DefaultTrigger.PauseMS
	}
	if c.MinChars <= 0 {
		c.MinChars = DefaultTrigger.MinChars
	}
	if c.FewResults <= 0 {
		c.FewResults = DefaultTrigger.FewResults
	}
	if c.TitleTop == 0 {
		c.TitleTop = DefaultTrigger.TitleTop
	}
	return c
}

// QueryChars counts the letters and digits in a query (spaces and
// punctuation do not count).
func QueryChars(q string) int {
	n := 0
	for _, r := range q {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

// isbnish: only digits, hyphens, spaces and X (an ISBN being typed or
// pasted), returning the digit count. Titles made of digits only ("1984",
// "2666") have fewer than 5 digits and stay text.
func isbnish(q string) (digits int, ok bool) {
	q = strings.TrimSpace(q)
	if q == "" {
		return 0, false
	}
	for _, r := range q {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '-' || r == ' ' || r == 'x' || r == 'X':
		default:
			return 0, false
		}
	}
	return digits, digits >= 5
}

// LooksLikeISBN: only digits, hyphens, spaces and X, with at least 10 digits.
func LooksLikeISBN(q string) bool {
	d, ok := isbnish(q)
	return ok && d >= 10
}

// Decide computes the hint for a query and the local result shown for it.
// It is a pure function of its inputs (no I/O), so a client could run the
// same rules itself. limit is the number of results the client asked for
// (0 = the default 10).
func Decide(q string, r *search.Result, limit int, cfg TriggerConfig) Hint {
	cfg = cfg.withDefaults()
	if limit <= 0 {
		limit = 10
	}
	// ISBNs: a complete, valid ISBN goes online at once when the file lacks
	// it; digits still being typed never do.
	if d, ok := isbnish(q); ok {
		isbn, valid := search.NormalizeISBN(q)
		switch {
		case valid && r != nil && r.Stage == "isbn" && len(r.Works) > 0:
			return Hint{Reason: ReasonISBNHit}
		case valid && d == 10 && (strings.HasPrefix(isbn[3:], "978") || strings.HasPrefix(isbn[3:], "979")):
			// Ten digits starting 978/979 are more likely the first ten of
			// an ISBN-13 that happen to pass the ISBN-10 check: wait.
			return Hint{Suggest: true, Reason: ReasonISBNMiss, AfterMS: cfg.PauseMS}
		case valid:
			return Hint{Suggest: true, Reason: ReasonISBNMiss}
		default:
			return Hint{Reason: ReasonISBNPartial, AfterMS: cfg.PauseMS}
		}
	}
	text := Hint{AfterMS: cfg.PauseMS}
	if QueryChars(q) < cfg.MinChars {
		text.Reason = ReasonTooShort
		return text
	}
	n := 0
	if r != nil {
		n = len(r.Works)
		if n >= limit && r.Candidates > n {
			n = r.Candidates // the list was cut by the limit, not by a lack of matches
		}
	}
	// The member typed an author's name and sees that author's books, or
	// made one slip in a title the file has: the local list is not weak.
	authorOK := !cfg.NoAuthor && n > 0 && authorMatch(q, r, max(cfg.TitleTop, 1), !cfg.NoAuthorFirst)
	typoOK := !cfg.NoTypoTitle && n > 0 && typoTitle(q, r, cfg.TypoTitleRank)
	switch {
	case n == 0:
		text.Suggest, text.Reason = true, ReasonNoResults
	case n < cfg.FewResults && !authorOK && !typoOK && (cfg.FewAlways || !titleStarts(q, r, n)):
		text.Suggest, text.Reason = true, ReasonFewResults
	case r.Partial && !cfg.NoPartial:
		text.Suggest, text.Reason = true, ReasonPartial
	case r.Stage == "typo" && !cfg.NoTypo && r.Works[0].Match.Typos > 0 && !typoOK:
		text.Suggest, text.Reason = true, ReasonTypo
	case cfg.TitleTop > 0 && !authorOK && !typoOK && !titleStarts(q, r, cfg.TitleTop):
		text.Suggest, text.Reason = true, ReasonNoTitle
	case cfg.ObscureRank > 0 && obscure(r, 3, cfg.ObscureRank):
		text.Suggest, text.Reason = true, ReasonObscure
	default:
		text.Reason = ReasonOK
	}
	return text
}

// Offline is the hint a server without online sources returns.
func Offline() Hint { return Hint{Reason: ReasonOffline} }

// titleStarts: one of the first top results is a title match without a
// spelling correction: the search marked it exact or starting with the typed
// title words, or the typed text begins with its whole main title (the
// member typed the title, then the author: "the fire next time baldwin").
// The second test does not depend on which words the search counted as
// title words. One-word titles need 4+ letters for it ("It" would match too
// much).
func titleStarts(q string, r *search.Result, top int) bool {
	qt := search.Tokens(q)
	if len(qt) > 1 && search.IsArticle(qt[0]) {
		qt = qt[1:]
	}
	for i, w := range r.Works {
		if i >= top {
			break
		}
		if w.Match.Typos > 0 {
			continue
		}
		if w.Match.Starts || w.Match.Exact {
			return true
		}
		for _, t := range []string{w.Title, w.Match.MatchedTitle} {
			if k := search.MainKey(t); len(k) > 0 && (len(k) > 1 || len(k[0]) >= 4) && hasPrefix(qt, k) {
				return true
			}
		}
	}
	return false
}

// authorMatch: one of the first top results matched every typed word in
// its authors' names, with no spelling correction ("colleen hoover",
// "hoover" while the member is still typing "hoover it ends with us"). A
// stage C result (a word dropped) never counts: its match covers fewer words
// than were typed. With two or more typed words, words matched only through
// an author's alternative name do not count: they may belong to different
// people ("alexander richardson" -> an anthology edited by Alexander Roberts
// and E. C. Richardson); one word ("dostoevsky") does.
func authorMatch(q string, r *search.Result, top int, first bool) bool {
	qt := search.Tokens(q)
	nq := len(qt)
	if nq == 0 || r.Partial {
		return false
	}
	for i, w := range r.Works {
		if i >= top {
			break
		}
		if w.Match.Typos != 0 {
			continue
		}
		aw := w.Match.AuthorWords
		if nq > 1 {
			aw -= w.Match.AltAuthorWords
		}
		if aw >= nq {
			return true
		}
		if first && nq > 1 && w.Match.Words >= nq && w.Match.AuthorWords >= 1 && w.Match.TitleWords >= 1 && isSurname(qt[0], w.Authors) {
			return true
		}
	}
	return false
}

// isSurname: t is the last word of one of the authors' names, spelled the
// same.
func isSurname(t string, authors []string) bool {
	for _, a := range authors {
		if x := search.Tokens(a); len(x) > 0 && x[len(x)-1] == t {
			return true
		}
	}
	return false
}

// typoTitle: the first result needed exactly one spelling correction, it
// matched every typed word, and the slip is in the title:
//   - no typed word matched an author: the member is still typing the title
//     and the result's title starts with it ("the hobit", "lord of the rig");
//   - or the typed title words are the result's whole main title and every
//     typed author word is spelled as in its authors ("harry poter and the
//     philosopher's stone rowling").
//
// A whole title followed by an author, matching only the start of a longer
// title ("held michaels" -> Help Me Remember by Corinne Michaels), or a
// correction in the author's name ("atmosphere reid" -> The Atmosphere by
// Redina Herman), does not count: those are other books. rank > 0 also asks
// that the result be one of the rank most popular works.
func typoTitle(q string, r *search.Result, rank int64) bool {
	if len(r.Works) == 0 || r.Partial {
		return false
	}
	w := r.Works[0]
	qt := search.Tokens(q)
	if w.Match.Typos != 1 || w.Match.Words < len(qt) || (rank > 0 && w.Rank > rank) {
		return false
	}
	if w.Match.AuthorWords == 0 {
		return w.Match.Starts || w.Match.Exact
	}
	return w.Match.Exact && exactAuthorWords(q, qt, w.Authors) >= w.Match.AuthorWords
}

// exactAuthorWords counts the typed words spelled as in one of the author
// names (the last word may be a prefix while it is being typed).
func exactAuthorWords(q string, qt []string, authors []string) int {
	var at []string
	for _, a := range authors {
		at = append(at, search.Tokens(a)...)
	}
	open := !search.EndsWithSeparator(q)
	n := 0
	for i, t := range qt {
		for _, a := range at {
			if a == t || (open && i == len(qt)-1 && strings.HasPrefix(a, t)) {
				n++
				break
			}
		}
	}
	return n
}

func hasPrefix(q, k []string) bool {
	if len(k) > len(q) {
		return false
	}
	for i := range k {
		if q[i] != k[i] {
			return false
		}
	}
	return true
}

func obscure(r *search.Result, top int, rank int64) bool {
	for i, w := range r.Works {
		if i >= top {
			break
		}
		if w.Rank <= rank {
			return false
		}
	}
	return len(r.Works) > 0
}
