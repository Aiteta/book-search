package build

// Round 5: small repairs of what the combined trial int2 showed (research/round5/integrated/CHECK-records.md
// and CHECK-fields.md), each behind its own switch, on by default:
//
//	isbn_release    ISBNs filed under a textbook by mistake go to their own book when the textbook leaves
//	comic_subject   the subject "Graphic novels" keeps the comic mark (clearGraphicForm)
//	school_edition  the group "school" does not take a student edition away from the novel it is an edition of
//	drop_list       copies let back in by copies_title that are dropped by hand (kind "drop")
//
// The repairs of the textbook rule are in rules/groups/textbook.go (textbook_fixed); its rows of kind
// "not_textbook" are read here.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/rules/display"
)

// handLists: the rows of data/work_overrides.tsv that the drop rules read, by work key.
type handLists struct {
	notTextbook map[string]bool
	drop        map[string]string // key -> rule the drop is counted under
	notCourse   map[string]bool   // exempt from lang_a, lang_b (exempt.go)
	notStudy    map[string]bool   // exempt from study_a, study_b
	notGroup    map[string]bool   // exempt from the groups that are no reading books (drops_guarded)
	isbn        map[int64]string  // ISBN of a study book that leaves -> the work it is an edition of
}

func readHandLists(ov []workOverride) handLists {
	h := handLists{map[string]bool{}, map[string]string{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[int64]string{}}
	for _, o := range ov {
		switch o.kind {
		case "not_textbook":
			h.notTextbook[o.key] = true
		case "drop":
			h.drop[o.key] = o.value
		case "exempt", "isbn":
			h.readExempt(o)
		}
	}
	return h
}

// isListed: the group, or one of its member records, is in the list.
func (h handLists) isListed(d *candData, g *gRec, list map[string]bool) bool {
	if len(list) == 0 {
		return false
	}
	for _, m := range g.members {
		if list[fmt.Sprintf("OL%dW", d.ws[m].work)] {
			return true
		}
	}
	return false
}

// handDrops (M9) drops the listed works. Only a work's own key counts, never that of a member: a listed
// record that joined a larger book must not take the book away. A row with the value "textbook" marks the
// work as one, so it leaves with the textbooks, and only when that rule is on.
func handDrops(all []*gRec, list map[string]string) int {
	n := 0
	for i, g := range all {
		if len(list) == 0 || g.drop != "" {
			continue
		}
		k := g.ark
		if !g.bnfOnly {
			k = fmt.Sprintf("OL%dW", g.ol)
		}
		if rule := list[k]; rule == "textbook" {
			g.textbook = "listed in work_overrides.tsv"
			n++
		} else if rule != "" {
			g.drop, g.dropReason, g.dropStage, g.dropPos = rule, "listed in work_overrides.tsv", "M9", i+1
			n++
		}
	}
	return n
}

// saysGraphicNovel: a subject of the work is "Graphic novels" and nothing more.
func saysGraphicNovel(d *candData, g *gRec) bool {
	for _, m := range g.members {
		for _, s := range d.ws[m].subjects {
			for _, x := range subjSplit.Split(s, -1) {
				if strings.TrimSpace(dedupe.Fold(x)) == "graphic novels" {
					return true
				}
			}
		}
	}
	return false
}

// ---------- student editions (M7) ----------

var studentEdRe = regexp.MustCompile(` students?(?: s)? edition$`)

// studentEditions: "Heart of Darkness Student Edition", one edition under Conrad's name, is an edition of
// the novel, not a school book. Such a record is not dropped in M7; if the same-book rules of M11 then do
// not join it to its novel, it is dropped after all (close). Only for fiction: "The Case for Grace Student
// Edition" is a book of its own for teenagers.
type studentEditions struct {
	on   bool
	kept map[string]*gRec // title key | author -> the best-ranked kept novel
	back []*gRec
}

// look (M7, in score order): lets a student edition of a novel kept above it through.
func (s *studentEditions) look(d *candData, g *gRec) {
	if !s.on || len(g.authors) == 0 {
		return
	}
	k := fullKey(g.dTitle)
	if g.drop == "" {
		if g.fiction != "fiction" || g.textbook != "" || k == "" {
			return
		}
		for _, a := range g.authors {
			if x := fmt.Sprint(k, "|", a); s.kept[x] == nil {
				s.kept[x] = g
			}
		}
		return
	}
	if g.drop != "school" || len(g.members) != 1 || len(d.ws[g.members[0]].eds) != 1 {
		return
	}
	// the record's own title: the display title may have lost the note
	k = fullKey(g.title)
	if t := studentEdRe.ReplaceAllString(k, ""); t != k && s.kept[fmt.Sprint(t, "|", g.authors[0])] != nil {
		g.drop, g.dropReason = "", ""
		s.back = append(s.back, g)
	}
}

// close (M11): the student editions that joined no book leave.
func (s *studentEditions) close(final []*gRec) (kept, gone []*gRec, joined int) {
	lone := map[*gRec]bool{}
	for _, g := range s.back {
		if g.mergedTo == nil && g.drop == "" {
			lone[g] = true
		} else if g.drop == "same_book" {
			joined++
		}
	}
	if len(lone) == 0 {
		return final, nil, joined
	}
	for _, g := range final {
		if lone[g] {
			g.drop, g.dropReason, g.dropStage, g.dropPos = "school", "student edition that joined no book", "M11", g.pos
			gone = append(gone, g)
			continue
		}
		kept = append(kept, g)
	}
	return kept, gone, joined
}

// ---------- ISBNs of another book under a textbook (M11) ----------

// smallWord: words that do not make two titles alike.
var smallWord = map[string]bool{"the": true, "and": true, "for": true, "des": true, "les": true, "une": true, "aux": true,
	"introduction": true, "principles": true}

func titleWords(ts ...string) map[string]bool {
	out := map[string]bool{}
	for _, t := range ts {
		for _, x := range strings.Fields(dedupe.Fold(t)) {
			if len(x) >= 3 && !smallWord[x] {
				out[x] = true
			}
		}
	}
	return out
}

func surnameOf(d *candData, a uint32) string {
	if t := display.Toks(display.StripParens(d.dispName(a))); len(t) > 0 {
		return t[len(t)-1]
	}
	return ""
}

// releaseISBNs: Open Library files some editions under the wrong work: five of Annie Ernaux's "The Use of
// Photography" under Harrison's Principles of Internal Medicine. When the textbook leaves, an edition whose
// authors are none of the textbook's shown authors and whose title shares no word with it gives its ISBNs to the kept
// work with its title and author. Editions one record holds under the same author are one book, so its
// translation goes along ("L'usage de la photo"), and so do the BnF's ISBNs for the same title and author.
// An edition with no book of its own stays without one, as before.
func releaseISBNs(d *candData, gone, final []*gRec) (int, []string) {
	type box struct {
		m int32
		a uint32
	}
	type stray struct {
		g    *gRec
		eds  []*edRec
		a    uint32
		dest map[*gRec]bool
	}
	var strays []*stray
	want := map[uint32]bool{} // first authors of the stray editions
	for _, g := range gone {
		if g.bnfOnly {
			continue
		}
		var recs []int32
		var walk func(x *gRec)
		walk = func(x *gRec) {
			recs = append(recs, x.members...)
			for _, y := range x.mergedIn {
				walk(y)
			}
		}
		walk(g)
		ids, names := map[uint32]bool{}, map[string]bool{}
		know := func(as []uint32) {
			for _, a := range as {
				ids[a] = true
				if s := surnameOf(d, a); s != "" {
					names[s] = true
				}
			}
		}
		// the shown authors, not all the record lists: the misfiled editions put their authors there
		// (Harrison's record names 25 people, Annie Ernaux among them)
		know(g.authors)
		know(g.listed)
		titles := []string{g.title, g.sub, g.dTitle, g.dSub, g.titleEN, g.titleFR}
		for _, m := range recs {
			titles = append(titles, d.ws[m].title)
		}
		if len(ids) == 0 {
			continue
		}
		tw := titleWords(titles...)
		boxes := map[box]*stray{}
		for _, m := range recs {
			for _, e := range d.ws[m].eds {
				if len(e.isbns) == 0 || len(e.authors) == 0 {
					continue
				}
				other := true
				for _, a := range e.authors {
					other = other && !ids[a] && !names[surnameOf(d, a)]
				}
				for x := range titleWords(e.title, e.sub) {
					other = other && !tw[x]
				}
				if !other {
					continue
				}
				k := box{m, e.authors[0]}
				if boxes[k] == nil {
					boxes[k] = &stray{g: g, a: k.a, dest: map[*gRec]bool{}}
					strays = append(strays, boxes[k])
					want[k.a] = true
				}
				boxes[k].eds = append(boxes[k].eds, e)
			}
		}
	}
	if len(strays) == 0 {
		return 0, nil
	}
	own := map[string]*gRec{} // author | title key -> best-ranked kept work
	held := map[int64]bool{}
	for _, g := range final {
		for _, r := range g.isbns {
			held[r.isbn] = true
		}
		for _, a := range g.authors {
			if g.bnfOnly || !want[a] {
				continue
			}
			for _, t := range []string{g.dTitle, g.title, g.titleEN, g.titleFR} {
				if k := fmt.Sprint(a, "|", fullKey(t)); fullKey(t) != "" && own[k] == nil {
					own[k] = g
				}
			}
		}
	}
	n := 0
	var ex []string
	for _, s := range strays {
		of := func(e *edRec) *gRec { return own[fmt.Sprint(s.a, "|", fullKey(joinPrefix(e.prefix, e.title)))] }
		langs := 0 // languages of the editions that carry the book's title
		var to *gRec
		for _, e := range s.eds {
			if g := of(e); g != nil {
				s.dest[g] = true
				to = g
				langs |= int(e.lang) & 3
			}
		}
		if len(s.dest) != 1 {
			continue
		}
		give := func(r *isbnRow) {
			if held[r.isbn] {
				return
			}
			held[r.isbn] = true
			to.isbnSet[r.isbn] = r
			to.isbns = append(to.isbns, r)
			to.langs |= r.lang
			n++
			ex = append(ex, fmt.Sprintf("%d: #%d %q -> %q", r.isbn, s.g.pos, s.g.dTitle, to.dTitle))
		}
		moved := map[string]bool{}
		for _, e := range s.eds {
			l := int(e.lang) & 3
			if of(e) == nil && (l == 0 || l&langs != 0) {
				continue // neither the book's title nor a translation of it
			}
			moved[fullKey(e.title)] = true
			cv := e.cover
			if d.tiny[cv] {
				cv = 0
			}
			for _, x := range e.isbns {
				give(&isbnRow{isbn: x, ed: e.id, pages: int(e.pages), lang: l, year: int(e.year), cover: cv, logs: e.logs})
			}
		}
		for _, e := range s.g.bnfAdded {
			if moved[fullKey(e.title)] && strings.Contains(" "+dedupe.Fold(e.author)+" ", " "+surnameOf(d, s.a)+" ") {
				for _, x := range e.isbns {
					give(&isbnRow{isbn: x, pages: e.pages, lang: 2, year: e.year})
				}
			}
		}
	}
	return n, ex
}
