package build

// M5: one book sold in parts (spec §4.1): part groups are re-pointed to their whole.

import (
	"fmt"

	"github.com/Aiteta/book-search/builder/internal/rules/parts"
)

func partsPass(c *Config, d *candData, gs []*gRec) (map[string]int, map[string][]string) {
	ws := make([]*parts.Work, len(gs))
	parallel(len(gs), 12, func(i int) {
		g := gs[i]
		w := &parts.Work{ID: int32(i + 1), Title: g.title, Sub: g.sub, Form: g.preForm, Year: g.yPre, Comics: g.preComics}
		if len(g.listed) > 0 {
			a := g.listed[0]
			ar := d.authors[a]
			w.A1, w.A1Name = int64(a), ar.name
			w.A1Alts = append(append([]string(nil), ar.altOL...), ar.wdNames...)
			if ar.hasBorn {
				w.Born = ar.born
				if w.Born <= 0 {
					w.Born = 1 // a BCE birth: the research read BCE years as positive (classic author)
				}
			}
		}
		for _, m := range g.members {
			for _, e := range d.ws[m].eds {
				w.Edc++
				w.Eds = append(w.Eds, parts.Ed{Lang: int(e.lang), Pages: int(e.pages), Fm: int(e.fmt), Year: int(e.year),
					Title: e.title, Sub: e.sub, Pub: e.pub})
			}
		}
		ws[i] = w
	})
	st := map[string]int{}
	decs := parts.Run(ws, st)
	ws = nil
	ex := map[string][]string{}
	merged, mergedRef := 0, 0
	for _, dc := range decs {
		switch dc.Rule {
		case "part", "named", "orphan":
			child, parent := gs[dc.ID-1], gs[dc.Parent-1]
			if child.canon < 0 || parent.canon < 0 {
				st["skipped: chained decision"]++
				continue
			}
			if child.ownName != "" || parent.ownName != "" {
				st["skipped: kept volume"]++ // keep.go
				continue
			}
			if parent.partLbl == nil {
				parent.partLbl = map[int32]string{}
			}
			lbl := dc.Label
			if lbl == "" {
				lbl = "part"
			}
			for _, m := range child.members {
				parent.members = append(parent.members, m)
				parent.partLbl[m] = lbl
			}
			parent.absorbed = true
			if child.score > parent.score {
				parent.score = child.score
			}
			if dc.Rule == "named" {
				parent.ftsExtra = append(parent.ftsExtra, child.title)
			}
			merged++
			if int(dc.ID) <= c.RefCut {
				mergedRef++
			}
			k := "R " + dc.Rule + " (" + dc.Reason + ")"
			if len(ex[k]) < 10 {
				ex[k] = append(ex[k], fmt.Sprintf("OL%dW %q [%s] -> OL%dW %q", child.ol, child.title, lbl, parent.ol, parent.title))
			}
			child.canon = -1
		case "canon":
			g := gs[dc.ID-1]
			if g.canon < 0 {
				continue
			}
			g.r5 = true
			if g.partLbl == nil {
				g.partLbl = map[int32]string{}
			}
			for _, m := range g.members {
				if _, ok := g.partLbl[m]; !ok {
					g.partLbl[m] = dc.Label
				}
			}
		}
	}
	st["parts merged"] = merged
	st["parts merged (position <= N_ref)"] = mergedRef
	return st, ex
}
