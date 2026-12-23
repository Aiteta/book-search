package build

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/genre"
)

// Round 5: which "novels" keep or get a Short Story Collections, Poetry or Plays tag (genreFix3 drops them all today)?
// Rules behind switches; only stories_wide_fixed is on by default (it won the second blind test):
//    form_tags_back      nothing is dropped any more
//    stories_back        Short Story Collections is never dropped; Poetry and Plays still are
//    form_tags_backed    as stories_back, and Poetry or Plays stays when at least 10% of the editions that have
//                        subjects carry a poetry or drama subject
//    stories_wide        as form_tags_backed, and a fiction book without the tag gets it when its title says it is a
//                        story collection, or when it has a "short stories" heading and so do a quarter of its editions
//                        (a tenth when it has two such headings)
//    stories_wide_fixed  as stories_wide, but it gives no Short Story Collections to a book whose headings say it is a
//                        picture book, no Poetry to a book with the genre Picture Books, and no Plays at all. A tag that
//                        a book has without this rule stays
// (The first test also had three rules for genres borrowed from the author's other books; they did not win and are gone.)

// oneOf: rules of which at most one may be on.
var oneOf = [][]string{
	{"form_tags_back", "stories_back", "form_tags_backed", "stories_wide", wideFixed},
	textbookRules,
	{"drops_narrow", "drops_guarded"}, // rules/groups/refine.go
	{"lang_a", "lang_b"},              // owner.go
	{"study_a", "study_b"},
}

// textbookRules: textbook_wide and textbook_guarded stand in place of textbook_two.
var textbookRules = []string{"textbook_two", "textbook_wide", "textbook_guarded"}

const wideFixed = "stories_wide_fixed"

func checkOneOf(on map[string]bool) error {
	for _, set := range oneOf {
		var got []string
		for _, r := range set {
			if on[r] {
				got = append(got, r)
			}
		}
		if len(got) > 1 {
			return fmt.Errorf("rules %s exclude each other", strings.Join(got, " and "))
		}
	}
	return nil
}

func pickRule(c *Config, set []string) string {
	for _, r := range set {
		if c.on(r) {
			return r
		}
	}
	return ""
}

const storyTag = "Short Story Collections"

// formEditions counts the group's editions that have subjects, and those with a subject of the given form.
func formEditions(M *genre.Model, d *candData, g *gRec, form string) (with, all int) {
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if len(e.subj) == 0 {
				continue
			}
			all++
			if M.FormVotes(e.subj)[form] > 0 {
				with++
			}
		}
	}
	return with, all
}

// keepFormTag says whether a "novel" keeps the tag x under the switched-on rule ("" = today's rule: never).
func keepFormTag(rule string, M *genre.Model, d *candData, g *gRec, x string) bool {
	switch {
	case rule == "form_tags_back":
		return true
	case rule == "":
		return false
	case rule == wideFixed && (x == "Plays" || x == storyTag && saysPictureBook(d, g) || x != storyTag && hasGenre(g, "Picture Books")):
		return false
	case x == storyTag:
		return true
	case rule == "stories_back":
		return false
	}
	form := "poetry"
	if x == "Plays" {
		form = "drama"
	}
	with, all := formEditions(M, d, g, form)
	return with > 0 && 10*with >= all
}

var (
	// a title or subtitle that names a story collection: "... and Other Stories", "Collected Stories",
	// "Tales of ... a collection of stories", "Stories", "... et autres nouvelles"
	storyTitleRe = regexp.MustCompile(`(?i)\b(?:and|&) (?:\w+ )?other (?:\w+ ){0,3}(?:stories|tales)\b` +
		`|\b(?:short|collected|complete|selected|best|new|ghost|horror|\d+) (?:\w+ )?stories\b` +
		`|\bstories (?:of|by|from)\b|^\W*stories\W*$|: stories\b` +
		`|\b(?:collection|anthology) of (?:\w+ )?(?:stories|tales)\b` +
		`|\bet autres (?:nouvelles|contes|récits)\b|^\W*nouvelles\b`)
	// a subject heading that says "short stories". The French library heading "Romans, nouvelles, etc." means just
	// "fiction" and does not count; headings about short stories (criticism, writing) do not either
	storyHeadRe  = regexp.MustCompile(`(?i)short stor(?:y|ies)|^nouvelles\b`)
	storyAboutRe = regexp.MustCompile(`(?i)critic|history|authorship|techni|writing|study|bibliog|translat|film|index`)
)

// storyHeadings counts the different headings that say "short stories".
func storyHeadings(subjects []string) int {
	seen := map[string]bool{}
	for _, s := range subjects {
		if s = genre.Norm(s); storyHeadRe.MatchString(s) && !storyAboutRe.MatchString(s) {
			seen[s] = true
		}
	}
	return len(seen)
}

// storyEvidence: the title or 30% of the English and French edition titles name a story collection ("title"), or the
// book's own subjects have a "short stories" heading and so have 25% of its editions with subjects; 10% is enough when the
// book has two such headings (The Adventures of Sherlock Holmes: 28 of 235 editions) ("subjects").
func storyEvidence(d *candData, g *gRec) string {
	says := func(title, sub string) bool { return storyTitleRe.MatchString(title) || storyTitleRe.MatchString(sub) }
	if says(g.dTitle, g.dSub) {
		return "title"
	}
	titles, named, subj, headed := 0, 0, 0, 0
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.lang&3 != 0 && e.title != "" {
				titles++
				if says(e.title, e.sub) {
					named++
				}
			}
			if len(e.subj) > 0 {
				subj++
				if storyHeadings(e.subj) > 0 {
					headed++
				}
			}
		}
	}
	if named > 0 && 10*named >= 3*titles {
		return "title"
	}
	own := storyHeadings(d.ws[g.canon].subjects)
	if headed > 0 && (own >= 1 && 4*headed >= subj || own >= 2 && 10*headed >= subj) {
		return "subjects"
	}
	return ""
}

// pictureHeadRe: a subject heading that says "picture book" ("Picture books for children", "Livres d'images").
var pictureHeadRe = regexp.MustCompile(`(?i)\bpicture[- ]?books?\b|\blivres? d['’]images\b`)

func pictureHeading(subjects []string) bool {
	for _, s := range subjects {
		if s = genre.Norm(s); pictureHeadRe.MatchString(s) && !storyAboutRe.MatchString(s) {
			return true
		}
	}
	return false
}

// pictureEditions counts the editions that have subjects, and those with a picture-book heading.
func pictureEditions(d *candData, g *gRec) (with, all int) {
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if len(e.subj) > 0 {
				all++
				if pictureHeading(e.subj) {
					with++
				}
			}
		}
	}
	return with, all
}

// saysPictureBook: the book's own subjects say "picture book", or those of 10% of its editions with subjects do (the share
// that keepFormTag asks for too: one picture-book edition of a classic collection does not make it one).
func saysPictureBook(d *candData, g *gRec) bool {
	if g.canon >= 0 && pictureHeading(d.ws[g.canon].subjects) {
		return true
	}
	with, all := pictureEditions(d, g)
	return with > 0 && 10*with >= all
}

// addStoryTags (stories_wide, stories_wide_fixed) puts Short Story Collections, as the last genre, on fiction that shows
// story evidence; skip = books that get none.
func addStoryTags(d *candData, all []*gRec, over map[uint32][]string, skip func(*gRec) bool) map[string]int {
	why := make([]string, len(all))
	parallel(len(all), 12, func(i int) {
		g := all[i]
		if g.bnfOnly || g.canon < 0 || g.drop != "" || g.fiction != "fiction" || hasGenre(g, storyTag) || over[g.ol] != nil {
			return
		}
		if g.form == "novel" || g.form == "short-stories" || g.form == "" {
			if why[i] = storyEvidence(d, g); why[i] != "" && skip != nil && skip(g) {
				why[i] = ""
			}
		}
	})
	st := map[string]int{}
	for i, g := range all {
		if why[i] == "" {
			continue
		}
		sc := 1.0
		if len(g.genres) == 0 {
			g.genreSrc = 1
		} else if len(g.gscores) > 0 { // below the lowest, as genreOrder does with Classics
			low := g.gscores[0]
			for _, x := range g.gscores {
				low = math.Min(low, x)
			}
			sc = math.Max(low-0.1, low/2)
		}
		g.genres = append(append([]string(nil), g.genres...), storyTag)
		g.gscores = append(append([]float64(nil), g.gscores...), sc)
		st["stories tag added by "+why[i]]++
	}
	return st
}
