package build

// M10: omnibus and box-set records (spec §4.5), on the M9 sorted list. Parts are the works at
// position <= N_ref (c.RefCut). Ported from the reference apply_main.go / isbnmove_main.go.

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/rules/guides"
)

// keptWhy: the omnibus decision on a kept volume (keep.go).
const keptWhy = "kept volume"

type omniDec struct {
	kind, stem string
	comps      []*guides.Member
	drop       bool
	same       int // position of the book a one-book set merges into (0 = none)
	keysTo     int // fix round 1: position of the book a mis-titled single book's keys resolve to
	why        string
}

// mistitledTarget (fix round 1): the part whose main key titles most of the editions of a mis-titled
// single book ("Novels (Pride and Prejudice / Sense and Sensibility)", whose editions are mostly
// "Pride and Prejudice"), when it ranks above w and shares w's first author; 0 = none.
func mistitledTarget(w *guides.Work, comps []*guides.Member) int {
	if len(w.AuthorIDs) == 0 {
		return 0
	}
	cnt := map[string]int{}
	for _, e := range w.EdTitles {
		cnt[guides.MainKey(e)]++
	}
	best, bn := 0, 0
	for _, m := range comps {
		if m.ID >= w.ID || cnt[m.Main] <= bn {
			continue
		}
		for _, a := range m.AuthorIDs {
			if a == w.AuthorIDs[0] {
				best, bn = m.ID, cnt[m.Main]
				break
			}
		}
	}
	return best
}

func omnibusPass(c *Config, d *candData, all []*gRec) (map[string]int, map[string][]string) {
	n := len(all)
	wks := make([]*guides.Work, n)
	kind := make([]string, n)
	stem := make([]string, n)
	aboutKey := make([]string, n)
	aboutWord := make([]string, n)
	parallel(n, 12, func(i int) {
		g := all[i]
		w := guideWork(d, g, i+1, g.fiction, g.form, true)
		wks[i] = w
		kind[i], stem[i] = guides.OmnibusKind(w)
		if kind[i] == "" {
			aboutKey[i], aboutWord[i] = guides.SeriesAboutStem(w)
		}
	})
	byAuthor := map[int64][]*guides.Member{}
	for i := 0; i < n && i < c.RefCut; i++ {
		w := wks[i]
		m := &guides.Member{ID: i + 1, Main: guides.MainKey(w.Title), Text: guides.Pad(w.Title + " " + w.Sub),
			Readers: w.Readers, Editions: w.Editions, Omnibus: kind[i] != "" || all[i].ownName != "", Title: w.Title, Sub: w.Sub, AuthorIDs: w.AuthorIDs}
		if len(w.AuthorIDs) > 0 {
			m.First = w.AuthorIDs[0]
		}
		m.Keys = otherKeys(all[i], m.Main)
		for _, a := range w.AuthorIDs {
			byAuthor[a] = append(byAuthor[a], m)
		}
	}
	otherWork := func(w *guides.Work) bool {
		if len(w.AuthorIDs) == 0 {
			return false
		}
		for _, m := range byAuthor[w.AuthorIDs[0]] {
			if m.ID != w.ID && !m.Omnibus && m.First == w.AuthorIDs[0] {
				return true
			}
		}
		return false
	}
	decs := make([]omniDec, n)
	parallel(n, 12, func(i int) {
		g, w := all[i], wks[i]
		if g.drop != "" {
			return // dropped earlier in M9 (copycat)
		}
		k, st := kind[i], stem[i]
		if k == "" && aboutKey[i] != "" && len(w.AuthorIDs) > 0 {
			for _, m := range byAuthor[w.AuthorIDs[0]] {
				if m.ID != w.ID && !m.Omnibus && m.First == w.AuthorIDs[0] && m.Main == aboutKey[i] {
					k, st = "S:"+aboutWord[i], aboutKey[i]
					break
				}
			}
		}
		comps, list := guides.Components(w, st, byAuthor)
		if omniTrace != nil && omniTrace.MatchString(g.title) && k == "" && !list {
			c.Logf("  trace omnibus #%d %q: no kind, no list (comps %d, authors %v)", i+1, g.title, len(comps), w.AuthorIDs)
		}
		if g.ownName != "" { // round 5: a kept volume (keep.go)
			decs[i] = omniDec{kind: "kept", comps: comps, why: keptWhy}
			return
		}
		if k == "" && !list {
			return
		}
		dc := omniDec{kind: k, stem: st, comps: comps}
		if k == "" {
			dc.kind = "L"
		}
		dc.why = "no component found"
		if g.absorbed {
			dc.why = "absorbed parts (exempt)"
			decs[i] = dc
			return
		}
		set, single, ne := guides.EditionCounts(w, comps)
		share := 1.0
		if ne > 0 {
			share = float64(set) / float64(ne)
		}
		authorOmni := len(comps) == 0 && st == "" && strings.HasPrefix(k, "W:omnibus") && otherWork(w)
		strong := k != "" && k[0] == 'P'
		listOrSeries := k == "" || k[0] == 'S'
		switch {
		case k == guides.TrailingRangeKind && len(comps) < 2:
			dc.why = "trailing range with fewer than 2 parts"
		case guides.Mistitled(set, single):
			dc.why = "mis-titled single book"
			// fix round 1: it is that book: drop the record, move the ISBNs titled as the book, and
			// resolve its keys to the book (it no longer shows above the book in search)
			if p := mistitledTarget(w, comps); p > 0 {
				dc.drop, dc.keysTo = true, p
				dc.why = "mis-titled single book, merged"
			}
		case listOrSeries && guides.StoryCollection(w, comps) && !(strongList(w.Title) && len(comps) >= 2):
			dc.why = "story collection"
		default:
			if named, _ := guides.NamedCompilation(w, comps); listOrSeries && named != "" && guides.NamedBookKept(w, comps) &&
				!(strongList(w.Title) && len(comps) >= 2) {
				dc.why = "named compilation"
				break
			}
			// fix round 3: a " / " or ";" list of two kept works is never read as one book
			// ("Novels (Black House / Talisman)", "The Bachman Books (Long Walk / Rage / …)")
			oneb := len(comps) > 0 && guides.ReadAsOneBook(w, comps) && (!strong || share < 0.5) && !(strongList(w.Title) && len(comps) >= 2)
			safe := (len(comps) > 0 || authorOmni) && !oneb
			dc.drop = strong && !oneb || safe
			if oneb {
				dc.why = "read as one book"
			}
		}
		if dc.drop && dc.keysTo == 0 {
			dc.same = guides.SameBook(w, k, st, comps)
		}
		if omniTrace != nil && omniTrace.MatchString(g.title) {
			c.Logf("  trace omnibus #%d %q kind=%q stem=%q comps=%d set=%d single=%d drop=%v why=%q same=%d keysTo=%d", i+1, g.title, dc.kind, st, len(comps), set, single, dc.drop, dc.why, dc.same, dc.keysTo)
		}
		decs[i] = dc
	})
	st := map[string]int{}
	ex := map[string][]string{}
	note := func(k, s string) {
		if len(ex[k]) < 10 {
			ex[k] = append(ex[k], s)
		}
	}
	dropped := make([]bool, n)
	for i := range decs {
		if decs[i].drop {
			dropped[i] = true
		}
	}
	for i := range decs {
		dc := decs[i]
		g := all[i]
		if dc.kind == "" {
			continue
		}
		if !dc.drop {
			st["kept: "+dc.why]++
			if dc.why != keptWhy {
				continue
			}
		}
		label := fmt.Sprintf("#%d OL%dW %q (%s)", i+1, g.ol, g.title, dc.kind)
		if g.bnfOnly {
			label = fmt.Sprintf("#%d %s %q (%s)", i+1, g.ark, g.title, dc.kind)
		}
		if !dc.drop { // a kept volume: only ISBNs of editions that are one part go
			movePartISBNs(d, all, dropped, i, dc, label, st, note)
			continue
		}
		g.drop, g.dropReason, g.dropStage, g.dropPos = "omnibus", dc.kind, "M10", i+1
		st["dropped"]++
		if i+1 <= c.RefCut {
			st["dropped (position <= N_ref)"]++
		}
		if dc.same > 0 && dc.same-1 < n && !dropped[dc.same-1] && all[dc.same-1] != g {
			p := all[dc.same-1]
			for _, r := range g.isbns {
				r.part = ""
				p.isbns = append(p.isbns, r)
				p.isbnSet[r.isbn] = r
			}
			st["one-book set merged"]++
			st["isbn rows merged with a one-book set"] += len(g.isbns)
			p.edCount += g.edCount
			for _, m := range g.members {
				p.aliasKeys = append(p.aliasKeys, d.ws[m].work)
			}
			p.aliasKeys = append(p.aliasKeys, g.aliasKeys...)
			g.dropReason = dc.kind + " -> merged"
			g.dropStage = "M10merge"
			note("one-book set merged", fmt.Sprintf("%s -> #%d OL%dW %q", label, dc.same, p.ol, p.title))
			continue
		}
		note("dropped "+dc.kind[:1], label)
		movePartISBNs(d, all, dropped, i, dc, label, st, note)
		if dc.keysTo > 0 && dc.keysTo-1 < n && !dropped[dc.keysTo-1] {
			p := all[dc.keysTo-1]
			if !g.bnfOnly && !p.bnfOnly {
				for _, m := range g.members {
					p.aliasKeys = append(p.aliasKeys, d.ws[m].work)
				}
				p.aliasKeys = append(p.aliasKeys, g.aliasKeys...)
			}
			g.dropReason = dc.kind + " -> mis-titled single book of #" + fmt.Sprint(dc.keysTo)
			g.dropStage = "M10merge"
			st["mis-titled single book merged"]++
			note("mis-titled single book merged", fmt.Sprintf("%s -> #%d OL%dW %q", label, dc.keysTo, p.ol, p.title))
		}
	}
	return st, ex
}

// movePartISBNs gives the ISBNs of the set at index i to its parts when every edition that carries
// one is titled as exactly that part. A dropped set loses its other ISBNs, a kept volume (keep.go)
// keeps them; the parts of a kept volume may rank below it.
func movePartISBNs(d *candData, all []*gRec, dropped []bool, i int, dc omniDec, label string, st map[string]int, note func(k, s string)) {
	g := all[i]
	kept := g.ownName != ""
	setPos := i + 1
	if kept {
		setPos = 0
	}
	// ISBN moves: every edition carrying the ISBN is titled as exactly one listed part
	var ts []*guides.MoveTarget
	for _, m := range dc.comps {
		if m.ID-1 >= len(all) || dropped[m.ID-1] {
			continue
		}
		t := all[m.ID-1]
		var alts []string
		for _, a := range t.legacyAlts {
			alts = append(alts, a.title)
		}
		ts = append(ts, &guides.MoveTarget{ID: m.ID, Title: t.title, Sub: t.sub, Alts: alts, AuthorIDs: ids64(t.listed), AuthorNames: d.olNames(t.listed)})
	}
	x := guides.NewMoveIndex(guides.MoveOmnibus{ID: setPos, Title: g.title, AuthorIDs: ids64(g.listed), AuthorNames: d.olNames(g.listed)}, ts)
	edTitles := map[int64][]string{}
	whole := map[int64]bool{} // kept volume: the edition names several parts
	if len(ts) > 0 && !g.bnfOnly {
		for _, m := range g.members {
			for _, e := range d.ws[m].eds {
				for _, xx := range e.isbns {
					edTitles[xx] = append(edTitles[xx], e.title)
					if kept && !partISBN(e.sub, dc.comps, e.title) {
						whole[xx] = true
					}
				}
			}
		}
	}
	var stay []*isbnRow
	for _, r := range g.isbns {
		var tg *guides.MoveTarget
		ok := r.ed != 0 && !whole[r.isbn] && len(edTitles[r.isbn]) > 0
		for _, t := range edTitles[r.isbn] {
			if !ok {
				break
			}
			m := x.Match(t)
			if m == nil || tg != nil && m != tg {
				ok = false
				break
			}
			tg = m
		}
		if ok && tg != nil {
			p := all[tg.ID-1]
			r.part = ""
			p.isbns = append(p.isbns, r)
			p.isbnSet[r.isbn] = r
			st["isbn moved to a part"]++
			note("isbn moved", fmt.Sprintf("%d: %s -> #%d OL%dW %q", r.isbn, label, tg.ID, p.ol, p.title))
			delete(g.isbnSet, r.isbn)
		} else if kept {
			stay = append(stay, r)
		} else {
			st["isbn dropped with the set"]++
		}
	}
	if kept {
		g.isbns = stay
	}
}

// otherKeys (fix round 3): main keys of the work's translated and English/French alt titles other than main.
func otherKeys(g *gRec, main string) []string {
	var out []string
	seen := map[string]bool{main: true}
	add := func(t string) {
		if k := guides.MainKey(t); k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	add(g.dTitle)
	add(g.titleEN)
	add(g.titleFR)
	for _, a := range g.alts {
		if a.Lang&3 != 0 {
			add(a.Title)
		}
	}
	return out
}

// strongList (fix round 2): the title lists books with " / " or ";" ("Novels and Stories 1932-1937
// (In Dubious Battle / Of Mice and Men / ...)"): with two of them kept as works by the same author,
// the story-collection and named-compilation exemptions do not apply.
func strongList(t string) bool { return strings.Contains(t, " / ") || strings.Contains(t, ";") }

// omniTrace: OLBUILD_TRACE (a regexp on the canonical title) logs the omnibus decision of matching works.
var omniTrace = func() *regexp.Regexp {
	if v := os.Getenv("OLBUILD_TRACE"); v != "" {
		return regexp.MustCompile(v)
	}
	return nil
}()
