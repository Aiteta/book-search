package build

// Round 5, two decisions of the owner (BRIEF.md, 2026-12-23), each behind two switches; lang_b and study_b are on by default:
//
//	lang_a, lang_b    beginner language courses go; dictionaries, grammars and phrase books stay
//	                  (rules/groups/course.go; both act in M7 with the other groups)
//	study_a, study_b  books about one single novel, play or poem go (rules/study)
//
// a is the careful version of each, b the wider one. A study book is marked in M9, once every genre is
// known, and leaves after M11 like a textbook (textbooks.go): until then it holds its ISBNs, so none of them
// lands on the novel it is about, and its duplicate records join it and leave with it.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"

	"github.com/Aiteta/book-search/builder/internal/rules/groups"
	"github.com/Aiteta/book-search/builder/internal/rules/study"
)

// setOwnerRules reads the switches into the rule packages; study says which study version is on ("" = none).
func setOwnerRules(c *Config) {
	groups.Course = ""
	for _, v := range []string{"a", "b"} {
		if c.on("lang_" + v) {
			groups.Course = v
		}
	}
}

// markStudy (M9) marks the books about one work. Works that are dropped, or marked as textbooks, are neither
// marked nor taken as the work a book is about.
func markStudy(d *candData, all []*gRec, wide bool) (int, []string) {
	open := func(g *gRec) bool { return g.drop == "" && g.textbook == "" && g.ownName == "" }
	rs := make([]*study.Rec, len(all))
	parallel(len(all), 12, func(i int) {
		if open(all[i]) {
			rs[i] = studyRec(d, all[i], i+1, false)
		}
	})
	x := study.NewIndex(rs)
	parallel(len(all), 12, func(i int) {
		if rs[i] != nil && !d.hand.isListed(d, all[i], d.hand.notStudy) && x.Names(rs[i]) {
			all[i].study = x.Reason(studyRec(d, all[i], i+1, true), wide)
		}
	})
	n := 0
	var ex []string
	for i, g := range all {
		if g.study != "" {
			n++
			if len(ex) < 40 {
				ex = append(ex, fmt.Sprintf("#%d %q: %s", i+1, g.dTitle, g.study))
			}
		}
	}
	return n, ex
}

// takeStudies (after M11) removes the marked works with everything that was merged into them; their ISBNs
// go with them and land on no other work. A marked record that joined an unmarked one in M11: under the
// same title it is the same book (they have the same author), so that one leaves too; under another title
// it is taken out again with its ISBNs. A work that is listed as no study book, or that a listed record
// joined, stays (exempt.go); a marked record of the same title stays in it.
func takeStudies(d *candData, final []*gRec) (kept, gone []*gRec, st map[string]int) {
	st = map[string]int{}
	leave := func(g *gRec, why string) {
		g.drop, g.dropReason, g.dropStage, g.dropPos = "study", why, "M9", g.pos
		gone = append(gone, g)
		st["dropped"]++
		st["records merged into them"] += len(g.aliasKeys)
		st["isbns gone with them"] += len(g.isbns)
	}
	for _, g := range final {
		exempt := exemptStudy(d, g)
		if g.study != "" && exempt {
			st["exempt: a listed record joined it"]++
			g.study = ""
		}
		if g.study != "" {
			leave(g, g.study)
			continue
		}
		same := ""
		for _, w := range g.mergedIn {
			if w.study == "" {
				continue
			}
			if fullKey(w.dTitle) == fullKey(g.dTitle) {
				if exempt {
					continue
				}
				same = w.study
				break
			}
			st["taken out of another work"]++
			own := map[*isbnRow]bool{}
			for _, r := range w.isbns {
				own[r] = true
			}
			rows := g.isbns[:0:0]
			for _, r := range g.isbns {
				if own[r] {
					delete(g.isbnSet, r.isbn)
					st["isbns taken back from another work"]++
					continue
				}
				rows = append(rows, r)
			}
			g.isbns = rows
			g.edCount -= w.edCount
			keys := map[uint32]bool{}
			for _, m := range w.members {
				keys[d.ws[m].work] = true
			}
			for _, k := range w.aliasKeys {
				keys[k] = true
			}
			ak := g.aliasKeys[:0:0]
			for _, k := range g.aliasKeys {
				if !keys[k] {
					ak = append(ak, k)
				}
			}
			g.aliasKeys = ak
			w.drop, w.dropReason, w.dropStage = "study", w.study, "M9"
			gone = append(gone, w)
		}
		if same != "" {
			st["joined by a marked record of the same title"]++
			leave(g, "same book: "+same)
			continue
		}
		kept = append(kept, g)
	}
	return kept, gone, st
}

// studyRec is the study rules' view of a work; without full only what the index of works reads.
func studyRec(d *candData, g *gRec, pos int, full bool) *study.Rec {
	r := &study.Rec{Pos: pos, Title: g.dTitle, Sub: g.dSub, OwnTitle: g.title, OwnSub: g.sub, Year: g.year, Form: g.form,
		Fiction: ficInt(g.fiction), Genres: g.genres, GenreOwn: g.genreSrc == 1 || g.genreSrc == 2, Readers: g.readersSum, NEd: g.edCount}
	for _, t := range []string{g.titleEN, g.titleFR} {
		if t != "" {
			r.Names = append(r.Names, t)
		}
	}
	for _, a := range g.alts {
		r.Names = append(r.Names, a.Title)
	}
	if g.bnfOnly {
		r.Key, r.French = g.ark, true
		if g.bnfAuthor != "" {
			r.Authors = []string{g.bnfAuthor}
		}
		for _, e := range g.bnfEds {
			if e.pub != "" {
				r.Pubs = append(r.Pubs, e.pub)
			}
		}
		return r
	}
	r.Key = fmt.Sprintf("OL%dW", g.ol)
	for _, a := range g.authors {
		r.Authors, r.IDs = append(r.Authors, d.dispName(a)), append(r.IDs, a)
	}
	if !full {
		return r
	}
	seen := map[string]bool{}
	add := func(to *[]string, kind, s string) {
		if s != "" && !seen[kind+s] && len(*to) < 40 {
			seen[kind+s] = true
			*to = append(*to, s)
		}
	}
	for _, m := range g.members {
		r.Subjects = append(r.Subjects, d.ws[m].subjects...)
		for _, e := range d.ws[m].eds {
			t := joinPrefix(e.prefix, e.title)
			if e.sub != "" {
				t += ": " + e.sub
			}
			add(&r.EdTitles, "t", t)
			add(&r.Pubs, "p", e.pub)
			add(&r.Series, "s", e.series)
			add(&r.Credits, "c", e.bs)
		}
	}
	return r
}

// ownerDump writes both views of every work, one line per work in score order, for design work only
// (OLB_OWNER_DUMP=FILE). It changes nothing.
func ownerDump(path string, d *candData, all []*gRec) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	out := make([][]byte, len(all))
	parallel(len(all), 12, func(i int) {
		g := all[i]
		if g.drop != "" {
			return
		}
		x := struct {
			S *study.Rec
			G *groups.Rec
			T bool // marked as a textbook
		}{S: studyRec(d, g, i+1, true), T: g.textbook != ""}
		if !g.bnfOnly {
			x.G = groupRec(d, g)
			x.G.EdTitles, x.G.Subjects = nil, nil // the same as in S
		}
		out[i], _ = json.Marshal(x)
	})
	w := bufio.NewWriterSize(f, 1<<20)
	for _, b := range out {
		if b != nil {
			w.Write(b)
			w.WriteByte('\n')
		}
	}
	return w.Flush()
}

// seriesOf: the distinct series of the editions.
func seriesOf(d *candData, g *gRec) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.series != "" && !seen[e.series] {
				seen[e.series] = true
				out = append(out, e.series)
			}
		}
	}
	return out
}
