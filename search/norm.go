package search

// The one shared normaliser. Tokens() reproduces SQLite FTS5's
// "unicode61 remove_diacritics 2" tokenizer exactly (foldtable.go is generated
// from SQLite itself by internal/genfold), so a query is split and folded the
// same way the lookup file's index was. A builder that wants to pre-normalise
// text in Go should call Tokens() too.
//
//	Tokens("L'Étranger")        -> [l etranger]
//	Tokens("Guards! Guards!")   -> [guards guards]
//	Tokens("Catch-22")          -> [catch 22]
//	Tokens("Œuvres")            -> [œuvres]   (FTS5 keeps œ, æ, ß, ø, ł, ı, đ)
//
// Extra helpers used only by the re-ranker (never sent to FTS): Joined()
// glues words split by apostrophes/hyphens ("letranger"), NumberAlts() spells
// numbers both ways (EN + FR), MainKey() is the title without article,
// subtitle and volume marker.

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type rng struct{ lo, hi rune }

// asciiClass: 0 separator, otherwise the folded byte.
var asciiClass [128]byte

func init() {
	for c := 0; c < 128; c++ {
		r := rune(c)
		if inRanges(sepRanges, r) {
			continue
		}
		if f, ok := foldTable[r]; ok {
			asciiClass[c] = byte(f)
		} else {
			asciiClass[c] = byte(c)
		}
	}
}

func inRanges(rs []rng, r rune) bool {
	i := sort.Search(len(rs), func(i int) bool { return rs[i].hi >= r })
	return i < len(rs) && rs[i].lo <= r
}

// foldRune returns the folded rune, or sep=true for a separator, or drop=true
// for a character removed inside a token.
func foldRune(r rune) (f rune, sep, drop bool) {
	if r < 128 {
		c := asciiClass[r]
		if c == 0 {
			return 0, true, false
		}
		return rune(c), false, false
	}
	if inRanges(sepRanges, r) {
		return 0, true, false
	}
	if inRanges(dropRanges, r) {
		return 0, false, true
	}
	if f, ok := foldTable[r]; ok {
		return f, false, false
	}
	return r, false, false
}

// Tokens splits and folds s exactly as the index tokenizer does.
func Tokens(s string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range s {
		if r == utf8.RuneError {
			flush()
			continue
		}
		f, sep, drop := foldRune(r)
		switch {
		case sep:
			flush()
		case drop:
		default:
			b.WriteRune(f)
		}
	}
	flush()
	return out
}

// Fold returns the folded tokens of s joined by single spaces.
func Fold(s string) string { return strings.Join(Tokens(s), " ") }

// EndsWithSeparator reports whether the last character of s is a token
// separator, i.e. the user has finished the last word ("dune " vs "dune").
func EndsWithSeparator(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	if r == utf8.RuneError {
		return false
	}
	_, sep, _ := foldRune(r)
	return sep
}

func isJoiner(r rune) bool {
	switch r {
	case '\'', '’', 'ʼ', '‘', '`', '-', '‐', '‑', '.':
		return true
	}
	return false
}

// Joined returns alternates for words glued by apostrophes, hyphens or dots:
// "l'étranger" -> "letranger", "catch-22" -> "catch22", "J.R.R." -> "jrr".
func Joined(s string) []string {
	var out []string
	for _, w := range strings.Fields(s) {
		has := false
		for _, r := range w {
			if isJoiner(r) {
				has = true
				break
			}
		}
		if !has {
			continue
		}
		var parts []string
		for _, seg := range strings.FieldsFunc(w, isJoiner) {
			parts = append(parts, Tokens(seg)...)
		}
		if len(parts) > 1 {
			out = append(out, strings.Join(parts, ""))
		}
	}
	return out
}

// elisions are French (and a few English) prefixes that users often type
// glued to the next word: "letranger", "lecume des jours".
var elisions = []string{"jusqu", "lorsqu", "puisqu", "quoiqu", "qu", "l", "d", "j", "m", "n", "s", "t", "c"}

// SplitElision returns the word after a glued elision ("letranger" ->
// "etranger") when has(rest) is true, or "".
func SplitElision(w string, has func(string) bool) string {
	for _, e := range elisions {
		if len(w) > len(e)+2 && strings.HasPrefix(w, e) {
			if rest := w[len(e):]; has(rest) {
				return rest
			}
		}
	}
	return ""
}

// ---- numbers -------------------------------------------------------------

var enOnes = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen")
var enTens = strings.Fields("_ _ twenty thirty forty fifty sixty seventy eighty ninety")

func enWords(n int) string {
	switch {
	case n < 20:
		return enOnes[n]
	case n < 100:
		if n%10 == 0 {
			return enTens[n/10]
		}
		return enTens[n/10] + " " + enOnes[n%10]
	case n < 1000:
		s := enOnes[n/100] + " hundred"
		if n%100 != 0 {
			s += " " + enWords(n%100)
		}
		return s
	case n < 1000000:
		s := enWords(n/1000) + " thousand"
		if n%1000 != 0 {
			s += " " + enWords(n%1000)
		}
		return s
	}
	return strconv.Itoa(n)
}

// enYear: 1984 -> "nineteen eighty four", 1905 -> "nineteen oh five".
func enYear(n int) string {
	if n < 1100 || n > 2099 || n%100 == 0 || (n >= 2000 && n < 2010) {
		return ""
	}
	lo := n % 100
	if lo < 10 {
		return enWords(n/100) + " oh " + enOnes[lo]
	}
	return enWords(n/100) + " " + enWords(lo)
}

var frOnes = strings.Fields("zero un deux trois quatre cinq six sept huit neuf dix onze douze treize quatorze quinze seize")
var frTens = strings.Fields("_ dix vingt trente quarante cinquante soixante")

func frWords(n int) string {
	switch {
	case n <= 16:
		return frOnes[n]
	case n < 20:
		return "dix " + frOnes[n-10]
	case n < 70:
		t, u := frTens[n/10], n%10
		if u == 0 {
			return t
		}
		if u == 1 {
			return t + " et un"
		}
		return t + " " + frOnes[u]
	case n < 80:
		if n == 71 {
			return "soixante et onze"
		}
		return "soixante " + frWords(n-60)
	case n < 100:
		if n == 80 {
			return "quatre vingts"
		}
		return "quatre vingt " + frWords(n-80)
	case n < 1000:
		h := "cent"
		if n/100 > 1 {
			h = frOnes[n/100] + " cent"
			if n%100 == 0 {
				h += "s"
			}
		}
		if n%100 != 0 {
			h += " " + frWords(n%100)
		}
		return h
	case n < 1000000:
		h := "mille"
		if n/1000 > 1 {
			h = frWords(n/1000) + " mille"
		}
		if n%1000 != 0 {
			h += " " + frWords(n%1000)
		}
		return h
	}
	return strconv.Itoa(n)
}

var numPhrases = map[string]string{}
var maxNumPhrase = 1

func init() {
	add := func(p string, n int) {
		if p == "" || p == "zero" || p == "un" || p == "one" {
			return // "un"/"one" alone are far too common as words
		}
		numPhrases[p] = strconv.Itoa(n)
		if k := len(strings.Fields(p)); k > maxNumPhrase {
			maxNumPhrase = k
		}
	}
	for n := 0; n <= 2100; n++ {
		add(enWords(n), n)
		add(enYear(n), n)
		add(frWords(n), n)
	}
	for _, n := range []int{5000, 10000, 20000, 50000, 100000} {
		add(enWords(n), n)
		add(frWords(n), n)
	}
}

// NumberAlts returns extra tokens: digits spelled out (EN + FR, and EN year
// style) and spelled-out numbers as digits.
func NumberAlts(toks []string) []string {
	var out []string
	for _, t := range toks {
		if n, err := strconv.Atoi(t); err == nil && n <= 100000 {
			out = append(out, strings.Fields(enWords(n))...)
			out = append(out, strings.Fields(enYear(n))...)
			out = append(out, strings.Fields(frWords(n))...)
		}
	}
	for i := 0; i < len(toks); i++ {
		for k := maxNumPhrase; k >= 1; k-- {
			if i+k > len(toks) {
				continue
			}
			if d, ok := numPhrases[strings.Join(toks[i:i+k], " ")]; ok {
				out = append(out, d)
				i += k - 1
				break
			}
		}
	}
	return out
}

// ---- exactness key -------------------------------------------------------

var articles = map[string]bool{"the": true, "a": true, "an": true, "le": true, "la": true, "les": true, "l": true, "un": true, "une": true}
var volWords = map[string]bool{"vol": true, "volume": true, "tome": true, "t": true, "book": true, "livre": true, "part": true, "no": true}

// MainKey: title before ":" / " - " / "(", folded tokens, leading article and
// a trailing volume marker removed. Used for "exact title" detection.
func MainKey(title string) []string {
	t := Tokens(MainTitle(title))
	if len(t) > 1 && articles[t[0]] {
		t = t[1:]
	}
	if n := len(t); n >= 3 && volWords[t[n-2]] && isDigits(t[n-1]) {
		t = t[:n-2]
	}
	return t
}

// MainTitle cuts a subtitle: the part before ":", " - ", "(", " / " or ";".
func MainTitle(title string) string {
	m := title
	for _, sep := range []string{":", " - ", " – ", "(", " / ", ";"} {
		if i := strings.Index(m, sep); i > 0 {
			m = m[:i]
		}
	}
	return strings.TrimSpace(m)
}

// VolumeOf returns the number of the trailing volume marker that MainKey
// removes ("Monstress, Vol. 1" -> "1", "Le Combat ordinaire, tome 2" -> "2"),
// or "" when there is none.
func VolumeOf(title string) string {
	t := Tokens(MainTitle(title))
	if len(t) > 1 && articles[t[0]] {
		t = t[1:]
	}
	if n := len(t); n >= 3 && volWords[t[n-2]] && isDigits(t[n-1]) {
		return strings.TrimLeft(t[n-1], "0")
	}
	return ""
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
