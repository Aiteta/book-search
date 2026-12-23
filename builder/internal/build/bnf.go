package build

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Aiteta/book-search/builder/internal/bnf"
	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/rules/display"
	"github.com/Aiteta/book-search/builder/internal/rules/guides"
	"github.com/Aiteta/book-search/builder/internal/stage"
)

type bnfEd struct {
	ark, title, sub, author, pub, class, workArk, created, origLang string
	year, pages                                                     int
	reading                                                         bool
	blocked                                                         bool // carries an ISBN of a dropped work (spec §4.3)
	isbns                                                           []int64
	used                                                            *gRec
}

type parisRec struct{ loans, copies int }

func bnfKey(title, author string) string {
	nk := dedupe.NameKeys(author)
	k := dedupe.MainKey(title) + "|"
	if len(nk) > 0 {
		k += nk[0]
	}
	return k
}

// mergeBnF enriches Open Library works from BnF editions that share an ISBN (French flag,
// pages, earlier year, form, extra French ISBNs) and adds gated BnF-only French works
// (research/web/14-bnf-recommendation.md §3).
func mergeBnF(c *Config, d *candData, groups []*gRec, claimed map[int64]*gRec, blocked map[int64]bool, ref *guides.RefIndex) (map[string]any, []*gRec, []*gRec, error) {
	st := map[string]any{}
	db, err := stage.OpenRO(c.Root + "/work/fr/bnf.db")
	if err != nil {
		return nil, nil, nil, err
	}
	defer db.Close()
	rows, err := db.Query(`select ark, title, coalesce(subtitle,''), coalesce(author,''), coalesce(publisher,''), coalesce(year,0),
		coalesce(pages,0), coalesce(class_norm,''), reading, coalesce(work_ark,''), coalesce(created,''), isbns, coalesce(orig_lang,'')
		from bnf_editions where isbn13 is not null`)
	if err != nil {
		return nil, nil, nil, err
	}
	var eds []*bnfEd
	for rows.Next() {
		e := &bnfEd{}
		var isbns string
		rows.Scan(&e.ark, &e.title, &e.sub, &e.author, &e.pub, &e.year, &e.pages, &e.class, &e.reading, &e.workArk, &e.created, &isbns, &e.origLang)
		var xs []string
		json.Unmarshal([]byte(isbns), &xs)
		for _, x := range xs {
			if n, err := strconv.ParseInt(x, 10, 64); err == nil {
				e.isbns = append(e.isbns, n)
			}
		}
		if e.year > c.MaxYear || e.year < 1450 {
			e.year = 0
		}
		for _, x := range e.isbns {
			if blocked[x] {
				e.blocked = true
			}
		}
		if len(e.isbns) > 0 {
			eds = append(eds, e)
		}
	}
	rows.Close()
	refused := 0
	for _, e := range eds {
		if e.blocked {
			refused++
		}
	}
	st["bnf records refused (blocked isbn)"] = refused
	st["bnf editions with an ISBN"] = len(eds)
	var extracted string
	db.QueryRow(`select value from meta where key='built'`).Scan(&extracted)

	pdb, err := stage.OpenRO(c.Root + "/work/fr/paris.db")
	if err != nil {
		return nil, nil, nil, err
	}
	defer pdb.Close()
	paris := map[int64]parisRec{}
	rows, err = pdb.Query(`select isbn13, loans_2024+loans_2025, copies from paris_isbn`)
	if err != nil {
		return nil, nil, nil, err
	}
	for rows.Next() {
		var s string
		var p parisRec
		rows.Scan(&s, &p.loans, &p.copies)
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			paris[n] = p
		}
	}
	rows.Close()

	byISBN := map[int64][]*bnfEd{}
	byArk := map[string][]*bnfEd{}
	byKey := map[string][]*bnfEd{}
	for _, e := range eds {
		for _, x := range e.isbns {
			byISBN[x] = append(byISBN[x], e)
		}
		if e.workArk != "" {
			byArk[e.workArk] = append(byArk[e.workArk], e)
		}
		k := bnfKey(e.title, e.author) + "|" + dedupeVol(e.title, e.sub)
		byKey[k] = append(byKey[k], e)
	}
	t := time.Now()
	matchedWorks, newFre, pagesFilled, workPagesFilled, yearsEarlier, extraISBNs, formSet := 0, 0, 0, 0, 0, 0, 0
	attach := func(g *gRec, e *bnfEd) {
		if e.blocked {
			return
		}
		e.used = g
		if g.textbook != "" {
			g.bnfAdded = append(g.bnfAdded, e) // round 5, releaseISBNs
		}
		for _, x := range e.isbns {
			if claimed[x] != nil {
				continue
			}
			r := &isbnRow{isbn: x, pages: e.pages, lang: 2, year: e.year}
			g.isbnSet[x] = r
			g.isbns = append(g.isbns, r)
			claimed[x] = g
			extraISBNs++
		}
	}
	enrich := func(g *gRec, matched []*bnfEd) {
		if g.langs&2 == 0 {
			newFre++
		}
		g.langs |= 2
		// siblings: same work ARK, or same title + author + volume
		var sib []*bnfEd
		for _, e := range matched {
			if e.workArk != "" {
				sib = append(sib, byArk[e.workArk]...)
			}
			sib = append(sib, byKey[bnfKey(e.title, e.author)+"|"+dedupeVol(e.title, e.sub)]...)
		}
		for _, e := range sib {
			if e.used == nil {
				attach(g, e)
				matched = append(matched, e)
			}
		}
		var ps []int
		cls := map[string]int{}
		for _, e := range matched {
			// fix round 1: original-language evidence (101 $c) for the display-language rule
			if e.origLang == "" || strings.Contains(" "+e.origLang+" ", " fre ") {
				g.bnfFrOrig++
				if e.year > 0 && (g.bnfFrYear == 0 || e.year < g.bnfFrYear) {
					g.bnfFrYear = e.year
				}
				if g.bnfFrTitle == nil {
					g.bnfFrTitle = map[string]int{}
				}
				g.bnfFrTitle[e.title]++
			} else {
				g.bnfTrans++
			}
		}
		for _, e := range matched {
			if e.pages > 0 {
				ps = append(ps, e.pages)
			}
			if e.class != "" {
				cls[e.class]++
			}
			// year rule F+: matched records whose main key equals the group's
			if e.year > 0 && dedupe.MainKey(e.title) == g.mainKey {
				g.bnfYears = append(g.bnfYears, e.year)
			}
		}
		for _, r := range g.isbns {
			if r.pages == 0 {
				for _, e := range byISBN[r.isbn] {
					if e.pages > 0 {
						r.pages = e.pages
						pagesFilled++
						break
					}
				}
			}
		}
		if g.pagesN == 0 && len(ps) > 0 {
			g.pages, g.pagesN = median(ps), len(ps)
			workPagesFilled++
		}

		best, bn := "", 0
		for k, n := range cls {
			if n > bn || n == bn && k < best {
				best, bn = k, n
			}
		}
		g.bnfClass = best
		if f := classForm(best); f != "" && g.form == "" {
			g.form = f
			formSet++
		}
	}
	for _, g := range groups {
		var matched []*bnfEd
		for _, r := range g.isbns {
			for _, e := range byISBN[r.isbn] {
				if e.used == nil && !e.blocked {
					e.used = g
					matched = append(matched, e)
				}
			}
		}
		if len(matched) > 0 {
			matchedWorks++
			enrich(g, matched)
		}
	}
	st["open library works matched by ISBN"] = matchedWorks
	// title + first author match for the rest (report 12's second rule)
	gByKey := map[string]*gRec{}
	for _, g := range groups {
		if len(g.authors) == 0 {
			continue
		}
		k := bnfKey(d.ws[g.canon].title, d.authors[g.authors[0]].name) + "|" + dedupeVol(d.ws[g.canon].title, d.ws[g.canon].sub)
		if _, ok := gByKey[k]; !ok && !strings.HasPrefix(k, "|") {
			gByKey[k] = g
		}
	}
	byTitle := 0
	for _, e := range eds {
		if e.used != nil || !e.reading || e.author == "" || e.blocked {
			continue
		}
		k := bnfKey(e.title, e.author) + "|" + dedupeVol(e.title, e.sub)
		if g := gByKey[k]; g != nil && !strings.HasPrefix(k, "|") {
			byTitle++
			attach(g, e)
			enrich(g, []*bnfEd{e})
		}
	}
	st["bnf editions attached by title + author"] = byTitle
	st["works newly flagged French"] = newFre
	st["isbn rows given BnF pages"] = pagesFilled
	st["works given BnF pages"] = workPagesFilled
	// F+ again with the BnF years (spec §4.7: "call Year once after matching")
	var withB []*gRec
	for _, g := range groups {
		if len(g.bnfYears) > 0 {
			withB = append(withB, g)
		}
	}
	parallel(len(withB), 12, func(i int) {
		g := withB[i]
		old := g.year
		y, k := groupYear(c, d, g, g.authors, g.bnfYears)
		g.year, g.yearKind = y, yearKindOf(k)
		if y != old {
			mergeStats.Lock()
			yearsEarlier++
			mergeStats.Unlock()
		}
	})
	st["works whose year changed with BnF years"] = yearsEarlier
	st["extra BnF ISBNs added to works"] = extraISBNs
	st["works given a BnF form"] = formSet

	// trade publishers: 20+ reading-class editions since 2020
	pubN := map[string]int{}
	for _, e := range eds {
		if e.reading && e.year >= 2020 && e.pub != "" {
			pubN[bnf.Key(e.pub)]++
		}
	}
	cutoff := c.Date[:4] + c.Date[5:7] + c.Date[8:10]
	y, _ := strconv.Atoi(cutoff[:4])
	recentFrom := strconv.Itoa(y-2) + cutoff[4:]
	// BnF-only works
	type bg struct {
		eds []*bnfEd
	}
	cand := map[string]*bg{}
	var order []string
	for _, e := range eds {
		if e.used != nil || !e.reading || e.class == "" || e.blocked {
			continue
		}
		k := bnfKey(e.title, e.author) + "|" + dedupeVol(e.title, e.sub)
		if strings.HasPrefix(k, "|") {
			continue
		}
		if e.author == "" && dedupeGeneric(dedupe.MainKey(e.title)) {
			continue
		}
		b := cand[k]
		if b == nil {
			b = &bg{}
			cand[k] = b
			order = append(order, k)
		}
		b.eds = append(b.eds, e)
	}
	var out, dropped []*gRec
	admittedParis, admittedRecent := 0, 0
	bnfDrops := map[string]int{}
	for _, k := range order {
		b := cand[k]
		var p parisRec
		seen := map[int64]bool{}
		recent, trade := false, false
		for _, e := range b.eds {
			for _, x := range e.isbns {
				if !seen[x] {
					seen[x] = true
					pp := paris[x]
					p.loans += pp.loans
					p.copies += pp.copies
				}
			}
			if e.created >= recentFrom && e.year >= y-2 {
				recent = true
			}
			if pubN[bnf.Key(e.pub)] >= 20 {
				trade = true
			}
		}
		parisSig := p.loans > 0 || p.copies >= 5
		recentTrade := recent && trade
		if !parisSig && !recentTrade {
			continue
		}
		if parisSig {
			admittedParis++
		} else {
			admittedRecent++
		}
		g := &gRec{canon: -1, bnfOnly: true, paris: parisSig, isbnSet: map[int64]*isbnRow{}, langs: 2}
		// display record: the edition with most Paris copies, then the newest
		sort.SliceStable(b.eds, func(i, j int) bool {
			ci, cj := 0, 0
			for _, x := range b.eds[i].isbns {
				ci += paris[x].copies
			}
			for _, x := range b.eds[j].isbns {
				cj += paris[x].copies
			}
			if ci != cj {
				return ci > cj
			}
			return b.eds[i].year > b.eds[j].year
		})
		top := b.eds[0]
		g.title, g.sub, g.bnfAuthor = top.title, top.sub, top.author
		g.dTitle, g.dSub = g.title, g.sub
		g.bnfArkTop = top.ark
		// stable key: the ark of the group's earliest-created record, ties to the smallest ark (spec §4.4)
		key := b.eds[0]
		for _, e := range b.eds[1:] {
			if e.created != "" && (key.created == "" || e.created < key.created || e.created == key.created && e.ark < key.ark) ||
				e.created == "" && key.created == "" && e.ark < key.ark {
				key = e
			}
		}
		g.ark = key.ark
		nOrig, nOther := 0, 0
		for _, e := range b.eds {
			if e.origLang != "" {
				nOrig++
				if !strings.Contains(" "+e.origLang+" ", " fre ") && e.origLang != "fre" {
					nOther++
				}
			}
		}
		g.bnfOrig = nOrig > 0 && nOther == nOrig
		g.mainKey = dedupe.MainKey(top.title)
		var ps []int
		cls := map[string]int{}
		altSeen := map[string]bool{}
		for _, e := range b.eds {
			attach(g, e)
			g.edCount++
			if e.pages > 0 {
				ps = append(ps, e.pages)
			}
			if e.year > 0 && (g.year == 0 || e.year < g.year) {
				g.year = e.year
			}
			cls[e.class]++
			if f := dedupe.Fold(e.title); f != dedupe.Fold(g.title) && !altSeen[f] && len(g.alts) < 5 {
				altSeen[f] = true
				g.alts = append(g.alts, display.Alt{Title: e.title, Lang: 2})
			}
		}
		if len(g.isbns) == 0 {
			continue
		}
		g.pages, g.pagesN = median(ps), len(ps)
		best, bn := "", 0
		for k, n := range cls {
			if n > bn || n == bn && k < best {
				best, bn = k, n
			}
		}
		g.bnfClass = best
		g.form = classForm(best)
		switch {
		case best == "809":
			g.audience = "children"
		case best == "801" || best == "802" || best == "803" || best == "805":
			g.fiction = "fiction"
		case best != "":
			g.fiction = "nonfiction"
		}
		if g.audience == "" {
			g.audience = "adult"
		}
		if g.fiction == "" {
			g.fiction = "unknown"
		}
		if g.bnfOrig {
			g.yearKind = 2
		}
		var pubs []string
		for _, e := range b.eds {
			pubs = append(pubs, e.pub)
		}
		if rule, why := bnfOnlyDrop(c, g, top.class, pubs, ref); rule != "" {
			g.drop, g.dropReason, g.dropStage = rule, why, "M8"
			bnfDrops[rule]++
			// its ISBNs stay unclaimed; the records are not offered to another work
			dropped = append(dropped, g)
			continue
		}
		f := Feat{Fre: len(b.eds), ISBNEds: len(b.eds), Y: g.year, Loans: p.loans, Copies: p.copies}
		g.score = V4(&f, c.DumpYear)
		if recentTrade && !parisSig {
			g.score += recentW / 2 // a recent trade book with no Paris signal yet: half the new-book boost
		}
		out = append(out, g)
	}
	st["bnf-only works admitted (Paris signal)"] = admittedParis
	st["bnf-only works admitted (recent trade, no Paris signal)"] = admittedRecent
	st["bnf-only works"] = len(out)
	st["bnf-only works dropped (guides, groups)"] = bnfDrops
	st["bnf extraction (bnf.db built)"] = extracted
	c.Logf("  bnf merge %s", time.Since(t).Round(time.Second))
	return st, out, dropped, nil
}

func dedupeVol(title, sub string) string { return dedupe.VolTag(title, sub) }
func dedupeGeneric(k string) bool        { return dedupe.IsGeneric(k) }
