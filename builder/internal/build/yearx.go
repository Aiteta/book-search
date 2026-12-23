package build

// Round 5, topic "years": one pass over the finished works (M11, after every merge) that works the
// first-published year out again. Five switches; year_dates2 and year_second are on by
// default (they won the second blind test). With none on, no year changes.
// Only the year changes: drops, merges, genres and ranks were decided before.
//
//	year_dates    a library record that gives no definite year ("[18--]", "[1850?]") does not count (data/undated_marc.tsv)
//	year_dates2   the same with the corrected reader: one probable year such as "[1877?]" counts also under date type q
//	year_round    1500, 1600, 1700, 1800 and 1900 count only when something else supports them (firstyear.Options.Round)
//	year_recount  the editions of the works merged into this one count too
//	year_second   typed records and scans without an ISBN need a second source (firstyear.Options.Second)

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/rules/firstyear"
)

// yearVote is one dated edition of a work, with what the year rule needs.
type yearVote struct {
	Ed      uint32 `json:"e,omitempty"` // edition number; 0 = an edition in another language (edo.db has no number)
	Work    uint32 `json:"w"`           // member work
	Y       int    `json:"y"`
	Source  bool   `json:"s,omitempty"`
	Scan    bool   `json:"c,omitempty"`
	ISBN    bool   `json:"i,omitempty"`
	Anachr  bool   `json:"a,omitempty"`
	MK      string `json:"k,omitempty"` // main key of the edition title
	Undated bool   `json:"u,omitempty"`
}

// yearPart is one input of the rule: a work, or one part of an n/m set.
type yearPart struct {
	Keys  []string   `json:"keys"` // main keys of the member titles
	Votes []yearVote `json:"v"`
	BnF   []int      `json:"b,omitempty"`
}

func yearVotes(d *candData, members []int32) []yearVote {
	var out []yearVote
	for _, m := range members {
		w := d.ws[m]
		for _, e := range w.eds {
			if e.year != 0 {
				y := int(e.year)
				out = append(out, yearVote{Ed: e.id, Work: w.work, Y: y, Source: e.src, Scan: e.scan, ISBN: len(e.isbns) > 0,
					Anachr: anachronic(y, e.isbns), MK: edMK(e)})
			}
		}
		for _, e := range w.edo {
			if e.year != 0 {
				out = append(out, yearVote{Work: w.work, Y: int(e.year), Source: e.flags&1 != 0, ISBN: e.flags&2 != 0, Anachr: e.flags&4 != 0, MK: e.mk})
			}
		}
	}
	return out
}

// ownParts: the inputs groupYear uses for g.
func ownParts(d *candData, g *gRec) []yearPart {
	if g.r5 && len(g.partLbl) > 0 {
		var out []yearPart
		for _, m := range g.members {
			ms := []int32{m}
			out = append(out, yearPart{Keys: memberKeys(d, ms), Votes: yearVotes(d, ms), BnF: g.bnfYears})
		}
		return out
	}
	mem := nonPart(d, g)
	return []yearPart{{Keys: memberKeys(d, mem), Votes: yearVotes(d, mem), BnF: g.bnfYears}}
}

// partMerge: w went into its book as one volume or one named part of it, so its dates are not the
// dates of the whole book.
func partMerge(w *gRec) bool {
	return strings.HasPrefix(w.dropReason, "tome of") || strings.HasPrefix(w.dropReason, "part of")
}

// wholeMerges: the works merged into g as the same whole book, at any depth.
func wholeMerges(g *gRec) []*gRec {
	var out []*gRec
	for _, w := range g.mergedIn {
		if !partMerge(w) {
			out = append(out, w)
			out = append(out, wholeMerges(w)...)
		}
	}
	return out
}

// yearParts: g's inputs with the works merged into it added (year_recount). For an n/m set each
// merged work is one more input, and the rule takes the earliest.
func yearParts(d *candData, g *gRec) []yearPart {
	parts := ownParts(d, g)
	for _, w := range wholeMerges(g) {
		if w.bnfOnly {
			var b []int
			for _, e := range w.bnfEds {
				if e.year > 0 {
					b = append(b, e.year)
				}
			}
			for i := range parts {
				parts[i].BnF = append(append([]int(nil), parts[i].BnF...), b...)
			}
			continue
		}
		mem := nonPart(d, w)
		p := yearPart{Keys: memberKeys(d, mem), Votes: yearVotes(d, mem), BnF: w.bnfYears}
		if g.r5 && len(g.partLbl) > 0 {
			parts = append(parts, p)
			continue
		}
		q := &parts[0]
		q.Keys = append(q.Keys, p.Keys...)
		q.Votes = append(q.Votes, p.Votes...)
		q.BnF = append(append([]int(nil), q.BnF...), p.BnF...)
	}
	return parts
}

// yearInput turns a part into the rule's input. TitleMatch is worked out against all its titles.
func (p *yearPart) input(born int, hb bool, died int, hd bool) firstyear.Input {
	in := firstyear.Input{BnF: p.BnF, Born: born, HasBorn: hb, Died: died, HasDied: hd}
	for _, v := range p.Votes {
		match := false
		for _, k := range p.Keys {
			if firstyear.TitleMatch(v.MK, k) {
				match = true
				break
			}
		}
		in.Editions = append(in.Editions, firstyear.Edition{Year: v.Y, Source: v.Source, Scan: v.Scan, ISBN: v.ISBN,
			Anachronic: v.Anachr, TitleMatch: match, Undated: v.Undated, Other: v.Ed == 0})
	}
	return in
}

// yearOver: the rule over all parts, the earliest year wins (as groupYear does).
func yearOver(d *candData, g *gRec, parts []yearPart, dumpYear int, o firstyear.Options) (int, firstyear.Kind) {
	born, hb, died, hd := bornDied(d, g.authors)
	best, bk := 0, firstyear.KindNone
	for i := range parts {
		y, k := firstyear.YearOpt(parts[i].input(born, hb, died, hd), dumpYear, o)
		if y != 0 && (best == 0 || y < best) {
			best, bk = y, k
		}
	}
	return best, bk
}

// yearPass is described at the top of the file.
func yearPass(c *Config, d *candData, final []*gRec) map[string]int {
	st := map[string]int{}
	o := firstyear.Options{Dates: c.on("year_dates") || c.on("year_dates2"), Round: c.on("year_round"), Second: c.on("year_second")}
	recount := c.on("year_recount")
	var und *undatedSet
	if o.Dates {
		und = loadUndated(c.on("year_dates2"))
		st["undated records known"] = und.n
	}
	if o != (firstyear.Options{}) || recount {
		type res struct{ y, k int }
		out := make([]res, len(final))
		parallel(len(final), 12, func(i int) {
			g := final[i]
			out[i] = res{g.year, g.yearKind}
			if g.bnfOnly || g.yearSet || g.yearKind != 0 {
				return
			}
			parts := ownParts(d, g)
			own, _ := yearOver(d, g, parts, c.DumpYear, firstyear.Options{})
			if recount {
				parts = yearParts(d, g)
			} else if own != g.year {
				return // the year came from a merged record: only year_recount may judge it
			}
			if und != nil {
				und.mark(parts)
			}
			if y, k := yearOver(d, g, parts, c.DumpYear, o); y != 0 {
				out[i] = res{y, yearKindOf(k)}
			}
		})
		for i, g := range final {
			if g.year == out[i].y {
				continue
			}
			st["years changed"]++
			if i < 10000 {
				st["years changed (top 10,000)"]++
			}
			if out[i].y < g.year {
				st["now earlier"]++
			} else {
				st["now later"]++
			}
			g.year, g.yearKind = out[i].y, out[i].k
		}
	}
	if p := os.Getenv("OLBUILD_YEARTRACE"); p != "" {
		yearTrace(p, c, d, final)
	}
	return st
}

type yearTraceRow struct {
	Rank    int        `json:"rank"`
	OL      uint32     `json:"ol"`
	Title   string     `json:"title"`
	Authors []string   `json:"authors"`
	Year    int        `json:"year"`
	Kind    int        `json:"kind"`
	Set     bool       `json:"set,omitempty"`
	Born    int        `json:"born"`
	HasBorn bool       `json:"hb"`
	Died    int        `json:"died"`
	HasDied bool       `json:"hd"`
	Own     []yearPart `json:"own"`
	All     []yearPart `json:"all,omitempty"` // only when works were merged in
	Merged  []string   `json:"merged,omitempty"`
}

// yearTrace writes the inputs of the rule for the first works, for tests outside the build.
func yearTrace(path string, c *Config, d *candData, final []*gRec) {
	f, err := os.Create(path)
	if err != nil {
		c.Logf("  year trace: %v", err)
		return
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 1<<20)
	defer w.Flush()
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for i, g := range final {
		if i >= 100000 {
			break
		}
		if g.bnfOnly {
			continue
		}
		r := yearTraceRow{Rank: i + 1, OL: g.ol, Title: g.dTitle, Year: g.year, Kind: g.yearKind, Set: g.yearSet, Own: ownParts(d, g)}
		r.Born, r.HasBorn, r.Died, r.HasDied = bornDied(d, g.authors)
		for _, a := range g.authors {
			r.Authors = append(r.Authors, d.dispName(a))
		}
		if len(g.mergedIn) > 0 {
			r.All = yearParts(d, g)
			for _, x := range g.mergedIn {
				r.Merged = append(r.Merged, x.dTitle+" ("+x.dropReason+")")
			}
		}
		enc.Encode(r)
	}
}
