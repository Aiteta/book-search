package web

import (
	"sort"
	"strings"

	"github.com/Aiteta/book-search/search"
)

// FuzzyKey is the display-dedupe key of a book: its folded main title
// (before ":" or "(", leading article dropped) and the first author's
// surname. Two rows with the same key are shown as one; this key never
// merges stored records (research/web/10-fallback-apis.md §4).
func FuzzyKey(title string, authors []string) string {
	t := search.MainKey(title)
	if len(t) == 0 || len(authors) == 0 {
		return ""
	}
	s := search.Surname(authors[0])
	if s == "" {
		return ""
	}
	return strings.Join(t, " ") + "|" + s
}

// merge builds the online list: Open Library rows in Open Library's order,
// then BnF rows that matched no Open Library row. Rows are the same book when
// they share an ISBN-13 or a FuzzyKey; the first row is kept and its empty
// fields (cover, pages, year, languages, publisher) are filled from the
// others. BnF records are editions, so several BnF records of one book
// become one row whose year is the earliest edition's. Google is never
// merged.
func merge(ol, bnf []Book) []Book {
	var out []Book
	byISBN := map[string]int{}
	byKey := map[string]int{}
	find := func(b Book) int {
		for _, s := range b.allISBNs {
			if i, ok := byISBN[s]; ok {
				return i
			}
		}
		if k := FuzzyKey(b.Title, b.Authors); k != "" {
			if i, ok := byKey[k]; ok {
				return i
			}
		}
		return -1
	}
	index := func(b Book, i int) {
		for _, s := range b.allISBNs {
			if _, ok := byISBN[s]; !ok {
				byISBN[s] = i
			}
		}
		if k := FuzzyKey(b.Title, b.Authors); k != "" {
			if _, ok := byKey[k]; !ok {
				byKey[k] = i
			}
		}
	}
	// BnF editions of one book: keep the earliest edition first.
	bnf = groupBnF(bnf)
	for _, src := range [][]Book{ol, bnf} {
		for _, b := range src {
			i := find(b)
			if i < 0 {
				out = append(out, b)
				index(b, len(out)-1)
				continue
			}
			fill(&out[i], b)
			index(b, i)
		}
	}
	return out
}

// groupBnF orders BnF records so that, within one book (FuzzyKey), the
// earliest edition comes first, keeping the order of first appearance.
func groupBnF(bs []Book) []Book {
	if len(bs) < 2 {
		return bs
	}
	first := map[string]int{}
	pos := make([]int, len(bs))
	for i, b := range bs {
		k := FuzzyKey(b.Title, b.Authors)
		if k == "" {
			pos[i] = i
			continue
		}
		if p, ok := first[k]; ok {
			pos[i] = p
		} else {
			first[k] = i
			pos[i] = i
		}
	}
	idx := make([]int, len(bs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		x, y := idx[a], idx[b]
		if pos[x] != pos[y] {
			return pos[x] < pos[y]
		}
		yx, yy := bs[x].Year, bs[y].Year
		if yx == 0 {
			yx = 9999
		}
		if yy == 0 {
			yy = 9999
		}
		return yx < yy
	})
	out := make([]Book, len(bs))
	for i, j := range idx {
		out[i] = bs[j]
	}
	return out
}

// fill copies b's data into the kept row o where o has none.
func fill(o *Book, b Book) {
	if b.Source != o.Source {
		if len(o.Sources) == 0 {
			o.Sources = []string{o.Source}
		}
		if !contains(o.Sources, b.Source) {
			o.Sources = append(o.Sources, b.Source)
		}
	} else if b.Key != "" && b.Key != o.Key {
		o.Also = append(o.Also, b.Key)
	}
	if o.CoverURL == "" && b.CoverURL != "" {
		o.CoverID, o.CoverURL = b.CoverID, b.CoverURL
	}
	if o.Pages == 0 && b.Pages > 0 {
		o.Pages, o.PagesSource = b.Pages, b.PagesSource
	}
	if o.Year == 0 && b.Year > 0 {
		o.Year, o.YearKind = b.Year, b.YearKind
	}
	if len(o.Authors) == 0 && len(b.Authors) > 0 {
		o.Authors = b.Authors
	}
	if len(o.Languages) == 0 {
		o.Languages = b.Languages
	}
	if o.Publisher == "" {
		o.Publisher = b.Publisher
	}
	if o.Link == "" {
		o.Link = b.Link
	}
	for _, s := range b.allISBNs {
		if !contains(o.allISBNs, s) {
			o.allISBNs = append(o.allISBNs, s)
		}
	}
	o.ISBNs = shown(o.allISBNs)
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// MinMatch: an online row whose title and authors contain less than this
// share of the query's words is dropped as noise. Open Library and the BnF
// match words in other fields too (contents, series, contributors, notes);
// research/online/REPORT.md measures the cut.
var MinMatch = 0.6

// relevant scores each row against the query tokens and drops poor matches.
// The source's order is kept.
func relevant(bs []Book, qt []string) ([]Book, int) {
	if len(qt) == 0 {
		return bs, 0
	}
	var out []Book
	dropped := 0
	for _, b := range bs {
		b.Match = matchShare(qt, b)
		if b.Match < MinMatch {
			dropped++
			continue
		}
		out = append(out, b)
	}
	return out, dropped
}

// matchShare: share of the query's words (leading article ignored) found in
// the row's title, subtitle and names. A word matches a row word that is
// equal, starts with it (the last word may be half-typed; plurals), or is
// one letter off for words of 5+ letters.
func matchShare(qt []string, b Book) float64 {
	if len(qt) > 1 && search.IsArticle(qt[0]) {
		qt = qt[1:]
	}
	var words []string
	words = append(words, search.Tokens(b.Title)...)
	words = append(words, search.Tokens(b.Subtitle)...)
	for _, a := range b.Authors {
		words = append(words, search.Tokens(a)...)
	}
	for _, a := range b.creators {
		words = append(words, search.Tokens(a)...)
	}
	n := 0
	for _, q := range qt {
		for _, w := range words {
			if w == q || strings.HasPrefix(w, q) || (len(q) >= 4 && strings.HasPrefix(q, w) && len(w) >= len(q)-2) || (len(q) >= 5 && oneOff(q, w)) {
				n++
				break
			}
		}
	}
	return float64(n) / float64(len(qt))
}

// oneOff: edit distance exactly 1 (one substitution, insertion or deletion).
func oneOff(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if d := len(ra) - len(rb); d > 1 || d < -1 || (d == 0 && a == b) {
		return false
	}
	i := 0
	for i < len(ra) && i < len(rb) && ra[i] == rb[i] {
		i++
	}
	switch {
	case len(ra) == len(rb):
		return string(ra[i+1:]) == string(rb[i+1:])
	case len(ra) > len(rb):
		return string(ra[i+1:]) == string(rb[i:])
	default:
		return string(ra[i:]) == string(rb[i+1:])
	}
}

// LocalSet is what the member already sees in the local results.
type LocalSet struct {
	Keys  map[string]bool // work keys ("/works/OL…W" or BnF arks)
	ISBNs map[string]bool // ISBN-13 of those works
	Fuzzy map[string]bool // FuzzyKey of those works
	// Query is the text the member typed (optional). An online row that is
	// one of these works by key or ISBN is kept, not dropped, when it names
	// an author the local work lacks: the work has no author, or a typed
	// word is in the row's authors but not in the work's. See DropLocal.
	Query string

	authors map[string][]string // key -> folded author words (known works only)
	isbnKey map[string]string   // ISBN-13 -> key
}

// Add records one local work. A work the caller could not look up is added
// with an empty title: its key still drops rows, but it never counts as a
// work without an author.
func (l *LocalSet) Add(key, title string, authors []string, isbns []string) {
	if l.Keys == nil {
		l.Keys, l.ISBNs, l.Fuzzy = map[string]bool{}, map[string]bool{}, map[string]bool{}
	}
	if l.authors == nil {
		l.authors, l.isbnKey = map[string][]string{}, map[string]string{}
	}
	if key != "" {
		l.Keys[key] = true
		if title != "" {
			toks := []string{}
			for _, a := range authors {
				toks = append(toks, search.Tokens(a)...)
			}
			l.authors[key] = toks
		}
	}
	for _, s := range isbns {
		l.ISBNs[s] = true
		if _, ok := l.isbnKey[s]; !ok && key != "" {
			l.isbnKey[s] = key
		}
	}
	if k := FuzzyKey(title, authors); k != "" {
		l.Fuzzy[k] = true
	}
}

// localKey: the local work an online row is, by key or ISBN ("" if none).
func (l *LocalSet) localKey(b Book) string {
	if l == nil || l.Keys == nil {
		return ""
	}
	for _, k := range append([]string{b.Key}, b.Also...) {
		if k != "" && l.Keys[k] {
			return k
		}
	}
	for _, list := range [][]string{b.allISBNs, b.ISBNs} {
		for _, s := range list {
			if k, ok := l.isbnKey[s]; ok {
				return k
			}
		}
	}
	return ""
}

// fixesAuthor: the row is the local work key and names an author the local
// work lacks. True when the work has no author at all, or when a typed word
// (3+ letters) begins one of the row's author words and none of the work's
// ("où on va papa fournier": the file credits the book to another writer).
func (l *LocalSet) fixesAuthor(b Book, key string) bool {
	la, known := l.authors[key]
	if !known || len(b.Authors) == 0 {
		return false
	}
	if len(la) == 0 {
		return true
	}
	var ra []string
	for _, a := range b.Authors {
		ra = append(ra, search.Tokens(a)...)
	}
	starts := func(ws []string, q string) bool {
		for _, w := range ws {
			if strings.HasPrefix(w, q) {
				return true
			}
		}
		return false
	}
	for _, q := range search.Tokens(l.Query) {
		if len([]rune(q)) >= 3 && starts(ra, q) && !starts(la, q) {
			return true
		}
	}
	return false
}

// Has reports whether an online row is a book the member already sees.
func (l *LocalSet) Has(b Book) bool {
	if l == nil || l.Keys == nil {
		return false
	}
	if b.Key != "" && l.Keys[b.Key] {
		return true
	}
	for _, k := range b.Also {
		if l.Keys[k] {
			return true
		}
	}
	for _, s := range b.allISBNs {
		if l.ISBNs[s] {
			return true
		}
	}
	for _, s := range b.ISBNs {
		if l.ISBNs[s] {
			return true
		}
	}
	if b.WorkTitle != "" && l.Fuzzy[FuzzyKey(b.WorkTitle, b.Authors)] {
		return true
	}
	return l.Fuzzy[FuzzyKey(b.Title, b.Authors)]
}

// DropLocal removes online rows the member already sees locally (never the
// Google list: its results may not be altered) and returns how many went.
// A row that is a local work (same key or ISBN) but names an author that
// work lacks is kept, with LocalKey set to the work and Fixes ["authors"]:
// the online record corrects the local one (priority 2: the author).
func (r *Results) DropLocal(l *LocalSet) int {
	kept := r.Books[:0]
	n := 0
	for _, b := range r.Books {
		if k := l.localKey(b); k != "" && l.fixesAuthor(b, k) {
			b.LocalKey, b.Fixes = k, []string{"authors"}
			kept = append(kept, b)
			continue
		}
		if l.Has(b) {
			n++
			continue
		}
		kept = append(kept, b)
	}
	r.Books = kept
	r.DroppedLocal += n
	return n
}

// AllISBNs returns every ISBN-13 the row's sources gave (not only the 20 shown).
func (b *Book) AllISBNs() []string {
	if len(b.allISBNs) > 0 {
		return b.allISBNs
	}
	return b.ISBNs
}
