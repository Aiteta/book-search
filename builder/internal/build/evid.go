package build

// Round 5, topic "titles": what the editions say about a title that two records of one author share.

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/rules/display"
)

// titleEv: how the editions of the popular book g and of the record o use the title t.
type titleEv struct {
	all, t [3]int // g's editions in English, French, untagged or other: all of them, and those titled t
	top    [2]int // the commonest title's editions in English and in French
	own    [2]int // editions titled as g is shown, in English and in French
	naming int    // editions titled t that also carry g's own title: "Mistborn: The Final Empire"
	oAll   int    // o's editions
	oT     int    // of them titled t
	oG     int    // of them titled (or subtitled) as g
	isbn   int    // ISBNs on editions of both records
	gComic int    // g's editions that say they are comics
	oComic int
	orig   int // editions of o whose "translation of" note is a title of g, or the original title in g's own notes
	origT  int // g's editions titled t whose note is a title of g
	origX  int // g's editions titled t whose note is neither a title of g nor t
	// the originals that the editions name ("translation of"): on those titled t (of g and o), and on
	// those with g's shown title; and how many of the first agree with one of the second
	noteT, noteG, agree int
}

// otherOriginal: the editions with this title are translations of another original than those with the
// book's own title ("The Metaphysics" on Poetics; "The Cloak" on Dead Souls).
func (e titleEv) otherOriginal() bool { return e.noteT > 0 && e.noteG > 0 && 4*e.agree < e.noteT }

func (e titleEv) n() int { return e.t[0] + e.t[1] + e.t[2] }

func edKeys(e *edRec) (title, whole string) {
	t := display.JoinPrefix(e.prefix, e.title)
	return fullKey(t), fullKey(t + " " + e.sub)
}

func hasWords(whole, part string) bool {
	return part != "" && strings.Contains(" "+whole+" ", " "+part+" ")
}

// evidence reads the editions of both records. A title counts as t with or without a subtitle.
func evidence(d *candData, g, o *gRec, t string) titleEv {
	var ev titleEv
	k, gk := fullKey(t), fullKey(g.dTitle)
	if k == "" {
		return ev
	}
	is := func(title string) bool { return title == k || fullKey(display.MainKey(title)) == k }
	names := map[string]bool{}
	for _, x := range []string{g.dTitle, g.title, g.titleEN, g.titleFR} {
		names[fullKey(display.MainKey(x))] = true
	}
	delete(names, k)
	delete(names, "")
	notes := map[string]int{}
	noteT, noteG := map[string]int{}, map[string]int{}
	count := [2]map[string]int{{}, {}}
	ib := map[int64]bool{}
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			title, whole := edKeys(e)
			head := fullKey(display.MainKey(display.JoinPrefix(e.prefix, e.title)))
			l := 2
			if e.lang == 1 || e.lang == 2 {
				l = int(e.lang) - 1
				count[l][head]++
				if title == gk || head == gk {
					ev.own[l]++
				}
			}
			ev.all[l]++
			note := fullKey(display.MainKey(e.trof))
			if note != "" && note != k {
				notes[note]++
			}
			if note != "" && (title == gk || head == gk) {
				noteG[note]++
			}
			if is(title) || head == k {
				if note != "" {
					noteT[note]++
				}
				ev.t[l]++
				if names[note] {
					ev.origT++
				} else if note != "" && note != k {
					ev.origX++
				}
				if gk != k && hasWords(whole, gk) {
					ev.naming++
				}
			}
			if graphicEd(e) {
				ev.gComic++
			}
			for _, x := range e.isbns {
				ib[x] = true
			}
		}
	}
	for l, c := range count {
		for _, n := range c {
			ev.top[l] = max(ev.top[l], n)
		}
	}
	for _, m := range o.members {
		for _, e := range d.ws[m].eds {
			title, whole := edKeys(e)
			head := fullKey(display.MainKey(display.JoinPrefix(e.prefix, e.title)))
			ev.oAll++
			if note := fullKey(display.MainKey(e.trof)); note != "" && (names[note] || notes[note] >= 2) {
				ev.orig++
			}
			if is(title) || head == k {
				ev.oT++
				if note := fullKey(display.MainKey(e.trof)); note != "" {
					noteT[note]++
				}
			}
			if gk != k && hasWords(whole, gk) {
				ev.oG++
			}
			if graphicEd(e) {
				ev.oComic++
			}
			for _, x := range e.isbns {
				if ib[x] {
					ev.isbn++
				}
			}
		}
	}
	for a, n := range noteT {
		ev.noteT += n
		for b := range noteG {
			if similarTitles(a, b) || 3*levenshtein([]rune(a), []rune(b)) <= max(len(a), len(b)) {
				ev.agree += n // transliterations differ: "Ottsy i deti", "Otcy i deti"
				break
			}
		}
	}
	for _, n := range noteG {
		ev.noteG += n
	}
	return ev
}

// pairDump writes every title that two records of one author share, with the evidence (only when
// OLBUILD_PAIRS names a file; for research, it changes nothing).
type pairDump struct {
	f   *os.File
	w   *bufio.Writer
	use *titleUse
}

var pairs *pairDump

func openPairs() {
	pairs = nil
	p := os.Getenv("OLBUILD_PAIRS")
	if p == "" {
		return
	}
	f, err := os.Create(p)
	if err != nil {
		return
	}
	pairs = &pairDump{f: f, w: bufio.NewWriter(f)}
	fmt.Fprintln(pairs.w, "stage\thow\tt\tseries\tg_ol\tg_pos\tg_title\tg_sub\tg_authors\tg_year\tg_eds\tg_readers\tg_lang\tg_form\tg_mark"+
		"\to_ol\to_pos\to_title\to_sub\to_authors\to_year\to_eds\to_readers\to_lang\to_form\to_mark"+
		"\ten\ten_t\tfr\tfr_t\tun\tun_t\ttop_en\ttop_fr\town_en\town_fr\tnaming\to_all\to_t\to_g\tisbn\tg_comic\to_comic\torig\torig_t\torig_x\tnote_t\tnote_g\tagree\tother\tdone")
}

func (p *pairDump) close() {
	if p != nil {
		p.w.Flush()
		p.f.Close()
	}
}

func authorList(d *candData, g *gRec) string {
	if g.bnfOnly {
		return g.bnfAuthor
	}
	var out []string
	for _, a := range g.authors {
		out = append(out, d.dispName(a))
	}
	return strings.Join(out, ", ")
}

func olKey(g *gRec) string {
	if g.bnfOnly {
		return g.ark
	}
	return fmt.Sprintf("OL%dW", g.ol)
}

func (p *pairDump) put(d *candData, stage, how, t string, series int, g, o *gRec, gi, oi int, done string) {
	if p == nil {
		return
	}
	c := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	mark := func(g *gRec) string {
		var m []string
		if display.HasMarker(g.dTitle) {
			m = append(m, "marker")
		}
		if isListTitle(g.dTitle) {
			m = append(m, "list")
		}
		if v := display.VolTag(g.dTitle, g.dSub); v != "" {
			m = append(m, v)
		}
		return strings.Join(m, ",")
	}
	side := func(g *gRec, i int) string {
		return fmt.Sprintf("%s\t%d\t%s\t%s\t%s\t%d\t%d\t%d\t%d\t%s\t%s", olKey(g), i+1, c(g.dTitle), c(g.dSub), c(authorList(d, g)), g.year, g.edCount, g.readersMax, g.dispLang, g.form, mark(g))
	}
	e := evidence(d, g, o, t)
	fmt.Fprintf(p.w, "%s\t%s\t%s\t%d\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%s\n", stage, how, c(t), series, side(g, gi), side(o, oi),
		e.all[0], e.t[0], e.all[1], e.t[1], e.all[2], e.t[2], e.top[0], e.top[1], e.own[0], e.own[1], e.naming, e.oAll, e.oT, e.oG, e.isbn, e.gComic, e.oComic, e.orig, e.origT, e.origX, e.noteT, e.noteG, e.agree, p.use.other(d, g, t), done)
}

// titleHolders: how many works of an author carry a title as an alternative or translated title, or
// at the start of a longer display title. Three or more: it names a series.
func titleHolders(d *candData, final []*gRec) map[akT]int {
	n := map[akT]int{}
	for _, g := range final {
		a := authorKey(d, g)
		if a == "" || g.drop != "" {
			continue
		}
		own := fullKey(g.dTitle)
		seen := map[string]bool{own: true}
		add := func(k string) {
			if k != "" && !seen[k] {
				seen[k] = true
				n[akT{a, k}]++
			}
		}
		add(fullKey(g.titleEN))
		add(fullKey(g.titleFR))
		for _, x := range g.alts {
			add(fullKey(x.Title))
		}
		for _, x := range g.ftsExtra {
			add(fullKey(x))
		}
		add(fullKey(display.MainKey(g.dTitle)))
		if g.dSub != "" && !editionNote(g.dTitle, g.dSub, g.dTitle) {
			n[akT{a, own}]++ // "Dog Man" | "Fetch-22"
		}
	}
	return n
}

// dumpCollisions: every alternative or translated title that is another record's display title.
func dumpCollisions(d *candData, stage string, final []*gRec) {
	if pairs == nil {
		return
	}
	pairs.use = newTitleUse(d, final)
	series := pairs.use.holders
	owner := map[akT]int{}
	for i, g := range final {
		if a, k := authorKey(d, g), fullKey(g.dTitle); a != "" && k != "" && g.drop == "" {
			if _, ok := owner[akT{a, k}]; !ok {
				owner[akT{a, k}] = i
			}
		}
	}
	for i, g := range final {
		a := authorKey(d, g)
		if a == "" || g.drop != "" {
			continue
		}
		seen := map[string]bool{fullKey(g.dTitle): true}
		put := func(how, t string) {
			k := fullKey(t)
			if k == "" || seen[k] {
				return
			}
			seen[k] = true
			if j, ok := owner[akT{a, k}]; ok && j != i {
				pairs.put(d, stage, how, t, series[akT{a, k}], g, final[j], i, j, "")
			}
		}
		put("en", g.titleEN)
		put("fr", g.titleFR)
		for _, x := range g.alts {
			put("alt", x.Title)
		}
		for _, x := range g.ftsExtra {
			put("extra", x)
		}
	}
}

// surnamesOf: the last word of each author name of a record (at most three).
func surnamesOf(d *candData, g *gRec) []string {
	var out []string
	names := []string{g.bnfAuthor}
	if !g.bnfOnly {
		names = names[:0]
		for _, a := range g.authors[:min(3, len(g.authors))] {
			names = append(names, d.dispName(a))
		}
	}
	for _, n := range names {
		if t := display.Toks(display.StripParens(n)); len(t) > 0 {
			out = append(out, t[len(t)-1])
		}
	}
	return out
}

// dumpSameTitle: every record that has the display title of a better-ranked one with a common author surname.
func dumpSameTitle(d *candData, stage string, final []*gRec) {
	if pairs == nil {
		return
	}
	pairs.use = newTitleUse(d, final)
	series := pairs.use.holders
	first := map[akT]int{}
	for i, g := range final {
		if g.drop != "" || g.dTitle == "" {
			continue
		}
		full := strings.ReplaceAll(fullKey(g.dTitle), " ", "")
		keys := []string{full}
		if display.VolTag(g.dTitle, g.dSub) != "" {
			if mk := strings.ReplaceAll(fullKey(display.MainKey(g.dTitle)), " ", ""); mk != full && mk != "" {
				keys = append(keys, mk)
			}
		}
		if dedupe.IsGeneric(display.MainKey(g.dTitle)) || full == "" {
			continue
		}
		hit := false
		for _, s := range surnamesOf(d, g) {
			for n, k := range keys {
				if j, ok := first[akT{s, k}]; ok && !hit {
					hit = true
					pairs.put(d, stage, []string{"same", "volume"}[n], final[j].dTitle, series[akT{authorKey(d, final[j]), fullKey(final[j].dTitle)}], final[j], g, j, i, "")
				}
			}
		}
		if s := surnamesOf(d, g); len(s) > 0 {
			if _, ok := first[akT{s[0], full}]; !ok {
				first[akT{s[0], full}] = i
			}
		}
	}
}
