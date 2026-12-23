package build

// Round 5, rule copies_title: when a book that names a famous book in its title is dropped as a copy
// of it (copycatPass, aboutBook). It won the blind test sets-2.

import (
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
)

// aidMakerRe: names under which study aids are written.
var aidMakerRe = regexp.MustCompile(`\b(harold bloom|bookcaps|trivia on books|cram101|sparknotes|cliffs?notes|cliffs? notes|coles|monarch|york notes|supersummary|bookrags|gradesaver|instaread|shmoop|novel units|litplans?|lepetitlitteraire|readings on)\b`)

// aidTitleRe: the same in the title ("Anne Frank's Diary (Monarch notes)", "A Guide for Using ... in the Classroom").
var aidTitleRe = regexp.MustCompile(`\b(bookcaps|trivia on books|cram101|sparknotes|cliffs?notes|(cliffs?|coles|monarch|york|brodies?|brodie s|letts) notes|guide for using|in the classroom|puzzle pack|litplan|novel units?|study guide|unofficial guide)\b`)

// aidMaker: the record comes from a maker of study aids.
func aidMaker(d *candData, w *gRec) bool {
	n := w.bnfAuthor
	for _, a := range w.authors {
		n += " | " + d.dispName(a)
	}
	t := dedupe.Fold(w.dTitle + " " + w.dSub)
	return aidMakerRe.MatchString(dedupe.Fold(n)) || aidTitleRe.MatchString(t) || guideSeriesRe.MatchString(t)
}

// copyStays (copies_title): the title of the famous book r was found in the words [a, a+n) of w's
// title and subtitle. w stays all the same unless a maker of study aids wrote it, or the whole famous
// title stands in w's own title (not in the subtitle) and names that book: a one-word title, or the
// title of a non-fiction book, needs its author beside it, and a one-word title also a criticism genre
// or none. So "Campbell Biology in Focus" and "High Tide in Tucson: Essays from Now or Never" stay.
func copyStays(d *candData, r, w *gRec, a, n int, poss, hasName, crit, noOwn bool) bool {
	if aidMaker(d, w) {
		return false
	}
	if a+n > len(strings.Fields(dedupe.Fold(w.dTitle))) {
		return true
	}
	if n == 1 && !(poss && (crit || noOwn)) {
		return true
	}
	return r.fiction != "fiction" && !hasName
}
