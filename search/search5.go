package search

import (
	"context"
	"math"
	"sort"
	"strings"
)

// typoSkipRank: the typo search is skipped only for a found work at least this popular.
const typoSkipRank = 20000

// q5: the typed text, read once for all works.
type q5 struct {
	lists    [][]string // the typed words; with "&" also as "and" and "et"
	lastDone bool
	conns    []int // positions of connectors in lists[0]
	num      bool  // a typed word is a number
	// noArticle: which of lists has a glued l' taken off its words (0 = none)
	noArticle int
	wholeLast bool // the last word is a common word of its own, not the start of a glued one
	r         Rules
}

// known: a word found in enough works to be taken as it is; with prefix, the
// start of such words.
func (ix *Index) known(t string, prefix bool) bool {
	if prefix {
		return ix.vocab.prefixDF(t, gluedDF) >= gluedDF
	}
	return ix.vocab.DF(t) >= gluedDF
}

func (ix *Index) read5(q string, qt []string, lastDone bool) *q5 {
	c := &q5{lists: [][]string{qt}, lastDone: lastDone, r: ix.rules}
	if c.r.Amp && strings.Contains(q, "&") {
		for _, w := range []string{" and ", " et "} {
			if t := Tokens(strings.ReplaceAll(q, "&", w)); len(t) > len(qt) && len(t) <= maxTokens {
				c.lists = append(c.lists, t)
			}
		}
	}
	// "leneide" also as "eneide", "winnie lourson" as "winnie ourson": the
	// title may be filed without the l'.
	if c.r.Glued {
		var out []string
		for i, t := range qt {
			rest := strings.TrimPrefix(t, "l")
			last := i == len(qt)-1 && !lastDone
			if rest == t || len(rest) < 4 || !isVowelStart(rest) || ix.known(t, last) || !(ix.vocab.Has(rest) || last && ix.vocab.HasPrefix(rest)) {
				continue
			}
			if out == nil {
				out = append([]string{}, qt...)
			}
			out[i] = rest
		}
		if out != nil {
			c.lists = append(c.lists, out)
			c.noArticle = len(c.lists) - 1
		}
	}
	c.wholeLast = ix.vocab.DF(qt[len(qt)-1]) >= gluedDF
	c.setConns(qt)
	if c.r.Numbers {
		for i, t := range qt {
			_, k := digits5(qt, i)
			_, o := ord5[t]
			c.num = c.num || k > 0 || o || isDigits(t)
		}
	}
	if c.r.Letters {
		for i, l := range c.lists {
			c.lists[i] = plainAll(l)
		}
	}
	return c
}

func (c *q5) setConns(qt []string) {
	c.conns = nil
	if !c.r.Connector {
		return
	}
	for i, t := range qt {
		if i > 0 && connectors[t] && (t != "d" || (i+1 < len(qt) && isVowelStart(qt[i+1])) || (i+1 == len(qt) && c.lastDone)) {
			c.conns = append(c.conns, i)
		}
	}
}

func plainAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = Plain(s)
	}
	return out
}

// extended: the one extra FTS query of stage A. Every typed word may also be
// found in its other spellings, and connectors and "and" are left out. "" when
// it would find nothing new.
func (ix *Index) extended(qt []string, parts []string, lastDone bool, c *q5) string {
	n := len(qt)
	r := ix.rules
	skip := map[int]bool{}
	for _, i := range c.conns {
		skip[i] = true
	}
	changed := len(skip) > 0
	or := func(xs []string) string {
		if len(xs) == 1 {
			return xs[0]
		}
		return "(" + strings.Join(xs, " OR ") + ")"
	}
	and := func(ws []string, prefix bool) string {
		o := make([]string, len(ws))
		for i, w := range ws {
			o[i] = ftsQuote(w)
			if prefix && i == len(ws)-1 && len([]rune(w)) >= 2 {
				o[i] += "*"
			}
		}
		if len(o) == 1 {
			return o[0]
		}
		return "(" + strings.Join(o, " AND ") + ")"
	}
	var out []string
	for i := 0; i < n; i++ {
		last := i == n-1 && !lastDone
		if skip[i] || isAndWord(qt[i], last) || (i == 0 && n > 1 && articles[qt[0]]) {
			continue
		}
		if last && n > 1 && len([]rune(qt[i])) == 1 {
			continue // checked by the re-ranker
		}
		if r.Numbers {
			if d, k := digits5(qt, i); k > 0 {
				ws := parts[i]
				if k > 1 {
					ws = "(" + strings.Join(parts[i:i+k], " AND ") + ")"
				}
				out = append(out, or([]string{ws, ftsQuote(d)}))
				changed = true
				i += k - 1
				continue
			}
		}
		if r.Initials && len(qt[i]) == 1 { // "j p delaney" for JP Delaney
			k := i
			for k < n && len(qt[k]) == 1 && asciiLetters(qt[k]) && !skip[k] {
				k++
			}
			if j := strings.Join(qt[i:k], ""); k-i >= 2 && k-i <= 3 && k < n && ix.vocab.Has(j) {
				out = append(out, or([]string{and(qt[i:k], false), ftsQuote(j)}))
				changed = true
				i = k - 1
				continue
			}
		}
		a := []string{parts[i]}
		add := func(ws []string, prefix bool) {
			a = append(a, and(ws, prefix))
			changed = true
		}
		if r.Numbers {
			for _, w := range spell5(qt[i]) {
				add(w, false)
			}
			if d, ok := ord5[qt[i]]; ok && d != qt[i] {
				add([]string{d}, false)
			}
		}
		if r.Letters {
			for _, w := range ix.letterAlts(qt[i], last) {
				add([]string{w}, last)
			}
		}
		if r.Initials && ix.isInitials(qt, i, lastDone) {
			add(strings.Split(qt[i], ""), false)
		}
		if r.Glued {
			for _, w := range ix.splitGlued(qt[i], last) {
				add(w, last)
			}
		}
		out = append(out, or(a))
	}
	if !changed || len(out) == 0 {
		return ""
	}
	return strings.Join(out, " AND ")
}

// searchRules is Search with round-5 rules: qt, parts and lastDone as there.
func (ix *Index) searchRules(ctx context.Context, q string, qt []string, lastDone bool, mask int, o Options, res *Result) (*Result, error) {
	c := ix.read5(q, qt, lastDone)
	n := len(qt)
	lit, ext := map[int64]bool{}, map[int64]bool{}
	run := func(fq string, into map[int64]bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := ix.run(ctx, fq, into)
		if o.Exclude != nil {
			for id := range into {
				if o.Exclude(id) {
					delete(into, id)
				}
			}
		}
		return err
	}
	parts := make([]string, n)
	for i, t := range qt {
		parts[i] = ftsQuote(t)
		if i == n-1 && !lastDone && len([]rune(t)) >= 2 {
			parts[i] += "*"
		}
	}
	// Stage A, the text as typed: the same queries as Search.
	literal := []string{strings.Join(parts, " AND ")}
	if n > 1 && !lastDone && len([]rune(qt[n-1])) == 1 {
		literal = append(literal, strings.Join(parts[:n-1], " AND "))
	}
	if n > 1 && articles[qt[0]] && !(n == 2 && len([]rune(qt[1])) == 1 && !lastDone) {
		literal = append(literal, strings.Join(parts[1:], " AND "))
	}
	if n > 1 {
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
			literal = append(literal, strings.Join(keep, " AND "))
			if !lastDone && len([]rune(qt[n-1])) == 1 && len(keep) > 1 {
				literal = append(literal, strings.Join(keep[:len(keep)-1], " AND "))
			}
		}
	}
	extq := ix.extended(qt, parts, lastDone, c)
	useExt := extq != ""
	if err := func() error {
		var ch chan error
		if useExt { // at the same time as the text as typed
			ch = make(chan error, 1)
			go func() { ch <- run(extq, ext) }()
		}
		var err error
		for _, fq := range literal {
			if err = run(fq, lit); err != nil {
				break
			}
		}
		if ch != nil {
			if e := <-ch; err == nil {
				err = e
			}
		}
		return err
	}(); err != nil {
		return nil, err
	}

	works := map[int64]*Work{} // everything read so far
	// score reads the new candidates and scores all; ok says which count.
	score := func(typos bool) ([]*Work, error) {
		var ids []int64
		for _, m := range []map[int64]bool{lit, ext} {
			for id := range m {
				if _, ok := works[id]; !ok {
					works[id] = nil
					ids = append(ids, id)
				}
			}
		}
		ws, err := ix.fetch(ctx, ids, true)
		if err != nil {
			return nil, err
		}
		for _, w := range ws {
			works[w.id] = w
			ix.prepare5(c, w)
		}
		var out []*Work
		k := 0
		for id, w := range works {
			if k++; k&63 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			if w == nil || (mask != 0 && w.langMask&mask == 0) {
				continue
			}
			if ix.score5(c, w, o, typos) || lit[id] {
				out = append(out, w)
			}
		}
		// The steps after this compare works in turn: always in the same order
		// (most popular first, as Search reads them), so that the same text
		// always gives the same answer.
		sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
		return out, nil
	}
	scored, err := score(false)
	if err != nil {
		return nil, err
	}
	stage := "exact"
	if len(scored) == 0 {
		stage = "none"
	}
	letterOnly := false

	// Stage B.
	needB := len(scored) < TypoGate
	if needB && ix.rules.TypoGate {
		for _, w := range scored {
			if ix.settled(c, w) {
				needB = false
				break
			}
		}
	}
	if needB {
		groups := make([]string, n)
		alts := make([][]string, n)
		var groups2 []string
		changed, second := false, len(c.conns) > 0
		for i, t := range qt {
			last := i == n-1 && !lastDone
			a := []string{parts[i]}
			var shown []string
			for _, x := range ix.vocab.Correct(t, last, MaxCorr) {
				s := ftsQuote(x.w)
				if x.prefix {
					s += "*"
				}
				a = append(a, s)
				shown = append(shown, x.w)
			}
			if last && len(t) >= minLen1 {
				for _, x := range ix.vocab.Correct(t, false, (MaxCorr+1)/2) {
					a = append(a, ftsQuote(x.w))
					shown = append(shown, x.w)
				}
			}
			if !ix.vocab.Has(t) {
				if rest := SplitElision(t, ix.vocab.Has); rest != "" {
					a = append(a, ftsQuote(rest))
					shown = append(shown, rest)
				}
			}
			b := a // for the second query, whose works must match every word
			if ix.rules.Letters {
				for _, x := range ix.letterAlts(t, last) {
					s := ftsQuote(x)
					if last {
						s += "*"
					}
					b = append(b[:len(b):len(b)], s)
				}
			}
			if ix.rules.Initials && ix.initials[t] != nil && len(t) <= 3 {
				b = append(b[:len(b):len(b)], `("`+strings.Join(strings.Split(t, ""), `" AND "`)+`")`)
			}
			if len(b) > len(a) {
				second = true
			}
			if !(i == n-1 && n > 1 && !lastDone && len([]rune(t)) == 1) && !containsInt(c.conns, i) {
				groups2 = append(groups2, "("+strings.Join(b, " OR ")+")")
			}
			if len(b) > 1 {
				changed = true
				if len(shown) > 0 {
					if res.Corrections == nil {
						res.Corrections = map[string][]string{}
					}
					res.Corrections[t] = dedupeStrings(shown)
				}
			}
			alts[i] = a
			groups[i] = "(" + strings.Join(a, " OR ") + ")"
		}
		before := len(scored)
		if changed {
			if err := run(strings.Join(groups, " AND "), lit); err != nil {
				return nil, err
			}
			if n > 1 && !lastDone && len([]rune(qt[n-1])) == 1 && changedBefore(alts[:n-1]) {
				if err := run(strings.Join(groups[:n-1], " AND "), lit); err != nil {
					return nil, err
				}
				letterOnly = before > 0
			}
			if second && len(groups2) > 0 { // without the connectors, with the other spellings
				if err := run(strings.Join(groups2, " AND "), ext); err != nil {
					return nil, err
				}
			}
			if scored, err = score(true); err != nil {
				return nil, err
			}
			if len(scored) > before {
				stage = "typo"
			}
		}
		// Stage C: drop the most suspicious word, a connector first.
		if len(scored) == 0 && n > 1 {
			order := ix.dropOrder(qt, alts, lastDone)
			for k := len(c.conns) - 1; k >= 0; k-- {
				order = append([]int{c.conns[k]}, order...)
			}
			for _, drop := range order {
				g := append(append([]string{}, groups[:drop]...), groups[drop+1:]...)
				if err := run(strings.Join(g, " AND "), lit); err != nil {
					return nil, err
				}
				if len(lit) > 0 {
					stage = "partial"
					res.Partial = true
					res.Dropped = qt[drop]
					qt = append(append([]string{}, qt[:drop]...), qt[drop+1:]...)
					c = ix.read5(strings.Join(qt, " "), qt, lastDone)
					c.conns = nil
					if scored, err = score(true); err != nil {
						return nil, err
					}
					break
				}
			}
		}
	}
	res.Stage = stage
	res.Candidates = len(scored)
	if len(scored) == 0 {
		return res, nil
	}
	demoteExact(scored)
	unboostRecent(scored, o.RecentBoost)
	capConnected(scored)
	if ix.rules.SameSigns {
		firstSameSigns(q, scored)
	}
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
	if res.Stage == "typo" && len(out) > 0 && out[0].Match.Typos == 0 && (letterOnly || out[0].connected) {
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

func containsInt(xs []int, x int) bool {
	for _, y := range xs {
		if x == y {
			return true
		}
	}
	return false
}

// settled: a popular work matches every typed word without a typo, and the
// typed text is its whole title with its author, its author's full name, or
// at least three words of the start of its title.
func (ix *Index) settled(c *q5, w *Work) bool {
	m := w.Match
	if w.id > typoSkipRank || m.Typos > 0 || !w.allWords {
		return false
	}
	lastLen := len([]rune(c.lists[0][len(c.lists[0])-1]))
	return m.Author == "exact" || (m.Exact && m.AuthorWords > 0 && (c.lastDone || lastLen >= 3)) || (m.Starts && m.TitleWords >= 3)
}

// capConnected: a book found by leaving out "by", or by another way to write a
// number, never goes ahead of a more
// popular book whose title starts with the text as typed. When what stands
// before "by" is only the start of its title, or fewer than 3 letters are typed
// after "by", it goes behind every such book.
func capConnected(ws []*Work) {
	for _, r := range ws {
		if !r.connected {
			continue
		}
		cap := r.Score
		for _, l := range ws {
			if l.asTyped && l.Match.Author == "" && (r.soft || l.id < r.id) && cap >= l.Score {
				cap = math.Round((l.Score-0.01)*100) / 100
			}
		}
		r.Score = max(cap, min(r.Score, r.litScore))
	}
}

// signs: s with capitals, spaces and curly apostrophes evened out, every other
// sign kept.
func signs(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(s, "’", "'"))), " ")
}

// firstSameSigns (rule samesigns): a book with a title that is the typed text,
// sign for sign, goes before the books found by a looser reading: "banks &
// banking" is Banks & Banking before Banks and Banking. Books that fit the text
// as typed keep their place ("harry potter" is still the novel, not the box set).
func firstSameSigns(q string, ws []*Work) {
	q = signs(q)
	best := math.Inf(-1)
	for _, w := range ws {
		if !w.loose && w.allWords && w.sameSigns(q) {
			best = max(best, w.Score)
		}
	}
	for _, w := range ws {
		if w.loose && w.Score >= best && !math.IsInf(best, -1) && !w.sameSigns(q) {
			w.Score = math.Round((best-0.01)*100) / 100
		}
	}
}

// sameSigns: q (see signs) is one of the titles the file has for w.
func (w *Work) sameSigns(q string) bool {
	if signs(w.Title) == q || (w.TitleEN != "" && signs(w.TitleEN) == q) || (w.TitleFR != "" && signs(w.TitleFR) == q) {
		return true
	}
	for _, a := range w.alts[:w.fileAlts] {
		if signs(a) == q {
			return true
		}
	}
	return false
}

// ---- scoring -----------------------------------------------------------------

// prep5: a work's words, read once.
type prep5 struct {
	title     string
	alts      []string
	authors   []string
	words     []string            // title words, all titles
	extra     []string            // glued and number words
	num       map[string]bool     // words of extra that come only from a number
	parts     map[string][]string // glued word -> its parts
	dt        docToks
	wholeLast bool
}

func (ix *Index) prepare5(c *q5, w *Work) {
	r := ix.rules
	pl := func(s string) string {
		if r.Letters {
			return Plain(s)
		}
		return s
	}
	p := &prep5{title: pl(w.Title), wholeLast: c.wholeLast, parts: map[string][]string{}, num: map[string]bool{}}
	t := Tokens(p.title)
	p.words = append(p.words, t...)
	joinedParts(p.title, p.parts)
	var nums []string
	if r.Numbers {
		nums = append(NumberAlts(t), numberTokens(t)...)
	} else {
		nums = NumberAlts(t)
	}
	for _, a := range w.alts {
		a = pl(a)
		p.alts = append(p.alts, a)
		at := Tokens(a)
		p.words = append(p.words, at...)
		if r.Glued {
			joinedParts(a, p.parts)
		}
		if r.Numbers {
			nums = append(nums, numberTokens(at)...)
		}
	}
	if r.Glued { // edition titles may have lost the apostrophe: "Winnie L Ourson"
		joinedParts(pl(w.TitleFR), p.parts)
		joinedParts(pl(w.TitleEN), p.parts)
	}
	has := map[string]bool{}
	for _, x := range p.words {
		has[x] = true
	}
	for g := range p.parts {
		if has[g] { // a word of its own too: "sonnets" beside "Sonnet's"
			delete(p.parts, g)
		} else {
			has[g] = true
			p.extra = append(p.extra, g)
		}
	}
	sort.Strings(p.extra)
	for _, x := range nums {
		if !has[x] {
			has[x] = true
			p.extra = append(p.extra, x)
			p.num[x] = true
		}
	}
	authors := pl(w.authors)
	a := Tokens(authors)
	a = append(a, Joined(authors)...)
	for _, s := range w.Authors {
		s = pl(s)
		p.authors = append(p.authors, s)
	}
	if r.Initials {
		a = append(a, c.initialWords(p.authors)...)
	}
	alt := w.authorTok
	if r.Letters {
		alt = plainAll(alt)
	}
	p.dt = docToks{title: append(append([]string{}, p.words...), p.extra...), author: a, authorAlt: alt, key: MainKey(p.title)}
	w.p5 = p
}

// initialWords: the other way to type the initials of an author whose surname
// is typed too: "jk" for J. K. Rowling, "j", "p" for JP Delaney.
func (c *q5) initialWords(authors []string) (out []string) {
	qt := c.lists[0]
	typed := func(sur string) bool {
		for i, q := range qt {
			if q == sur || (len(q) >= 5 && osa(q, sur, 1) <= 1) || (i == len(qt)-1 && i > 0 && !c.lastDone && strings.HasPrefix(sur, q)) {
				return true
			}
		}
		return false
	}
	for _, s := range authors {
		if ini, sur := initialsOf(s); ini != "" && typed(sur) {
			out = append(out, ini)
		}
		if k := capitals(s); k != "" && typed(surname(s)) {
			out = append(out, strings.Split(k, "")...)
		}
	}
	return out
}

// fit5: fitTitle, and the same with every number written in digits.
func (c *q5) fit5(qTitle []string, p *prep5) titleFit {
	f := fitTitle(qTitle, p.dt.key, p.alts)
	if !c.num || f.exact || len(qTitle) == 0 {
		return f
	}
	// One side in digits, the other as written: "four" is "4" and "4" is
	// "quatre", but "the four" is not "Les Quatre".
	qc := Canon(qTitle)
	try := func(key []string, alt string) {
		for _, x := range [][2][]string{{qc, key}, {qTitle, Canon(key)}} {
			if e, s, cov := titleMatch(x[0], x[1]); !f.exact && (e || (s && !f.starts)) {
				f = titleFit{e, s, cov, alt}
			}
		}
	}
	try(p.dt.key, "")
	for _, a := range p.alts {
		if f.exact {
			break
		}
		try(MainKey(a), a)
	}
	return f
}

// titleWord: matchTok over the title words; words that are only there because
// of a number or a glued spelling come second.
func (p *prep5) titleWord(q string, last bool) (int, string) {
	d, t := matchTok(q, last, p.words)
	if d > 0 && len(p.extra) > 0 {
		if d2, t2 := matchTok(q, last, p.extra); d2 < d && !p.early(q, t2) {
			return d2, t2
		}
	}
	return d, t
}

// early: t is a glued word and q ends inside its first part: "gol" is the
// start of "gold", not yet of "goldbug"; or q is a common word ("de" is not yet
// "d'espérance").
func (p *prep5) early(q, t string) bool {
	ps, ok := p.parts[t]
	return ok && q != t && (len(q) <= len(ps[0]) || p.wholeLast)
}

// expand: a glued word as its parts, for the comparison with a title.
func (p *prep5) expand(ws []string) []string {
	if len(p.parts) == 0 {
		return ws
	}
	var out []string
	for i, w := range ws {
		if ps, ok := p.parts[w]; ok {
			if out == nil {
				out = append([]string{}, ws[:i]...)
			}
			out = append(out, ps...)
		} else if out != nil {
			out = append(out, w)
		}
	}
	if out == nil {
		return ws
	}
	return out
}

// score5 scores w with the best reading of the typed text. It reports whether
// the work counts when only the extra query found it: every word matches, and
// a title that matches only through another way to write a number, or without
// the connector, must start with the typed title words.
func (ix *Index) score5(c *q5, w *Work, o Options, typos bool) bool {
	type state struct {
		score                                                                    float64
		m                                                                        Match
		titleExact, startsLike, boosted, litExact, all, asTyped, connected, soft bool
		diary                                                                    []string
	}
	save := func() state {
		return state{w.Score, w.Match, w.titleExact, w.startsLike, w.boosted, w.litExact, w.allWords, w.asTyped, w.connected, w.soft, w.diary}
	}
	load := func(s state) {
		w.Score, w.Match, w.titleExact, w.startsLike, w.boosted, w.litExact, w.allWords, w.asTyped, w.connected, w.soft, w.diary =
			s.score, s.m, s.titleExact, s.startsLike, s.boosted, s.litExact, s.all, s.asTyped, s.connected, s.soft, s.diary
	}
	valid, loose := false, false
	var best state
	for i, qt := range c.lists {
		w.titleExact, w.startsLike, w.connected, w.soft, w.diary = false, false, false, false, nil
		byNumber := ix.scoreList(c, qt, w, o)
		w.allWords = w.Match.Words == len(qt)
		w.connected, w.soft = byNumber, byNumber && !w.Match.Exact
		w.asTyped = !byNumber && w.allWords && w.Match.Typos == 0 && (w.Match.Starts || w.Match.Exact || w.Match.Author != "")
		v := w.allWords && (typos || w.Match.Typos == 0) && (!byNumber && (i == 0 || i != c.noArticle) || w.Match.Starts || w.Match.Exact)
		if i == 0 || w.Score > best.score || (v && !valid) {
			best = save()
			loose = i > 0
		}
		valid = valid || v
	}
	load(best)
	w.litScore = best.score
	if best.connected {
		w.litScore = 0
	}
	if len(c.conns) > 0 && !w.asTyped {
		for _, k := range c.conns {
			if ix.scoreConnected(c, k, w, o, typos) {
				if w.Score > best.score || !valid {
					best = save()
				}
				valid = true
			}
			load(best)
		}
	}
	w.loose = loose || w.connected
	return valid
}

// scoreConnected reads the typed words as TITLE by AUTHOR, the connector at k.
func (ix *Index) scoreConnected(c *q5, k int, w *Work, o Options, typos bool) bool {
	qt, p := c.lists[0], w.p5
	n := len(qt)
	var m Match
	var before []string
	for _, q := range qt[:k] {
		d, t := p.titleWord(q, false)
		if d == 99 || (d > 0 && !typos) {
			if q == qt[0] && articles[q] && k > 1 {
				continue
			}
			return false
		}
		m.Typos += d
		m.TitleWords++
		before = append(before, t)
	}
	for i := k + 1; i < n; i++ {
		d, alt := p.dt.authorDist(qt[i], i == n-1 && !c.lastDone)
		if d == 99 || (d > 0 && !typos) {
			return false
		}
		m.Typos += d
		m.AuthorWords++
		if alt {
			m.AltAuthorWords++
		}
	}
	fit := c.fit5(p.expand(before), p)
	if !fit.exact && !fit.starts {
		return false
	}
	m.Words, m.Exact, m.Starts, m.MatchedTitle = n, fit.exact, fit.starts, p.original(w, fit.matched)
	named := 0 // letters typed of the author
	for _, q := range qt[k+1:] {
		named += len([]rune(q))
	}
	soft := !fit.exact || named < 3
	w.titleExact, w.startsLike, w.litExact = fit.exact, fit.starts && !soft, fit.exact
	w.allWords, w.asTyped, w.connected, w.soft, w.diary = true, false, true, soft, nil
	ix.total(w, m, fit.points()+5*b2f(m.AuthorWords > 0), 1, o)
	return true
}

// original: the title as the file has it, for a title in plain letters.
func (p *prep5) original(w *Work, t string) string {
	for i, a := range p.alts {
		if a == t && i < len(w.alts) {
			return w.alts[i]
		}
	}
	return t
}

// total: words matched first, then typos, then bonus and popularity, as in score.
func (ix *Index) total(w *Work, m Match, bonus, share float64, o Options) {
	pop := 1 - math.Log(float64(w.id))/math.Log(float64(max(ix.n, 2)))
	w.boosted = o.RecentBoost > 0 && w.Year >= o.RecentFrom
	if w.boosted {
		pop += o.RecentBoost / PopWeight
	}
	w.Score = math.Round((1000*share-100*float64(m.Typos)+bonus+PopWeight*pop)*100) / 100
	w.Match = m
}

// word5: a typed word that matched a title.
type word5 struct {
	tok       string // the title word
	both, alt bool   // it also matches an author (alt: only an alternative name)
	at        int    // position in the typed text
}

func typedWords(tw []word5, qt []string) []string {
	out := make([]string, len(tw))
	for i, x := range tw {
		out[i] = qt[x.at]
	}
	return out
}

// spellsAuthor: the typed words are the start of an author's name ("anne",
// "anne fr") or the surname ("frank"); one word alone needs 4 letters.
func spellsAuthor(ws []string, lastDone bool, authors []string) bool {
	if len(ws) == 1 {
		if len(ws[0]) < minSurname || articles[ws[0]] {
			return false
		}
		for _, a := range authors {
			for _, v := range nameVariants(a) {
				if len(v) > 1 && (v[0] == ws[0] || v[len(v)-1] == ws[0]) {
					return true
				}
			}
		}
		return false
	}
	f := authorFit(ws, lastDone, authors)
	return f.exact || f.starts
}

// scoreList is score with the round-5 readings of words. byNumber: a typed
// word matched only through another way to write a number.
func (ix *Index) scoreList(c *q5, qt []string, w *Work, o Options) (byNumber bool) {
	p := w.p5
	dt := p.dt
	lastDone := c.lastDone
	var m Match
	var tw []word5
	lastInTitle := false
	for i, q := range qt {
		last := i == len(qt)-1 && !lastDone
		d1, t1 := p.titleWord(q, last)
		d2, alt := dt.authorDist(q, last)
		switch {
		case d1 <= d2 && d1 < 99:
			m.Words++
			m.TitleWords++
			m.Typos += d1
			tw = append(tw, word5{t1, d1 == d2, alt, i})
			lastInTitle = last && d1 == 0
			byNumber = byNumber || (p.num[t1] && d1 < d2)
		case d2 < 99:
			m.Words++
			m.AuthorWords++
			m.Typos += d2
			if alt {
				m.AltAuthorWords++
			}
		}
	}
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
	fit := c.fit5(p.expand(qTitle), p)
	if n := len(tw); lastInTitle && !fit.exact && tw[n-1].tok != qt[len(qt)-1] {
		q := qt[len(qt)-1]
		best := fit.points()
		for _, t := range dt.title {
			if t == tw[n-1].tok || !strings.HasPrefix(t, q) || p.early(q, t) {
				continue
			}
			qTitle[n-1] = t
			if f2 := c.fit5(p.expand(qTitle), p); f2.points() > best {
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
		type cut struct{ from, to int }
		var cuts []cut
		shortLast := !lastDone && len(qt) > 0 && len([]rune(qt[len(qt)-1])) < 3
		for k := 1; k <= len(tw) && tw[len(tw)-k].both && !shortLast; k++ {
			cuts = append(cuts, cut{len(tw) - k, len(tw)})
		}
		for k := 1; k <= len(tw) && tw[k-1].both; k++ {
			cuts = append(cuts, cut{0, k})
		}
		best, bestN, bestCut := fit.points()+bothBonus, 0, cut{}
		for _, x := range cuts {
			n, diary := x.to-x.from, []string(nil)
			if n >= len(tw) {
				continue
			}
			rest := make([]string, 0, len(tw)-n)
			for i, y := range tw {
				if i < x.from || i >= x.to {
					rest = append(rest, y.tok)
				}
			}
			f2 := c.fit5(p.expand(rest), p)
			if x.to == len(tw) && x.from > 0 && !f2.exact {
				// "the diary of anne frank": the start of the title, two words or
				// more, then the author's name, counts as such (rule diary).
				named := typedWords(tw[x.from:], qt)
				if !c.r.Diary || !f2.starts || len(rest) < 2 || (len(rest) == 2 && articles[rest[0]]) || !spellsAuthor(named, lastDone, p.authors) {
					continue
				}
				diary = named
			}
			pt := f2.points() + 5
			if pt > best || (pt == best && bestN > 0 && n < bestN) {
				best, bestN, bestCut, fit, w.diary = pt, n, x, f2, diary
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
	m.Exact, m.Starts, m.MatchedTitle = fit.exact, fit.starts, p.original(w, fit.matched)
	bonus := fit.points() + bothBonus
	w.titleExact = fit.exact
	w.startsLike = fit.starts
	if af := authorFit(qt, lastDone, p.authors); af.exact || af.starts {
		w.startsLike = true
		if pt := af.points(); pt > bonus {
			bonus = pt
			w.titleExact, w.diary = false, nil
			m.Author = "starts"
			if af.exact {
				m.Author = "exact"
			}
			m.TitleWords, m.AuthorWords = 0, m.Words
			m.Exact, m.Starts, m.MatchedTitle = false, false, ""
		}
	}
	if !w.startsLike && len(qt) == 1 && m.AuthorWords == 1 && isSurnameOf(qt[0], p.authors) {
		w.startsLike = true
		m.Author = "surname"
	}
	w.litExact = w.titleExact && (lastDone || !lastInTitle || len(tw) == 0 || tw[len(tw)-1].tok == qt[len(qt)-1])
	ix.total(w, m, bonus, words/float64(len(qt)), o)
	return byNumber
}
