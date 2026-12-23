package build

// Fix round 1 (2026-12-20): rules added after the round-4 review, each behind a switch in -rules
// (all on by default). See builder/REPORT.md, "Fix round 1".
//
//   nonbook           M7   notebooks/journals, soundtracks and sheet music, poster books
//   copycat           M9   a short or critical work titled exactly like a far more read book by
//                          another author (study guides, knock-offs), or that title plus a guide word
//   french_display    M9   a French original (BnF records are not translations and came first) is
//                          shown with its French title
//   genre_order       M9   a plot genre (Mystery, Legal Thriller, Romance, ...) is not the first genre of
//                          a classic or literary novel; top-ranked fiction older than 1975 is a Classic
//   audience_majority M9   the Kids & YA tag follows the series majority, else the author's
//   same_book         M11  one book in named parts (Les Misérables: Cosette, Fantine) and duplicate or
//                          translated records of one book (same author and title) become one row;
//                          title_en/title_fr shared by two works of one author (a series name) are removed
//
// Always on (bug fixes): best_isbn in the display title's language for every work, the title_en /
// title_fr head and volume test (group.go), page median without single tomes (group.go), solid
// support in rule F+ (rules/firstyear), the omnibus patterns (rules/guides) and the best written
// form without volume markers (rules/display).

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/genre"
	"github.com/Aiteta/book-search/builder/internal/rules/display"
	"github.com/Aiteta/book-search/builder/internal/rules/guides"
)

// ---------------------------------------------------------------- nonbook (M7)

var (
	// blank books: "Onyx (Asterales) Mini Lined Hardback Journal (Elastic Band Closure)"
	nbBlankRe = regexp.MustCompile(`\b(lined|ruled|wide ruled|college ruled|dot grid|dotted|blank|unlined|graph paper|squared|gridded)\b.*\b(journal|journals|notebook|notebooks|planner|sketchbook|notepad|diary)\b|\b(journal|notebook|planner|sketchbook)\b.*\b(elastic band|elastic closure|wrap closure|ruled|lined|dot grid|blank pages|\d+ pages)\b|\bcomposition notebook\b|\bblank book\b`)
	// recordings and sheet music: "Pride and Prejudice: Music from the Motion Picture Soundtrack"
	nbMusicRe = regexp.MustCompile(`\b(music from the (original )?(motion picture|film|movie|musical|broadway|series|hbo|netflix)|motion picture soundtrack|original (motion picture |television |broadway |cast )?soundtrack|soundtrack album|original score|vocal selections|piano selections|piano vocal|piano vocal guitar|easy piano|sheet music|piano solo|guitar tab|guitar tablature)\b`)
	// poster books: "Harry Potter poster annual 2008"
	nbPosterRe = regexp.MustCompile(`\b(poster annual|poster book|poster books|poster collection|posters collection|poster art book)\b`)
	// stationery publishers: every edition from one of them
	nbPubRe = regexp.MustCompile(`\b(paperblanks|moleskine|leuchtturm)\b`)
)

// nonBook (M7): the reason a group is not a book to read, or "".
func nonBook(d *candData, g *gRec) string {
	t := " " + dedupe.Fold(g.title+" "+g.sub) + " "
	// a title that is only the phrase names a book about it (Nick Hornby's "Songbook", "Sheet
	// Music", "The Blank Book")
	whole := strings.TrimSpace(dedupe.Fold(g.title))
	for _, art := range []string{"the ", "a ", "an "} {
		whole = strings.TrimPrefix(whole, art)
	}
	for _, re := range []*regexp.Regexp{nbBlankRe, nbMusicRe, nbPosterRe} {
		if m := strings.TrimSpace(re.FindString(t)); m != "" && m == whole {
			return ""
		}
	}
	switch {
	case nbBlankRe.MatchString(t):
		return "blank book: " + nbBlankRe.FindString(t)
	case nbMusicRe.MatchString(t):
		return "music: " + nbMusicRe.FindString(t)
	case nbPosterRe.MatchString(t):
		return "poster book: " + nbPosterRe.FindString(t)
	}
	if g.bnfOnly {
		return ""
	}
	n, hit := 0, 0
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.pub == "" {
				continue
			}
			n++
			if nbPubRe.MatchString(dedupe.Fold(e.pub)) {
				hit++
			}
		}
	}
	if n > 0 && hit == n {
		return "stationery publisher"
	}
	return ""
}

// allPacks: every edition title of g names a box set (at least one edition).
func allPacks(d *candData, g *gRec) bool {
	if g.bnfOnly {
		return false
	}
	n := 0
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if !guides.IsPack(display.JoinPrefix(e.prefix, e.title), e.sub) {
				return false
			}
			n++
		}
	}
	return n > 0
}

// ---------------------------------------------------------------- helpers

func firstAuthor(g *gRec) uint32 {
	if g.bnfOnly || len(g.authors) == 0 {
		return 0
	}
	return g.authors[0]
}

func firstSurname(d *candData, g *gRec) string {
	a := g.bnfAuthor
	if !g.bnfOnly && len(g.authors) > 0 {
		a = d.dispName(g.authors[0])
	}
	t := display.Toks(display.StripParens(a))
	if len(t) == 0 {
		return ""
	}
	return t[len(t)-1]
}

// sameName: the first authors have the same surname and initial ("Tiffany Clear" is not James Clear).
func sameName(d *candData, a, b *gRec) bool {
	n := func(g *gRec) []string {
		x := g.bnfAuthor
		if !g.bnfOnly && len(g.authors) > 0 {
			x = d.dispName(g.authors[0])
		}
		return display.Toks(display.StripParens(x))
	}
	x, y := n(a), n(b)
	if len(x) == 0 || len(y) == 0 {
		return len(x) == len(y)
	}
	return x[len(x)-1] == y[len(y)-1] && (len(x) == 1 || len(y) == 1 || x[0][:1] == y[0][:1])
}

func shareAuthor(a, b *gRec) bool {
	for _, x := range a.authors {
		for _, y := range b.authors {
			if x == y {
				return true
			}
		}
	}
	return false
}

func hasGenre(g *gRec, names ...string) bool {
	for _, x := range g.genres {
		for _, n := range names {
			if x == n {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------- copycat (M9)

// copySuffix: words that turn a famous title into a book about it ("Crime and Punishment Notes",
// "Atomic Habits for Kids").
var copySuffix = []string{"notes", "study guide", "a study guide", "guide", "summary", "analysis", "companion",
	"workbook", "for kids", "for teens", "for students", "journal", "quiz", "trivia", "critical study",
	"critical guide", "reader s guide", "readers guide", "teacher s guide", "teaching guide", "lesson plans",
	"cliffs notes", "cliffsnotes", "sparknotes", "york notes"}

// fullKey: the whole display title, folded, without a leading article ("Star Wars - Thrawn Trilogy -
// Heir to the Empire" stays apart from "Star Wars - Young Jedi Knights - The Lost Ones", which
// MainKey would join at " - ").
func fullKey(t string) string {
	f := strings.Fields(dedupe.Fold(t))
	if len(f) > 1 && (f[0] == "the" || f[0] == "a" || f[0] == "an" || f[0] == "le" || f[0] == "la" || f[0] == "les" || f[0] == "l") {
		f = f[1:]
	}
	return strings.Join(f, " ")
}

// knownAuthor: a classic (born before 1900) or well-known author (Wikidata sitelinks >= 15) writes
// books of their own, not knock-offs (Machiavelli's "The Art of War", Studs Terkel's "Hard Times").
func knownAuthor(d *candData, g *gRec) bool {
	for _, a := range g.authors {
		if ar := d.authors[a]; ar != nil && (ar.hasBorn && ar.born < 1900 || ar.sitelink >= 15) {
			return true
		}
	}
	return false
}

// copyMaxPages: a same-title work this short (and by an author without a name of their own) is a
// guide, a summary, a picture-book retelling or a knock-off.
const copyMaxPages = 160

// copycatPass drops works that copy the title of a far more read book by another author: guides
// and criticism under the bare title (Harold Bloom's "To kill a mockingbird", Cliffs "Crime and
// Punishment Notes") and knock-offs ("Atomic Habits" by Phil Graham, 90 p). all is in rank order.
func copycatPass(c *Config, d *candData, all []*gRec) (map[string]int, []string) {
	st := map[string]int{}
	var ex []string
	stays := c.on("copies_title")
	famous := map[string]int{} // main key -> index of the best-ranked work read by >= 50 people
	for i, g := range all {
		if g.drop != "" || g.readersMax < 50 {
			continue
		}
		k := fullKey(g.dTitle)
		if k == "" || dedupe.IsGeneric(k) {
			continue
		}
		if _, ok := famous[k]; !ok {
			famous[k] = i
		}
	}
	// restart: the book's English and French titles too ("Albert Camus's The Stranger" is about
	// L'étranger). Kept apart from the own titles: Harlan Coben's "The Stranger" holds that title too,
	// and a guide may be about either
	trans := map[string]int{}
	altT := map[string]int{} // English and French alternative titles ("Nineteen Eighty-Four" on 1984)
	for i, g := range all {
		if g.drop != "" || g.readersMax < 50 {
			continue
		}
		for _, t := range []string{g.titleEN, g.titleFR} {
			k := fullKey(t)
			if k == "" || dedupe.IsGeneric(k) {
				continue
			}
			if _, ok := trans[k]; !ok && famous[k] != i {
				trans[k] = i
			}
		}
		for _, x := range g.alts {
			// only spellings of the book's title ("James Bond" on a Fleming novel is not one)
			if k := fullKey(x.Title); x.Lang&3 != 0 && k != "" && !dedupe.IsGeneric(k) && similarTitles(k, fullKey(g.dTitle)) {
				if _, ok := altT[k]; !ok {
					altT[k] = i
				}
			}
		}
	}
	for j, w := range all {
		if w.drop != "" || w.form == "graphic" || w.ownName != "" {
			continue
		}
		k := fullKey(w.dTitle)
		if k == "" {
			continue
		}
		ri, how := -1, ""
		if i, ok := famous[k]; ok && i < j && strings.Contains(k, " ") {
			ri, how = i, "same title"
		} else if i, ok := famous[k+"s"]; ok && i < j && strings.Contains(k, " ") {
			ri, how = i, "same title (singular)"
		} else {
			for _, s := range copySuffix {
				if strings.HasSuffix(k, " "+s) {
					if i, ok := famous[strings.TrimSuffix(k, " "+s)]; ok && i < j {
						ri, how = i, "title + "+s
						break
					}
				}
			}
		}
		if ri < 0 {
			// fix round 2: a book about a famous book ("Letts explore \"Of Mice and Men\"", "To kill a
			// mockingbird, by Harper Lee", "Harper Lee's To Kill a Mockingbird (Bloom's Notes)", "New
			// essays on The great Gatsby", "L'étranger d'Albert Camus")
			i, why := aboutBook(d, all, famous, w, j, stays)
			if i < 0 {
				i, why = aboutBook(d, all, trans, w, j, stays)
			}
			if i < 0 {
				// an alternative title may be another book's: the author's name is needed
				if i, why = aboutBook(d, all, altT, w, j, stays); !strings.Contains(why, "'s title") {
					i = -1
				}
			}
			if i >= 0 {
				w.drop, w.dropReason, w.dropStage, w.dropPos = "copycat", why+" as #"+fmt.Sprint(i+1), "M9", j+1
				st["dropped"]++
				st["dropped: about a famous book"]++
				if j+1 <= c.RefCut {
					st["dropped (position <= N_ref)"]++
					if len(ex) < 60 {
						ex = append(ex, fmt.Sprintf("#%d %q (%s) -> about #%d %q: %s", j+1, w.dTitle, firstSurname(d, w), i+1, all[i].dTitle, why))
					}
				}
			}
			continue
		}
		r := all[ri]
		if shareAuthor(r, w) || sameName(d, r, w) || 10*w.readersMax > r.readersMax {
			continue
		}
		if w.year > 0 && r.year > 0 && w.year < r.year-1 {
			continue // older than the book: not a copy of it
		}
		if r.textbook != "" && strings.HasPrefix(how, "same title") && !aidMaker(d, w) {
			// round 5: the textbook itself leaves the list, so a short book with the same title by
			// another author ("International Relations", a Very Short Introduction) is no copy beside it
			st["kept: the textbook of that title leaves"]++
			continue
		}
		why := ""
		switch {
		case strings.HasPrefix(how, "title + ") && !knownAuthor(d, w):
			// Flannery O'Connor's "A Prayer Journal" is not a journal for "A Prayer..."
			why = how
		case hasGenre(w, "Literary Criticism"):
			why = how + ", literary criticism"
		case hasGenre(w, "Education") && r.fiction == "fiction":
			why = how + ", education genre on a novel's title"
		case w.pages > 0 && w.pages <= copyMaxPages && !knownAuthor(d, w):
			why = fmt.Sprintf("%s, short (%d p)", how, w.pages)
		}
		if why == "" {
			continue
		}
		w.drop, w.dropReason, w.dropStage, w.dropPos = "copycat", why+" as #"+fmt.Sprint(ri+1), "M9", j+1
		st["dropped"]++
		if j+1 <= c.RefCut {
			st["dropped (position <= N_ref)"]++
			if len(ex) < 40 {
				ex = append(ex, fmt.Sprintf("#%d %q (%s) -> copies #%d %q: %s", j+1, w.dTitle, firstSurname(d, w), ri+1, r.dTitle, why))
			}
		}
	}
	return st, ex
}

// guideWordRe: words of a book about a book (folded tokens).
var guideWordRe = regexp.MustCompile(`\b(notes|essays?|explore|explores|criticism|critical|critique|study|studies|guide|guides|analysis|analyse|commentary|companion|casebook|interpretations?|approaches|readings|lecture|lectures|etude|etudes|commentaire|commentaires|explication|profil|fiche|fiches|resume|summary|monarch|cliffs|cliffsnotes|sparknotes|york|letts|coles|barron s|bloom s|blooms|understanding|teaching|insights|handbook|workbook|questions|novel units|book notes|reader s companion|dossier|lire|parcours|reading|scholarly|engaged reader|social issues)\b`)

// aboutBook (fix round 2): w's title contains the whole title of a book read at least 10x more, by
// another author, together with that book's author surname or a guide word, and w is criticism,
// a study aid or untagged non-fiction. A one-word title ("Beloved", "L'étranger") needs the
// surname. Returns the book's index (-1 = none) and the reason.
// titleArticle: a leading article the famous-title keys leave out ("the great gatsby" -> "great gatsby").
var titleArticle = map[string]bool{"the": true, "a": true, "an": true, "le": true, "la": true, "les": true, "l": true}

// stays: rule copies_title (copies.go).
func aboutBook(d *candData, all []*gRec, famous map[string]int, w *gRec, j int, stays bool) (int, string) {
	crit := hasGenre(w, "Literary Criticism") || hasGenre(w, "Education")
	// fix round 3: untagged, BnF-class-only or not-known-fiction works pass the gate too
	// (Pingaud and Mougenot on L'étranger have no genre; "Understanding To Kill a Mockingbird" is
	// Children's Nonfiction with no fiction flag); a fiction work passes only with the possessive
	// "<Author>'s <Title>" below (Bloom's "Ray Bradbury's Fahrenheit 451", tagged Science Fiction)
	// restart: a genre borrowed from the author or series (genre_src 3, "suggested") is no genre of
	// its own (Pingaud's "L'Etranger d'Albert Camus" borrowed Biography)
	noOwn := len(w.genres) == 0 || w.genreSrc == 3 || w.genreSrc == 4
	full := strings.Fields(dedupe.Fold(w.dTitle + " " + w.dSub))
	// a named guide series is criticism whatever its genre ("Modern Critical Interpretations. Lord
	// of the Flies", tagged fiction and Classics)
	weak := crit || noOwn || w.fiction != "fiction" || guideSeriesRe.MatchString(strings.Join(full, " "))
	if len(full) < 2 {
		return -1, ""
	}
	own := fullKey(w.dTitle)
	ownNames := map[string]bool{}
	for _, x := range authorSurnames(d, w) {
		ownNames[x] = true
	}
	for n := len(full); n >= 1; n-- {
		for a := 0; a+n <= len(full); a++ {
			k := strings.Join(full[a:a+n], " ")
			i, ok := famous[k]
			if !ok || i >= j || k == own {
				continue
			}
			r := all[i]
			if shareAuthor(r, w) || sameName(d, r, w) || 10*w.readersMax > r.readersMax {
				continue
			}
			older := w.year > 0 && r.year > 0 && w.year < r.year
			rest := " " + strings.Join(full[:a], " ") + " " + strings.Join(full[a+n:], " ") + " "
			sn := firstSurname(d, r)
			hasName := len(sn) >= 3 && strings.Contains(rest, " "+sn+" ")
			// fix round 3: "<Author>'s <Title>" (folded "bradbury s fahrenheit 451", "fitzgerald s
			// the great gatsby"), with the surname of any of the book's authors
			poss := false
			for _, x := range authorSurnames(d, r) {
				if len(x) < 3 || ownNames[x] { // the Grimms' own editions of their tales
					continue
				}
				b := a
				if b > 0 && titleArticle[full[b-1]] {
					b--
				}
				if b >= 2 && full[b-1] == "s" && sameSurname(full[b-2], x) ||
					b >= 1 && full[b-1] == x+"s" && r.fiction == "fiction" && (crit || noOwn) { // "Chinua Achebes Things Fall Apart"
					poss = true
					hasName = true
				}
				// restart: "<Author>, <Title>" ("Albert Camus, The stranger") and "<Title> d'<Author>"
				// ("L'Etranger d'Albert Camus") are guide titles too
				if b >= 1 && sameSurname(full[b-1], x) {
					poss = true
					hasName = true
				}
				if e := a + n; e+1 < len(full) && (full[e] == "d" || full[e] == "de") {
					for q := e + 1; q < len(full) && q <= e+3; q++ {
						if full[q] == x {
							poss = true
							hasName = true
						}
					}
				}
			}
			if !weak && !poss {
				continue
			}
			// an older record is not about the book, unless it names the author with the title and has
			// a study genre or none: then its year is wrong (Coles's "Hemingway The Old Man and the Sea", "1944")
			if older && !(poss && (crit || noOwn)) {
				continue
			}
			// a one-word title needs the author's name and a criticism or study genre ("How to Think
			// Like Leonardo da Vinci" is not about "Leonardo"); fix round 3: or no genre of its own
			// (or only the BnF class), or the possessive form
			if n == 1 && (len(k) < 5 || !hasName || !(crit || noOwn || poss)) {
				continue
			}
			// a famous "book" titled with its author's name is a monograph ("Vincent van Gogh"):
			// another book naming that person is not about it
			if len(sn) >= 3 && strings.Contains(" "+k+" ", " "+sn+" ") {
				continue
			}
			// a two-word title with only a guide word needs a criticism or study genre ("All-In-One
			// Exam Guide" is not about "All In")
			if n == 2 && !hasName && !crit && !(a > 0 && titleArticle[full[a-1]]) {
				continue
			}
			if stays && copyStays(d, r, w, a, n, poss, hasName, crit, noOwn) {
				continue
			}
			switch {
			case poss:
				return i, "about the book: " + sn + "'s title"
			case hasName:
				return i, "about the book: title + author " + sn
			case r.fiction != "fiction" && !crit && !strongGuideRe.MatchString(rest):
				// about a non-fiction book only with its author's name ("Beilstein Handbook of
				// Organic Chemistry" is not about "Organic Chemistry")
			case guideWordRe.MatchString(rest):
				return i, "about the book: title + " + strings.TrimSpace(guideWordRe.FindString(rest))
			}
		}
	}
	return -1, ""
}

// guideSeriesRe (fix round 3): the name of a study-guide or criticism series.
var guideSeriesRe = regexp.MustCompile(`\b(modern critical (interpretations|views)|bloom s (notes|guides|reviews)|blooms (notes|guides|reviews)|cliffs ?notes|sparknotes|york notes)\b`)

// sameSurname: one surname, or two spellings of a long one ("dostoyevsky" / "dostoevsky").
func sameSurname(a, b string) bool {
	return a == b || len(a) >= 9 && len(b) >= 9 && levenshtein([]rune(a), []rune(b)) <= 1
}

// strongGuideRe (fix round 3): guide words that make a book about a book whatever that book's
// genre ("Reading the Diary of Anne Frank", "A scholarly look at The diary of Anne Frank": the
// play is tagged non-fiction).
var strongGuideRe = regexp.MustCompile(`\b(understanding|reading|scholarly|study guide|notes|cliffs|cliffsnotes|sparknotes|york notes|bloom s|blooms|companion|casebook|critical|criticism|essays on|interpretations?|engaged reader|social issues)\b`)

// authorSurnames: the last name token of each display author of g.
func authorSurnames(d *candData, g *gRec) []string {
	if g.bnfOnly {
		t := display.Toks(display.StripParens(g.bnfAuthor))
		if len(t) == 0 {
			return nil
		}
		return []string{t[len(t)-1]}
	}
	var out []string
	for _, a := range g.authors {
		t := display.Toks(display.StripParens(d.dispName(a)))
		if len(t) > 0 {
			out = append(out, t[len(t)-1])
		}
	}
	return out
}

// ---------------------------------------------------------------- french_display (M9)

var digitsRe = regexp.MustCompile(`[\s\-–]*\d+([\s\-–]+\d+)*`)

// noDigits: a key without its numbers ("persepolis 1 4" -> "persepolis").
func noDigits(k string) string {
	return strings.Join(strings.Fields(digitsRe.ReplaceAllString(k, " ")), " ")
}

// frenchDisplay shows a French original under its French title ("Triste tigre", not "Sad Tiger";
// Condé's "L'évangile du nouveau monde"): the matched BnF records are not translations (no 101 $c
// other than French), and the earliest French record or edition predates every dated English one.
func frenchDisplay(d *candData, all []*gRec) (int, []string) {
	n := 0
	var ex []string
	for i, g := range all {
		if g.bnfOnly || g.bnfFrOrig == 0 || g.bnfTrans > 0 {
			continue
		}
		frKeys := map[string]bool{}
		best, bn := "", 0
		for t, k := range g.bnfFrTitle {
			frKeys[display.MainKey(t)] = true
			if k > bn || k == bn && (len(t) < len(best) || len(t) == len(best) && t < best) {
				best, bn = t, k
			}
		}
		dk := display.MainKey(g.dTitle)
		if frKeys[dk] || display.Frenchish(g.dTitle) {
			continue // already French
		}
		if frKeys[noDigits(dk)] {
			continue // the titles differ only by volume numbers ("Persepolis 1-4")
		}
		if setDispLang(d, g); g.dispLang == 2 {
			continue // the French editions carry this title ("Le Horla", "Astérix en Corse")
		}
		enYear, frYear := 0, g.bnfFrYear
		for _, m := range nonPart(d, g) {
			for _, e := range d.ws[m].eds {
				if e.year == 0 {
					continue
				}
				y := int(e.year)
				if e.lang&1 != 0 && (enYear == 0 || y < enYear) {
					enYear = y
				}
				if e.lang == 2 && (frYear == 0 || y < frYear) {
					frYear = y
				}
			}
		}
		// the French record dates the first publication (F+ year within 2): not Plato's Laws in 1842
		if enYear == 0 || frYear == 0 || frYear >= enYear || g.year == 0 || frYear-g.year > 2 || g.year-frYear > 2 {
			continue
		}
		newT, newS := "", ""
		switch {
		case g.switched && (frKeys[display.MainKey(g.title)] || display.Frenchish(g.title)):
			newT, newS = g.title, g.sub
		case g.titleFR != "":
			newT = g.titleFR // (BnF record titles are not used: a sibling record can be another album)
		}
		_ = best
		if newT == "" || display.MainKey(newT) == dk || display.NonLatin(newT) || display.HasVolumeMarker(newT) || englishWords(newT) {
			continue
		}
		old := g.dTitle
		g.dTitle, g.dSub = newT, newS
		g.titleFR = ""
		if display.MainKey(old) != display.MainKey(newT) {
			g.titleEN = old
		}
		g.switched, g.switchLang = false, ""
		alts := []display.Alt{{Title: old, Lang: 1}}
		seen := map[string]bool{display.MainKey(newT): true, display.MainKey(old): true}
		for _, a := range g.alts {
			if k := display.MainKey(a.Title); !seen[k] && len(alts) < 5 {
				seen[k] = true
				alts = append(alts, a)
			}
		}
		g.alts = alts
		n++
		if len(ex) < 20 {
			ex = append(ex, fmt.Sprintf("#%d %q -> %q (French %d, English %d)", i+1, old, newT, frYear, enYear))
		}
	}
	return n, ex
}

var enFunc = map[string]bool{"the": true, "of": true, "and": true, "an": true, "to": true, "in": true, "for": true,
	"with": true, "from": true, "by": true, "first": true, "my": true, "your": true}

// englishWords: a "French" title written in English (a mis-tagged edition: "Annapurna, first
// conquest of an 8000-meter peak").
func englishWords(t string) bool {
	for _, w := range display.Toks(t) {
		if enFunc[w] {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- genre_order (M9)

// plotGenres: genres that should not lead a classic or literary novel.
var plotGenres = map[string]bool{"Mystery": true, "Crime Fiction": true, "Legal Thriller": true, "Thriller": true,
	"Psychological Thriller": true, "Domestic Thriller": true, "Romance": true, "Westerns": true,
	"Detective Fiction": true, "Police Procedural": true, "Hard-Boiled & Noir": true, "Erotica": true,
	"Romantic Suspense": true, "Contemporary Romance": true, "Historical Romance": true}

const (
	modernClassicYear = 1975 // fiction ranked in the top modernClassicRank and older than this is a Classic
	modernClassicRank = 5000
)

// weakPlot (fix round 2): a plot genre scored below this is a weak signal (To Kill a Mockingbird's
// Legal Thriller 2.6, written 26 in work_genre); a strong one (Christie's Mystery 7.7-10.6, The
// Godfather's Crime Fiction 4.4) stays first. Scores are written x10 in the files.
const weakPlot = 4.0

// classicOldYear (fix round 2): before this year an own Classics tag (from the subjects) may lead a
// strong plot genre (Pride and Prejudice: Classics before Romance 64).
const classicOldYear = 1900

// genreOrder: (1) fiction in the top 5,000 published before 1975 gains Classics (the scorer's own
// rule stops at 1950: To Kill a Mockingbird had Legal Thriller first), scored strictly below its
// lowest genre so it never ties the first one (fix round 2: Dune was "Classics 43, Science Fiction
// 43"); (2) when a plot genre leads, Literary Fiction moves first; Classics moves first only when
// the plot genre is weak (score < weakPlot) or the book is older than 1900 and tagged Classics by
// its own subjects (fix round 2: Christie keeps Mystery first, Jaws Thriller, Dune Science Fiction).
func genreOrder(all []*gRec) map[string]int {
	st := map[string]int{}
	for i, g := range all {
		added := false
		if g.fiction == "fiction" && i < modernClassicRank && g.year > 0 && g.year < modernClassicYear && len(g.genres) > 0 && !hasGenre(g, "Classics") {
			sc := 0.0
			if len(g.gscores) > 0 {
				sc = g.gscores[0]
				for _, x := range g.gscores {
					sc = math.Min(sc, x)
				}
			}
			g.genres = append(g.genres, "Classics")
			g.gscores = append(g.gscores, math.Max(sc-0.1, sc/2))
			added = true
			st["Classics added (fiction, top 5,000, before 1975)"]++
		}
		if len(g.genres) < 2 || len(g.gscores) != len(g.genres) {
			continue
		}
		top := 0
		for j := range g.genres {
			if g.gscores[j] > g.gscores[top] {
				top = j
			}
		}
		if !plotGenres[g.genres[top]] {
			continue
		}
		weak := g.gscores[top] < weakPlot
		lead := -1
		for j, x := range g.genres {
			if x == "Literary Fiction" {
				lead = j
			}
		}
		if lead < 0 {
			for j, x := range g.genres {
				if x == "Classics" && (weak || !added && g.year > 0 && g.year < classicOldYear) {
					lead = j
				}
			}
		}
		if lead < 0 {
			continue
		}
		g.gscores[lead] = g.gscores[top] + 0.1
		st["literary genre moved before a plot genre"]++
	}
	return st
}

// ---------------------------------------------------------------- audience_majority (M9)

var seriesSubjRe = regexp.MustCompile(`(?i)^\s*s[eé]ries?\s*:\s*(.+)$`)

func seriesKey(d *candData, g *gRec) string {
	if g.bnfOnly {
		return ""
	}
	for _, s := range d.ws[g.canon].subjects {
		for _, x := range subjSplit.Split(s, -1) {
			if m := seriesSubjRe.FindStringSubmatch(x); m != nil {
				if k := dedupe.Fold(strings.ReplaceAll(m[1], "_", " ")); k != "" {
					return k
				}
			}
		}
	}
	return ""
}

// edSeriesKey (fix round 2): the most common series named by the group's editions, folded and
// without its volume part ("Court of Thorns and Roses #2", "A Court of Thorns and Roses, Book 5" ->
// "court of thorns and roses"); publisher series ("Penguin Classics") are skipped. "" = none.
func edSeriesKey(d *candData, g *gRec) string {
	if g.bnfOnly {
		return ""
	}
	cnt := map[string]int{}
	best, bn := "", 0
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.series == "" {
				continue
			}
			k := normSeries(e.series)
			if k == "" {
				continue
			}
			cnt[k]++
			if cnt[k] > bn || cnt[k] == bn && k < best {
				best, bn = k, cnt[k]
			}
		}
	}
	return best
}

var (
	seriesCutRe   = regexp.MustCompile(`\s*(#|,|;|\(|\[|:|\s[-–—]\s|\s/\s).*$`)
	seriesTailRe  = regexp.MustCompile(`(\s+(book|books|tome|tomes|t|t[0-9]+|vol|volume|volumes|part|series|serie|saga|novel|novels|trilogy|trilogie|cycle|livre|no|n|number|[0-9]+|[ivx]+))+$`)
	seriesPubRe   = regexp.MustCompile(`\b(classics?|library|edition|editions|collection|large print|readers?|level|penguin|vintage|oxford|signet|bantam|everyman|wordsworth|folio|pocket|poche|j ai lu|livre de poche|harlequin|mills|boon|signature|bestseller|bestsellers|paperback|hardcover|audio|unabridged|reading|graded|literature|studies|textbook|series of|world s|bookshelf|favourites?|favorites?|ballantine|arden|del rey|tor|ace|daw|picador|faber|puffin|ladybird|scholastic|treasury|masterpieces?|illustrated|books for|young readers)\b`)
	seriesWorksRe = regexp.MustCompile(`^(novels|works|writings|complete|collected|selected|oeuvres|romans|letters|tales of|stories of)\b|\b(reel|century|microfilm|microform)\b`)
	seriesArticle = regexp.MustCompile(`^(a|an|the|un|une|le|la|les|l)\s+`)
)

// pubSeriesKey (fix round 3, restart): the most common publisher series of the group's editions
// ("Ballantine science fiction", "Pan science fiction"), which normSeries skips. It only removes
// the Kids & YA tag (audienceMajority): a publisher series never adds it ("Canadian favourites"
// gave The Blue Castle the tag).
func pubSeriesKey(d *candData, g *gRec) string {
	if g.bnfOnly {
		return ""
	}
	cnt := map[string]int{}
	best, bn := "", 0
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.series == "" {
				continue
			}
			f := dedupe.Fold(seriesCutRe.ReplaceAllString(e.series, ""))
			f = strings.TrimSpace(seriesTailRe.ReplaceAllString(f, ""))
			f = seriesArticle.ReplaceAllString(f, "")
			if len(f) < 4 || !seriesPubRe.MatchString(f) {
				continue
			}
			cnt[f]++
			if cnt[f] > bn || cnt[f] == bn && f < best {
				best, bn = f, cnt[f]
			}
		}
	}
	return best
}

func normSeries(s string) string {
	f := dedupe.Fold(seriesCutRe.ReplaceAllString(s, ""))
	f = strings.TrimSpace(seriesTailRe.ReplaceAllString(f, ""))
	f = seriesArticle.ReplaceAllString(f, "")
	if len(f) < 4 || seriesPubRe.MatchString(f) || seriesWorksRe.MatchString(f) {
		return ""
	}
	return f
}

var youthGenre = map[string]bool{"YA Fiction": true, "YA Fantasy": true, "YA Science Fiction & Dystopian": true,
	"YA Romance": true, "YA Contemporary": true, "YA Nonfiction": true, "Middle Grade": true, "Early Readers": true,
	"Children's Fantasy & Adventure": true, "Children's Nonfiction": true, "Picture Books": true}

// weakYouth (fix round 3, restart): below this youth weight a work's own Kids & YA signal is weak
// (Children of Dune 1.8, Double Star 1.0; The Hobbit 10.8, A Wizard of Earthsea 4.0, The Wee Free Men 6.8).
const weakYouth = 3.0

func isKids(g *gRec) bool { return g.audience == "ya" || g.audience == "children" }

// adultSignal (fix round 3): an adult-romance or erotic genre. A series majority may remove the
// Kids & YA tag only when some volume of the series has one (Fourth Wing, A Court of Thorns and
// Roses): an untagged majority alone removed it from The Hobbit ("Lord of the Rings"), Earthsea,
// Tiffany Aching, Magic Tree House, Wings of Fire and Keeper of the Lost Cities.
func adultSignal(g *gRec) bool {
	for _, x := range g.genres {
		if adultGenre[x] {
			return true
		}
	}
	return false
}

var adultGenre = map[string]bool{"Romance": true, "Romantasy": true, "Erotica": true, "Contemporary Romance": true,
	"Dark Romance": true, "Paranormal Romance": true, "Historical Romance": true, "Regency Romance": true,
	"Romantic Suspense": true, "Romantic Comedy": true, "LGBTQ+ Romance": true}

// audienceMajority (fiction only: untagged translation records of Harry Potter outvoted the
// novels in the full build): the Kids & YA tag of a series follows its majority (Fourth Wing loses it like
// Iron Flame and Onyx Storm); a work outside a tagged series follows its first author when at least
// 75% of 4+ other works by that author (in the top N_ref) are Kids & YA and it has some youth
// signal of its own (Harry Potter and the Half-Blood Prince). The author never removes the tag.
func audienceMajority(c *Config, d *candData, all []*gRec) (map[string]int, []string) {
	st := map[string]int{}
	var ex []string
	type cnt struct{ kids, adult, youthy, adultSig int } // youthy: works with any youth signal; adultSig: fix round 3
	ser := map[string]*cnt{}
	auth := map[uint32]*cnt{}
	keys := make([]string, len(all))
	pub := map[string]*cnt{}
	pkeys := make([]string, len(all))
	// title families stand in for a missing series subject: 3+ works of one author whose titles
	// start with the same two words ("Harry Potter and the ...", "A Court of ...") or contain the
	// one-word title of another ("Dune Messiah", "Children of Dune")
	type fk struct {
		a uint32
		k string
	}
	pre := map[fk]int{}
	tok := map[fk]int{}
	one := map[fk]bool{}
	in := func(i int, g *gRec) bool {
		return i < c.RefCut && g.drop == "" && g.fiction == "fiction" && firstAuthor(g) != 0
	}
	toks := func(g *gRec) []string { return strings.Fields(fullKey(g.dTitle)) }
	for i, g := range all {
		if !in(i, g) {
			continue
		}
		a, t := firstAuthor(g), toks(g)
		if len(t) >= 3 {
			pre[fk{a, t[0] + " " + t[1]}]++
		}
		if len(t) == 1 && len(t[0]) >= 4 {
			one[fk{a, t[0]}] = true
		}
		seen := map[string]bool{}
		for _, x := range t {
			if !seen[x] {
				seen[x] = true
				tok[fk{a, x}]++
			}
		}
	}
	family := func(g *gRec) string {
		a, t := firstAuthor(g), toks(g)
		if len(t) >= 3 && pre[fk{a, t[0] + " " + t[1]}] >= 3 {
			return fmt.Sprintf("fam:%d:%s %s", a, t[0], t[1])
		}
		for _, x := range t {
			if one[fk{a, x}] && tok[fk{a, x}] >= 3 {
				return fmt.Sprintf("fam:%d:%s", a, x)
			}
		}
		return ""
	}
	for i, g := range all {
		if i >= c.RefCut || g.drop != "" || g.fiction != "fiction" {
			continue
		}
		// the family first: series subjects are spotty (Harry Potter volumes carry "harry potter"
		// or nothing)
		// fix round 2: the editions' own series field first ("Throne of Glass", "Court of Thorns and
		// Roses #2"): Throne of Glass volumes share no title words
		if a := firstAuthor(g); a != 0 {
			if k := edSeriesKey(d, g); k != "" {
				keys[i] = fmt.Sprintf("ser:%d:%s", a, k)
			} else {
				keys[i] = family(g)
			}
		}
		if keys[i] == "" {
			keys[i] = seriesKey(d, g)
		}
		if k := pubSeriesKey(d, g); k != "" {
			pkeys[i] = "pub:" + k
		}
		add := func(x *cnt) {
			if isKids(g) {
				x.kids++
			} else {
				x.adult++
			}
			if g.youth > 0 {
				x.youthy++
			}
			if adultSignal(g) {
				x.adultSig++
			}
		}
		if keys[i] != "" {
			if ser[keys[i]] == nil {
				ser[keys[i]] = &cnt{}
			}
			add(ser[keys[i]])
		}
		if pkeys[i] != "" {
			if pub[pkeys[i]] == nil {
				pub[pkeys[i]] = &cnt{}
			}
			add(pub[pkeys[i]])
		}
		if a := firstAuthor(g); a != 0 {
			if auth[a] == nil {
				auth[a] = &cnt{}
			}
			add(auth[a])
		}
	}
	set := func(i int, g *gRec, kids bool, why string) {
		if kids == isKids(g) {
			return
		}
		if kids {
			g.audience = "ya"
			st["kids added ("+why+")"]++
		} else {
			g.audience = "adult"
			st["kids removed ("+why+")"]++
			// the YA / children's genres go with the tag (Fourth Wing kept "YA Fiction")
			var gs []string
			var sc []float64
			for j, x := range g.genres {
				if youthGenre[x] {
					continue
				}
				gs = append(gs, x)
				if j < len(g.gscores) {
					sc = append(sc, g.gscores[j])
				}
			}
			if len(gs) > 0 && len(gs) < len(g.genres) {
				g.genres, g.gscores = gs, sc
				st["youth genres removed with the tag"]++
			}
		}
		if len(ex) < 40 && i < 20000 {
			ex = append(ex, fmt.Sprintf("#%d %q kids=%v (%s %s, youth %.1f)", i+1, g.dTitle, kids, why, keys[i], g.youth))
		}
	}
	for i, g := range all {
		if i >= c.RefCut || g.drop != "" || g.fiction != "fiction" {
			continue
		}
		own := 0
		if g.youth > 0 {
			own = 1
		}
		if omniTrace != nil && omniTrace.MatchString(g.dTitle) {
			x := cnt{}
			if keys[i] != "" {
				x = *ser[keys[i]]
			}
			y := cnt{}
			if pkeys[i] != "" {
				y = *pub[pkeys[i]]
			}
			z := cnt{}
			if a := firstAuthor(g); a != 0 && auth[a] != nil {
				z = *auth[a]
			}
			c.Logf("  trace audience #%d %q: %q kids=%v youth %.1f; series kids %d adult %d youthy %d adultSig %d; %q kids %d adult %d youthy %d; author kids %d adult %d youthy %d",
				i+1, g.dTitle, keys[i], isKids(g), g.youth, x.kids, x.adult, x.youthy, x.adultSig, pkeys[i], y.kids, y.adult, y.youthy, z.kids, z.adult, z.youthy)
		}
		if k := keys[i]; k != "" {
			// fix round 2: a series of 4 or more follows its simple majority on every volume (A Court of
			// Thorns and Roses had 2 of 5 tagged, Throne of Glass 4 of 8); a tie goes to the youth
			// signals; an adult majority removes the tag unless every volume has a youth signal
			// (children's series are under-tagged)
			if x := ser[k]; x.kids+x.adult >= 4 {
				n := x.kids + x.adult
				switch {
				case 2*x.kids > n:
					set(i, g, true, "series majority")
				case 2*x.adult > n && x.youthy < n && x.adultSig > 0:
					set(i, g, false, "series majority")
				case 2*x.adult > n && 3*x.youthy <= n && g.youth < weakYouth:
					// restart: few youth signals in the series and a weak one of its own (Children of
					// Dune, youth 1.8 in a Dune series with 1 of 7) still remove the tag; Tiffany Aching
					// (Discworld, 5 of 40) keeps it by its own signal (The Wee Free Men 6.8)
					set(i, g, false, "series majority, weak youth signals")
				case 2*x.kids == n && 2*x.youthy > n:
					set(i, g, true, "series tie, youth signals")
				case 2*x.kids == n && x.adultSig > 0:
					set(i, g, false, "series tie, few youth signals")
				case 3*x.kids >= n && 3*x.youthy >= 2*n && x.adultSig == 0:
					// fix round 3: children's series are under-tagged (Keeper of the Lost Cities 4 of
					// 11 tagged, 8 with a youth signal; Wings of Fire 6 of 15, 14): a third tagged,
					// two thirds with a youth signal and no adult genre in the series adds the tag
					set(i, g, true, "series youth signals")
				}
				continue
			}
			if x := ser[k]; x.kids+x.adult >= 3 {
				if 3*x.kids >= 2*(x.kids+x.adult) || 2*x.kids > x.kids+x.adult && g.youth >= 3 {
					set(i, g, true, "series")
					continue
				}
				// children's books are under-tagged: a series loses the tag only when at most a
				// third of its other volumes have any youth signal (Fourth Wing: Iron Flame and Onyx
				// Storm have none)
				// a strong youth signal of its own keeps it (Sharon Draper's "Out of My Mind")
				if n := x.kids + x.adult; 3*x.adult >= 2*n && 3*(x.youthy-own) <= n-1 && g.youth <= 2 && x.adultSig > 0 {
					set(i, g, false, "series")
					continue
				}
			}
		}
		a := firstAuthor(g)
		// restart: a publisher series of adult books ("Ballantine science fiction") removes a weak tag
		// from a book by a mostly adult author (Childhood's End, youth 1.8; Michael Ende's "Momo"
		// keeps it); a publisher series of mostly children's books ("Puffin Classics": 43 of 78 tagged) adds
		// it to a book with a youth signal of its own (Little Women 4.0)
		if k := pkeys[i]; k != "" && a != 0 && auth[a] != nil {
			x, z := pub[k], *auth[a]
			if isKids(g) {
				z.kids--
			} else {
				z.adult--
			}
			n, an := x.kids+x.adult, z.kids+z.adult
			switch {
			case isKids(g) && g.youth < weakYouth && n >= 4 && 4*x.adult >= 3*n && 3*x.youthy <= n && an >= 4 && 4*z.kids <= an:
				set(i, g, false, "publisher series, weak youth signal")
				continue
			case !isKids(g) && g.youth >= weakYouth && n >= 4 && 2*x.kids > n:
				set(i, g, true, "children's publisher series")
				continue
			}
		}
		if a == 0 || auth[a] == nil {
			continue
		}
		x := *auth[a]
		if isKids(g) {
			x.kids--
		} else {
			x.adult--
		}
		x.youthy -= own
		n := x.kids + x.adult
		if n < 4 {
			continue
		}
		// only adds: removing by author also removed real children's books (Sudha Murty's "The
		// Magic of the Lost Temple") in the test build
		if !isKids(g) && 4*x.kids >= 3*n && g.youth > 0 {
			set(i, g, true, "author")
		}
	}
	return st, ex
}

// ---------------------------------------------------------------- same_book (M11)

var partWordRe = regexp.MustCompile(`(?i)\b(part|parts|partie|tome|tomes|volume|vol|book|livre|episode|épisode|episodio)\b|\[\s*\d+\s*/\s*\d+\s*\]`)

// subNoise: subtitles that do not tell two books apart.
var subNoise = regexp.MustCompile(`^(a |an |the |un |une )?(novel|roman|memoir|thriller|mystery|romance|novella|nouvelle|recit|story|play|tragedy|comedy|poem|poems|stories|tale|tales|biography|autobiography)?$`)

func subsCompatible(a, b string) bool {
	fa, fb := dedupe.Fold(a), dedupe.Fold(b)
	if subNoise.MatchString(fa) {
		fa = ""
	}
	if subNoise.MatchString(fb) {
		fb = ""
	}
	return fa == "" || fa == fb
}

// mergeInto moves w (ranked below r) into r: ISBNs, member keys (as work_alias), edition count,
// the missing fields, and w's display title as an alt title (and as title_fr / title_en when it is
// in the other language).
func mergeInto(d *candData, r, w *gRec, translation bool) {
	for _, x := range w.isbns {
		if r.isbnSet[x.isbn] != nil {
			continue
		}
		r.isbnSet[x.isbn] = x
		r.isbns = append(r.isbns, x)
	}
	for _, m := range w.members {
		r.aliasKeys = append(r.aliasKeys, d.ws[m].work)
	}
	r.aliasKeys = append(r.aliasKeys, w.aliasKeys...)
	r.edCount += w.edCount
	r.langs |= w.langs
	if r.cover == 0 {
		r.cover = w.cover
	}
	if r.pagesN == 0 && w.pagesN > 0 {
		r.pages, r.pagesN = w.pages, w.pagesN
	}
	if r.year == 0 {
		r.year, r.yearKind = w.year, w.yearKind
	}
	if len(r.genres) == 0 && len(w.genres) > 0 {
		r.genres, r.gscores, r.genreSrc = w.genres, w.gscores, w.genreSrc
	}
	rk := display.MainKey(r.dTitle)
	wk := display.MainKey(w.dTitle)
	if wk != rk {
		fr := w.dispLang == 2 || display.Frenchish(w.dTitle) || w.langs == 2
		// only a translation gives a title_en/title_fr: a part's title ("Cosette") or a spelling
		// ("To kill a Mocking Bird") stays an alternative title
		switch {
		case !translation:
		case fr && r.titleFR == "" && display.MainKey(r.titleEN) != wk:
			r.titleFR = w.dTitle
		case !fr && r.titleEN == "" && display.MainKey(r.titleFR) != wk:
			r.titleEN = w.dTitle
		}
		seen := map[string]bool{rk: true}
		for _, a := range r.alts {
			seen[display.MainKey(a.Title)] = true
		}
		if !seen[wk] {
			if len(r.alts) >= 5 {
				r.alts = r.alts[:4]
			}
			r.alts = append(r.alts, display.Alt{Title: w.dTitle, Lang: 0})
		}
	}
	w.drop, w.dropStage = "same_book", "M11merge"
	r.mergedIn = append(r.mergedIn, w) // round 5 (yearx.go): the year can be counted again over all records
}

// editionNoteRe: what follows a book's title in an edition record, not another book's title: a
// whole genre word ("a novel", "a tale") or an edition note at the start ("illustrated", "translated
// by ...", "Penguin Classics").
var editionNoteRe = regexp.MustCompile(`^((a |an |the |un |une )?(novel|roman|memoir|thriller|mystery|romance|novella|nouvelle|recit|story|play|tragedy|comedy|poem|poems|tale|tales|classic|classics)$|(edition|unabridged|abridged|illustrated|annotated|complete|deluxe|large print|texte integral|edition integrale|integrale|bilingual|graded reader|readers?|with notes|notes|retold|adapted|adaptation|a new translation|new translation|translated|traduction|tr|trans|translation|penguin classics|oxford world s classics|vintage classics|everyman s library|signet classics|dover thrift editions|wordsworth classics|bantam classics|modern library|norton critical edition|a norton critical edition|collector s edition|anniversary edition|\d+(st|nd|rd|th) anniversary edition|illustree|illustre|annote|annotee|edition illustree)\b)`)

// editionNote: the subtitle (or the text after the head in the title) of a record is an edition
// note ("illustrated", "a novel", "translated by ...", "Penguin Classics") (fix round 2).
func editionNote(title, sub, head string) bool {
	rest := strings.TrimSpace(sub)
	if rest == "" {
		t := fullKey(title)
		h := fullKey(head)
		if !strings.HasPrefix(t, h) {
			return false
		}
		rest = strings.TrimSpace(strings.TrimPrefix(t, h))
	}
	rest = dedupe.Fold(rest)
	return rest == "" || editionNoteRe.MatchString(rest)
}

// edYearNear: an edition of g is dated within one year of y.
func edYearNear(d *candData, g *gRec, y int) bool {
	if g.bnfOnly {
		return false
	}
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.year > 0 && int(e.year) >= y-1 && int(e.year) <= y+1 {
				return true
			}
		}
	}
	return false
}

// selfParts: an edition of g carries its own title with a numbered part word ("Micah Clarke - Tome
// I", "The Second World War, Vol. III"): the book was published in tomes.
func selfParts(d *candData, g *gRec) bool {
	if g.bnfOnly {
		return false
	}
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if partNumRe.MatchString(dedupe.Fold(display.JoinPrefix(e.prefix, e.title) + " " + e.sub)) {
				return true
			}
		}
	}
	return false
}

// partNamedBy: an edition of the book names this part with a part word ("Les Misérables, tome 1:
// Fantine" among the editions of Les Misérables).
func partNamedBy(d *candData, r *gRec, part string) bool {
	p := " " + dedupe.Fold(part) + " "
	if r.bnfOnly || len(strings.TrimSpace(p)) < 4 {
		return false
	}
	for _, m := range r.members {
		for _, e := range d.ws[m].eds {
			t := display.JoinPrefix(e.prefix, e.title) + " " + e.sub
			if strings.Contains(" "+dedupe.Fold(t)+" ", p) && partWordRe.MatchString(t) {
				return true
			}
		}
	}
	return false
}

var (
	// partNumRe: a part word with its number ("tome 3", "vol. II", "volume of 2", "part one")
	partNumRe   = regexp.MustCompile(`\b(part|parts|partie|tome|tomes|volume|volumes|vol|vols|book|livre|bd|bde|band|teil)\s+(of\s+)?([0-9]+|[ivx]+|one|two|three|four|five|six|un|deux|trois|quatre|premier|premiere|first|second|third)\b`)
	bdeRe       = regexp.MustCompile(`\bbde?\b`)
	romanTailRe = regexp.MustCompile(`\s(i|ii|iii|iv|v|vi|vii|viii|ix|x)$`)
)

// firstWordsKey: the display main key of the shortest leading title in a longer folded title
// ("miserables 3 bde tome 3 gavroche" -> "miserables"): the words before the first number or
// volume word.
func firstWordsKey(fk string) string {
	var out []string
	for _, w := range strings.Fields(fk) {
		if w[0] >= '0' && w[0] <= '9' || partWordRe.MatchString(w) || w == "bde" || w == "bd" {
			break
		}
		out = append(out, w)
	}
	if len(out) == 0 {
		return ""
	}
	return display.MainKey(strings.Join(out, " "))
}

// sbTrace: OLBUILD_TRACE also logs the same-book decisions of matching display titles.
var sbTrace = omniTrace

// cutPartRe: a title with a series or subtitle part ("Spooksville - Night of the vampire").
var cutPartRe = regexp.MustCompile(`:|;|\s/\s|\(|\[|\s[-–—]\s|#`)

// listTitleRe: a title that lists books ("Animal Farm / Nineteen Eighty-Four", "Dracula & The Sign of Four").
var listTitleRe = regexp.MustCompile(`\s/\s|;|\s&\s`)

// isListTitle: a list of books; the ";" of "Frankenstein; or, The Modern Prometheus" is no list
// (fix round 3).
func isListTitle(t string) bool { return listTitleRe.MatchString(semiOrRe.ReplaceAllString(t, " or")) }

var semiOrRe = regexp.MustCompile(`(?i)\s*;\s*or\b`)

// partEvidence: an edition of w names the book (key) together with a part word ("Les Misérables,
// tome 2: Cosette").
func partEvidence(d *candData, w *gRec, key string) bool {
	if w.bnfOnly {
		return false
	}
	for _, m := range w.members {
		for _, e := range d.ws[m].eds {
			t := display.JoinPrefix(e.prefix, e.title) + " " + e.sub
			if partWordRe.MatchString(t) && strings.Contains(" "+display.Fold(t)+" ", " "+key+" ") {
				return true
			}
		}
	}
	return false
}

// sameBookPass (M11): (1) a named part of one book (same first author, same year, or a classic
// author within one year, the book's title among the part's titles and a part word in an edition
// title) merges into the book; (2) a title_en/title_fr shared by two works of one author is a series
// name and is removed; (3) a work whose whole display title, title_en or title_fr equals another's in
// the same language (same first author, not a series name, not a list, same volume, compatible
// subtitles, same year for a modern book, later for a translation) is the same book: the
// lower-ranked one merges into the other.
func sameBookPass(c *Config, d *candData, final []*gRec) ([]*gRec, map[string]int, map[string][]string) {
	st := map[string]int{}
	ex := map[string][]string{}
	note := func(k, s string) {
		if len(ex[k]) < 30 {
			ex[k] = append(ex[k], s)
		}
	}
	type ak struct {
		a string
		k string
	}
	// the first author by name, not by id: Open Library has duplicate author records (Joël Dicker
	// is two ids), and BnF-only works have only a name
	akey := map[*gRec]string{}
	for _, g := range final {
		n := g.bnfAuthor
		if !g.bnfOnly && len(g.authors) > 0 {
			n = d.dispName(g.authors[0])
		}
		akey[g] = display.Fold(display.StripParens(n))
	}
	firstAuthor := func(g *gRec) string { return akey[g] }
	usable := func(k string) bool { return len(k) >= 4 && !display.IsGeneric(k) && !dedupe.IsGeneric(k) }
	marked := func(g *gRec) bool {
		return display.HasMarker(g.dTitle) || display.HasMarker(g.title) || g.form == "graphic" ||
			isListTitle(g.dTitle) || isListTitle(g.title)
	}
	pos := map[*gRec]int{}
	for i, g := range final {
		pos[g] = i
		setDispLang(d, g)
	}
	disp := map[ak]int{}  // (author, display main key) -> best-ranked index
	heads := map[ak]int{} // (author, main key) -> works whose whole title goes on after it (a series name)
	for i, g := range final {
		a := firstAuthor(g)
		if a == "" {
			continue
		}
		mk := display.MainKey(g.dTitle)
		k := ak{a, mk}
		if _, ok := disp[k]; !ok && usable(k.k) {
			disp[k] = i
		}
		// fix round 2: only works within N_ref count, and only when what follows the head names
		// another book ("Dog Man: Fetch-22"), not an edition ("Crime and Punishment (illustrated)",
		// "…: a novel", "…, translated by …"): every classic had two such records, so its duplicates
		// were never merged
		if i < c.RefCut && fullKey(g.dTitle+" "+g.dSub) != fullKey(mk) && !editionNote(g.dTitle, g.dSub, mk) {
			heads[k]++
		}
	}
	classic := func(g *gRec) bool {
		if g.bnfOnly || len(g.authors) == 0 {
			return false
		}
		ar := d.authors[g.authors[0]]
		return ar != nil && ar.hasBorn && ar.born < 1900
	}
	// (1) named parts
	for j, w := range final {
		a := firstAuthor(w)
		// round 5 (title_merge): a volume row without a year is still a volume ("Les Miserables Volume of 2")
		noYear := w.year == 0 && c.mergeTitles() && display.VolTag(w.dTitle, w.dSub) != ""
		if a == "" || w.drop != "" || w.year == 0 && !noYear || w.ownName != "" {
			continue
		}
		// fix round 2: a tome of a classic under the book's own title ("Les Misérables: Fantine",
		// "Les Miserables, 3 Bde., Tome.3, Gavroche", "Les Miserables Volume of 2"): the best-ranked
		// work by the same author whose whole title starts the part's, by an author born before
		// 1900, no older than the book and less read; the part has a subtitle with part evidence in
		// its editions, or a volume number
		if !w.bnfOnly && w.form != "graphic" && !listTitleRe.MatchString(w.dTitle) {
			{
				fk := fullKey(w.dTitle)
				merged := false
				for _, key := range []string{display.MainKey(w.dTitle), firstWordsKey(fk)} {
					i, ok := disp[ak{a, key}]
					if !ok || i >= j {
						continue
					}
					r := final[i]
					rf := fullKey(r.dTitle)
					if r.drop != "" || r.mergedTo != nil || r.ownName != "" || !classic(r) || w.readersMax > r.readersMax || marked(r) ||
						display.VolTag(r.dTitle, r.dSub) != "" || cutPartRe.MatchString(r.dTitle) || len(rf) < 4 {
						continue
					}
					if r.year > 0 && w.year < r.year && !noYear {
						continue
					}
					// a volume needs a part word or a trailing Roman numeral: a bare number is often a
					// year or another book ("The Book of Enoch - 1821", "Synergetics 2")
					vol := display.VolTag(w.dTitle, w.dSub) != "" && (partNumRe.MatchString(dedupe.Fold(w.dTitle+" "+w.dSub)) ||
						bdeRe.MatchString(fk) || romanTailRe.MatchString(fk))
					sameT := fk == rf && strings.TrimSpace(w.dSub) != "" && !editionNote(w.dTitle, w.dSub, w.dTitle)
					// a longer title needs the book itself published in tomes: "Les Jalna, tome 1"
					// and "Biggles, tome 7" are books of a series named after the first one
					longer := strings.HasPrefix(fk, rf+" ") && vol && selfParts(d, r)
					if sbTrace != nil && sbTrace.MatchString(w.dTitle) {
						c.Logf("  trace tome: #%d %q: %q -> #%d %q: vol %v sameT %v longer %v", j+1, w.dTitle, w.dSub, i+1, r.dTitle, vol, sameT, longer)
					}
					// or the subtitle is the title of another work by the author whose editions name the
					// book with a part word ("Fantine": "Les misérables, tome 1 : Fantine")
					// or a small record dated the book's own pre-1900 year: a catalogued part
					// ("Les Misérables: Marius", 1862, 2 editions)
					oldSame := r.year >= 1700 && r.year < 1900 && w.year == r.year && len(w.members) == 1 && w.edCount <= 3
					namedPart := func() bool {
						pi, ok := disp[ak{a, display.MainKey(w.dSub)}]
						return ok && pi != j && pi != i && partEvidence(d, final[pi], display.MainKey(r.dTitle))
					}
					if !(sameT && (vol || partEvidence(d, w, display.MainKey(r.dTitle)) || partNamedBy(d, r, w.dSub) || namedPart() || oldSame) || longer) {
						continue
					}
					if noYear && staysAdapted(c, d, r, w) {
						continue
					}
					mergeInto(d, r, w, false)
					w.mergedTo = r
					w.dropReason = "tome of #" + fmt.Sprint(i+1)
					st["tome of a classic merged into its book"]++
					note("tome of a classic", fmt.Sprintf("#%d %q: %q (%d) -> #%d %q (%d)", j+1, w.dTitle, w.dSub, w.year, i+1, r.dTitle, r.year))
					merged = true
					break
				}
				if merged {
					continue
				}
			}
		}
		if marked(w) || noYear {
			continue
		}
		cands := []string{w.rawEN, w.rawFR}
		for _, x := range w.alts {
			cands = append(cands, x.Title)
		}
		for _, t := range cands {
			if t == "" {
				continue
			}
			rk := display.MainKey(t)
			i, ok := disp[ak{a, rk}]
			if !ok || i >= j {
				continue
			}
			r := final[i]
			if r.drop != "" || r.year == 0 || r.ownName != "" || marked(r) || rk == display.MainKey(w.dTitle) || w.readersMax > r.readersMax {
				continue
			}
			// the book is a whole: not itself a volume ("Tales from the Pizzaplex #4"), not a series
			// name ("Spooksville - Night of the vampire"), no subtitle part in its title
			if display.VolTag(r.dTitle, r.dSub) != "" || cutPartRe.MatchString(r.dTitle) {
				continue
			}
			dy := w.year - r.year
			if dy != 0 && !(classic(w) && (dy == 1 || dy == -1)) {
				continue
			}
			if !partEvidence(d, w, rk) {
				continue
			}
			mergeInto(d, r, w, false)
			w.mergedTo = r
			w.dropReason = "part of #" + fmt.Sprint(i+1)
			st["named part merged into its book"]++
			note("named part", fmt.Sprintf("#%d %q (%d) -> #%d %q (%d)", j+1, w.dTitle, w.year, i+1, r.dTitle, r.year))
			break
		}
	}
	// (2) a translated title shared by two works of one author is a series name ("Le trône de fer"
	// on A Game of Thrones and A Clash of Kings). Fix round 2: only works within N_ref count, a work
	// whose own display title is that title (or starts with it: "Gatsby le Magnifique Illustrée") is
	// an edition of the same book, not another volume, and works with the same display title count
	// once (duplicates step 3 merges); two distinct other books are needed.
	tx := map[ak][]*gRec{}
	for i, g := range final {
		if i >= c.RefCut || g.drop != "" || firstAuthor(g) == "" {
			continue
		}
		seen := map[string]bool{}
		for _, t := range []string{g.titleEN, g.titleFR} {
			if k := display.MainKey(t); t != "" && !seen[k] {
				seen[k] = true
				tx[ak{firstAuthor(g), k}] = append(tx[ak{firstAuthor(g), k}], g)
			}
		}
	}
	for k, gs := range tx {
		if len(gs) < 2 {
			continue
		}
		books := map[string]bool{}
		for _, g := range gs {
			dk := fullKey(g.dTitle)
			if mk := display.MainKey(g.dTitle); mk == k.k || strings.HasPrefix(mk, k.k+" ") || strings.HasPrefix(dk, k.k+" ") {
				continue
			}
			books[strings.ReplaceAll(dk, " ", "")] = true
		}
		if len(books) < 2 {
			st["shared translated title kept: one book"]++
			continue
		}
		// a work read 10 times more than every other keeps it: it is that book's translation and
		// the others carry it by mistake (Treasure Island and "L'île au trésor")
		var top *gRec
		for _, g := range gs {
			if top == nil || g.readersMax > top.readersMax {
				top = g
			}
		}
		for _, g := range gs {
			if g != top && 10*g.readersMax > top.readersMax {
				top = nil
				break
			}
		}
		for _, g := range gs {
			if display.MainKey(g.dTitle) == k.k {
				continue
			}
			if g == top {
				st["shared translated title kept on a much more read work"]++
				continue
			}
			if sbTrace != nil && sbTrace.MatchString(g.dTitle) {
				c.Logf("  trace same-book: #%d %q shares %q with %d works", pos[g]+1, g.dTitle, k.k, len(gs))
			}
			if display.MainKey(g.titleEN) == k.k {
				g.titleEN = ""
				st["title_en removed: shared by works of one author"]++
			}
			if display.MainKey(g.titleFR) == k.k {
				g.titleFR = ""
				st["title_fr removed: shared by works of one author"]++
			}
			note("shared title", fmt.Sprintf("#%d %q: %q", pos[g]+1, g.dTitle, k.k))
		}
	}
	// (3) the same book under one title in one language
	type tk struct {
		a    string
		k    string
		lang int
	}
	// titles compare whole and without spaces ("To kill a Mocking Bird" = "To Kill a Mockingbird")
	tkey := func(t string) string { return strings.ReplaceAll(fullKey(t), " ", "") }
	idx := map[tk]int{}
	titles := func(g *gRec) []struct {
		t    string
		lang int
	} {
		return []struct {
			t    string
			lang int
		}{{g.dTitle, g.dispLang}, {g.titleEN, 1}, {g.titleFR, 2}}
	}
	for i, g := range final {
		a := firstAuthor(g)
		if a == "" || g.drop != "" || marked(g) {
			continue
		}
		for _, x := range titles(g) {
			k := tk{a, tkey(x.t), x.lang}
			if x.t == "" || !usable(fullKey(x.t)) {
				continue
			}
			if _, ok := idx[k]; !ok {
				idx[k] = i
			}
		}
	}
	for j, w := range final {
		a := firstAuthor(w)
		if a == "" || w.drop != "" || marked(w) {
			continue
		}
		for _, x := range titles(w) {
			if x.t == "" {
				continue
			}
			i, ok := idx[tk{a, tkey(x.t), x.lang}]
			if !ok || i >= j {
				continue
			}
			r := final[i]
			for r.mergedTo != nil {
				r = r.mergedTo
			}
			if r.drop != "" || r == w || apart(r, w) {
				continue
			}
			translation := w.dispLang != r.dispLang && w.dispLang != 0 && r.dispLang != 0
			// a series name (two or more other books in N_ref go on after it) is not one book, unless
			// both records carry the whole title and no subtitle (fix round 2)
			series := heads[ak{a, display.MainKey(x.t)}] >= 2 &&
				!(fullKey(w.dTitle) == fullKey(r.dTitle) && strings.TrimSpace(w.dSub) == "" && strings.TrimSpace(r.dSub) == "")
			why := ""
			switch {
			case series:
				why = "series name"
			case ownVolTag(r) != ownVolTag(w):
				why = "volume differs"
			case !subsCompatible(ownSub(w), ownSub(r)):
				why = "subtitles differ"
			case w.year > 0 && r.year > 0 && w.year < r.year-1:
				why = "older than the book"
			case !translation && w.year > 0 && r.year >= 1950 && w.year > r.year+1 && !edYearNear(d, w, r.year) &&
				!(w.edCount <= 3 && heads[ak{a, display.MainKey(x.t)}] == 0 && 10*w.readersMax <= r.readersMax && strings.TrimSpace(w.dSub) == ""):
				// fix round 3: a tiny record (3 editions or fewer, a tenth of the readers, no subtitle)
				// of a book that is no series name is a late duplicate (A Thousand Splendid Suns 2015,
				// A Clash of Kings 2023, Norwegian Wood 1990), not another volume
				// fix round 2: not when one of its editions is dated the book's year (the year rule
				// may have set aside that lone record: "To kill a Mocking Bird", 1960 edition)
				why = "a later modern record in the same language (another volume?)"
			}
			if sbTrace != nil && (sbTrace.MatchString(w.dTitle) || sbTrace.MatchString(r.dTitle)) {
				c.Logf("  trace same-book: #%d %q -> #%d %q: %q", j+1, w.dTitle, pos[r]+1, r.dTitle, why)
			}
			if why != "" {
				st["same title, kept apart: "+why]++
				continue
			}
			mergeInto(d, r, w, translation)
			w.mergedTo = r
			w.dropReason = "same book as #" + fmt.Sprint(pos[r]+1)
			kind := "same book"
			if translation {
				kind = "translation"
			}
			st[kind+" merged"]++
			if j < c.RefCut {
				st[kind+" merged (position <= N_ref)"]++
			}
			note(kind, fmt.Sprintf("#%d %q (%d) -> #%d %q (%d)", j+1, w.dTitle, w.year, pos[r]+1, r.dTitle, r.year))
			break
		}
	}
	kept := final[:0]
	for _, g := range final {
		if g.drop == "" {
			kept = append(kept, g)
		}
	}
	for _, g := range kept {
		setDispLang(d, g)
	}
	return kept, st, ex
}

// ---------------------------------------------------------------- display language (M12)

// setDispLang: the language of the display title, for best_isbn (spec 4.9): the switch language;
// else French for BnF-only works; else the language whose editions carry the display title most;
// else French when the title reads French, English otherwise.
func setDispLang(d *candData, g *gRec) {
	switch {
	case g.switched && g.switchLang == "fr":
		g.dispLang = 2
		return
	case g.switched && g.switchLang == "en":
		g.dispLang = 1
		return
	case g.bnfOnly:
		g.dispLang = 2
		return
	}
	dk := display.MainKey(g.dTitle)
	en, fr := 0, 0
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if e.lang&3 == 0 || display.MainKey(display.JoinPrefix(e.prefix, e.title)) != dk {
				continue
			}
			if e.lang&1 != 0 {
				en++
			}
			if e.lang&2 != 0 {
				fr++
			}
		}
	}
	switch {
	case fr > en:
		g.dispLang = 2
	case en > fr:
		g.dispLang = 1
	case display.Frenchish(g.dTitle):
		g.dispLang = 2
	default:
		g.dispLang = 1
	}
}

var _ = sort.Ints
var _ = genre.Load
