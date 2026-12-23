package build

// Fix round 3 (the third review of round 4): alternative titles, translated titles in search,
// same-book merges through an alternative title, and display-title clean-up.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/rules/display"
)

// authorKey: the folded display name of the first author ("" = none); duplicate author records
// (one person, two ids) share it.
func authorKey(d *candData, g *gRec) string {
	n := g.bnfAuthor
	if !g.bnfOnly && len(g.authors) > 0 {
		n = d.dispName(g.authors[0])
	}
	return display.Fold(display.StripParens(n))
}

type akT struct{ a, k string }

// orTitleRe: "Title; or, Subtitle" / "Title, or the Subtitle".
var orTitleRe = regexp.MustCompile(`(?i)[;,:]\s*or\b`)

// articleOnly: a title that is only articles ("The", "Le", "L'"): a cut-off alt title.
func articleOnly(t string) bool {
	f := strings.Fields(dedupe.Fold(t))
	for _, w := range f {
		if !articleWords[w] {
			return false
		}
	}
	return true
}

var articleWords = map[string]bool{"the": true, "a": true, "an": true, "le": true, "la": true, "les": true, "l": true,
	"un": true, "une": true, "des": true, "du": true, "de": true, "der": true, "die": true, "das": true, "el": true,
	"los": true, "las": true, "il": true, "lo": true, "gli": true, "o": true, "os": true}

// altSameBook (fix round 3, M11 after same_book): a small record whose display title is an
// English or French title of a much more read work by the same first author is that book
// ("Nineteen Eighty-Four", 2017, 1 edition -> 1984). Guards: the record has no volume, list or
// graphic marker, compatible subtitles, at most altDupEds editions and a tenth of the book's
// readers, and no better-ranked work of that author has its title as main title (step 3 of
// same_book merges exact titles).
const altDupEds = 100

func altSameBook(c *Config, d *candData, final []*gRec) ([]*gRec, map[string]int, []string) {
	st := map[string]int{}
	var ex []string
	type altRef struct {
		i     int
		trans bool // the key is the work's title_en / title_fr
		head  bool // the head of a classic's "Title; or, Subtitle"
		lang  int  // the alt title's language bits (1 English, 2 French)
	}
	main := map[akT]int{}
	alt := map[akT]altRef{}
	for i, g := range final {
		a := authorKey(d, g)
		if a == "" || g.drop != "" {
			continue
		}
		if k := fullKey(g.dTitle); k != "" {
			if _, ok := main[akT{a, k}]; !ok {
				main[akT{a, k}] = i
			}
		}
		put := func(k string, trans, head bool, lang int) {
			if k == "" || k == fullKey(g.dTitle) || dedupe.IsGeneric(k) || display.IsGeneric(k) {
				return
			}
			// short keys ("Ça") only as a translated title
			if len(k) < 4 && !trans {
				return
			}
			if _, ok := alt[akT{a, k}]; !ok {
				alt[akT{a, k}] = altRef{i, trans, head, lang}
			}
		}
		put(fullKey(g.titleEN), true, false, 1)
		put(fullKey(g.titleFR), true, false, 2)
		// the head of a "Title; or, Subtitle" form ("Frankenstein; or, The Modern
		// Prometheus" holds "Frankenstein")
		if h := fullKey(display.MainKey(g.dTitle)); len(h) >= 4 && orTitleRe.MatchString(g.dTitle) {
			put(h, false, true, 0)
		}
		for _, x := range g.alts {
			if x.Lang&3 != 0 {
				put(fullKey(x.Title), false, false, x.Lang&3)
			}
		}
	}
	marked := func(g *gRec) bool {
		return display.HasMarker(g.dTitle) || g.form == "graphic" || listTitleRe.MatchString(g.dTitle) ||
			display.VolTag(g.dTitle, g.dSub) != ""
	}
	for j, w := range final {
		a := authorKey(d, w)
		if a == "" || w.drop != "" || w.bnfOnly || marked(w) {
			continue
		}
		k := fullKey(w.dTitle)
		ref, ok := alt[akT{a, k}]
		if !ok || ref.i >= j {
			continue
		}
		if m, ok := main[akT{a, k}]; ok && m != j {
			continue
		}
		i := ref.i
		r := final[i]
		for r.mergedTo != nil {
			r = r.mergedTo
		}
		// the head of "Frankenstein; or, The Modern Prometheus" is that book whatever its size
		// ("Frankenstein; or, The Modern Prometheus" is no list: its ";" is the "or" form)
		rMarked := marked(r)
		if ref.head {
			rMarked = display.HasMarker(r.dTitle) || r.form == "graphic" || display.VolTag(r.dTitle, r.dSub) != ""
		}
		if r == w || r.drop != "" || r.ownName != "" || w.ownName != "" || rMarked || !subsCompatible(w.dSub, r.dSub) ||
			!ref.head && (w.edCount > altDupEds || 10*w.readersMax > r.readersMax) || ref.head && w.edCount >= r.edCount {
			continue
		}
		if w.year > 0 && r.year > 0 && w.year < r.year-1 {
			continue
		}
		translation := w.dispLang != r.dispLang && w.dispLang != 0 && r.dispLang != 0
		// an alt title can name another book (a combined edition: "Rhetoric" on The Metaphysics,
		// "The Arctic Incident" on Artemis Fowl): in one language the two titles must be spellings
		// of one title ("Thus Spoke"/"Thus Spake Zarathustra", "Tragedy of Hamlet, Prince of
		// Denmark"/"Hamlet"); across languages the key must be a translated title, or an English or
		// French alt title in w's language
		why := ""
		similar := similarTitles(k, fullKey(r.dTitle))
		switch {
		case ref.head:
			why = "head of the title"
		case ref.trans && (translation || similar):
			why = "translated title"
		case translation && ref.lang&w.dispLang != 0:
			why = "alt title in another language"
		case similar:
			why = "spelling"
		default:
			st["kept apart: alt title of another book?"]++
			continue
		}
		mergeInto(d, r, w, translation)
		w.mergedTo = r
		w.dropReason = "same book as #" + fmt.Sprint(i+1) + " (" + why + ")"
		st["merged: "+why]++
		if len(ex) < 40 {
			ex = append(ex, fmt.Sprintf("#%d %q (%d, %d eds) -> #%d %q (%d): %s", j+1, w.dTitle, w.year, w.edCount, i+1, r.dTitle, r.year, why))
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

// similarTitles: one folded title contains the other as whole words, or they differ by at most
// a sixth of their letters (spaces removed).
func similarTitles(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	// numbers written out ("Nineteen Eighty-Four" = "1984")
	if na, nb := numKey(a), numKey(b); na != a || nb != b {
		if na == nb {
			return true
		}
		a, b = na, nb
	}
	if strings.Contains(" "+a+" ", " "+b+" ") || strings.Contains(" "+b+" ", " "+a+" ") {
		return true
	}
	x, y := []rune(strings.ReplaceAll(a, " ", "")), []rune(strings.ReplaceAll(b, " ", ""))
	n := len(x)
	if len(y) > n {
		n = len(y)
	}
	return 6*levenshtein(x, y) <= n
}

func levenshtein(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := prev[j-1]
			if a[i-1] != b[j-1] {
				c++
			}
			if prev[j]+1 < c {
				c = prev[j] + 1
			}
			if cur[j-1]+1 < c {
				c = cur[j-1] + 1
			}
			cur[j] = c
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// altCleanup (fix round 3, M12 before the master is written):
//   - title_fr and title_en become alt titles (and so FTS titles): "Le crime de l'Orient-Express"
//     was shown but not findable;
//   - an alt title that is only an article ("The", "Le") is dropped;
//   - an alt title (or FTS-only series title) that is the display title of another kept work by
//     the same first author is dropped: The Odyssey held "The Iliad", A Midsummer Night's Dream
//     "Much Ado About Nothing", The Gunslinger "The Dark Tower", so typing that title showed the
//     wrong book first.
func altCleanup(d *candData, final []*gRec) (map[string]int, []string) {
	st := map[string]int{}
	var ex []string
	owner := map[akT]*gRec{}
	for _, g := range final {
		a := authorKey(d, g)
		if a == "" {
			continue
		}
		k := fullKey(g.dTitle)
		if k == "" {
			continue
		}
		if _, ok := owner[akT{a, k}]; !ok {
			owner[akT{a, k}] = g
		}
	}
	for i, g := range final {
		a := authorKey(d, g)
		own := fullKey(g.dTitle)
		stolen := func(t string) bool {
			if a == "" {
				return false
			}
			k := fullKey(t)
			o, ok := owner[akT{a, k}]
			// a far less read record under that title in another language, or a tiny one, is a
			// translation or duplicate record of this book ("Ça" beside It), not another book: the
			// alt title stays. A real book of its own stays its title's owner however little read
			// (Aristotle's "Rhetoric", 19 editions, beside The Metaphysics and Poetics)
			if !ok || o == g || k == own {
				return false
			}
			small := 10*o.readersMax < g.readersMax && (o.dispLang != g.dispLang && o.dispLang != 0 || o.edCount <= 3)
			return !small
		}
		var keep []display.Alt
		seen := map[string]bool{dedupe.Fold(g.dTitle): true}
		for _, x := range g.alts {
			f := dedupe.Fold(x.Title)
			switch {
			case seen[f]:
				continue
			case articleOnly(x.Title):
				st["article-only alt title dropped"]++
				continue
			case stolen(x.Title):
				st["alt title of another work by the author dropped"]++
				if len(ex) < 40 && i < 20000 {
					ex = append(ex, fmt.Sprintf("#%d %q: alt %q is #%d's title", i+1, g.dTitle, x.Title, idxOf(final, owner[akT{a, fullKey(x.Title)}])+1))
				}
				continue
			}
			seen[f] = true
			keep = append(keep, x)
		}
		for _, t := range []struct {
			s    string
			lang int
		}{{g.titleFR, 2}, {g.titleEN, 1}} {
			f := dedupe.Fold(t.s)
			if t.s == "" || seen[f] || articleOnly(t.s) {
				continue
			}
			if stolen(t.s) {
				// the title of another book by the author that was not merged: a series name or a
				// sibling's title ("Six of Crows" on Crooked Kingdom, "Diary of a Wimpy Kid" on Dog
				// Days), wrong to show as this book's translated title
				st["title_fr/title_en removed: another work's title"]++
				if t.lang == 2 {
					g.titleFR = ""
				} else {
					g.titleEN = ""
				}
				continue
			}
			seen[f] = true
			keep = append(keep, display.Alt{Title: t.s, Lang: t.lang})
			st["title_fr/title_en added as alt title"]++
		}
		g.alts = keep
		var fx []string
		for _, t := range g.ftsExtra {
			if stolen(t) {
				st["fts series title of another work dropped"]++
				continue
			}
			fx = append(fx, t)
		}
		g.ftsExtra = fx
	}
	return st, ex
}

func idxOf(final []*gRec, g *gRec) int {
	for i, x := range final {
		if x == g {
			return i
		}
	}
	return -1
}

// ---------------------------------------------------------------- display title clean-up (M7)

var (
	// junk descriptors in brackets: audio formats, "[12 stories]", "[novel]", "[by]"
	junkBracketRe = regexp.MustCompile(`(?i)\s*\[(?:[^\]]*\b(?:cd|cds|audio|audiobook|unabridged|abridged|cassettes?|mp3|tape)\b[^\]]*|\d+ (?:stories|tales|works|novels|novellas)\b[^\]]*|novel|by)\]|\s*\((?:[^)]*\b(?:audio|audiobook|unabridged|abridged|cassettes?|cd|cds|mp3|large print)\b[^)]*)\)`)
	// a bracketed date and whatever follows ("[Jul 04, 2013] Keller, Gary and Papasan, Jay")
	junkDateRe = regexp.MustCompile(`(?i)\s*\[(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]* \d{1,2}, \d{4}\].*$`)
	// a trailing series note: "(Mickey Haller #1)", "(Book 2, The Septimus Heap series)"
	seriesParenRe = regexp.MustCompile(`(?i)\s*\((?:[^()]*(?:#\s*\d|\bbook\s+\d|\bseries\b|\bvol\.?\s*\d)[^()]*)\)\s*$`)
	spacesRe      = regexp.MustCompile(`\s+`)
)

// cleanJunk removes audio, date and count descriptors from a display title.
func cleanJunk(t string) string {
	x := junkDateRe.ReplaceAllString(t, "")
	x = junkBracketRe.ReplaceAllString(x, "")
	x = strings.TrimSpace(spacesRe.ReplaceAllString(x, " "))
	if x == "" {
		return t
	}
	return x
}

// edTitleCount is one written form of an edition title and its count.
type edTitleCount struct {
	key  string
	form string
	n    int
}

// fixDisplayTitle (fix round 3): the work record's title is junk ("Flyte [UNABRIDGED CD]
// (Audiobook) (Book 2, The Septimus Heap series)", "The Adventures of Sherlock Holmes [12 stories]")
// or names another book ("The Devotional Bible for Dads" on the Bible, 4,907 editions, 1 of them
// so titled). titles are the English/French edition titles (prefix joined). It returns the new
// display title, or "" for no change.
//   - junk descriptors are removed;
//   - a trailing series note goes when the rest is the commonest edition title;
//   - with 50+ editions, when at most 1 in 400 carries the title and one edition title has 15%,
//     that title (its commonest written form) is shown.
func fixDisplayTitle(cur string, titles []string) string {
	key := fullKey
	cnt := map[string]int{}
	forms := map[string]map[string]int{}
	tot := 0
	for _, t := range titles {
		k := key(t)
		if k == "" {
			continue
		}
		cnt[k]++
		if forms[k] == nil {
			forms[k] = map[string]int{}
		}
		forms[k][strings.TrimSpace(spacesRe.ReplaceAllString(t, " "))]++
		tot++
	}
	topK, topN := "", 0
	for k, n := range cnt {
		if n > topN || n == topN && k < topK {
			topK, topN = k, n
		}
	}
	form := func(k string) string {
		b, bn := "", 0
		for f, n := range forms[k] {
			if n > bn || n == bn && f < b {
				b, bn = f, n
			}
		}
		return b
	}
	nt := cleanJunk(cur)
	if m := seriesParenRe.FindStringIndex(nt); m != nil && topN >= 2 && key(nt[:m[0]]) == topK {
		nt = strings.TrimSpace(nt[:m[0]])
	}
	if tot >= 50 && cnt[key(nt)]*400 < tot && topN*100 >= 15*tot && topK != key(nt) {
		nt = form(topK)
	}
	if nt == cur {
		return ""
	}
	return nt
}

// ---------------------------------------------------------------- genres (M9)

// novelOnly: genres a novel does not have; they come from one subject tag or an adaptation
// ("Notre Dame de Paris": Poetry first; "These Old Shades": Short Story Collections; "The Girl on
// the Train": Plays from the stage version).
var notForNovels = map[string]bool{"Poetry": true, "Epic Poetry": true, "Short Story Collections": true, "Plays": true}

// genreFix3 (fix round 3): per-work overrides (genre/data/genre_overrides.tsv), then the genres a
// novel cannot have are dropped from works whose form is "novel" while another genre remains.
func genreFix3(all []*gRec, over map[uint32][]string, known map[string]bool, keep func(g *gRec, x string) bool) map[string]int {
	st := map[string]int{}
	for _, g := range all {
		if gs, ok := over[g.ol]; ok && !g.bnfOnly {
			var ng []string
			var sc []float64
			for k, x := range gs {
				if known[x] {
					ng = append(ng, x)
					sc = append(sc, float64(30-2*k))
				}
			}
			if len(ng) > 0 {
				g.genres, g.gscores = ng, sc
				if g.genreSrc == 0 || g.genreSrc == 3 {
					g.genreSrc = 1
				}
				st["overridden"]++
			}
			continue
		}
		if g.form != "novel" || g.fiction != "fiction" || len(g.genres) < 2 {
			continue
		}
		var ng []string
		var sc []float64
		for k, x := range g.genres {
			if notForNovels[x] && !keep(g, x) { // round 5: keep = keepFormTag, never by default
				continue
			}
			ng = append(ng, x)
			if k < len(g.gscores) {
				sc = append(sc, g.gscores[k])
			}
		}
		if len(ng) > 0 && len(ng) < len(g.genres) {
			g.genres, g.gscores = ng, sc
			st["poetry/stories/plays dropped from a novel"]++
		}
	}
	return st
}

// ---------------------------------------------------------------- late omnibus (M11)

var (
	lateSplitRe = regexp.MustCompile(`\s+/\s+|\s*;\s*`)
	lateAmpRe   = regexp.MustCompile(`\s+&\s+`)
	lateParenRe = regexp.MustCompile(`\(([^()]*)\)`)
	// genericHeadRe: the head of a collection named by its form ("Works", "Seven Plays", "Three
	// Screenplays", "The Comedies. Volume II", "Asimov Chronicles. Volume Three", "Stories from
	// Shakespeare"), not a book of its own ("The Forsyte Saga", "Dead Man's Mirror")
	genericHeadRe = regexp.MustCompile(`(?i)^(the\s+)?(best of\b|stories from\b|((complete|collected|selected|major|great|early|later|famous|short|two|three|four|five|six|seven|eight|nine|ten|\d+)\s+)*(works|novels|plays|stories|tales|poems|comedies|histories|tragedies|screenplays|novellas|writings|omnibus|chronicles|collection|treasury)\b)|\b(volume|vol\.?|tome|book|part)\s+\w+\s*$|\b(comedies|histories|tragedies|plays|works)\s*$`)
)

// lateOmnibus (fix round 3, after same_book): a record whose title lists two or more books
// ("Animal Farm / Nineteen Eighty-Four", "Bonjour Tristesse & A Certain Smile", "Novels (Black
// House / Talisman)") that are other kept works by the same first author, by their display,
// translated or alternative titles, is dropped. The M10 pass misses lists whose parts only match
// through titles that same_book adds later ("Nineteen Eighty-Four" joins 1984 in M11). A part
// matches a work ranked above the record. " & " lists need every part to be such a work.
func lateOmnibus(d *candData, final []*gRec) (kept, gone []*gRec, st map[string]int, ex []string) {
	st = map[string]int{}
	idx := map[akT][]int{}
	for i, g := range final {
		a := authorKey(d, g)
		if a == "" {
			continue
		}
		seen := map[string]bool{}
		add := func(t string) {
			k := display.MainKey(t)
			// three letters are enough: both parts of a list must match ("Boy / Going Solo", "Noces / L'Été")
			if len(k) < 3 || seen[k] || display.IsGeneric(k) || dedupe.IsGeneric(k) {
				return
			}
			seen[k] = true
			idx[akT{a, k}] = append(idx[akT{a, k}], i)
		}
		add(g.dTitle)
		add(g.titleEN)
		add(g.titleFR)
		for _, x := range g.alts {
			if x.Lang&3 != 0 && !listTitleRe.MatchString(x.Title) {
				add(x.Title)
			}
		}
	}
	anyIdx := map[string]int{} // display title main key -> best-ranked work, any author
	for i, g := range final {
		k := display.MainKey(g.dTitle)
		if len(k) < 4 || display.IsGeneric(k) || dedupe.IsGeneric(k) {
			continue
		}
		if _, ok := anyIdx[k]; !ok {
			anyIdx[k] = i
		}
	}
	for j, w := range final {
		a := authorKey(d, w)
		if a == "" || w.absorbed || w.ownName != "" {
			continue
		}
		t := w.dTitle
		comma := false
		// a collection named by its form with 3+ parts in brackets ("Works (Buried Talents / ... /
		// I Am Legend / ...)", "Three Screenplays (Tender Mercies / The Trip to Bountiful / To Kill a
		// Mockingbird)", "The Comedies. Volume II (...)"): one part that is a kept work of the
		// author, or a book read 10 times more by another author, is enough
		if m := lateParenRe.FindStringSubmatchIndex(t); m != nil && genericHeadRe.MatchString(strings.TrimSpace(t[:m[0]])) {
			if ps := lateSplitRe.Split(t[m[2]:m[3]], -1); len(ps) >= 3 {
				hit := -1
				for _, p := range ps {
					k := display.MainKey(p)
					for _, i := range idx[akT{a, k}] {
						if i < j && final[i] != w && !listTitleRe.MatchString(final[i].dTitle) {
							hit = i
							break
						}
					}
					if i, ok := anyIdx[k]; hit < 0 && ok && i < j && final[i] != w && len(strings.Fields(k)) >= 2 &&
						final[i].readersMax >= 10*w.readersMax && !listTitleRe.MatchString(final[i].dTitle) {
						hit = i
					}
					if hit >= 0 {
						break
					}
				}
				if hit >= 0 {
					w.drop, w.dropReason, w.dropStage, w.dropPos = "omnibus", fmt.Sprintf("named collection of %d parts, #%d among them", len(ps), hit+1), "M11late", j+1
					st["dropped: named collection"]++
					if len(ex) < 30 {
						ex = append(ex, fmt.Sprintf("#%d %q (collection; #%d %q)", j+1, w.dTitle, hit+1, final[hit].dTitle))
					}
					continue
				}
			}
		}
		if m := lateParenRe.FindStringSubmatch(t); m != nil {
			if lateSplitRe.MatchString(m[1]) {
				t = m[1]
			} else if strings.Count(m[1], ", ") >= 2 {
				// "Brandon Sanderson's Fantasy Firsts : (the Way of Kings, Mistborn: the Final
				// Empire, Rithmatist, Alcatraz vs. the Evil Librarians)"
				t, comma = m[1], true
			}
		}
		var parts []string
		amp := false
		switch {
		case comma:
			parts = strings.Split(t, ", ")
		case lateSplitRe.MatchString(t):
			parts = lateSplitRe.Split(t, -1)
		case bareSlashList(t):
			// "Shadow and Bone/Siege and Storm/Ruin and Rising"
			parts = strings.Split(t, "/")
		case lateAmpRe.MatchString(t):
			parts, amp = lateAmpRe.Split(t, -1), true
		default:
			continue
		}
		hit := map[int]bool{}
		miss := 0
		for _, p := range parts {
			k := display.MainKey(p)
			found := false
			for _, i := range idx[akT{a, k}] {
				if i < j && final[i] != w && !listTitleRe.MatchString(final[i].dTitle) {
					hit[i] = true
					found = true
					break
				}
			}
			if !found {
				miss++
			}
		}
		if len(hit) < 2 || amp && miss > 0 {
			continue
		}
		w.drop, w.dropReason, w.dropStage, w.dropPos = "omnibus", fmt.Sprintf("late list of %d kept works", len(hit)), "M11late", j+1
		st["dropped"]++
		if len(ex) < 30 {
			ex = append(ex, fmt.Sprintf("#%d %q (%d parts kept)", j+1, w.dTitle, len(hit)))
		}
	}
	for _, g := range final {
		if g.drop == "" {
			kept = append(kept, g)
		} else {
			gone = append(gone, g)
		}
	}
	return kept, gone, st, ex
}

// ---------------------------------------------------------------- bracketed tome records (M11)

// bracketTomeRe: "It [1/2]": a record of one tome of a book, numbered "[n/m]".
var bracketTomeRe = regexp.MustCompile(`^(.*\S)\s*\[\s*(\d)\s*/\s*(\d)\s*\]$`)

var schoolEdRe = regexp.MustCompile(`(?i)^(.*[^\s,:;-])[\s,:;-]+(?:with connections|(?:and|with) related readings)$`)

// tomeRecords (fix round 3, M11 after altSameBook): a record titled "<Title> [n/m]" (m <= 6), whose
// title is the display title of a work by the same first author read at least 10 times more, is a
// tome of that book and merges into it ("It [1/2]", 2 French editions, was #2 for "it stephen
// king"). Any author: the bracketed n/m form is a library's tome numbering, not a series number.
func tomeRecords(d *candData, final []*gRec) ([]*gRec, map[string]int, []string) {
	st := map[string]int{}
	var ex []string
	main := map[akT]int{}
	for i, g := range final {
		a := authorKey(d, g)
		if a == "" || g.drop != "" {
			continue
		}
		if k := fullKey(g.dTitle); k != "" {
			if _, ok := main[akT{a, k}]; !ok {
				main[akT{a, k}] = i
			}
		}
	}
	for j, w := range final {
		// a school edition with extra texts ("Animal Farm with Connections", "Animal Farm and Related
		// Readings") is the book
		if m := schoolEdRe.FindStringSubmatch(w.dTitle); m != nil && w.drop == "" && w.dSub == "" {
			a := authorKey(d, w)
			if i, ok := main[akT{a, fullKey(m[1])}]; a != "" && ok && i < j && final[i].drop == "" && 10*w.readersMax <= final[i].readersMax {
				r := final[i]
				w.dTitle = m[1]
				mergeInto(d, r, w, false)
				w.mergedTo = r
				w.dropReason = "school edition of #" + fmt.Sprint(i+1)
				st["school edition merged into its book"]++
			}
			continue
		}
		m := bracketTomeRe.FindStringSubmatch(w.dTitle)
		if m == nil || w.drop != "" || m[3] < "2" || m[3] > "6" || m[2] > m[3] || m[2] == "0" {
			continue
		}
		a := authorKey(d, w)
		i, ok := main[akT{a, fullKey(m[1])}]
		if a == "" || !ok || i >= j {
			continue
		}
		r := final[i]
		if r.drop != "" || r.ownName != "" || 10*w.readersMax > r.readersMax || bracketTomeRe.MatchString(r.dTitle) {
			st["kept: book not read 10x more"]++
			continue
		}
		w.dTitle = m[1] // the tome's number is not an alternative title
		mergeInto(d, r, w, false)
		w.mergedTo = r
		w.dropReason = "tome of #" + fmt.Sprint(i+1)
		st["merged into its book"]++
		if len(ex) < 30 {
			ex = append(ex, fmt.Sprintf("#%d %q -> #%d %q", j+1, w.dTitle, i+1, r.dTitle))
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

// bareSlashList: a title of 2+ parts joined by "/" without spaces, every part 2 words or more
// ("Shadow and Bone/Siege and Storm/Ruin and Rising"; not "11/22/63" or "Borderlands/La Frontera").
func bareSlashList(t string) bool {
	if !strings.Contains(t, "/") || strings.Contains(t, " / ") {
		return false
	}
	ps := strings.Split(t, "/")
	if len(ps) < 2 {
		return false
	}
	for _, p := range ps {
		if len(strings.Fields(p)) < 2 {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- numbers written out

var (
	numUnits = map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9}
	numTeens = map[string]int{"ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15,
		"sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19}
	numTens = map[string]int{"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90}
)

// numKey writes runs of English number words in a folded title as digits: a run of two pairs is a
// year ("nineteen eighty four" -> "1984"), one pair a number ("twenty one" -> "21"). Other runs
// ("one hundred") stay as they are.
func numKey(k string) string {
	t := strings.Fields(k)
	var out []string
	for i := 0; i < len(t); {
		// read up to two pairs: teen | tens [unit] | unit
		var pairs []int
		j := i
		for len(pairs) < 2 && j < len(t) {
			if v, ok := numTeens[t[j]]; ok {
				pairs = append(pairs, v)
				j++
			} else if v, ok := numTens[t[j]]; ok {
				if j+1 < len(t) && numUnits[t[j+1]] > 0 {
					v += numUnits[t[j+1]]
					j++
				}
				pairs = append(pairs, v)
				j++
			} else if v, ok := numUnits[t[j]]; ok && len(pairs) == 0 {
				pairs = append(pairs, v)
				j++
				break
			} else {
				break
			}
		}
		switch {
		case len(pairs) == 2 && pairs[0] >= 10:
			out = append(out, fmt.Sprintf("%d%02d", pairs[0], pairs[1]))
			i = j
		case len(pairs) == 1 && j-i >= 1 && (pairs[0] >= 10 || j-i == 1):
			out = append(out, fmt.Sprint(pairs[0]))
			i = j
		default:
			out = append(out, t[i])
			i++
		}
	}
	return strings.Join(out, " ")
}

// ---------------------------------------------------------------- translated-title pairs (M11)

// transTitleMerge (fix round 3, restart; M11 after tomeRecords): a work whose title_en (title_fr)
// is the display title of another work by the same first author, shown in that language while the
// work itself is shown in another language, is the same book in translation: the lower-ranked
// record merges into the higher-ranked one. Examples: "Crónica de una muerte anunciada" /
// "Chronicle of a Death Foretold", "Der Tod in Venedig" / "Death in Venice", "Paradise Lost" / "Le
// paradis perdu", "Les confidences d'Arsène Lupin" / "The Confessions of Arsène Lupin". Before, the
// translated title was neither merged nor searchable (it is another work's title). Guards: neither
// record has a volume, list or graphic marker, their subtitles are compatible, and the translated
// title is no series name (a series name shared by two works was removed earlier: "Dog Days" ->
// "Diary of a Wimpy Kid" is shown in English like Dog Days itself, so it never qualifies).
func transTitleMerge(d *candData, final []*gRec) ([]*gRec, map[string]int, []string) {
	st := map[string]int{}
	var ex []string
	pos := map[*gRec]int{}
	owner := map[akT]*gRec{}
	for i, g := range final {
		pos[g] = i
		a := authorKey(d, g)
		k := fullKey(g.dTitle)
		if a == "" || k == "" || g.drop != "" {
			continue
		}
		if _, ok := owner[akT{a, k}]; !ok {
			owner[akT{a, k}] = g
		}
	}
	marked := func(g *gRec) bool {
		return display.HasMarker(g.dTitle) || g.form == "graphic" || listTitleRe.MatchString(g.dTitle) ||
			display.VolTag(g.dTitle, g.dSub) != ""
	}
	for _, g := range final {
		if g.drop != "" || g.bnfOnly || marked(g) {
			continue
		}
		a := authorKey(d, g)
		if a == "" {
			continue
		}
		for _, t := range []struct {
			s    string
			lang int
		}{{g.titleEN, 1}, {g.titleFR, 2}} {
			if t.s == "" || g.drop != "" {
				continue
			}
			k := fullKey(t.s)
			// dispLang falls back to English for a title in neither language ("Crónica de una muerte
			// anunciada"): what counts is that (almost) no edition in that language carries the
			// display title; Dog Days's English editions do
			dk := fullKey(g.dTitle)
			nd, nt := langTitleCounts(d, g, dk, k, t.lang)
			if g.dispLang == t.lang && (nt == 0 || 10*nd > nt) {
				continue
			}
			// a longer title in the same language is another book ("Literature, A Portable Anthology" /
			// "Literature"; "Vendredi ou les Limbes du Pacifique" / "Vendredi ou la vie sauvage")
			if strings.HasPrefix(dk, k+" ") || t.lang == 2 && display.Frenchish(g.dTitle) {
				continue
			}
			o, ok := owner[akT{a, k}]
			if !ok || o == g || o.drop != "" || o.dispLang != t.lang || marked(o) || !subsCompatible(g.dSub, o.dSub) ||
				dedupe.IsGeneric(k) || display.IsGeneric(k) || len(k) < 4 {
				continue
			}
			hi, lo := g, o
			if pos[o] < pos[g] {
				hi, lo = o, g
			}
			for hi.mergedTo != nil {
				hi = hi.mergedTo
			}
			if hi == lo || hi.drop != "" || apart(hi, lo) {
				continue
			}
			mergeInto(d, hi, lo, false)
			// one book: the earlier year of the two records, when it is not a single edition's
			// (Les Prophéties 1668 beside "The Complete Prophecies of Nostradamus" 1949) nor a century
			// typed for "unknown" ("1800" on a record of The Count of Monte Cristo)
			if lo.year != 0 && lo.year%100 != 0 && lo.year < hi.year && lo.yearKind == hi.yearKind && lo.edCount >= 2 {
				hi.year = lo.year
				st["earlier year taken"]++
			}
			// a title in neither English nor French gives way to the translated one
			if hi == g && !hi.switched && 10*nd <= nt && foreignTitle(d, hi, 3-t.lang) {
				old := hi.dTitle
				hi.dTitle, hi.dSub = lo.dTitle, "" // not the smaller record's subtitle ("and Seven Other Stories")
				hi.switched, hi.switchLang, hi.dispLang = true, map[int]string{1: "en", 2: "fr"}[t.lang], t.lang
				if t.lang == 1 {
					hi.titleEN = ""
				} else {
					hi.titleFR = ""
				}
				if len(hi.alts) >= 5 {
					hi.alts = hi.alts[:4]
				}
				hi.alts = append(hi.alts, display.Alt{Title: old})
				st["shown under the translated title"]++
			}
			lo.mergedTo = hi
			lo.dropReason = "translation of #" + fmt.Sprint(pos[hi]+1) + " (translated title)"
			st["merged"]++
			if len(ex) < 40 {
				ex = append(ex, fmt.Sprintf("#%d %q -> #%d %q (title_%s %q)", pos[lo]+1, lo.dTitle, pos[hi]+1, hi.dTitle,
					map[int]string{1: "en", 2: "fr"}[t.lang], t.s))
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

// langTitleCounts: g's editions in lang (1 English, 2 French) titled a, and titled b (full keys).
func langTitleCounts(d *candData, g *gRec, a, b string, lang int) (na, nb int) {
	if g.bnfOnly {
		return 0, 0
	}
	for _, m := range g.members {
		for _, e := range d.ws[m].eds {
			if int(e.lang) != lang { // bilingual editions do not count
				continue
			}
			switch fullKey(display.JoinPrefix(e.prefix, e.title)) {
			case a:
				na++
			case b:
				nb++
			}
		}
	}
	return na, nb
}

// foreignTitle: g's display title does not look French and no edition in lang carries it.
func foreignTitle(d *candData, g *gRec, lang int) bool {
	n, _ := langTitleCounts(d, g, fullKey(g.dTitle), "", lang)
	return n == 0 && !g.bnfOnly && !display.Frenchish(g.dTitle)
}
