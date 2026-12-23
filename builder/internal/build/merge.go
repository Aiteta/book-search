package build

// The merge step (round-4 spec §2): dedupe, parts, drop rules, display fields, year rule F+,
// BnF, genres, omnibus, and master.db. Steps are named M1..M12 as in the spec.

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Aiteta/book-search/builder/internal/clean"
	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/genre"
	"github.com/Aiteta/book-search/builder/internal/rules/display"
	"github.com/Aiteta/book-search/builder/internal/rules/firstyear"
	"github.com/Aiteta/book-search/builder/internal/rules/groups"
	"github.com/Aiteta/book-search/builder/internal/stage"
)

// isbnRow is one ISBN of a final work.
type isbnRow struct {
	isbn              int64
	ed                uint32 // OL edition id; 0 for an ISBN that came from the BnF
	pages, lang, year int
	cover             int64
	logs              int32
	erank             int    // rank of its edition inside the work (1 = most logged)
	part              string // isbn.part: the volume label of a part edition ("2/3", "tome 2")
}

type altRec struct {
	title string
	lang  int
	n     int
}

// gRec is one final work (an Open Library group, or a BnF-only work).
type gRec struct {
	canon      int32 // index into candData.ws; -1 for BnF-only
	members    []int32
	partLbl    map[int32]string // member -> part label (parts merged in M5)
	r5         bool             // an n/m set without a whole: every member is a part
	absorbed   bool             // absorbed parts in M5 (exempt from the omnibus drop)
	pos        int              // M7 loop position (1 = best score)
	ol         uint32
	ark        string
	title, sub string // canonical title (prefix restored) and subtitle: every drop/merge rule reads these
	dTitle     string // display title and subtitle (T1-T5)
	dSub       string
	titleEN    string
	titleFR    string
	switched   bool
	switchLang string
	ftsExtra   []string // FTS-only titles (R4 series-style titles)
	year       int
	yearKind   int
	yPre       int
	fy         []firstyear.Edition // F+ editions (kept for the re-run with BnF years)
	fyParts    [][]firstyear.Edition
	born, died int
	hasBorn    bool
	hasDied    bool
	cover      int64
	pages      int
	pagesN     int
	langs      int
	edCount    int
	isbns      []*isbnRow
	isbnSet    map[int64]*isbnRow
	alts       []display.Alt // A1-A3
	legacyAlts []altRec      // round-3 alt titles (ISBN move only)
	listed     []uint32      // round-3 author list (<= 5): canonical's authors, else the commonest edition author
	authors    []uint32      // display authors after U1-U3 (<= 5)
	bnfAuthor  string
	srchAuth   []string
	score      float64
	bnfOnly    bool
	paris      bool
	drop       string // rule that drops the work ("" = kept)
	dropReason string
	dropStage  string
	dropPos    int
	form       string
	bnfClass   string
	audience   string
	fiction    string
	genres     []string
	gscores    []float64
	themes     []string
	genreSrc   int
	bestISBN   int64
	mainKey    string
	readersMax int // max logs + max done over members (guides, omnibus)
	readersSum int // sum over members (groups)
	preForm    string
	preFic     string
	preComics  bool
	preGenres  []string
	aliasKeys  []uint32 // extra OL keys that resolve to this work (one-book sets merged in M10)
	grp        int
	bnfArkTop  string
	bnfOrig    bool // BnF-only: every record with orig_lang names a language other than French
	bnfEds     []*bnfEd
	bnfYears   []int
	r3junk     bool // an approved-group drop that the round-3 junk rule also made
	// fix round 1
	fixHead    int            // title_en/title_fr removed as a series head or a volume (buildGroup)
	dispLang   int            // language of the display title (1 English, 2 French; 0 unknown): best_isbn
	bnfFrOrig  int            // matched BnF records that are not translations
	bnfTrans   int            // matched BnF records that are translations (101 $c set, not French)
	bnfFrYear  int            // earliest year of those French-original records
	bnfFrTitle map[string]int // their titles
	youth      float64        // the genre scorer's youth audience weight
	rawEN      string         // title_en / title_fr before the head and volume test (same-book evidence)
	rawFR      string
	mergedTo   *gRec    // same_book: the work this one merged into
	mergedIn   []*gRec  // round 5: the works merged into this one (mergeInto)
	yearSet    bool     // round 5: the year is hand-set in work_overrides.tsv
	titleFixed string   // fix round 3: the display title before fixDisplayTitle ("" = unchanged)
	textbook   string   // round 5: why the work is a textbook; it leaves after M11 (textbooks.go)
	bnfAdded   []*bnfEd // round 5: a textbook's BnF editions that brought ISBNs of their own (releaseISBNs)
	study      string   // round 5: why the work is a book about one single work; it leaves after M11 (owner.go)
	ownName    string   // round 5: a kept volume (keep.go): the name it is shown under
}

var mergeStats sync.Mutex

// Merge runs M1..M12 and writes master.db, from which every tier is cut.
func Merge(c *Config) (any, error) {
	t0 := time.Now()
	old := debug.SetMemoryLimit(38 << 30)
	defer debug.SetMemoryLimit(old)
	groups.SetEnabled(c.Rules)
	setOwnerRules(c)
	signs, err := setDropRules(c)
	if err != nil {
		return nil, err
	}
	genreFixOn = c.on("genre_fix")

	// M1
	d, stats, err := loadCandidates(c)
	if err != nil {
		return nil, err
	}
	d.signs = signs
	ws := d.ws
	for _, w := range ws {
		w.mk = dedupe.MainKey(w.title)
	}
	// M2
	t := time.Now()
	stats["author display names"] = displayNames(d)
	c.Logf("  M2 author names (%s)", time.Since(t).Round(time.Second))

	// M3 dedupe (unchanged)
	names := map[uint32][]string{}
	for id, a := range d.authors {
		names[id] = append([]string{a.name}, a.wdNames...)
	}
	dw := make([]dedupe.Work, len(ws))
	for i, w := range ws {
		x := dedupe.Work{Title: w.title, Sub: w.sub, Authors: w.authors}
		for _, e := range w.eds {
			x.Editions = append(x.Editions, dedupe.Edition{Title: e.title, Sub: e.sub, EF: e.lang&3 != 0, Author: e.author, ISBNs: e.isbns})
		}
		dw[i] = x
	}
	t = time.Now()
	res := dedupe.Group(dw, names)
	dw = nil
	names = nil
	stats["dedupe"] = res.Stats
	c.Logf("  M3 dedupe: %v (%s)", res.Stats, time.Since(t).Round(time.Second))
	if c.on("outline_press") {
		n := splitOutlines(ws, res.Canon)
		stats["outline records taken out of their group"] = n
		c.Logf("  M3 round 5: %d outline records taken out of their group", n)
	}
	members := map[int32][]int32{}
	for i, r := range res.Canon {
		members[r] = append(members[r], int32(i))
	}
	var gs []*gRec
	for i := range ws {
		if res.Canon[i] != int32(i) {
			continue
		}
		cw := ws[i]
		g := &gRec{canon: int32(i), members: members[int32(i)], ol: cw.work, score: cw.score, isbnSet: map[int64]*isbnRow{}}
		gs = append(gs, g)
	}
	members = nil
	res = nil
	ov, err := parseWorkOverrides(workOverridesTSV)
	if err != nil {
		return nil, err
	}
	ov = overridesOn(c, ov)
	d.hand = readHandLists(ov)
	if keeps := keepRows(ov); len(keeps) > 0 {
		n := markKept(d, gs, keeps)
		stats["kept volumes"] = map[string]int{"listed": len(keeps), "found": n}
		c.Logf("  M3 kept volumes: %d listed, %d found", len(keeps), n)
	}

	// M4 pre-score: title, round-3 author list, yPre, genres on the group's subjects
	t = time.Now()
	M := genre.Load()
	parallel(len(gs), 12, func(i int) {
		g := gs[i]
		prepGroup(c, d, g)
		g.yPre, _ = groupYear(c, d, g, g.listed[:min(1, len(g.listed))], nil)
		r := genreResult(M, d, g, g.yPre, 0)
		g.preGenres, g.preForm, g.preFic = r.Genres, r.Form, r.Fiction
		for _, x := range r.Genres {
			if id := genreIndex(M, x); id >= 109 && id <= 113 {
				g.preComics = true
			}
		}
		if g.preForm == "graphic" {
			g.preComics = true
		}
	})
	c.Logf("  M4 pre-score %d groups (%s)", len(gs), time.Since(t).Round(time.Second))

	// M5 parts
	if c.on("parts") {
		t = time.Now()
		pst, examples := partsPass(c, d, gs)
		stats["parts"] = pst
		stats["parts examples"] = examples
		kept := gs[:0]
		for _, g := range gs {
			if g.canon >= 0 {
				kept = append(kept, g)
			}
		}
		gs = kept
		c.Logf("  M5 parts: %v (%s)", pst, time.Since(t).Round(time.Second))
	}

	// M6 guide reference index (score order, over the post-parts groups)
	t = time.Now()
	ref := buildRefIndex(d, gs)
	c.Logf("  M6 ref index (%s)", time.Since(t).Round(time.Second))

	// M7 group loop: compute in parallel, then claims in score order
	t = time.Now()
	dropCount := map[string]int{}
	dropRef := map[string]int{}
	parallel(len(gs), 12, func(i int) {
		g := gs[i]
		g.pos = i + 1
		buildGroup(c, d, g)
		showKept(g)
		r := genreResult(M, d, g, g.year, 0)
		g.genres, g.gscores, g.themes, g.genreSrc = r.Genres, r.Scores, r.Themes, genreSrcOf(r)
		g.audience, g.fiction, g.form, g.youth = r.Audience, r.Fiction, r.Form, r.Youth
		decideDrop(c, d, g, ref)
	})
	c.Logf("  M7 groups built (%s)", time.Since(t).Round(time.Second))
	claimed := map[int64]*gRec{}
	blocked := map[int64]bool{}
	blockedOL := 0
	var kept []*gRec
	var dropped []*gRec
	eds := &studentEditions{on: c.on("school_edition"), kept: map[string]*gRec{}}
	for _, g := range gs {
		eds.look(d, g)
		if g.drop != "" {
			g.dropStage, g.dropPos = "M7", g.pos
			dropCount[g.drop]++
			if g.pos <= c.RefCut {
				dropRef[g.drop]++
				if g.drop == "examprep" && groups.WideExam(g.dropReason) {
					dropRef["exam_wide"]++ // round 5: counted apart, the band below is round 4's
				} else if approvedGroup[g.drop] && !g.r3junk {
					dropRef["approved_not_round3_junk"]++
				}
			}
			for _, m := range g.members {
				for _, e := range d.ws[m].eds {
					for _, x := range e.isbns {
						blocked[x] = true
					}
				}
			}
			dropped = append(dropped, g)
			continue
		}
		if g.ownName == "" {
			claimISBNs(d, g, claimed)
		}
		kept = append(kept, g)
	}
	for _, g := range kept { // a kept volume claims after every other record (keep.go)
		if g.ownName != "" {
			claimISBNs(d, g, claimed)
		}
	}
	for _, g := range kept {
		for _, r := range g.isbns {
			if blocked[r.isbn] {
				blockedOL++
			}
		}
	}
	stats["open library groups"] = len(gs)
	stats["open library works kept after M7"] = len(kept)
	c.Logf("  M7 %d kept, drops %v (%s)", len(kept), dropCount, time.Since(t).Round(time.Second))

	// M8 BnF
	t = time.Now()
	bstats, bnfWorks, bnfDropped, err := mergeBnF(c, d, kept, claimed, blocked, ref)
	ref = nil
	if err != nil {
		return nil, err
	}
	bstats["blocked isbns"] = len(blocked)
	bstats["blocked isbns claimed by open library groups"] = blockedOL
	stats["bnf"] = bstats
	c.Logf("  M8 bnf: %v (%s)", bstats, time.Since(t).Round(time.Second))

	// M9 sort, final genres
	t = time.Now()
	all := append(kept, bnfWorks...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].score > all[j].score })
	gst := map[string]int{}
	memoirFold := 0
	parallel(len(all), 12, func(i int) {
		g := all[i]
		if g.canon >= 0 {
			r := genreResult(M, d, g, g.year, i+1)
			g.genres, g.gscores, g.themes, g.genreSrc = r.Genres, r.Scores, r.Themes, genreSrcOf(r)
			g.audience, g.fiction, g.youth = r.Audience, r.Fiction, r.Youth
			if g.form == "" {
				g.form = r.Form
			}
		}
	})
	if p := os.Getenv("OLB_GENRE_DUMP"); p != "" {
		if err := genreDump(p, M, d, all); err != nil {
			return nil, err
		}
	}
	stats["genre fallback"] = authorFallback(d, all, M.Shelf)
	for _, g := range all {
		if len(g.genres) == 0 && g.bnfClass != "" {
			if gg := classGenre(g.bnfClass); gg != "" {
				g.genres, g.gscores, g.genreSrc = []string{gg}, []float64{1}, 4
			}
		}
		if c.on("memoir_as_biography") && foldMemoir(g) {
			memoirFold++
		}
		gst["source "+[]string{"none", "work", "editions", "author", "bnf class"}[g.genreSrc]]++
	}
	gst["memoir folded into biography"] = memoirFold
	stats["genres"] = gst
	c.Logf("  M9 genres %v (%s)", gst, time.Since(t).Round(time.Second))
	// fix round 1 (fix1.go)
	if c.on("genre_order") {
		stats["genre order"] = genreOrder(all)
	}
	if c.on("audience_majority") {
		ast, aex := audienceMajority(c, d, all)
		stats["audience majority"], stats["audience majority examples"] = ast, aex
	}
	if c.on("french_display") {
		n, fex := frenchDisplay(d, all)
		stats["french display"], stats["french display examples"] = n, fex
	}
	if n := handDrops(all, d.hand.drop); n > 0 {
		stats["dropped by hand"] = n
		c.Logf("  M9 round 5: %d of %d listed copies dropped by hand", n, len(d.hand.drop))
	}
	if c.on("copycat") {
		cst, cex := copycatPass(c, d, all)
		stats["copycat"], stats["copycat examples"] = cst, cex
		for i, g := range all {
			if g.drop == "copycat" {
				dropCount["copycat"]++
				if i+1 <= c.RefCut {
					dropRef["copycat"]++
				}
			}
		}
	}
	c.Logf("  M9 fix round 1: genre order %v; audience %v; french display %v; copycat %v", stats["genre order"], stats["audience majority"], stats["french display"], stats["copycat"])
	// fix round 2 (fix2.go)
	if c.on("genre_fix") {
		stats["graphic genre demoted"] = demoteGraphic(d, all)
	}
	if c.on("graphic_form") {
		n, gex := clearGraphicForm(d, all, c.on("comic_subject"))
		stats["graphic form cleared"], stats["graphic form cleared examples"] = n, gex
		c.Logf("  M9 round 5: graphic form cleared on %d works", n)
	}
	if c.on("empty_record") {
		n, ex := emptyRecords(c, all)
		stats["empty records"], stats["empty records examples"] = n, ex
		for i, g := range all {
			if g.drop == "empty_record" {
				dropCount["empty_record"]++
				if i+1 <= c.RefCut {
					dropRef["empty_record"]++
				}
			}
		}
	}
	c.Logf("  M9 fix round 2: graphic demoted %v; empty records %v", stats["graphic genre demoted"], stats["empty records"])
	// fix round 3 (fix3.go)
	if c.on("genre_fix") {
		over, err := genre.Overrides(c.on)
		if err != nil {
			return nil, err
		}
		known := map[string]bool{}
		for _, x := range M.Genres {
			known[x] = true
		}
		formRule := pickRule(c, oneOf[0])
		stats["genre fix round 3"] = genreFix3(all, over, known, func(g *gRec, x string) bool { return keepFormTag(formRule, M, d, g, x) })
		if formRule == "stories_wide" || formRule == wideFixed {
			var skip func(*gRec) bool
			if formRule == wideFixed {
				skip = func(g *gRec) bool { return saysPictureBook(d, g) }
			}
			stats["round 5 stories"] = addStoryTags(d, all, over, skip)
			c.Logf("  M9 round 5: %v", stats["round 5 stories"])
		}
		c.Logf("  M9 fix round 3: genres %v", stats["genre fix round 3"])
	}

	if c.on("study_a") || c.on("study_b") {
		t := time.Now()
		n, sex := markStudy(d, all, c.on("study_b"))
		stats["study books marked"], stats["study books marked examples"] = n, sex
		c.Logf("  M9 round 5: %d books about one work marked (%s)", n, time.Since(t).Round(time.Millisecond))
	}
	if p := os.Getenv("OLB_OWNER_DUMP"); p != "" {
		if err := ownerDump(p, d, all); err != nil {
			return nil, err
		}
	}

	// M10 omnibus
	t = time.Now()
	if c.on("omnibus") {
		ost, examples := omnibusPass(c, d, all)
		stats["omnibus"] = ost
		stats["omnibus examples"] = examples
		if n := reclaimKept(d, all, claimed); n > 0 {
			ost["isbn back to a kept volume"] = n
		}
		c.Logf("  M10 omnibus %v (%s)", ost, time.Since(t).Round(time.Second))
	}
	for i, g := range all {
		if g.drop == "omnibus" && g.dropStage == "M10" {
			dropCount[g.drop]++
			if i+1 <= c.RefCut {
				dropRef[g.drop]++
			}
		}
	}
	for _, g := range bnfDropped {
		dropCount[g.drop]++
	}

	// M11 remove drops, T6
	final := all[:0:0]
	for _, g := range all {
		if g.drop != "" {
			dropped = append(dropped, g)
			continue
		}
		final = append(final, g)
	}
	dropped = append(dropped, bnfDropped...)
	all = nil
	t6 := 0
	if c.on("display_switch") {
		t6 = revertCollisions(d, final)
	}
	for _, g := range final {
		showKept(g)
	}
	stats["T6 title collisions reverted"] = t6
	openPairs()
	defer func() { pairs.close() }()
	dumpSameTitle(d, "S", final)
	if c.on("same_book") {
		var sst map[string]int
		var sex map[string][]string
		final, sst, sex = sameBookPass(c, d, final)
		stats["same book"], stats["same book examples"] = sst, sex
		c.Logf("  M11 same book %v", sst)
	}
	if c.on("same_book") {
		var ast map[string]int
		var aex []string
		dumpCollisions(d, "A", final)
		final, ast, aex = altSameBook(c, d, final)
		stats["alt same book"], stats["alt same book examples"] = ast, aex
		c.Logf("  M11 alt same book %v", ast)
		final, ast, aex = tomeRecords(d, final)
		stats["tome records"], stats["tome records examples"] = ast, aex
		c.Logf("  M11 tome records %v", ast)
		final, ast, aex = transTitleMerge(d, final)
		stats["translated-title pairs"], stats["translated-title pairs examples"] = ast, aex
		c.Logf("  M11 translated-title pairs %v", ast)
		if c.mergeTitles() {
			t := time.Now()
			final, ast, aex = titleMerge5(c, d, final)
			stats["title merge"], stats["title merge examples"] = ast, aex
			c.Logf("  M11 title merge %v (%s)", ast, time.Since(t).Round(time.Millisecond))
		}
		final, ast, aex = applyOverrides(d, final, ov)
		stats["overrides"], stats["overrides examples"] = ast, aex
		c.Logf("  M11 overrides %v", ast)
	}
	if c.on("omnibus") {
		var gone []*gRec
		var lst map[string]int
		var lex []string
		final, gone, lst, lex = lateOmnibus(d, final)
		dropped = append(dropped, gone...)
		dropCount["omnibus"] += len(gone)
		stats["late omnibus"], stats["late omnibus examples"] = lst, lex
		c.Logf("  M11 late omnibus %v", lst)
	}
	if c.on("school_edition") {
		var gone []*gRec
		joined := 0
		final, gone, joined = eds.close(final)
		dropped = append(dropped, gone...)
		dropCount["school"] += len(gone)
		stats["student editions"] = map[string]int{"joined their book": joined, "dropped after all": len(gone)}
		c.Logf("  M11 student editions: %d joined their book, %d dropped after all", joined, len(gone))
	}
	if c.textbooks() {
		var gone []*gRec
		var tst map[string]int
		final, gone, tst = takeTextbooks(c, final)
		if c.on("textbook_rest") {
			var rest []*gRec
			var rst map[string]int
			var rex []string
			final, rest, rst, rex = restTextbooks(c, d, gone, final)
			gone = append(gone, rest...)
			tst["dropped"] += len(rest)
			tst["dropped (position <= N_ref)"] += rst["position <= N_ref"]
			for k, n := range rst {
				tst["rest: "+k] = n
			}
			stats["textbooks: rest"] = rex
			n, iex := textbookISBNs(d, gone, final)
			tst["isbns taken from another author's book"] = n
			stats["textbooks: isbns taken from another author's book"] = iex
		}
		if c.on("isbn_release") {
			n, rex := releaseISBNs(d, gone, final)
			tst["isbns given to their own book"] = n
			stats["textbooks: isbns given to their own book"] = rex
		}
		dropped = append(dropped, gone...)
		dropCount["textbook"], dropRef["textbook"] = tst["dropped"], tst["dropped (position <= N_ref)"]
		stats["textbooks"] = tst
		c.Logf("  M11 textbooks %v", tst)
	}
	if c.on("study_a") || c.on("study_b") {
		var gone []*gRec
		var sst map[string]int
		final, gone, sst = takeStudies(d, final)
		if n, iex := handISBNs(d, gone, final); n > 0 {
			sst["isbns given to their own book by hand"] = n
			stats["study books: isbns given to their own book by hand"] = iex
		}
		dropped = append(dropped, gone...)
		dropCount["study"] = sst["dropped"]
		stats["study books"] = sst
		c.Logf("  M11 study books %v", sst)
	}
	// round 5 (yearx.go): the year again, once every merge is done
	stats["year pass"] = yearPass(c, d, final)
	c.Logf("  M11 year pass %v", stats["year pass"])
	head := 0
	for _, g := range final {
		head += g.fixHead
		setDispLang(d, g)
	}
	if c.on("title_fix") {
		tf, tex := 0, []string{}
		for i, g := range final {
			if g.titleFixed != "" {
				tf++
				if len(tex) < 40 && i < 20000 {
					tex = append(tex, fmt.Sprintf("#%d %q -> %q", i+1, g.titleFixed, g.dTitle))
				}
			}
		}
		stats["display title fixed"], stats["display title fixed examples"] = tf, tex
		dumpSameTitle(d, "T", final)
		dumpCollisions(d, "C", final)
		ast, aex := altCleanup(d, final)
		stats["alt cleanup"], stats["alt cleanup examples"] = ast, aex
		c.Logf("  M12 display titles fixed %d; alt cleanup %v", tf, ast)
	}
	stats["title_en/title_fr removed (series head or volume)"] = head
	stats["drops"] = dropCount
	stats["drops_ref"] = dropRef

	// M12
	t = time.Now()
	setGrp(d, final)
	mst, err := writeMaster(c, d, final, dropped, M, stats)
	if err != nil {
		return nil, err
	}
	stats["master"] = mst
	c.Logf("  M12 master written (%s); total merge %s", time.Since(t).Round(time.Second), time.Since(t0).Round(time.Second))
	return stats, nil
}

func genreIndex(M *genre.Model, name string) int {
	for i, g := range M.Genres {
		if g == name {
			return i + 1
		}
	}
	return 0
}

func genreSrcOf(r genreRes) int { return r.src }

// genreRes is a genre.Result with the source it came from.
type genreRes struct {
	genre.Result
	src int
}

// genreResult: own subjects, members' subjects, edition subjects (round-3 scoreGenres).
func genreResult(M *genre.Model, d *candData, g *gRec, year, rank int) genreRes {
	ws := d.ws
	r := M.Score(ws[g.canon].subjects, year, rank)
	src := 1
	if len(r.Genres) == 0 {
		var subj []string
		for _, m := range g.members {
			if m != g.canon {
				subj = append(subj, ws[m].subjects...)
			}
		}
		if len(subj) > 0 {
			if r2 := M.Score(append(append([]string(nil), ws[g.canon].subjects...), subj...), year, rank); len(r2.Genres) > 0 {
				r = r2
			}
		}
	}
	if len(r.Genres) == 0 {
		set := map[string]bool{}
		for _, m := range g.members {
			for _, e := range ws[m].eds {
				for _, s := range e.subj {
					set[strings.TrimSpace(s)] = true
				}
			}
		}
		if len(set) > 0 {
			subj := make([]string, 0, len(set))
			for s := range set {
				subj = append(subj, s)
			}
			sort.Strings(subj)
			if r2 := M.Score(subj, year, rank); len(r2.Genres) > 0 {
				r2.Themes = r.Themes
				if r.Form != "" {
					r2.Form = r.Form
				}
				r = r2
				src = 2
			}
		}
	}
	// fix round 2 (genre_fix): a novel whose own subjects do not read as fiction takes the genres of
	// its edition subjects when those do (Lessons in Chemistry: "Feminism & Gender" from the work,
	// "Fiction, historical" and "Fiction, feminist" on the editions)
	if genreFixOn && r.Fiction != "fiction" && r.Form == "novel" && src == 1 {
		if subj := edSubjects(d, g); len(subj) > 0 {
			if r2 := M.Score(subj, year, rank); r2.Fiction == "fiction" && len(r2.Genres) > 0 {
				r2.Themes = r.Themes
				r2.Form = r.Form
				r = r2
				src = 2
			}
		}
	}
	if len(r.Genres) == 0 {
		src = 0
	}
	return genreRes{r, src}
}

// genreFixOn: rule genre_fix (set by Merge).
var genreFixOn bool

// edSubjects: the distinct edition subjects of the group, sorted.
func edSubjects(d *candData, g *gRec) []string {
	set := map[string]bool{}
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			for _, s := range e.subj {
				set[strings.TrimSpace(s)] = true
			}
		}
	}
	subj := make([]string, 0, len(set))
	for s := range set {
		if s != "" {
			subj = append(subj, s)
		}
	}
	sort.Strings(subj)
	return subj
}

// foldMemoir: memoir_as_biography (spec §4.9): Memoir is written as Biography.
func foldMemoir(g *gRec) bool {
	mi, bi := -1, -1
	for i, x := range g.genres {
		switch x {
		case "Memoir":
			mi = i
		case "Biography":
			bi = i
		}
	}
	if mi < 0 {
		return false
	}
	ms := 0.0
	if mi < len(g.gscores) {
		ms = g.gscores[mi]
	}
	if bi >= 0 {
		if bi < len(g.gscores) && ms > g.gscores[bi] {
			g.gscores[bi] = ms
		}
		g.genres = append(g.genres[:mi:mi], g.genres[mi+1:]...)
		if mi < len(g.gscores) {
			g.gscores = append(g.gscores[:mi:mi], g.gscores[mi+1:]...)
		}
		return true
	}
	g.genres[mi] = "Biography"
	return true
}

func median(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	s := append([]int(nil), xs...)
	sort.Ints(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// joinPrefix restores an edition title_prefix ("The ", "L'") onto a title.
func joinPrefix(p, t string) string {
	if p == "" {
		return t
	}
	if strings.HasSuffix(p, " ") || strings.HasSuffix(p, "'") || strings.HasSuffix(p, "’") || strings.HasSuffix(p, "-") {
		return p + t
	}
	return p + " " + t
}

// prepGroup (M4): canonical title with its title_prefix restored, the round-3 author list,
// readers. Cheap fields every later step reads.
func prepGroup(c *Config, d *candData, g *gRec) {
	ws := d.ws
	cw := ws[g.canon]
	g.title, g.sub = cw.title, cw.sub
	ft := dedupe.Fold(cw.title)
	pc := map[string]int{}
	same := 0
	for _, e := range cw.eds {
		if e.lang&3 != 0 && dedupe.Fold(e.title) == ft {
			same++
			if e.prefix != "" {
				pc[e.prefix]++
			}
		}
	}
	bestP, bn := "", 0
	for p, n := range pc {
		if n > bn || n == bn && p < bestP {
			bestP, bn = p, n
		}
	}
	if bn > 0 && 2*bn >= same && !strings.HasPrefix(strings.ToLower(cw.title), strings.ToLower(strings.TrimSpace(bestP))+" ") {
		g.title = joinPrefix(bestP, cw.title)
	}
	g.mainKey = dedupe.MainKey(g.title)
	g.listed = g.listed[:0]
	for _, a := range cw.authors {
		if d.authors[a] != nil && d.authors[a].name != "" && len(g.listed) < 5 {
			g.listed = append(g.listed, a)
		}
	}
	if len(g.listed) == 0 {
		cnt := map[uint32]int{}
		for _, m := range g.members {
			for _, e := range ws[m].eds {
				if e.author != 0 && d.authors[e.author] != nil {
					cnt[e.author]++
				}
			}
		}
		var best uint32
		for a, n := range cnt {
			if best == 0 || n > cnt[best] || n == cnt[best] && a < best {
				best = a
			}
		}
		if best != 0 {
			g.listed = []uint32{best}
		}
	}
	readers(d, g)
}

func readers(d *candData, g *gRec) {
	ml, md, sum := 0, 0, 0
	for _, m := range g.members {
		w := d.ws[m]
		ml, md = max(ml, w.logs), max(md, w.done)
		sum += w.logs + w.done
	}
	g.readersMax, g.readersSum = ml+md, sum
}

// nonPart: the members whose editions F+, the page median and the display counts read
// (spec §4.1): every non-part member, or all members of an R5 set.
func nonPart(d *candData, g *gRec) []int32 {
	if len(g.partLbl) == 0 {
		return g.members
	}
	var out []int32
	has := false
	for _, m := range g.members {
		if _, p := g.partLbl[m]; !p {
			out = append(out, m)
			if len(d.ws[m].eds) > 0 {
				has = true
			}
		}
	}
	if !has {
		return g.members
	}
	return out
}

// groupYear: F+ over the given members' editions (all languages) with the given authors' dates
// and BnF years. An R5 set takes the minimum over its parts.
func groupYear(c *Config, d *candData, g *gRec, authors []uint32, bnfYears []int) (int, firstyear.Kind) {
	born, hb, died, hd := bornDied(d, authors)
	in := func(eds []firstyear.Edition) firstyear.Input {
		return firstyear.Input{Editions: eds, BnF: bnfYears, Born: born, HasBorn: hb, Died: died, HasDied: hd}
	}
	if g.r5 && len(g.partLbl) > 0 {
		// per part (each original part group shares one label run): F+ per member, min over parts
		best, bk := 0, firstyear.KindNone
		for _, m := range g.members {
			eds := fyEditions(d, []int32{m}, memberKeys(d, []int32{m}))
			y, k := firstyear.Year(in(eds), c.DumpYear)
			if y != 0 && (best == 0 || y < best) {
				best, bk = y, k
			}
		}
		return best, bk
	}
	mem := nonPart(d, g)
	eds := fyEditions(d, mem, memberKeys(d, mem))
	y, k := firstyear.Year(in(eds), c.DumpYear)
	if omniTrace != nil && omniTrace.MatchString(g.title) {
		var b strings.Builder
		sort.Slice(eds, func(i, j int) bool { return eds[i].Year < eds[j].Year })
		for i, e := range eds {
			if i >= 40 {
				break
			}
			fmt.Fprintf(&b, " %d", e.Year)
			for _, f := range []struct {
				on bool
				s  string
			}{{e.Source, "s"}, {e.Scan, "c"}, {e.ISBN, "i"}, {e.Anachronic, "a"}, {e.TitleMatch, "t"}} {
				if f.on {
					b.WriteString(f.s)
				}
			}
		}
		c.Logf("  trace year %q: %d (%s) born %d/%v died %d/%v bnf %v eds%s", g.title, y, k, born, hb, died, hd, bnfYears, b.String())
	}
	return y, k
}

// claimISBNs (M7, sequential, score order): the group's ISBN rows, skipping claimed ones.
func claimISBNs(d *candData, g *gRec, claimed map[int64]*gRec) {
	for _, m := range g.members {
		lbl := g.partLbl[m]
		for _, e := range d.ws[m].eds {
			cv := e.cover
			if d.tiny[cv] {
				cv = 0
			}
			for _, x := range e.isbns {
				if claimed[x] != nil && claimed[x] != g {
					continue
				}
				r := &isbnRow{isbn: x, ed: e.id, pages: int(e.pages), lang: int(e.lang) & 3, year: int(e.year), cover: cv, logs: e.logs, part: lbl}
				if old := g.isbnSet[x]; old != nil {
					if old.pages == 0 && r.pages > 0 || old.pages > 0 == (r.pages > 0) && old.cover == 0 && r.cover > 0 {
						*old = *r
					}
					continue
				}
				g.isbnSet[x] = r
				g.isbns = append(g.isbns, r)
				claimed[x] = g
			}
		}
	}
}

// finishISBNs ranks each work's editions (most-logged first) and picks the preferred ISBN:
// in the display title's language when the title was switched (spec §4.9).
func finishISBNs(g *gRec) {
	type edk struct {
		ed   uint32
		isbn int64
	}
	sort.SliceStable(g.isbns, func(i, j int) bool {
		a, b := g.isbns[i], g.isbns[j]
		if a.logs != b.logs {
			return a.logs > b.logs
		}
		if (a.cover > 0) != (b.cover > 0) {
			return a.cover > 0
		}
		if (a.pages > 0) != (b.pages > 0) {
			return a.pages > 0
		}
		if (a.lang != 0) != (b.lang != 0) {
			return a.lang != 0
		}
		if a.year != b.year {
			return a.year > b.year
		}
		return a.isbn < b.isbn
	})
	rank := map[edk]int{}
	n := 0
	for _, r := range g.isbns {
		k := edk{r.ed, 0}
		if r.ed == 0 {
			k.isbn = r.isbn
		}
		if _, ok := rank[k]; !ok {
			n++
			rank[k] = n
		}
		r.erank = rank[k]
	}
	g.bestISBN = 0
	// fix round 1: the display title's language for every work (setDispLang), not only switched
	// titles: French display -> a French edition; English display -> not a French-only edition
	want := g.dispLang
	if want == 0 && g.switched {
		want = map[string]int{"en": 1, "fr": 2}[g.switchLang]
	}
	for _, r := range g.isbns {
		if r.part != "" && g.bestISBN == 0 && len(g.isbns) > 1 {
			continue // a volume of the book is a poor single ISBN while a whole edition exists
		}
		if want == 2 && r.lang&2 == 0 || want == 1 && r.lang == 2 {
			continue
		}
		g.bestISBN = r.isbn
		break
	}
	if g.bestISBN == 0 && len(g.isbns) > 0 {
		g.bestISBN = g.isbns[0].isbn
	}
}

// authorFallback borrows one genre shared by >= 60% of at least 3 of the author's other works
// (works whose genres came from their own subjects).
// Fix round 3: genres count by shelf ("Romance" and "Contemporary Romance" are one shelf), works
// tagged from their edition subjects count too, 2 other works are enough and half of them must
// share the shelf; the borrowed genre is the shelf's own genre when it is one, else the commonest
// genre of that shelf. Great Big Beautiful Life (Emily Henry: Romance on 4 of 7, Contemporary
// Romance on others) had no genre at all. The author is the first author's display name, not the
// record id (one person often has several author records: Jennifer Lynn Barnes's The Final Gambit
// had none of her 15 tagged works in its pool), and the work's own series comes first (its
// editions' series field: The Final Gambit takes YA Fiction from The Inheritance Games, not
// Mystery from her other books); one tagged volume of the series is enough.
func authorFallback(d *candData, all []*gRec, shelf map[string]string) map[string]int {
	st := map[string]int{}
	type agg struct {
		n       int
		byShelf map[string]int
		cnt     map[string]int
	}
	shelfOf := func(x string) string {
		if s := shelf[x]; s != "" {
			return s
		}
		return x
	}
	empty := func(g *gRec) bool { return len(g.genres) == 0 && len(g.authors) > 0 && !g.bnfOnly }
	need := map[string]bool{}
	for _, g := range all {
		if empty(g) {
			if a := authorKey(d, g); a != "" {
				need[a] = true
			}
		}
	}
	byA := map[string]*agg{}
	byS := map[string]*agg{}
	add := func(m map[string]*agg, k string, g *gRec) {
		x := m[k]
		if x == nil {
			x = &agg{byShelf: map[string]int{}, cnt: map[string]int{}}
			m[k] = x
		}
		x.n++
		seen := map[string]bool{}
		for _, y := range g.genres {
			x.cnt[y]++
			if s := shelfOf(y); !seen[s] {
				seen[s] = true
				x.byShelf[s]++
			}
		}
	}
	for _, g := range all {
		if (g.genreSrc == 1 || g.genreSrc == 2) && len(g.authors) > 0 && !g.bnfOnly {
			a := authorKey(d, g)
			if a == "" || !need[a] {
				continue
			}
			add(byA, a, g)
			if sk := edSeriesKey(d, g); sk != "" {
				add(byS, a+"|"+sk, g)
			}
		}
	}
	pick := func(x *agg) string {
		bs, bn, second := "", 0, 0
		for y, n := range x.byShelf {
			if n > bn || n == bn && y < bs {
				bs, bn, second = y, n, bn
			} else if n > second {
				second = n
			}
		}
		// half of the works share the shelf, or (fix round 3) 40% and at least 2 works with no
		// tie (Jennifer Lynn Barnes: Mystery & Thriller on 6 of 15, Young Adult on 4)
		if 2*bn < x.n && !(5*bn >= 2*x.n && bn >= 2 && bn > second) {
			return ""
		}
		best, gn := "", 0
		for y, n := range x.cnt {
			if shelfOf(y) != bs {
				continue
			}
			if y == bs {
				n += 1 << 20 // the shelf's own genre first
			}
			if n > gn || n == gn && y < best {
				best, gn = y, n
			}
		}
		return best
	}
	for _, g := range all {
		if !empty(g) {
			continue
		}
		a := authorKey(d, g)
		if a == "" {
			continue
		}
		best, why := "", ""
		if sk := edSeriesKey(d, g); sk != "" {
			if x := byS[a+"|"+sk]; x != nil && x.n >= 1 {
				best, why = pick(x), "series"
			}
		}
		if best == "" {
			if x := byA[a]; x != nil && x.n >= 2 {
				best, why = pick(x), "author"
			}
		}
		if best != "" {
			g.genres, g.gscores, g.genreSrc = []string{best}, []float64{0}, 3
			st["borrowed from the "+why]++
		}
	}
	return st
}

func classGenre(class string) string {
	switch class {
	case "801":
		return "Poetry"
	case "802":
		return "Plays"
	case "805":
		return "Bande dessinée"
	case "803":
		return "Literary Fiction" // fix round 1: a BnF novel with no genre (Veiller sur elle, Jacaranda)
	case "920":
		return "Biography"
	}
	return ""
}

func classForm(class string) string {
	switch class {
	case "801":
		return "poetry"
	case "802":
		return "drama"
	case "803":
		return "novel"
	case "804":
		return "essays"
	case "805":
		return "graphic"
	}
	return ""
}

// setGrp: work.grp = the id (final position) of the best-ranked work with the same main title
// and first-author surname, for the API's duplicate collapse; 0 = its own group. Fix round 2: the
// key also holds the volume number, and the subtitle when the title is a series name (the
// distinct subtitles that are not edition notes, three or more: "Dog Man: A Tale of Two Kitties", "Dog Man:
// Fetch-22"), so the separate books of a series are not folded into one row.
func setGrp(d *candData, final []*gRec) {
	sur := make([]string, len(final))
	subs := map[string]map[string]bool{}
	for i, g := range final {
		a := ""
		if g.bnfOnly {
			a = g.bnfAuthor
		} else if len(g.authors) > 0 {
			a = d.dispName(g.authors[0])
		}
		if t := display.Toks(a); len(t) > 0 {
			sur[i] = t[len(t)-1]
		}
		mk := dedupe.MainKey(g.dTitle)
		if sub := grpSub(g); sub != "" {
			k := mk + "|" + sur[i]
			if subs[k] == nil {
				subs[k] = map[string]bool{}
			}
			subs[k][sub] = true
		}
	}
	first := map[string]int{}
	whole := map[string]int{} // fix round 3: the best-ranked record of the book itself (no volume-like subtitle)
	for i, g := range final {
		mk := dedupe.MainKey(g.dTitle)
		k := mk + "|" + sur[i]
		if strings.HasPrefix(k, "|") {
			continue
		}
		vt := "|" + ownVolTag(g)
		if len(subs[k]) >= 3 {
			// fix round 3: only a subtitle that names another book splits ("Dog Man: Fetch-22");
			// a record with no subtitle, or a descriptive one ("A Brief History of Humankind",
			// "or, The Modern Prometheus", "the graphic novel"), stays with the book (Sapiens,
			// Frankenstein, Fourth Wing were split in fix round 2)
			if sub := grpSub(g); sub != "" && !descSubRe.MatchString(sub) {
				k += "|" + sub + vt
				if j, ok := first[k]; ok {
					g.grp = j + 1
				} else {
					first[k] = i
				}
				continue
			}
			k += "|" + vt
			if j, ok := whole[k]; ok {
				g.grp = j + 1
			} else {
				whole[k] = i
			}
			continue
		}
		k += vt
		if j, ok := first[k]; ok {
			g.grp = j + 1
		} else {
			first[k] = i
		}
	}
}

// descSubRe (fix round 3): a subtitle that describes the book rather than naming another one.
// Restart: a combined edition ("and, The secret sharer", "And Other Stories", "suivi de ..."), a
// publisher series ("Reclams Rote Reihe – Fremdsprachentexte"), a dated or bonus edition and a
// play's genre ("Der Tragödie erster Teil") describe the book too (Heart of Darkness, Jekyll and
// Hyde, Alice, Faust, Fourth Wing were split in fix round 2).
var descSubRe = regexp.MustCompile(`^(or|and|with|suivi|suivie|followed|together|plus)\b|\b(novel|edition|illustrated|graphic|adaptation|adapted|history|historia|histoire|biography|memoir|guide|annotated|unabridged|abridged|classics?|complete|deluxe|anniversary|retold|translation|translated|other stories|reihe|library|collection|readers?|level|bilingual|textes?|fremdsprachentexte|bonus|tragodie|tragedy|teil|\d{4})\b`)

// seriesNumSub (fix round 3): the volume number sits in a subtitle that places the book in a
// series of another name ("City of Ashes" | "The Mortal Instruments Book 2") or notes a bonus or
// dated edition ("Fourth Wing" | "T.1,5 Chapitres bonus", "Les fleurs du mal" | "1857-1868"): the
// number does not tell two books with this title apart. "Vol." is a volume of the title itself
// ("Demon Slayer" | "Kimetsu no yaiba, Vol. 3").
func seriesNumSub(g *gRec) bool {
	s := dedupe.Fold(g.dSub)
	if s == "" || display.VolTag(g.dTitle, "") != "" {
		return false
	}
	if bonusSubRe.MatchString(s) {
		return true
	}
	m := seriesNumRe.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	name, t := seriesArticle.ReplaceAllString(m[1], ""), seriesArticle.ReplaceAllString(fullKey(g.dTitle), "")
	return len(strings.Fields(name)) >= 2 && !strings.HasPrefix(name, t) && !strings.HasPrefix(t, name)
}

// ownVolTag: the volume tag, without the number of a series of another name (seriesNumSub).
func ownVolTag(g *gRec) string {
	if seriesNumSub(g) {
		return ""
	}
	return display.VolTag(g.dTitle, g.dSub)
}

// ownSub: the subtitle, "" when it only places the book in its series or dates the edition; a bonus
// edition keeps it (it is not the whole book).
func ownSub(g *gRec) string {
	if seriesNumSub(g) && !strings.Contains(dedupe.Fold(g.dSub), "bonus") {
		return ""
	}
	return g.dSub
}

var (
	seriesNumRe = regexp.MustCompile(`^([^0-9]+?) (?:book|no|number) (?:[0-9]+|[ivx]+|one|two|three|four|five|six|seven|eight|nine|ten)$`)
	bonusSubRe  = regexp.MustCompile(`\bbonus\b|^\d{4}\b`)
)

// grpSub: the folded subtitle, or the title text after its main key ("Big Nate - Game On!"), when
// it is not an edition note; "" otherwise.
func grpSub(g *gRec) string {
	mk := dedupe.MainKey(g.dTitle)
	sub := strings.TrimSpace(g.dSub)
	if sub == "" {
		t := fullKey(g.dTitle)
		if h := fullKey(mk); strings.HasPrefix(t, h+" ") {
			sub = strings.TrimSpace(strings.TrimPrefix(t, h))
		}
	}
	// a number at the end of the title is the title's own ("Fahrenheit 451") or a volume (ownVolTag)
	if sub == "" || strings.Trim(sub, "0123456789") == "" || editionNote(g.dTitle, g.dSub, mk) {
		return ""
	}
	return dedupe.Fold(sub)
}

var _ = math.Abs
var _ = stage.Str
var _ = clean.FmtOK
