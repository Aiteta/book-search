package build

// Round 5, rule "keep_list": kept volumes. Some classics were printed for decades as ONE book under
// their own name although their parts are also sold alone (The Forsyte Saga, The Foundation
// Trilogy). The omnibus rules (M10) take such a record out as a set. A row of kind "keep" in
// data/work_overrides.tsv (key = the volume's OL work key, value = the name it is shown under)
// brings it back as a book of its own, next to its parts:
//
//   - no drop rule applies to it (decideDrop, copycat, omnibus, late omnibus);
//   - it takes no part record in and is taken into none (parts, same book, alternative titles,
//     tomes, translated titles); only another record with exactly its name joins it;
//   - it claims its ISBNs last: an ISBN that another kept record also carries stays with that
//     record, and an ISBN whose editions are titled as exactly one part goes to the part;
//   - it is never the target of an ISBN of another set and never counts as a part of one.
//
// Whether a volume belongs in the list is a decision by hand; the row gives the reason and a source
// outside Open Library.

import (
	"fmt"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/rules/display"
	"github.com/Aiteta/book-search/builder/internal/rules/guides"
)

// keepRows: the volumes to keep, by the number of their OL work.
func keepRows(ov []workOverride) map[uint32]string {
	out := map[uint32]string{}
	for _, o := range ov {
		if o.kind != "keep" {
			continue
		}
		var id uint32
		if _, err := fmt.Sscanf(o.key, "OL%dW", &id); err == nil {
			out[id] = o.value
		}
	}
	return out
}

// markKept sets ownName on the groups that hold a listed volume: the group's main record is the
// listed one, or the listed one is a member and the group carries the volume's name (which record of
// a group is the main one can change from dump to dump). A listed key that is only a member of
// another book's group does not name that group.
func markKept(d *candData, gs []*gRec, rows map[uint32]string) int {
	n := 0
	for _, g := range gs {
		for _, m := range g.members {
			ol := d.ws[m].work
			if t := rows[ol]; t != "" && (ol == g.ol || strings.Contains(" "+fullKey(d.ws[g.canon].title)+" ", " "+fullKey(t)+" ")) {
				g.ownName = t
				n++
				break
			}
		}
	}
	return n
}

// showKept gives a kept volume its own name. Titles that belong to its parts are no translation of it.
func showKept(g *gRec) {
	if g.ownName == "" {
		return
	}
	g.dTitle, g.dSub = g.ownName, ""
	g.titleFixed = ""
}

// apart: a and b are not merged because one of them is a kept volume and the other does not carry
// exactly its name.
func apart(a, b *gRec) bool {
	if a.ownName == "" && b.ownName == "" {
		return false
	}
	return fullKey(a.dTitle) != fullKey(b.dTitle)
}

// reclaimKept (end of M10) gives a kept volume the ISBNs it carries that no work holds any more:
// they were claimed by a record that was dropped since (another record of the same set).
func reclaimKept(d *candData, all []*gRec, claimed map[int64]*gRec) int {
	held := map[int64]bool{}
	any := false
	for _, g := range all {
		any = any || g.ownName != "" && g.drop == ""
	}
	if !any {
		return 0
	}
	for _, g := range all {
		if g.drop == "" {
			for _, r := range g.isbns {
				held[r.isbn] = true
			}
		}
	}
	n := 0
	for _, g := range all {
		if g.ownName == "" || g.drop != "" {
			continue
		}
		before := len(g.isbns)
		closed := map[int64]*gRec{}
		for _, m := range g.members {
			for _, e := range d.ws[m].eds {
				for _, x := range e.isbns {
					// not an ISBN given to a part above (partISBN), nor one another work holds
					if g.isbnSet[x] == nil && (held[x] || claimed[x] == g) {
						closed[x] = &gRec{}
					}
				}
			}
		}
		claimISBNs(d, g, closed)
		for _, r := range g.isbns[before:] {
			held[r.isbn] = true
		}
		n += len(g.isbns) - before
	}
	return n
}

// partISBN: the edition with this title and subtitle is one part filed under the volume, not the
// volume: the subtitle names no other part ("Foundation: Foundation and empire ; Second foundation"
// is the whole).
func partISBN(sub string, comps []*guides.Member, part string) bool {
	s := " " + dedupe.Fold(sub) + " "
	pk := guides.MainKey(part)
	for _, m := range comps {
		if len(m.Main) >= 4 && m.Main != pk && !strings.Contains(" "+pk+" ", " "+m.Main+" ") && strings.Contains(s, " "+m.Main+" ") {
			return false
		}
	}
	return !display.HasMarker(sub)
}
