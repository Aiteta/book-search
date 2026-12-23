package build

// Drop rules in the group loop (M6, M7): study guides (spec §4.2), non-reading groups, microform
// and Junk4 (§4.3). The rules themselves are the frozen reference code in internal/rules.

import (
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/rules/groups"
	"github.com/Aiteta/book-search/builder/internal/rules/guides"
)

var subjSplit = regexp.MustCompile(`\^_|\x1f`)

func ficInt(f string) int {
	switch f {
	case "fiction":
		return 1
	case "nonfiction":
		return 0
	}
	return -1
}

// olNames: the OL names of the round-3 author list.
func (d *candData) olNames(ids []uint32) []string {
	var out []string
	for _, a := range ids {
		if ar := d.authors[a]; ar != nil {
			out = append(out, ar.name)
		}
	}
	return out
}

func ids64(ids []uint32) []int64 {
	out := make([]int64, len(ids))
	for i, a := range ids {
		out[i] = int64(a)
	}
	return out
}

// guideWork builds the guides/omnibus view of a group. full=false fills only what RefIndex.Add
// reads. fic/form: the genre scorer's fiction flag and form at that point.
func guideWork(d *candData, g *gRec, id int, fic, form string, full bool) *guides.Work {
	w := &guides.Work{ID: id, Title: g.title, Sub: g.sub, Year: g.year, Readers: g.readersMax, Editions: g.edCount,
		Fiction: ficInt(fic), Form: form}
	if g.bnfOnly {
		if g.bnfAuthor != "" {
			w.Authors = []string{g.bnfAuthor}
		}
		return w
	}
	w.Authors = d.olNames(g.listed)
	w.AuthorIDs = ids64(g.listed)
	if !full {
		return w
	}
	pubSeen := map[string]bool{}
	edSeen := map[string]bool{}
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.pub != "" && !pubSeen[e.pub] && len(w.Publishers) < 50 {
				pubSeen[e.pub] = true
				w.Publishers = append(w.Publishers, e.pub)
			}
			if e.lang&3 != 0 {
				if w.EdKeys == nil {
					w.EdKeys = map[string]int{}
				}
				w.EdKeys[edMK(e)]++
				w.EdN++
				t := e.title
				if e.sub != "" {
					t += ": " + e.sub
				}
				if !edSeen[t] && len(w.EdTitles) < 50 {
					edSeen[t] = true
					w.EdTitles = append(w.EdTitles, t)
				}
			}
		}
	}
	seen := map[string]bool{}
	for _, m := range g.members {
		for _, s := range d.ws[m].subjects {
			for _, x := range subjSplit.Split(s, -1) {
				f := guides.Fold(x)
				if guides.IsGuideSubject(f) && !seen[f] {
					seen[f] = true
					w.Subjects = append(w.Subjects, f)
				}
			}
		}
	}
	return w
}

// buildRefIndex (M6): every candidate group in score order. The refs' author names are the OL
// names plus the M2 display names (spec §4.2 deviation, so "Dostoevsky" finds Dostoyevsky's refs).
func buildRefIndex(d *candData, gs []*gRec) *guides.RefIndex {
	x := guides.NewRefIndex()
	for i, g := range gs {
		w := guideWork(d, g, i+1, g.preFic, g.preForm, false)
		seen := map[string]bool{}
		for _, n := range w.Authors {
			seen[n] = true
		}
		for _, a := range g.listed {
			if n := d.dispName(a); n != "" && !seen[n] {
				seen[n] = true
				w.Authors = append(w.Authors, n)
			}
		}
		x.Add(w)
	}
	return x
}

// groupRec builds the groups/Junk4 view of a group (reference rules.go Rec).
func groupRec(d *candData, g *gRec) *groups.Rec {
	r := &groups.Rec{Title: g.title, Sub: g.sub, Shown: g.dTitle + " " + g.dSub, Year: g.year, Readers: g.readersSum, Fiction: ficInt(g.fiction),
		Form: g.form, Genres: g.genres}
	var names []string
	for i, a := range g.authors {
		if i < 3 {
			names = append(names, d.dispName(a))
		}
	}
	r.Authors = strings.Join(names, " & ")
	if g.bnfOnly {
		r.Authors = g.bnfAuthor
		return r
	}
	pubSeen, fmtSeen, edSeen, nums := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[int]bool{}
	var pubs, fmts []string
	for _, m := range g.members {
		w := d.ws[m]
		r.Subjects = append(r.Subjects, w.subjects...)
		for _, e := range w.eds {
			r.NEd++
			if strings.TrimSpace(e.fmtRaw) != "" {
				r.NFmt++
				if !fmtSeen[e.fmtRaw] {
					fmtSeen[e.fmtRaw] = true
					fmts = append(fmts, e.fmtRaw)
				}
				if strings.Contains(e.fmtRaw, "micro") {
					r.NMf++
				}
			}
			if e.pub != "" && !pubSeen[e.pub] {
				pubSeen[e.pub] = true
				pubs = append(pubs, e.pub)
			}
			t := e.title
			if e.sub != "" {
				t += ": " + e.sub
			}
			if !edSeen[t] {
				edSeen[t] = true
				r.EdTitles = append(r.EdTitles, t)
				if d.signs != nil {
					if n := groups.EditionNumber(t); n > 0 {
						nums[n] = true
					}
				}
			}
			if d.signs != nil {
				if n := d.signs.edn[e.id]; n > 0 {
					nums[int(n)] = true
				}
			}
		}
	}
	if d.signs != nil {
		r.EdNums = len(nums)
		r.Companions = d.signs.comp[groups.BookKey(g.title)]
		if g.sub != "" {
			r.Companions += d.signs.comp[groups.BookKey(g.title+" "+g.sub)]
		}
	}
	// the research joined distinct values with "," and split again: "Lulu Press, Inc." -> 2 items
	r.Pubs = strings.Split(strings.Join(pubs, ","), ",")
	if len(pubs) == 0 {
		r.Pubs = nil
	}
	if groups.Course == "b" {
		r.Series = seriesOf(d, g)
	}
	r.Fmts = strings.Split(strings.Join(fmts, ","), ",")
	if len(fmts) == 0 {
		r.Fmts = nil
	}
	return r
}

// decideDrop (M7): guides -> groups (enabled ones, microform included) -> Junk4; first match wins.
func decideDrop(c *Config, d *candData, g *gRec, ref *guides.RefIndex) {
	if g.ownName != "" {
		return // a kept volume (keep.go)
	}
	if c.on("outline_press") && outlineGroup(d, g) {
		g.drop, g.dropReason = "guide", "outline press" // outlines.go
		return
	}
	if c.on("guides") {
		w := guideWork(d, g, g.pos, g.fiction, g.form, true)
		if r := guides.Guide(w, ref); r != "" {
			g.drop, g.dropReason = "guide", r
			return
		}
	}
	r := groupRec(d, g)
	r.NoCourse = d.hand.isListed(d, g, d.hand.notCourse) // exempt.go
	r.NoGroup = d.hand.isListed(d, g, d.hand.notGroup)
	if name, reason := classify(r); name == "textbook" {
		if !d.hand.isListed(d, g, d.hand.notTextbook) {
			g.textbook = reason // leaves after M11 (textbooks.go); the rules below still apply
		}
	} else if name != "" {
		g.drop, g.dropReason = name, reason
		return
	}
	if c.on("nonbook") {
		if why := nonBook(d, g); why != "" {
			g.drop, g.dropReason = "nonbook", why
			return
		}
	}
	if c.on("omnibus") && allPacks(d, g) {
		// a work shown under the series name whose every edition is a box set ("Harry Potter",
		// 2001: "Harry Potter Box Set: Books 1-5"); M10 only reads the display title
		g.drop, g.dropReason = "omnibus", "every edition is a box set"
		return
	}
	if groups.Enabled("junk") {
		if n, why := groups.Junk4(r); n != "" {
			g.drop, g.dropReason = "junk", why
		}
	}
	if approvedGroup[g.drop] {
		g.r3junk = round3Junk(d, g)
	}
}

var approvedGroup = map[string]bool{"colouring": true, "puzzle": true, "examprep": true, "junk": true}

// round3Junk: the round-3 junk rule (dedupe.Junk, as round 3 called it) also removes this group.
// The research measured the approved groups on round-3 master, after that rule, so the drift band
// (8.6) counts only the drops round 3 did not already make.
func round3Junk(d *candData, g *gRec) bool {
	cw := d.ws[g.canon]
	var pubs []string
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.pub != "" && len(pubs) < 50 {
				pubs = append(pubs, e.pub)
			}
		}
	}
	return dedupe.Junk(cw.title, cw.sub, g.year, cw.logs+cw.done, pubs) != ""
}

// bnfOnlyDrop (M8): guides and groups on title fields only (spec §4.4): title, subtitle, first
// author name, year. Microform and Junk4 do not apply. Round 5: only the groups of the tier
// "approved" (colouring, puzzle, exam prep), whatever -rules says: the rules measure, new, exam_wide and
// textbook_two were never tested on these records, and dropped real books among them ("Le guide de
// voyage du système solaire", "Les aventures d'Askeladd"). With drops_guarded a clear travel guide (by its
// brand in the title, or by class and publisher) and a language course go as well.
func bnfOnlyDrop(c *Config, g *gRec, topClass string, pubs []string, ref *guides.RefIndex) (string, string) {
	if c.on("guides") {
		w := &guides.Work{ID: 1 << 30, Title: g.title, Sub: g.sub, Year: g.year, Fiction: -1}
		if g.bnfAuthor != "" {
			w.Authors = []string{g.bnfAuthor}
		}
		if r := guides.Guide(w, ref); r != "" {
			return "guide", r
		}
	}
	r := &groups.Rec{Title: g.title, Sub: g.sub, Authors: g.bnfAuthor, Year: g.year, Fiction: ficInt(g.fiction), Form: g.form, BnFClass: g.bnfClass, BnFTop: topClass, BnFPubs: pubs}
	name, reason := groups.ClassifyApproved(r)
	if name != "" && !groups.IsReport(name) {
		return name, reason
	}
	return groups.ClassifyGuides(r) // drops_guarded: clear travel guides and language courses, guarded.go
}
