package build

// Round 5, topic "titles". Two switches, of which title_merge2 is on by default (it won the second blind test;
// title_keep, the third of the first test, is gone):
//
//	title_merge2 title_merge with the adaptation repair (adapt5.go).
//	title_merge  a hardly read record is merged into the popular book when the popular book's own
//	             editions prove that they are one book; and small faults of the same-title merge are
//	             repaired (a wrong comic label, a missing year, the author listed second).

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/rules/display"
)

//go:embed data/title_not.tsv
var titleNotTSV string

// titleNot: hand-made list of titles that name another book mixed into a popular record.
var titleNot = func() map[string]bool {
	m := map[string]bool{}
	for _, l := range strings.Split(titleNotTSV, "\n") {
		if f := strings.Split(l, "\t"); len(f) == 3 && !strings.HasPrefix(l, "#") {
			m[f[0]+"|"+fullKey(f[1])] = true
		}
	}
	return m
}()

// thin: the record is read by at most a tenth as many people as the book.
func thin(o, g *gRec) bool { return 10*o.readersMax <= g.readersMax && g.readersMax > 0 }

// titleUse: how the works of each author use a title.
type titleUse struct {
	holders map[akT]int        // works that carry it (titleHolders)
	works   map[string][]*gRec // author -> the works
}

func newTitleUse(d *candData, final []*gRec) *titleUse {
	u := &titleUse{titleHolders(d, final), map[string][]*gRec{}}
	for _, g := range final {
		if a := authorKey(d, g); a != "" && g.drop == "" {
			u.works[a] = append(u.works[a], g)
		}
	}
	return u
}

// other: how many other well-read works of the author (more than a tenth of the book's readers) have
// t in their own title: t is a book of its own or a series name ("Judy Moody Saves the World!",
// "Artemis Fowl: The Arctic Incident", "Aristotle's Metaphysics"). A longer form of the book's own title
// says nothing ("On the Duty of Civil Disobedience"). A title on the hand-made list counts too.
func (u *titleUse) other(d *candData, g *gRec, t string) int {
	k, n := fullKey(t), 0
	if titleNot[olKey(g)+"|"+k] {
		return 1
	}
	if hasWords(k, fullKey(g.dTitle)) {
		return 0
	}
	for _, h := range u.works[authorKey(d, g)] {
		if x := fullKey(h.dTitle); h != g && h.drop == "" && h.readersMax > 0 && !thin(h, g) && hasWords(x, k) {
			n++
		}
	}
	return n
}

// authorName: the title is the name of the book's author, or a part of it, in any language we know
// ("Virgil" on The Georgics): a book about the author, or a volume of collected works.
func authorName(d *candData, g *gRec, t string) bool {
	k := fullKey(t)
	for _, a := range g.authors[:min(3, len(g.authors))] {
		ar := d.authors[a]
		if ar == nil {
			continue
		}
		for _, n := range append([]string{ar.disp, ar.name, ar.nameFR, ar.wdEn, ar.wdFr, ar.wdMul}, ar.wdNames...) {
			if hasWords(fullKey(display.StripParens(n)), k) {
				return true
			}
		}
	}
	return false
}

// seriesLike: most of the book's editions with this title also carry its own title ("Mistborn: The
// Final Empire"), so the title is the name of a series, not another name of the book. A title that
// holds the book's title, or is held by it, says nothing here ("On the Duty of Civil Disobedience").
func seriesLike(ev titleEv, t, own string) bool {
	k, o := fullKey(t), fullKey(own)
	return ev.n() > 0 && 2*ev.naming >= ev.n() && !hasWords(k, o) && !hasWords(o, k)
}

// collectionRe: a title that names a collection by its form ("The plays of Oscar Wilde").
var collectionRe = regexp.MustCompile(`\b(works|plays|poems|stories|tales|speeches|letters|essays|writings|orations|poetical|poetry|collected|selected|complete|anthology|oeuvres|poesies|nouvelles|contes|theatre)\b`)

func collection(titles ...string) bool {
	for _, t := range titles {
		if collectionRe.MatchString(dedupe.Fold(t)) {
			return true
		}
	}
	return false
}

// topTitle: no title is commoner among the book's English (or French) editions.
func (e titleEv) topTitle() bool {
	return e.t[0] > 0 && e.t[0] >= e.top[0] || e.t[1] > 0 && e.t[1] >= e.top[1]
}

// mixed: fewer than a quarter of the book's English and French editions carry the title it is shown
// under, and this title is neither the usual one nor on a quarter of the English or French editions:
// the record is a mixture of several books ("Die Walkure", which also holds editions of Siegfried and
// Das Rheingold). A book shown under its German title passes ("The Sorrows of Young Werther").
func (e titleEv) mixed() bool {
	quarter := e.t[0] > 0 && 4*e.t[0] >= e.all[0] || e.t[1] > 0 && 4*e.t[1] >= e.all[1]
	return 4*(e.own[0]+e.own[1]) < e.all[0]+e.all[1] && !e.topTitle() && !quarter
}

// comic: the graphic label of a record counts, unless it has 10 editions or more and fewer than one
// in five says that it is a comic (Sapiens: 1 of 63).
func comic(form string, eds, comics int) bool {
	return form == "graphic" && (eds < 10 || 5*comics >= eds)
}

func comicEds(d *candData, g *gRec) (n, comics int) {
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			n++
			if graphicEd(e) {
				comics++
			}
		}
	}
	return n, comics
}

func isComic(d *candData, g *gRec) bool {
	if g.form != "graphic" {
		return false
	}
	n, c := comicEds(d, g)
	return comic(g.form, n, c)
}

var (
	abbrevs = map[string]string{"dr": "doctor", "mr": "mister", "mrs": "missis", "st": "saint"}
	// another book of the same author, not a longer form of the title: "The Second Jungle Book"
	sequelRe = regexp.MustCompile(`\b(second|third|fourth|fifth|two|three|four|five|more|further|return|returns|new|last|sequel|\d+(st|nd|rd|th)?|ii|iii|iv|v|vi)\b`)
)

// spelling: two folded titles are spellings of one title ("Dr. Faustus" / "Doctor Faustus"), or one
// holds the other and the extra words do not name a sequel.
func spelling(a, b string) bool {
	long := func(s string) string {
		w := strings.Fields(s)
		for i, x := range w {
			if y := abbrevs[x]; y != "" {
				w[i] = y
			}
		}
		return strings.Join(w, " ")
	}
	a, b = numKey(long(a)), numKey(long(b))
	if len(a) < len(b) {
		a, b = b, a
	}
	if b != "" && a != b && hasWords(a, b) {
		return !sequelRe.MatchString(strings.Replace(" "+a+" ", " "+b+" ", " ", 1))
	}
	return similarTitles(a, b)
}

// respelled: one title in two spellings, neither longer than the other by a word: such a title names no
// series, however many records carry it ("The Island of Doctor Moreau").
func respelled(a, b string) bool {
	a, b = fullKey(a), fullKey(b)
	return !hasWords(a, b) && !hasWords(b, a) && spelling(a, b)
}

// oneBook (title_merge): why the thin record o, shown under the title t of g, is g ("" = no proof).
//   - "usual title": t is the commonest title of g's English editions (3 or more) or French editions,
//     and at most a third as many carry the title g is shown under ("La Psy" / Never Lie);
//   - "spelling": the two titles are spellings of one title;
//   - "old book": g is from before 1900 and 1 in 10 of its English editions, 7 or more, carry t:
//     another translator's or publisher's title ("Fathers and Children" / Fathers and Sons).
//
// Never for a series name, a collection, a title most of o's editions do not carry, or editions that
// name another original ("The Metaphysics" on Poetics).
func oneBook(ev titleEv, g, o *gRec, t string, holders int) string {
	k, own := fullKey(t), fullKey(g.dTitle)
	if !thin(o, g) || ev.otherOriginal() || holders >= 4 && !respelled(t, g.dTitle) || seriesLike(ev, t, g.dTitle) || collection(t, g.dTitle, g.dSub) || 2*ev.oT < ev.oAll {
		return ""
	}
	switch {
	case ev.t[0] >= 3 && ev.t[0] >= ev.top[0] && 3*ev.own[0] <= ev.t[0],
		ev.t[1] >= 1 && ev.t[1] >= ev.top[1] && 3*ev.own[1] <= ev.t[1]:
		return "usual title"
	case spelling(k, own):
		return "spelling"
	case g.year != 0 && g.year < 1900 && ev.t[0] >= 7 && 10*ev.t[0] >= ev.all[0] && !ev.mixed():
		return "old book"
	}
	return ""
}

// writers: the folded author names of a record (at most three), without initials.
func writers(d *candData, g *gRec) []string {
	names := []string{g.bnfAuthor}
	if !g.bnfOnly {
		names = names[:0]
		for _, a := range g.authors[:min(3, len(g.authors))] {
			names = append(names, d.dispName(a))
		}
	}
	var out []string
	for _, n := range names {
		var w []string
		for _, x := range display.Toks(display.StripParens(n)) {
			if len(x) > 1 {
				w = append(w, x)
			}
		}
		if len(w) > 0 {
			out = append(out, strings.Join(w, " "))
		}
	}
	return out
}

func lastWord(s string) string { return s[strings.LastIndex(s, " ")+1:] }

// sameWriter: one name, or the record has only the surname ("Hugo").
func sameWriter(book, record string) bool {
	return book == record || !strings.Contains(record, " ") && lastWord(book) == record
}

// sameTitleRepair (title_merge): a thin record with the same whole title and no subtitle of its own is
// the book, whatever language its editions are tagged with, when the book's first author is among
// its first three authors, or is given by surname only. A comic label that almost no edition
// supports is ignored. Kept apart: another volume, an older record, a play or comic by somebody
// else, a title that is the author's own name, and a later record of a modern series, or one with
// more than 3 editions and a new author.
func sameTitleRepair(c *Config, d *candData, final []*gRec, holders map[akT]int) (map[string]int, []string) {
	st := map[string]int{}
	var ex []string
	first := map[akT][]int{} // surname of the first author + title without spaces -> records, best first
	for j, w := range final {
		ws := writers(d, w)
		k := fullKey(w.dTitle)
		if w.drop != "" || len(ws) == 0 || len(k) < 4 || dedupe.IsGeneric(k) || display.IsGeneric(k) || display.HasMarker(w.dTitle) {
			continue
		}
		key := strings.ReplaceAll(k, " ", "")
		merged := false
		for at, name := range ws {
			for _, i := range first[akT{lastWord(name), key}] {
				r := final[i]
				rs := writers(d, r)
				if r.drop != "" || !sameWriter(rs[0], name) {
					continue
				}
				if why := sameTitleApart(d, r, w, rs, ws, at, holders[akT{authorKey(d, r), fullKey(r.dTitle)}]); why != "" {
					st["kept apart: "+why]++
					continue
				}
				if staysAdapted(c, d, r, w) {
					st["kept apart: its editions say it is an adaptation"]++
					continue
				}
				mergeInto(d, r, w, false)
				w.mergedTo = r
				w.dropReason = "same book as #" + fmt.Sprint(i+1) + " (same title)"
				st["merged: same title"]++
				if len(ex) < 40 {
					ex = append(ex, fmt.Sprintf("#%d %q (%d, %d eds) -> #%d %q (%d)", j+1, w.dTitle, w.year, w.edCount, i+1, r.dTitle, r.year))
				}
				merged = true
				break
			}
			if merged {
				break
			}
		}
		if !merged {
			a := akT{lastWord(ws[0]), key}
			first[a] = append(first[a], j)
		}
	}
	return st, ex
}

// sameTitleApart: why the record w is not merged into the book r with the same title ("" = it is).
func sameTitleApart(d *candData, r, w *gRec, rs, ws []string, at, holders int) string {
	if !thin(w, r) {
		return "not thin"
	}
	if strings.TrimSpace(w.dSub) != "" && !editionNote(w.dTitle, w.dSub, w.dTitle) {
		return "has a subtitle"
	}
	if ownVolTag(r) != ownVolTag(w) {
		return "volume differs"
	}
	if authorName(d, r, r.dTitle) {
		return "the title is the author's name"
	}
	if isComic(d, r) || isComic(d, w) {
		return "comic"
	}
	if at > 0 && w.form != r.form && (w.form == "drama" || w.form == "graphic") {
		return "an adaptation by somebody else"
	}
	if w.year > 0 && r.year > 0 && w.year < r.year-1 {
		return "older than the book"
	}
	if r.year >= 1950 && w.year > r.year+1 {
		// 4 or more works named so are a series; 2 or 3 may be adaptations (the graphic volumes of
		// Sapiens), so a tiny record is still the book
		if holders >= 4 || holders >= 2 && w.edCount > 3 {
			return "a later record of a series"
		}
		if w.edCount > 3 {
			for _, n := range ws {
				known := false
				for _, m := range rs {
					known = known || lastWord(m) == lastWord(n)
				}
				if !known {
					return "a later record with a new author"
				}
			}
		}
	}
	return ""
}

// titleMerge5 (title_merge, M11 after transTitleMerge): the same-title repair, then every
// alternative or translated title of a book that is the display title of thin records by the same
// first author: with proof (oneBook) the records merge into the book.
func titleMerge5(c *Config, d *candData, final []*gRec) ([]*gRec, map[string]int, []string) {
	use := newTitleUse(d, final)
	st, ex := sameTitleRepair(c, d, final, use.holders)
	owners := map[akT][]int{}
	for i, g := range final {
		if a, k := authorKey(d, g), fullKey(g.dTitle); a != "" && k != "" && g.drop == "" {
			owners[akT{a, k}] = append(owners[akT{a, k}], i)
		}
	}
	marked := func(g *gRec) bool {
		return display.HasMarker(g.dTitle) || isComic(d, g) || isListTitle(g.dTitle) || display.VolTag(g.dTitle, g.dSub) != ""
	}
	for i, g := range final {
		a := authorKey(d, g)
		if a == "" || g.drop != "" || g.bnfOnly || g.readersMax == 0 || marked(g) {
			continue
		}
		titles := []string{g.titleEN, g.titleFR}
		for _, x := range g.alts {
			titles = append(titles, x.Title)
		}
		done := map[string]bool{fullKey(g.dTitle): true}
		for _, t := range titles {
			k := fullKey(t)
			if len(k) < 4 && t != g.titleEN && t != g.titleFR || k == "" || done[k] || authorName(d, g, t) || dedupe.IsGeneric(k) || display.IsGeneric(k) {
				continue
			}
			done[k] = true
			for _, j := range owners[akT{a, k}] {
				o := final[j]
				if j <= i || o.drop != "" || marked(o) || !thin(o, g) || !subsCompatible(o.dSub, g.dSub) ||
					o.year > 0 && g.year > 0 && o.year < g.year-1 {
					continue
				}
				why := ""
				if use.other(d, g, t) == 0 {
					why = oneBook(evidence(d, g, o, t), g, o, t, use.holders[akT{a, k}])
				}
				if why == "" {
					st["kept apart: no proof"]++
					continue
				}
				if staysAdapted(c, d, g, o) {
					st["kept apart: its editions say it is an adaptation"]++
					continue
				}
				translation := k == fullKey(g.titleEN) || k == fullKey(g.titleFR)
				mergeInto(d, g, o, translation)
				o.mergedTo = g
				o.dropReason = "same book as #" + fmt.Sprint(i+1) + " (" + why + ")"
				st["merged: "+why]++
				if len(ex) < 80 {
					ex = append(ex, fmt.Sprintf("#%d %q (%d, %d eds) -> #%d %q (%d): %s", j+1, o.dTitle, o.year, o.edCount, i+1, g.dTitle, g.year, why))
				}
			}
		}
	}
	kept := final[:0]
	for _, g := range final {
		if g.drop == "" {
			kept = append(kept, g)
		}
	}
	return kept, st, ex
}
