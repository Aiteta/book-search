package build

// Fix round 2 (2026-12-20): rules added after the second round-4 review, each behind a switch in
// -rules (on by default). See builder/REPORT.md, "Fix round 2". Most fix-round-2 changes are edits
// of the fix-round-1 rules in fix1.go (genre_order, audience_majority, copycat, same_book) and of
// rules/firstyear (LoneGuard).
//
//   empty_record  M9  an Open Library work with no year, no cover and no page count (a stray record:
//                     "Farenheit 451" by Borges & Lorenzini above Bradbury for "farenheit 451")
//   genre_fix     M7/M9  a novel takes its edition subjects' genres when its own subjects do not
//                     read as fiction; a graphic-novel genre does not lead a book most of whose
//                     editions are not graphic (The Alchemist)

import (
	"fmt"
	"math"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
)

// emptyRecords drops Open Library works with no year, no cover and no pages.
func emptyRecords(c *Config, all []*gRec) (int, []string) {
	n := 0
	var ex []string
	for i, g := range all {
		if g.drop != "" || g.bnfOnly || g.year != 0 || g.cover != 0 || g.pagesN != 0 {
			continue
		}
		g.drop, g.dropReason, g.dropStage, g.dropPos = "empty_record", "no year, cover or pages", "M9", i+1
		n++
		if len(ex) < 20 && i < c.RefCut {
			ex = append(ex, fmt.Sprintf("#%d OL%dW %q", i+1, g.ol, g.dTitle))
		}
	}
	return n, ex
}

var graphicGenres = map[string]bool{"Graphic Novels": true, "Manga": true, "Superhero Comics": true, "Bande dessinée": true}

// graphicEd: the edition is a comic (its subjects, title or format say so).
func graphicEd(e *edRec) bool {
	t := " " + dedupe.Fold(e.title+" "+e.sub+" "+e.fmtRaw) + " "
	if strings.Contains(t, " graphic novel") || strings.Contains(t, " bande dessinee") || strings.Contains(t, " comic") || strings.Contains(t, " manga ") {
		return true
	}
	for _, s := range e.subj {
		f := " " + dedupe.Fold(s) + " "
		if strings.Contains(f, " graphic novel") || strings.Contains(f, " comic") || strings.Contains(f, " bandes dessinees") ||
			strings.Contains(f, " bande dessinee") || strings.Contains(f, " manga ") {
			return true
		}
	}
	return false
}

// clearGraphicForm (round 5, rule "graphic_form"): a non-fiction book is not a comic because one or
// two subjects of its work record name its comic adaptation: Sapiens has 53 subjects, two of them
// "Comics & graphic novels, adaptations" and "Comic books, strips", no other subject names a form,
// so its form was "graphic" and the same-book rules (which never join a comic to a book) kept its
// other records apart. The mark goes when the work has no comics genre, at least 10 editions, and
// fewer than one edition in 20 is a comic. Fiction is left alone: a manga whose editions do not say
// so ("Fairy Tail - 100 Years Quest") looks the same as a novel. So is a series record, whose editions
// mostly have a subtitle of their own ("Careers in Focus: Nursing"): the mark is wrong there too, but
// without it the record took in 18 records of the series (trial int1).
//
// exact (rule "comic_subject"): a work with the subject "Graphic novels", nothing more, is one and keeps
// the mark (Doeden's comic biography of Thomas Jefferson).
func clearGraphicForm(d *candData, all []*gRec, exact bool) (int, []string) {
	n := 0
	var ex []string
	for i, g := range all {
		if g.drop != "" || g.bnfOnly || g.form != "graphic" || g.fiction != "nonfiction" {
			continue
		}
		comics := false
		for _, x := range g.genres {
			comics = comics || graphicGenres[x] || x == "Graphic Memoir"
		}
		if comics || exact && saysGraphicNovel(d, g) {
			continue
		}
		eds, comic := 0, 0
		subs := map[string]bool{}
		for _, m := range g.members {
			for _, e := range d.ws[m].eds {
				eds++
				if s := dedupe.Fold(e.sub); s != "" {
					subs[s] = true
				}
				if graphicEd(e) {
					comic++
				}
			}
		}
		if eds < 10 || 20*comic >= eds || 2*len(subs) >= eds {
			continue
		}
		g.form = ""
		n++
		if len(ex) < 60 {
			ex = append(ex, fmt.Sprintf("#%d OL%dW %q (%d of %d editions are comics)", i+1, g.ol, g.dTitle, comic, eds))
		}
	}
	return n, ex
}

// demoteGraphic: when a graphic genre leads a work that is not a comic (form other than graphic,
// at least 5 editions with subjects, under 20% of them comics: The Alchemist's graphic adaptation),
// that genre moves below the work's lowest genre.
func demoteGraphic(d *candData, all []*gRec) int {
	n := 0
	for _, g := range all {
		if g.drop != "" || g.bnfOnly || g.form == "graphic" || len(g.genres) < 2 || len(g.gscores) != len(g.genres) {
			continue
		}
		top, low := 0, math.Inf(1)
		for j := range g.genres {
			if g.gscores[j] > g.gscores[top] {
				top = j
			}
			low = math.Min(low, g.gscores[j])
		}
		if !graphicGenres[g.genres[top]] {
			continue
		}
		withSubj, comic := 0, 0
		for _, m := range g.members {
			for _, e := range d.ws[m].eds {
				gr := graphicEd(e)
				if len(e.subj) > 0 || gr {
					withSubj++
					if gr {
						comic++
					}
				}
			}
		}
		if withSubj < 5 || 5*comic >= withSubj {
			continue
		}
		g.gscores[top] = math.Max(low-0.1, low/2)
		n++
	}
	return n
}
