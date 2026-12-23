package search

// In-memory spelling vocabulary built at start-up from the FTS index itself
// (fts5vocab), so it costs no bytes in the file. Adapted from
// research/fuzzy-real/vocab.go (phonetic keys removed: not adopted).

import (
	"sort"
	"strings"
)

type ventry struct {
	w  string
	df int
}

// Vocab is the set of indexed terms with their document frequency.
type Vocab struct {
	byFirst map[byte][]ventry // sorted by word
	n       int
}

func newVocab(entries []ventry) *Vocab {
	v := &Vocab{byFirst: map[byte][]ventry{}}
	sort.Slice(entries, func(i, j int) bool { return entries[i].w < entries[j].w })
	for _, e := range entries {
		v.byFirst[e.w[0]] = append(v.byFirst[e.w[0]], e)
	}
	v.n = len(entries)
	return v
}

// Len is the number of terms.
func (v *Vocab) Len() int { return v.n }

// Typo thresholds by word length in bytes: 4+ letters allow one typo, 8+ two.
const minLen1, minLen2 = 4, 8

func maxTypos(l int) int {
	switch {
	case l >= minLen2:
		return 2
	case l >= minLen1:
		return 1
	}
	return 0
}

type corr struct {
	w      string // vocabulary word, or a prefix of one when prefix=true
	d      int
	df     int
	prefix bool
}

// Correct returns up to max vocabulary alternatives for tok within the
// allowed edit distance. With prefix=true (the word being typed) it matches
// tok against word prefixes and returns the matched prefix. The first letter
// is never corrected.
func (v *Vocab) Correct(tok string, prefix bool, max int) []corr {
	md := maxTypos(len(tok))
	if md == 0 || isDigits(tok) {
		return nil
	}
	best := map[string]corr{}
	for _, e := range v.byFirst[tok[0]] {
		if e.w == tok {
			continue
		}
		if !prefix {
			if abs(len(e.w)-len(tok)) > md {
				continue
			}
			if d := osa(tok, e.w, md); d <= md {
				if c, ok := best[e.w]; !ok || c.d > d {
					best[e.w] = corr{e.w, d, e.df, false}
				}
			}
			continue
		}
		if len(e.w) < len(tok)-md || strings.HasPrefix(e.w, tok) {
			continue // too short, or a plain prefix match that FTS already handles
		}
		d, j := prefixDist(tok, e.w, md)
		if d <= md && d > 0 {
			p := e.w[:j]
			c, ok := best[p]
			if !ok || d < c.d {
				best[p] = corr{p, d, e.df, true}
			} else if d == c.d {
				c.df += e.df
				best[p] = c
			}
		}
	}
	out := make([]corr, 0, len(best))
	for _, c := range best {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].d != out[j].d {
			return out[i].d < out[j].d
		}
		if out[i].df != out[j].df {
			return out[i].df > out[j].df
		}
		return out[i].w < out[j].w
	})
	if len(out) > max {
		out = out[:max]
	}
	return out
}

func (v *Vocab) find(w string) (ventry, bool) {
	if w == "" {
		return ventry{}, false
	}
	es := v.byFirst[w[0]]
	i := sort.Search(len(es), func(i int) bool { return es[i].w >= w })
	if i < len(es) && es[i].w == w {
		return es[i], true
	}
	return ventry{}, false
}

// Has reports whether w is an indexed term.
func (v *Vocab) Has(w string) bool { _, ok := v.find(w); return ok }

// DF is the number of works containing w (0 if unknown).
func (v *Vocab) DF(w string) int { e, _ := v.find(w); return e.df }

// HasPrefix reports whether some indexed term starts with p.
func (v *Vocab) HasPrefix(p string) bool {
	if p == "" {
		return false
	}
	es := v.byFirst[p[0]]
	i := sort.Search(len(es), func(i int) bool { return es[i].w >= p })
	return i < len(es) && strings.HasPrefix(es[i].w, p)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// osa: optimal string alignment distance (Damerau-Levenshtein without
// repeated edits), byte-based, with early exit once a row exceeds max.
func osa(a, b string, max int) int {
	la, lb := len(a), len(b)
	if abs(la-lb) > max {
		return max + 1
	}
	prev2 := make([]int, lb+1)
	prev := make([]int, lb+1)
	cur := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		rowMin := cur[0]
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			c := min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				c = min(c, prev2[j-2]+1)
			}
			cur[j] = c
			rowMin = min(rowMin, c)
		}
		if rowMin > max {
			return max + 1
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[lb]
}

// prefixDist: smallest OSA distance between a and any prefix of b; returns
// the distance and the length of that prefix (the longest one on ties).
func prefixDist(a, b string, max int) (int, int) {
	la := len(a)
	lb := min(len(b), la+max)
	b = b[:lb]
	prev2 := make([]int, lb+1)
	prev := make([]int, lb+1)
	cur := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		rowMin := i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			c := min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				c = min(c, prev2[j-2]+1)
			}
			cur[j] = c
			rowMin = min(rowMin, c)
		}
		if rowMin > max {
			return max + 1, 0
		}
		prev2, prev, cur = prev, cur, prev2
	}
	bd, bj := max+1, 0
	for j := 0; j <= lb; j++ {
		if prev[j] <= bd {
			bd, bj = prev[j], j
		}
	}
	return bd, bj
}
