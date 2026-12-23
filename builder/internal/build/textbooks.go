package build

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/rules/display"
	"github.com/Aiteta/book-search/builder/internal/rules/groups"
)

// Round 5: when a textbook leaves. The rule textbook_two marks a work in M7, but the work goes only
// after M11. Dropped at once, a famous textbook left behind what only its presence keeps out: study
// aids for it ("Study guide for Fundamentals of nursing") are found by its title (copycat), bundles
// with it ("Bundle: Calculus") by its parts (omnibus), and its other records by its title (same
// book). 522 such records came back in the trial of the rule alone. While it is there it also holds
// its ISBNs, so they do not land on another record.

// takeTextbooks removes the marked works from final, with everything that was merged into them.
func takeTextbooks(c *Config, final []*gRec) (kept, gone []*gRec, st map[string]int) {
	st = map[string]int{}
	for i, g := range final {
		if g.textbook == "" {
			kept = append(kept, g)
			continue
		}
		g.drop, g.dropReason, g.dropStage, g.dropPos = "textbook", g.textbook, "M7", g.pos
		st["dropped"]++
		st["records merged into them"] += len(g.aliasKeys)
		if i < c.RefCut {
			st["dropped (position <= N_ref)"]++
		}
		gone = append(gone, g)
	}
	return kept, gone, st
}

// ---------- what a textbook leaves behind (textbook_rest) ----------

// courseProduct: the title names what a publisher sells to a class: a bundle, an access card, a
// loose-leaf copy. bookName is applied to the folded title.
var courseProduct = regexp.MustCompile(` (?:access (?:card|code|kit|pack)s?|loose ?leaf (?:version|edition|for)|binder ready|student value edition|books a la carte|with pearson etext|pearson etext for|mylab [a-z ]+ for|webassign|cengagenow|coursemate|mindtap|infotrac|print upgrade|achieve for|connect plus|unbound for) `)
var bundleStart = regexp.MustCompile(`^ bundle `)

const editionWord = `(?:\d+(?:st|nd|rd|th|e)?|first|second|third|fourth|fifth|sixth|seventh|eighth|ninth|tenth|eleventh|twelfth|new|revised|global|international|student|instructor s|annotated|annotated instructor s|teacher s|brief|custom|value|canadian|us|asian|indian|metric|si|rental|media|media enhanced|enhanced|updated|update|high school|ap|binder ready|loose ?leaf|cengage international)`

var restCuts = []*regexp.Regexp{
	regexp.MustCompile(`^ (?:bundle|custom) `),
	regexp.MustCompile(`^ loose ?leaf (?:version |edition )?(?:for |of )?`),
	regexp.MustCompile(`^ (?:\d{4} )?(?:new |modified |revel|achieve|connect|my ?[a-z]*lab|mastering|student access|access card|pearson etext|companion website|launchpad|sapling)[a-z0-9 ]*? (?:for|to accompany) `),
	regexp.MustCompile(` (?:with|plus|and|w) (?:[a-z0-9]+ ){0,6}(?:access|code|card|my ?[a-z]*lab|mastering[a-z]*|connect|etext|e ?book|cd(?: rom)?|dvd|infotrac|webassign|cengagenow|coursemate|mindtap|achieve|launchpad|olc|powerweb|online|registration) .*$`),
	regexp.MustCompile(` (?:loose ?leaf(?: version| edition)?|binder ready(?: version)?|books a la carte(?: edition)?|student value edition|unbound|print upgrade|subscription|access (?:card|code)|package|paperback|hardcover|rental edition) (?:.*)$`),
	regexp.MustCompile(` (?:` + editionWord + ` )*(?:edition|ed) (?:.*)$`),
	regexp.MustCompile(` (?:volume|vol|book|part) (?:\d+|[ivx]+|one|two|three|[a-c]) $`),
}

// restKey: the title without what makes it a product or an edition of a book.
func restKey(t string) string {
	s := " " + strings.Join(strings.Fields(dedupe.Fold(t)), " ") + " "
	for _, re := range restCuts {
		if x := re.ReplaceAllString(s, " "); len(strings.TrimSpace(x)) >= 4 {
			s = " " + strings.TrimSpace(x) + " "
		}
	}
	return fullKey(s)
}

// restTextbooks removes what is left of the textbooks in gone: the course products of textbook
// publishers, and the small records with the title and an author of a textbook that left ("Principles of
// Economics, 7th edition, Loose-leaf"). A record above the textbook in the ranking stays: a school edition
// does not take a well-known book away. Fiction and the books listed as no textbooks stay too.
func restTextbooks(c *Config, d *candData, gone, final []*gRec) (kept, rest []*gRec, st map[string]int, ex []string) {
	st = map[string]int{}
	type book struct {
		g     *gRec
		ids   map[uint32]bool
		names map[string]string
	}
	who := func(g *gRec) (map[uint32]bool, map[string]string) {
		ids, names := map[uint32]bool{}, map[string]string{} // surname -> initials of the first names, "?" unknown
		for _, l := range [][]uint32{g.authors, g.listed} {
			for _, a := range l {
				ids[a] = true
				if s := surnameOf(d, a); s != "" {
					names[s] += initialOf(d.dispName(a), s)
				}
			}
		}
		last, first, _ := strings.Cut(g.bnfAuthor, ",")
		if t := strings.Fields(dedupe.Fold(last)); len(t) > 0 {
			names[t[len(t)-1]] += initialOf(first+" "+last, t[len(t)-1])
		}
		return ids, names
	}
	titles := func(g *gRec) []string { return []string{g.dTitle, g.title, g.titleEN, g.titleFR} }
	books := map[string][]*book{}
	mains := map[string][]*book{} // series of a school publisher: "Prentice Hall Literature -- Platinum"
	for _, g := range gone {
		b := &book{g: g}
		b.ids, b.names = who(g)
		seen := map[string]bool{}
		for _, t := range titles(g) {
			if k := restKey(t); len(k) >= 4 && !seen[k] {
				seen[k] = true
				books[k] = append(books[k], b)
			}
		}
		if m := seriesMain(g.title); m != "" && len(seen) > 0 {
			mains[m] = append(mains[m], b)
		}
	}
	for i, g := range final {
		why := ""
		if g.fiction != "fiction" && !g.listedNotTextbook(d) && g.form != "graphic" {
			ids, names := map[uint32]bool(nil), map[string]string(nil)
			product, pubs := isCourseProduct(d, g), textbookPubs(d, g)
			var near []*book
			for _, t := range titles(g) {
				near = append(near, books[restKey(t)]...)
			}
			if m := seriesMain(g.title); m != "" && len(mains[m]) > 0 && pubs {
				near = append(near, mains[m]...)
			}
			for _, b := range near {
				if why != "" || !product && b.g.pos > g.pos {
					continue
				}
				if ids == nil {
					ids, names = who(g)
				}
				id, name := false, false
				for a := range ids {
					id = id || b.ids[a]
				}
				for a, x := range names {
					// another first name: only a book made mostly by textbook publishers is taken for the textbook
					name = name || sameInitial(x, b.names[a]) || b.names[a] != "" && x != "" && mostlyTextbookPubs(d, g)
				}
				// without a publisher of textbooks the same author and three words of title are asked for:
				// "Algebra" by another Smith, or a "Christmas Carol" retold for children, is no record of the textbook
				if (id || name) && pubs || id && len(strings.Fields(restKey(g.title))) >= 3 {
					why = fmt.Sprintf("a record of the textbook #%d %q", b.g.pos, b.g.dTitle)
				}
			}
			if why == "" && product {
				why = "course product"
			}
		}
		if why == "" {
			kept = append(kept, g)
			continue
		}
		g.textbook = "rest:" + why
		g.drop, g.dropReason, g.dropStage, g.dropPos = "textbook", g.textbook, "M11", g.pos
		if why == "course product" {
			st["course products"]++
		} else {
			st["records of a textbook"]++
		}
		if i < c.RefCut {
			st["position <= N_ref"]++
		}
		if len(ex) < 60 {
			ex = append(ex, fmt.Sprintf("#%d %q: %s", g.pos, g.dTitle, why))
		}
		rest = append(rest, g)
	}
	return kept, rest, st, ex
}

// initialOf: the first letter of the first name in "Nora Roberts", "?" for a surname alone.
func initialOf(name, surname string) string {
	if t := display.Toks(display.StripParens(name)); len(t) > 1 && t[0] != surname {
		return string([]rune(t[0])[:1])
	}
	return "?"
}

// sameInitial: two lists of initials for one surname can mean one person. Russell Roberts wrote the
// textbook "The Choice", Nora Roberts the novel of that name.
func sameInitial(a, b string) bool {
	return a != "" && b != "" && (strings.ContainsAny(a, b) || strings.Contains(a+b, "?"))
}

// isCourseProduct: the shown title names a course product, and a publisher of textbooks sells it.
func isCourseProduct(d *candData, g *gRec) bool {
	if g.bnfOnly {
		return false
	}
	t := " " + strings.Join(strings.Fields(dedupe.Fold(g.title+" "+g.sub)), " ") + " "
	if !courseProduct.MatchString(t) && !bundleStart.MatchString(t) {
		return false
	}
	return textbookPubs(d, g)
}

// textbookPubs: a publisher of textbooks has an edition of the work.
func textbookPubs(d *candData, g *gRec) bool {
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if groups.TextbookPub(e.pub) {
				return true
			}
		}
	}
	return false
}

// mostlyTextbookPubs: more than half of the editions with a publisher come from one of textbooks. The novel
// "The Choice" has one audio book from Macmillan among its nine editions.
func mostlyTextbookPubs(d *candData, g *gRec) bool {
	n, all := 0, 0
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.pub == "" {
				continue
			}
			all++
			if groups.TextbookPub(e.pub) {
				n++
			}
		}
	}
	return 2*n > all
}

var seriesCut = regexp.MustCompile(`\s*(?:--|\x{2013}|\x{2014}|:)\s*`)

// seriesMain: the part of a title before a dash or a colon, when it is at least three words long.
func seriesMain(t string) string {
	l := seriesCut.FindStringIndex(t)
	if l == nil {
		return ""
	}
	if k := fullKey(t[:l[0]]); len(strings.Fields(k)) >= 3 {
		return k
	}
	return ""
}

// textbookISBNs takes an ISBN of a textbook that left away from another author's book. Open Library has
// some ISBNs on two records: the full record of the textbook's edition, and a bare one (no publisher, no
// year) under another book ("Fundamentals of queueing theory", Wiley 2013, and a Nancy Drew story). The
// full record is right. Where both records are full, or the book has an author in common, nothing changes.
func textbookISBNs(d *candData, gone, final []*gRec) (int, []string) {
	type owner struct {
		g *gRec
		e *edRec
	}
	own := map[int64]owner{}
	for _, g := range gone {
		var walk func(x *gRec)
		walk = func(x *gRec) {
			for _, m := range x.members {
				for _, e := range d.ws[m].eds {
					if e.pub == "" && e.year == 0 {
						continue
					}
					for _, i := range e.isbns {
						own[i] = owner{g, e}
					}
				}
			}
			for _, y := range x.mergedIn {
				walk(y)
			}
		}
		walk(g)
	}
	n := 0
	var ex []string
	for _, g := range final {
		var bad map[int64]bool
		for _, r := range g.isbns {
			o, ok := own[r.isbn]
			if !ok || r.ed == 0 || sharesAuthor(d, g, o.g) {
				continue
			}
			for _, m := range g.members {
				for _, e := range d.ws[m].eds {
					if e.id != r.ed || e.pub != "" || e.year != 0 {
						continue
					}
					tw := titleWords(o.g.dTitle, o.g.title)
					hit := false
					for x := range titleWords(o.e.title) {
						hit = hit || tw[x]
					}
					if hit {
						if bad == nil {
							bad = map[int64]bool{}
						}
						bad[r.isbn] = true
						ex = append(ex, fmt.Sprintf("%d: %q does not open %q any more", r.isbn, o.e.title, g.dTitle))
					}
				}
			}
		}
		if bad == nil {
			continue
		}
		var left []*isbnRow
		for _, r := range g.isbns {
			if bad[r.isbn] {
				delete(g.isbnSet, r.isbn)
				n++
			} else {
				left = append(left, r)
			}
		}
		g.isbns = left
	}
	return n, ex
}

func sharesAuthor(d *candData, a, b *gRec) bool {
	ids, names := map[uint32]bool{}, map[string]bool{}
	for _, x := range append(append([]uint32{}, b.authors...), b.listed...) {
		ids[x], names[surnameOf(d, x)] = true, true
	}
	for _, x := range append(append([]uint32{}, a.authors...), a.listed...) {
		if s := surnameOf(d, x); ids[x] || s != "" && names[s] {
			return true
		}
	}
	return false
}

// listedNotTextbook: the hand list keeps the work.
func (g *gRec) listedNotTextbook(d *candData) bool {
	return !g.bnfOnly && d.hand.isListed(d, g, d.hand.notTextbook)
}
