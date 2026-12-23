package build

// buildGroup (M7): display title and alt titles (T1-T5, A1-A3), author list (U1-U3), year F+,
// page median, cover, edition counts, round-3 alt titles (for the ISBN move). Ported from
// research/display/titles-authors/scripts/tadisplay/main.go (process) and the round-3 buildGroup.

import (
	"regexp"
	"sort"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/clean"
	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/rules/display"
)

var occCreator = map[string]bool{"Q715301": true, "Q1114448": true, "Q191633": true}
var occTrEd = map[string]bool{"Q333634": true, "Q1607826": true}

var (
	splitBS  = regexp.MustCompile(`\s*[;/\[\]]\s*`)
	splitBS2 = regexp.MustCompile(`(?i),\s*(translated|traduit|illustrat|edited|with |introduction|preface|foreword|notes)`)
	roleTr   = regexp.MustCompile(`translat|traduit|traduction|traduc|\btrad\b|\btr\b|ubersetz|vertaald|traducid|traduzid|tradotto|english version|version francaise|rendered into|done into english|adaptation francaise|texte francais|traduzione`)
	roleIl   = regexp.MustCompile(`illustr|pictures|drawings|drawn by|dessin|images de|artwork|art by|\bartist|colou?r|lettering|\bcover|photograph|photos|ilustra`)
	roleEd   = regexp.MustCompile(`edited|editor|\bed\b|\beds\b|edition etablie|etabli|presente par|presentee par|presentation|introduc|\bintro\b|foreword|preface|afterword|postface|\bnotes\b|commentar|annotat|selected|selection|compiled|compil|abridged|adapted|adapt|retold|narrat|read by|lu par|prepared|revised|with an essay|essay by|study guide|choisi|\bchoix\b|avant propos|simplified`)
	roleAu   = regexp.MustCompile(`\bwritten\b|\bwrote\b|\becrit\b|\btext by\b|\btexte de\b|\bstory by\b|\bwords by\b|\bscenario\b|\bauthor\b`)
	ctTr     = regexp.MustCompile(`transl|tradu`)
	ctIl     = regexp.MustCompile(`illustr|cover|\bart|design|colou?r|letter|photo|drawing|\bink|pencil`)
	ctAuthor = regexp.MustCompile(`^(author|writer|co-author|creator|additional author|author name)`)
	// a [n/m] marker of a part title (never a title or alt title of an R5 set)
	slashMarkRe = regexp.MustCompile(`\s*\[\s*\d{1,2}\s*/\s*(\d{1,2}|\?)\s*\]|[.,]\s*\d{1,2}\s*/\s*(\d{1,2}|\?)\s*$`)
)

func segments(bs string) []string {
	bs = splitBS2.ReplaceAllString(bs, ";$1")
	var out []string
	for _, p := range splitBS.Split(bs, -1) {
		if f := display.Fold(p); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func nameKey(n string) string {
	if k := dedupe.NameKeys(n); len(k) > 0 {
		return k[0]
	}
	return display.Fold(n)
}

// latinAlts: the author_alt names (Wikidata names that fold differently from the OL name, <= 10).
func altNames(a *authorRec) []string {
	seen := map[string]bool{dedupe.Fold(a.name): true}
	var out []string
	for _, n := range a.wdNames {
		f := strings.Join(strings.Fields(dedupe.Fold(n)), " ")
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, n)
		if len(out) >= 10 {
			break
		}
	}
	return out
}

func buildGroup(c *Config, d *candData, g *gRec) {
	ws := d.ws
	cw := ws[g.canon]
	np := nonPart(d, g)
	// ---- editions: counts, pages, covers, legacy alt titles ----
	var pages, pagesWhole []int
	partEds := 0 // fix round 2: editions with a volume marker ("tome 1", "vol. 2")
	tomeEds := 0 // fix round 3: of which a tome marker (tome, volume, part, "n of m"; not "book n", "no. n", "#n")
	tomeNums := map[string]int{}
	type cov struct {
		id   int64
		logs int32
		ef   bool
		year uint16
		part bool
	}
	var covs []cov
	alts := map[string]*altRec{}
	ownF := map[string]bool{dedupe.Fold(g.title): true, dedupe.Fold(cw.title): true}
	addAlt := func(title string, lang int) {
		f := dedupe.Fold(title)
		if strings.TrimSpace(f) == "" || ownF[f] {
			return
		}
		a := alts[f]
		if a == nil {
			a = &altRec{title: title}
			alts[f] = a
		}
		a.n++
		a.lang |= lang
	}
	inNP := map[int32]bool{}
	for _, m := range np {
		inNP[m] = true
	}
	for _, m := range g.members {
		w := ws[m]
		if m != g.canon {
			addAlt(w.title, 0)
		}
		for _, e := range w.eds {
			g.edCount++
			g.langs |= int(e.lang) & 3
			if inNP[m] && e.pages > 0 && e.fmt == clean.FmtOK {
				pages = append(pages, int(e.pages))
				if !display.HasVolumeMarker(e.title + " " + e.sub) {
					pagesWhole = append(pagesWhole, int(e.pages))
				} else {
					partEds++
					if m := tomeMarkRe.FindStringSubmatch(e.title + " " + e.sub); m != nil {
						tomeEds++
						tomeNums[tomeNum(m)]++
					}
				}
			}
			cv := e.cover
			if d.tiny[cv] {
				cv = 0
			}
			if cv > 0 {
				covs = append(covs, cov{cv, e.logs, e.lang&3 != 0, e.year, !inNP[m]})
			}
			if e.lang&3 != 0 {
				addAlt(joinPrefix(e.prefix, e.title), int(e.lang)&3)
			}
		}
	}
	g.pages, g.pagesN = median(pages), len(pages)
	if len(pagesWhole) >= 2 && len(pagesWhole) < len(pages) {
		// fix round 1: single tomes ("Les Misérables, tome 1", 516 p) do not set the book's length
		// while at least two editions without a volume marker have a page count
		g.pages, g.pagesN = median(pagesWhole), len(pagesWhole)
	}
	if g.r5 && len(g.partLbl) > 0 {
		g.pages, g.pagesN = r5Pages(d, g)
	} else if p, n := wholePages(d, g, pages, partEds, tomeNums); n > 0 {
		g.pages, g.pagesN = p, n
	}
	if omniTrace != nil && omniTrace.MatchString(g.title) {
		c.Logf("  trace pages %q: %d editions with pages, %d with a volume marker, %d tome markers %v; pages %d", g.title, len(pages), partEds, tomeEds, tomeNums, g.pages)
	}
	if cw.cover > 0 && !d.tiny[cw.cover] {
		g.cover = cw.cover
	} else if len(covs) > 0 {
		sort.SliceStable(covs, func(i, j int) bool {
			a, b := covs[i], covs[j]
			if a.part != b.part {
				return !a.part
			}
			if a.logs != b.logs {
				return a.logs > b.logs
			}
			if a.ef != b.ef {
				return a.ef
			}
			return a.year > b.year
		})
		g.cover = covs[0].id
	} else {
		for _, m := range g.members {
			if cv := ws[m].cover; cv > 0 && !d.tiny[cv] {
				g.cover = cv
				break
			}
		}
	}
	for _, a := range alts {
		g.legacyAlts = append(g.legacyAlts, *a)
	}
	sort.Slice(g.legacyAlts, func(i, j int) bool {
		a, b := g.legacyAlts[i], g.legacyAlts[j]
		if (a.lang != 0) != (b.lang != 0) {
			return a.lang != 0
		}
		if a.n != b.n {
			return a.n > b.n
		}
		return a.title < b.title
	})
	if len(g.legacyAlts) > 5 {
		g.legacyAlts = g.legacyAlts[:5]
	}

	// ---- display title and alt titles (T1-T5, A1-A3) ----
	canon, canonSub := g.title, g.sub
	if g.r5 {
		canon = strings.TrimSpace(slashMarkRe.ReplaceAllString(canon, ""))
		canonSub = strings.TrimSpace(slashMarkRe.ReplaceAllString(canonSub, ""))
		if canon == "" {
			canon = g.title
		}
		g.title, g.sub = canon, canonSub
	}
	var prim, oth []string
	for _, aid := range g.listed {
		a := d.authors[aid]
		prim = append(prim, a.name, d.dispName(aid))
		for _, x := range altNames(a) {
			if !display.NonLatin(x) {
				oth = append(oth, x)
			}
		}
	}
	ns := display.NewNameSet(prim, oth)
	type edFull struct {
		e  *edRec
		de display.Ed
	}
	var eds []edFull
	for _, m := range np {
		for _, e := range ws[m].eds {
			t, s := e.title, e.sub
			if g.r5 {
				t = strings.TrimSpace(slashMarkRe.ReplaceAllString(t, ""))
				s = strings.TrimSpace(slashMarkRe.ReplaceAllString(s, ""))
			}
			eds = append(eds, edFull{e, display.Ed{Lang: int(e.lang) & 3, Title: t, Prefix: e.prefix, Sub: s, Logs: int(e.logs), ID: int64(e.id)}})
		}
	}
	sort.Slice(eds, func(i, j int) bool { return eds[i].e.id < eds[j].e.id })
	var memTitles []string
	for _, m := range np {
		if m != g.canon && ws[m].title != "" {
			memTitles = append(memTitles, ws[m].title)
		}
	}
	des := make([]display.Ed, len(eds))
	for i := range eds {
		des[i] = eds[i].de
	}
	tr := display.Titles(canon, canonSub, des, memTitles, nil, ns, c.on("display_switch"), true)
	g.dTitle, g.dSub, g.alts = tr.Title, tr.Sub, tr.Alts
	if c.on("title_fix") {
		// fix round 3: junk descriptors and junk work titles (fix3.go)
		var ets []string
		for _, e := range eds {
			if e.de.Lang&3 != 0 {
				ets = append(ets, display.JoinPrefix(e.de.Prefix, e.de.Title))
			}
		}
		if nt := fixDisplayTitle(g.dTitle, ets); nt != "" {
			if display.MainKey(nt) != display.MainKey(g.dTitle) {
				g.alts = append(g.alts, display.Alt{Title: g.dTitle, Lang: 0})
			} else if strings.Contains(g.dTitle, "(") {
				// a removed series note stays searchable ("the selection the one")
				g.ftsExtra = append(g.ftsExtra, g.dTitle)
			}
			g.titleFixed = g.dTitle
			g.dTitle = nt
		}
	}
	g.titleEN, g.titleFR = tr.TitleEN, tr.TitleFR
	g.switched, g.switchLang = tr.Switched, tr.Lang
	// fix round 1: title_en / title_fr name the book, never the series head before ':' ("Diary of a
	// Wimpy Kid" for "Dog Days", "Mistborn" for "The Final Empire") nor one volume
	headOnly := func(t string, lang int) bool {
		k, dk := display.MainKey(t), display.MainKey(g.dTitle)
		if k == "" || dk == "" || k == dk || strings.Contains(" "+k+" ", " "+dk+" ") {
			return false
		}
		n, h := 0, 0
		for _, e := range eds {
			if e.de.Lang&lang == 0 {
				continue
			}
			full := display.JoinPrefix(e.de.Prefix, e.de.Title)
			if display.MainKey(full) != k {
				continue
			}
			n++
			if strings.Contains(" "+display.Fold(full+" "+e.de.Sub)+" ", " "+dk+" ") {
				h++
			}
		}
		return n > 0 && 2*h >= n
	}
	g.rawEN, g.rawFR = g.titleEN, g.titleFR
	volForm := func(t string) bool {
		return display.HasVolumeMarker(t) || strings.HasPrefix(display.VolTag(t, ""), "v")
	}
	if omniTrace != nil && omniTrace.MatchString(g.dTitle) {
		c.Logf("  trace titles %q: title_en %q (volume %v, head %v) title_fr %q (volume %v, head %v)", g.dTitle,
			g.titleEN, g.titleEN != "" && volForm(g.titleEN), g.titleEN != "" && headOnly(g.titleEN, 1),
			g.titleFR, g.titleFR != "" && volForm(g.titleFR), g.titleFR != "" && headOnly(g.titleFR, 2))
	}
	if g.titleEN != "" && (volForm(g.titleEN) || headOnly(g.titleEN, 1)) {
		g.titleEN = ""
		g.fixHead++
	}
	if g.titleFR != "" && (volForm(g.titleFR) || headOnly(g.titleFR, 2)) {
		g.titleFR = ""
		g.fixHead++
	}

	// ---- authors (U1-U3) ----
	efN := 0
	for _, e := range eds {
		if e.de.Lang != 0 {
			efN++
		}
	}
	efOnly := efN >= 5
	translated := display.NonLatin(g.title) || tr.Switched && tr.CanonInEF == 0
	if len(g.listed) > 0 && display.NonLatin(d.authors[g.listed[0]].name) {
		translated = true
	}
	for _, e := range eds {
		if e.de.Lang&1 != 0 && e.e.tr {
			translated = true
		}
	}
	type parsed struct {
		segs  []map[string]bool
		segS  []string
		ct    []string
		ctT   []map[string]bool
		eauth []uint32
	}
	ps := make([]parsed, len(eds))
	for i, e := range eds {
		for _, s := range segments(e.e.bs) {
			ts := map[string]bool{}
			for _, t := range strings.Fields(s) {
				ts[t] = true
			}
			ps[i].segs = append(ps[i].segs, ts)
			ps[i].segS = append(ps[i].segS, s)
		}
		if e.e.contrib != "" {
			for _, c := range strings.Split(e.e.contrib, "\x1f") {
				role, name, _ := strings.Cut(c, "\x1e")
				ts := map[string]bool{}
				for _, t := range strings.Fields(display.Fold(name)) {
					ts[t] = true
				}
				ps[i].ct = append(ps[i].ct, strings.ToLower(strings.TrimSpace(role)))
				ps[i].ctT = append(ps[i].ctT, ts)
			}
		}
		ps[i].eauth = e.e.authors
		if len(ps[i].eauth) == 0 && e.e.author != 0 {
			ps[i].eauth = []uint32{e.e.author}
		}
	}
	surCount := map[string]int{}
	nsets := make([]display.NameSet, len(g.listed))
	for j, aid := range g.listed {
		a := d.authors[aid]
		var nn []string
		for _, x := range altNames(a) {
			if !display.NonLatin(x) {
				nn = append(nn, x)
			}
		}
		nsets[j] = display.NewNameSet([]string{a.name, d.dispName(aid)}, nn)
		for s := range nsets[j].Surnames {
			surCount[s]++
		}
	}
	edKey := func(a uint32) string {
		if ar := d.authors[a]; ar != nil {
			return nameKey(ar.name)
		}
		return ""
	}
	var ls []display.Listed
	for j, aid := range g.listed {
		a := d.authors[aid]
		nsj := nsets[j]
		shared := false
		for s := range nsj.Surnames {
			if surCount[s] > 1 {
				shared = true
			}
		}
		newName := d.dispName(aid)
		given := display.Toks(display.StripParens(newName))
		if len(given) > 1 {
			given = given[:1]
		} else {
			given = nil
		}
		match := func(tokset map[string]bool) bool {
			hit := false
			for s := range nsj.Surnames {
				if tokset[s] {
					hit = true
				}
			}
			if !hit {
				return false
			}
			if shared && len(given) > 0 {
				gg := given[0]
				return tokset[gg] || tokset[gg[:1]]
			}
			return true
		}
		ev := display.AuthorEvidence{Fame: a.sitelink, EFEds: efN}
		oc := strings.Fields(a.occ)
		for _, q := range oc {
			if occCreator[q] {
				ev.Creator = true
			}
		}
		if len(oc) > 0 {
			only := true
			for _, q := range oc {
				if !occTrEd[q] {
					only = false
				}
			}
			ev.TrOnly = only
		}
		ak := nameKey(a.name)
		ak2 := nameKey(newName)
		for i := range eds {
			de := eds[i].de
			if de.Lang == 0 && (efOnly || display.ForeignTitle(display.JoinPrefix(de.Prefix, de.Title))) {
				continue
			}
			eaHit := false
			for _, x := range ps[i].eauth {
				if x == aid {
					eaHit = true
					break
				}
				if k := edKey(x); k != "" && (k == ak || k == ak2) {
					eaHit = true
					break
				}
			}
			if eaHit {
				ev.EdAuth++
			}
			var trr, il, ed, au bool
			for si, ts := range ps[i].segs {
				if !match(ts) {
					continue
				}
				s := ps[i].segS[si]
				switch {
				case roleAu.MatchString(s):
					au = true
				case roleTr.MatchString(s):
					trr = true
				case roleIl.MatchString(s):
					il = true
				case roleEd.MatchString(s):
					ed = true
				default:
					au = true
				}
			}
			var ctr, cil, ced, cau bool
			for ci, ts := range ps[i].ctT {
				if !match(ts) {
					continue
				}
				role := ps[i].ct[ci]
				switch {
				case role == "" || ctAuthor.MatchString(role):
					cau = true
				case ctTr.MatchString(role):
					ctr = true
				case ctIl.MatchString(role):
					cil = true
				default:
					ced = true
				}
			}
			if au {
				ev.BsAuth++
			}
			if de.Lang != 0 && (eaHit || au || cau) {
				ev.EFCredit++
			}
			if cau {
				ev.CtAuth++
			}
			if trr || ctr {
				ev.RoleTr++
			}
			if il || cil {
				ev.RoleIl++
			}
			if ed || ced {
				ev.RoleEd++
			}
		}
		var lalts []string
		wdLatin := []string{}
		for _, n := range a.wdNames {
			if !display.NonLatin(n) {
				wdLatin = append(wdLatin, n)
			}
		}
		for _, x := range append(append([]string{a.name}, a.altOL...), wdLatin...) {
			if !display.NonLatin(x) && display.Fold(x) != display.Fold(newName) {
				lalts = append(lalts, x)
			}
		}
		ls = append(ls, display.Listed{ID: int64(aid), OL: int64(aid), Name: newName, Key: ak2, Ev: ev, Alts: lalts})
	}
	dec := display.ChooseAuthorsW(ls, display.WorkCtx{Title: g.dTitle + " " + g.dSub, Translated: translated})
	g.authors = g.authors[:0]
	for _, k := range dec.Kept {
		if len(g.authors) < 5 {
			g.authors = append(g.authors, uint32(k.ID))
		}
	}
	if len(g.authors) == 0 {
		g.authors = append(g.authors, g.listed...)
	}

	// ---- year F+ (display authors' dates, OL editions of the non-part members) ----
	y, k := groupYear(c, d, g, g.authors, nil)
	g.year, g.yearKind = y, yearKindOf(k)
	g.born, g.hasBorn, g.died, g.hasDied = bornDied(d, g.authors)
}

// wholePages (fix round 2): a classic commonly sold in parts (Les Misérables: 972 editions with
// pages, most of them single tomes or abridged, median 520) takes its length from its complete
// editions: those at least wholeRatio times the median, when there are at least 3 of them and at
// least 5% of the editions. Only for authors born before 1900 (a modern series marks "Book 1" on
// its editions, and large-print editions would pass for complete ones). 0 = no change.
const wholeRatio = 1.8

// tomeMarkRe (fix round 3): a tome marker, not a series number ("Book 2", "No. 12", "#3").
var tomeMarkRe = regexp.MustCompile(`(?i)\b(?:tome|tomes|t\.|vol|vols|volume|volumes|band|bd|partie|part|livre)\.?\s*(\d{1,2}|[ivx]{1,4}|one|two|three|four|premier|second|seconde|deuxi[eè]me|troisi[eè]me)\b|\[(\d{1,2})\s*/\s*\d{1,2}\]|\b(\d{1,2})\s+(?:of|sur)\s+\d{1,2}\b`)

// tomeNum: the volume number of a tomeMarkRe match ("II", "two", "deuxième" -> "2").
func tomeNum(m []string) string {
	x := ""
	for _, v := range m[1:] {
		if v != "" {
			x = strings.ToLower(v)
			break
		}
	}
	if n, ok := tomeWords[x]; ok {
		return n
	}
	return strings.TrimLeft(x, "0")
}

var tomeWords = map[string]string{"one": "1", "two": "2", "three": "3", "four": "4", "premier": "1", "second": "2",
	"seconde": "2", "deuxieme": "2", "deuxième": "2", "troisieme": "3", "troisième": "3", "i": "1", "ii": "2",
	"iii": "3", "iv": "4"}

func wholePages(d *candData, g *gRec, pages []int, partEds int, nums map[string]int) (int, int) {
	if len(g.listed) == 0 || partEds < 5 || g.pages == 0 {
		return 0, 0
	}
	// a classic author (born before 1900): a modern book's long editions are large print or
	// collected editions, and a modern series marks "Book 1" on its editions
	old := false
	for _, a := range g.listed {
		if b, ok := lifeBorn(d.authors[a]); ok && b < 1900 {
			old = true
		}
	}
	if !old {
		return 0, 0
	}
	// fix round 3: tome evidence: tome 1 and tome 2 each on at least 2 editions (Les Misérables
	// tomes 1-5 on 61-116 editions each; War and Peace, Monte-Cristo, Don Quixote alike). A
	// Christmas Carol (tome 1 once), The Hound of the Baskervilles, The Communist Manifesto (only
	// "Band 1" of collected works) or The Return of the King (only "Part 3" of The Lord of the
	// Rings) are single books whose long editions are large print, collected or print-on-demand.
	if nums["1"] < 2 || nums["2"] < 2 {
		return 0, 0
	}
	var big []int
	for _, p := range pages {
		if float64(p) >= wholeRatio*float64(g.pages) {
			big = append(big, p)
		}
	}
	if len(big) < 3 || 20*len(big) < len(pages) {
		return 0, 0
	}
	return median(big), len(big)
}

// r5Pages: an n/m set with no whole: the sum of the largest part medians per part number when
// the set is complete, else the median over every part edition.
func r5Pages(d *candData, g *gRec) (int, int) {
	perLbl := map[string][]int{}
	var all []int
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.pages > 0 && e.fmt == clean.FmtOK {
				perLbl[g.partLbl[m]] = append(perLbl[g.partLbl[m]], int(e.pages))
				all = append(all, int(e.pages))
			}
		}
	}
	total, wantM := 0, 0
	for l, ps := range perLbl {
		n, mm := 0, 0
		if i := strings.IndexByte(l, '/'); i > 0 {
			n, mm = atoiSafe(l[:i]), atoiSafe(l[i+1:])
		}
		if n == 0 || mm == 0 {
			return median(all), len(all)
		}
		wantM = mm
		total += median(ps)
	}
	if wantM > 0 && len(perLbl) == wantM {
		return total, len(all)
	}
	return median(all), len(all)
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// revertCollisions (T6, M11): a switch that moved part of the canonical title into the subtitle
// is undone when the new title + first author surname equals another kept work's.
func revertCollisions(d *candData, final []*gRec) int {
	sig := func(g *gRec, title string) string {
		a := ""
		if g.bnfOnly {
			a = g.bnfAuthor
		} else if len(g.authors) > 0 {
			a = d.dispName(g.authors[0])
		}
		t := display.Toks(a)
		s := ""
		if len(t) > 0 {
			s = t[len(t)-1]
		}
		return display.MainKey(title) + "|" + s
	}
	count := map[string]int{}
	for _, g := range final {
		count[sig(g, g.dTitle)]++
	}
	n := 0
	for _, g := range final {
		if !g.switched || g.dSub == "" {
			continue
		}
		ck := map[string]bool{}
		for _, t := range strings.Fields(display.MainKey(g.title)) {
			ck[t] = true
		}
		part := true
		nk := map[string]bool{}
		for _, t := range strings.Fields(display.MainKey(g.dTitle)) {
			nk[t] = true
			if !ck[t] {
				part = false
			}
		}
		moved := false
		for t := range ck {
			if !nk[t] {
				moved = true
			}
		}
		s := sig(g, g.dTitle)
		if !part || !moved || count[s] < 2 {
			continue
		}
		count[s]--
		g.dTitle, g.dSub, g.switched, g.switchLang = g.title, g.sub, false, ""
		k0 := display.MainKey(g.title)
		var alts []display.Alt
		for _, a := range g.alts {
			if display.MainKey(a.Title) != k0 {
				alts = append(alts, a)
			}
		}
		g.alts = alts
		count[sig(g, g.dTitle)]++
		n++
	}
	return n
}
