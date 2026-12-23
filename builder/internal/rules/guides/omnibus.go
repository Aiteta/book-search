package guides

// Omnibus and box-set records (spec: research/droprules/guides-omnibus/REPORT.md §4).
//
// Three kinds, read from the canonical work's title and subtitle only (edition titles are used to
// find components, never to call a work an omnibus: The Lord of the Rings has box-set editions
// but is the one book):
//   P  packaging: box set, boxed set, books 1-3, omnibus, bundle, 3-in-1, coffret, l'intégrale,
//      tomes 1 à 3, "the complete X series".
//   S  a series word ending the main title: "The Foundation Trilogy", "Fifty Shades of Grey, a
//      Trilogy", "Kristin Lavransdatter Trilogy" (never a series note: "Matched (Matched Trilogy,
//      Book 1)", "Forged by Fire: Hazelwood High Trilogy").
//   L  a list of two or more titles of other works by the same author: "Works (Hitch Hiker's
//      Guide … / Restaurant at the End of the Universe / …)", "The Great Gatsby / The Last Tycoon",
//      "Confessions of a Shopaholic, Shopaholic Takes Manhattan, and Shopaholic Ties the Knot".
// Collections of stories or poems ("The Collected Stories of …", "The Complete Stories",
// "Nouvelles complètes", "… and Other Stories") are none of these and are never touched.

import (
	"regexp"
	"strings"
)

// P: packaging that only ever names a set (folded text). Dropped even when no part is in the file.
var packRe = regexp.MustCompile(`\b(box set|box sets|boxed set|boxset|box edition|boxed edition|gift set|giftset|collector s set|collection set|book set|books set|book collection set|book bundle|books bundle|(\d+|two|three|four|five|six|seven|eight|nine|ten) (book|books|novel|novels|title|titles) (set|collection|box|boxset|bundle|in one|in 1)|(\d|two|three|four|five|deux|trois|quatre) (books |novels |stories |romans |livres |titres )?in (1|one|un)|set of (\d+|two|three|four|five|six|seven|eight|nine|ten) (book|books|novel|novels|volume|volumes|title|titles)|complete series|complete trilogy|trilogie complete|trilogy complete|trilogy set|series set|saga set|serie complete|integrale de la serie|integrale de la saga)\b`)

// W: weaker packaging words, also used for one-book compilations ("The Omnibus of Crime",
// "Bundle of Joy", "Pilates: la bible intégrale"): dropped only when a part stays in the file.
var packWeakRe = regexp.MustCompile(`\b(coffret|bundle|omnibus|omnibus edition|the complete [a-z ]{2,40} (series|saga|trilogy|collection|novels|books|chronicles)|complete collection|l integrale|integrale|volume set|vol set|(\d+|two|three|four|five|six|seven|eight|nine|ten) (volume|volumes|vol|vols) (set|collection|box|boxset|in one|in 1)|(\d|two|three|four|five|deux|trois|quatre) volumes in (1|one|un))\b`)
var packWeakNotRe = regexp.MustCompile(`\bbundle of\b`)

// ranges on the raw title: "#1-3", "Books 1-3", "Vol. 1 to 3", "tomes 1 à 3", "T1-T3",
// "Books 1, 2, & 3" (not "T.1,5" = tome 1.5).
var rangeRe = regexp.MustCompile(`(?i)(#\s*\d{1,2}\s*[-–]\s*#?\d{1,2}\b|\b(books?|bks?\.?|livres?|episodes?|novels?|romans?)\s*#?\d{1,2}\s*(-|–|—|to|à|a|and|&|et)\s*#?\d{1,2}\b|\b(books?)\s*\d{1,2}\s*,\s*\d{1,2}\s*,?\s*(&|and|et)\s*\d{1,2}\b)`)

// volume ranges: often one work in parts ("Psyche and Eros, Volumes 1-2", "Les Misérables
// tomes 1 à 3"), so they need a part in the file (kind W).
var rangeVolRe = regexp.MustCompile(`(?i)(\b(vols?\.?|volumes?|tomes?|t\.?|parts?)\s*#?\d{1,2}\s*(-|–|—|to|à|a|and|&|et)\s*(t\.?\s*)?#?\d{1,2}\b|\b(vols?\.?|volumes?|tomes?)\s*\d{1,2}\s*,\s*\d{1,2}\s*,?\s*(&|and|et)\s*\d{1,2}\b)`)

var numRe = regexp.MustCompile(`\d+`)

// HasRange: a real range of parts on the raw text: the last number is greater than the first
// ("Books 1-3", not the Eurocode "Part 1-1").
func HasRange(s string) bool { return hasRange(rangeRe, s) }

// HasVolRange: a real range of volumes.
func HasVolRange(s string) bool { return hasRange(rangeVolRe, s) }

func hasRange(re *regexp.Regexp, s string) bool {
	for _, m := range re.FindAllString(s, -1) {
		ns := numRe.FindAllString(m, -1)
		if len(ns) >= 2 && atoi(ns[len(ns)-1]) > atoi(ns[0]) {
			return true
		}
	}
	return false
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

// seriesAboutRe: the series word belongs to a thing about the series ("Music from the Star Wars
// Trilogy", "A Map of the …" is kept by "of" being allowed: "The Lord of the Rings Trilogy").
var seriesAboutRe = regexp.MustCompile(`(?i)\b(from|about|behind|inside|beyond|to|for|on|sur|autour)\s+(the\s+|la\s+|le\s+|les\s+)?\S+(\s+\S+){0,4}\s+(trilogy|trilogie|duology|dilogy|tetralogy|tetralogie|quartet|quatuor|quintet|saga|collection|series)\W*$`)

// intégrale as an adjective ("édition intégrale" = unabridged), or a complete story/poem
// collection, is not a box set.
var integraleNotRe = regexp.MustCompile(`\b(edition|version|traduction|texte|textes|lecture|bible|methode|cure|nouvelle edition) integrale\b|\bintegrale (des|de ses) (nouvelles|contes|poemes|poesies|chansons|textes|lettres|ecrits|oeuvres|discours|chroniques)\b`)

// S: a series word that ends the main title (raw text, before ':' '(' '[' ' / ' ';').
// fix round 1: "series" added ("Three-Body Problem Series"); an S kind still needs a stem and, to drop,
// a part of the same author in the file.
var seriesEndRe = regexp.MustCompile(`(?i)\b(trilogy|trilogie|duology|dilogy|tetralogy|tetralogie|quartet|quatuor|quintet|saga|collection|series)\W*$`)

// trailingRangeRe (fix round 1): a bare range ending the title, with no volume word ("Harry Potter
// (series) 1-7", "Heartstopper 1-5", "Dark Tower (series) 1-8"). Kind W:trailing range; the caller drops it
// only when at least two of its parts by the same author are in the file ("Genesis 1-11" has none).
var trailingRangeRe = regexp.MustCompile(`(?:^|\s)#?(\d{1,2})\s*[-–]\s*#?(\d{1,2})\s*$`)

// TrailingRangeKind is the kind given to a trailing bare range.
const TrailingRangeKind = "W:trailing range"

// a single volume of a series ("book one of the Uplift trilogy", "Tome 2").
var oneVolRe = regexp.MustCompile(`\b(book|part|volume|vol|tome|livre|episode|partie)\s+(one|two|three|four|five|six|seven|eight|nine|ten|first|second|third|un|deux|trois|premier|premiere|i|ii|iii|iv|v|vi|\d{1,2})\b`)

var headCutRe = regexp.MustCompile(`\s*(:|\(|\[|\s/\s|;)`)

// stemDrop: words removed from the main title to get the series stem.
var stemDrop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`the a an le la les l the complete complete set box boxed boxset sets
		bundle omnibus edition collection collections series serie trilogy trilogie duology dilogy
		tetralogy tetralogie quartet quatuor quintet saga sequence cycle coffret integrale books book
		volume volumes vol vols tome tomes livre livres part parts novels romans in one and to et a
		ebook kindle paperback hardcover gift slipcase special deluxe collector collectors s
		two three four five six seven eight nine ten deux trois quatre cinq`) {
		stemDrop[w] = true
	}
}

// OmnibusKind returns "P", "W", "S" or "" and the series stem ("hunger games") for w. The L kind needs
// the candidate list and is found by Components.
// IsPack: the title names a box set or a multi-book pack ("Harry Potter Box Set: Books 1-5").
func IsPack(title, sub string) bool { return packRe.MatchString(pad(title + " " + sub)) }

func OmnibusKind(w *Work) (kind, stem string) {
	np := parenRe.ReplaceAllString(w.Title, " ")
	s := pad(w.Title + " " + w.Sub)
	if m := packRe.FindString(s); m != "" {
		kind = "P:" + strings.TrimSpace(m)
		if strings.TrimSpace(strings.Replace(s, m, " ", 1)) == "" {
			kind = "W:" + strings.TrimSpace(m) // the phrase is the whole title ("Two in One", a novel)
		}
	} else if t := parenRe.ReplaceAllString(w.Title, " ") + " " + w.Sub; HasRange(t) || hasRange(rangeWordRe, strings.Join(parenInner(w.Title), " ; ")) {
		// a range in a parenthetical series note is a combined book published as one
		// ("All Creatures Great and Small (All Creatures Great and Small #1-2)")
		kind = "P:range"
	} else if HasVolRange(t) || HasVolRange(strings.Join(parenInner(w.Title), " ; ")) {
		kind = "W:volume range"
	} else if m := trailingRangeRe.FindStringSubmatch(strings.TrimSpace(np)); m != nil && atoi(m[2]) > atoi(m[1]) && strings.TrimSpace(w.Sub) == "" {
		kind = TrailingRangeKind
	} else if m := packWeakRe.FindString(s); m != "" && !packWeakNotRe.MatchString(s) &&
		!(strings.Contains(m, "integrale") && integraleNotRe.MatchString(s)) {
		kind = "W:" + strings.TrimSpace(m)
	}
	head := np
	if loc := headCutRe.FindStringIndex(np); loc != nil && loc[0] > 0 {
		head = np[:loc[0]]
	}
	if kind == "" {
		if m := seriesEndRe.FindStringSubmatch(strings.TrimSpace(head)); m != nil {
			// "Matched Trilogy, Book 1", "Book one of the Uplift trilogy": one volume, not a set,
			// unless the volume marker is a range ("The Twig Trilogy (Edge Chronicles #1-3)")
			anyRange := HasRange(w.Title + " " + w.Sub)
			if (anyRange || !oneVolRe.MatchString(pad(w.Title+" "+w.Sub)) && !volRe.MatchString(w.Title+" "+w.Sub)) && !seriesAboutRe.MatchString(strings.TrimSpace(head)) {
				kind = "S:" + strings.ToLower(m[1])
			}
		} else if m := seriesStartRe.FindStringSubmatch(pad(head)); m != nil && !oneVolRe.MatchString(pad(w.Title+" "+w.Sub)) && !volRe.MatchString(w.Title+" "+w.Sub) {
			kind = "S:" + m[1] // French order: "La trilogie berlinoise", "La Trilogie Mackenzie"
		}
	}
	// stem: the main title without set words, numbers or the author's name
	names := map[string]bool{}
	for _, a := range w.Authors {
		for _, x := range strings.Fields(fold(a)) {
			names[x] = true
		}
	}
	var keep []string
	for _, x := range strings.Fields(fold(head)) {
		if stemDrop[x] || names[x] || isNum(x) {
			continue
		}
		keep = append(keep, x)
	}
	stem = strings.Join(keep, " ")
	if strings.HasPrefix(kind, "S:") && stem == "" {
		kind = "" // "Saga", "The Collection": no series name to match parts with
	}
	return kind, stem
}

func isNum(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Member is one work of the candidate list as the component search sees it.
type Member struct {
	ID       int
	Main     string // MainKey of the title
	Text     string // pad(fold(title + " " + subtitle)), parenthetical series notes included
	Readers  int
	Editions int
	Omnibus  bool  // itself an omnibus or a guide: never a component
	First    int64 // first author id
	// raw title, subtitle and every author id (SameBook checks volume markers and authors)
	Title, Sub string
	AuthorIDs  []int64
	// Keys (fix round 3): main keys of the work's other titles (title_en, title_fr, English or
	// French alt titles): "Nineteen Eighty-Four" names the work shown as "1984", "A Certain Smile"
	// the work shown as "Un certain sourire"
	Keys []string
}

// listSplitRe splits a title into listed titles: " / ", ";", ", ", " and ", " & ", " et ".
var listSplitRe = regexp.MustCompile(`\s+/\s+|\s*;\s*|,\s+(?:and\s+|&\s+|et\s+)?|\s+(?:and|&|et)\s+`)

// Components returns the works by the same author(s) that the omnibus w contains, and the L kind
// when w is an unmarked list of two or more of them. byAuthor maps an author id to the members
// (in the tier being built) that list that author.
func Components(w *Work, stem string, byAuthor map[int64][]*Member) (comps []*Member, list bool) {
	text := pad(w.Title + " " + w.Sub)
	for _, e := range w.EdTitles {
		text += pad(e)
	}
	seen := map[int]bool{w.ID: true}
	var pool []*Member
	for _, a := range w.AuthorIDs {
		for _, m := range byAuthor[a] {
			if !seen[m.ID] {
				seen[m.ID] = true
				pool = append(pool, m)
			}
		}
	}
	stemOK := len(stem) >= 4 && !generic[stem]
	// listed titles: each of the title (without parentheses), the parenthetical and the subtitle
	// is split into titles; a list needs two titles of the same part to be other works by the
	// same author ("A / B", "A; B", "A, B and C"). Titles split only at " and " / "&" / "et" must
	// be works of the same first author ("Twilight of the Idols and The Antichrist", not "Winnie
	// the Pooh and the Honey Tree" by Walt Disney Company & A. A. Milne).
	type part struct {
		keys    map[string]bool
		andOnly bool
		amp     bool // fix round 2: split at " & " (one-word titles allowed: "Emma & Pride and prejudice")
	}
	var parts []part
	for _, p := range []string{parenRe.ReplaceAllString(w.Title, " "), strings.Join(parenInner(w.Title), " / "), w.Sub} {
		// fix round 1: also split only at " / ", ";" and " & ", so a listed title that holds "and"
		// stays whole ("Of Mice and Men & Cannery Row")
		// fix round 2: and only at " / " and ";", so a listed title that holds "&" stays whole
		// ("Novels (Angels & Demons / Da Vinci Code)")
		for _, re := range []*regexp.Regexp{listSplitRe, ampSplitRe, slashSplitRe} {
			sg := re.Split(p, -1)
			if len(sg) < 2 {
				continue
			}
			pt := part{keys: map[string]bool{}, andOnly: !strongListRe.MatchString(p), amp: re == ampSplitRe}
			for _, x := range sg {
				if k := mainKey(x); k != "" {
					pt.keys[k] = true
				}
			}
			if len(pt.keys) >= 2 {
				parts = append(parts, pt)
			}
		}
	}
	var first int64 = -1
	if len(w.AuthorIDs) > 0 {
		first = w.AuthorIDs[0]
	}
	matched := make([]map[string]bool, len(parts))
	above := make([]bool, len(parts))
	for i := range matched {
		matched[i] = map[string]bool{}
	}
	for _, m := range pool {
		if m.Omnibus || m.Main == "" || generic[m.Main] || len(m.Main) < 4 {
			continue
		}
		hit := strings.Contains(text, " "+m.Main+" ") || stemOK && strings.Contains(m.Text, " "+stem+" ")
		for i, pt := range parts {
			// " and " / comma lists: same first author, and titles of two words or more
			// ("Foundation and Empire", "Beware, the Snowman" are one book)
			key := m.Main
			if !pt.keys[key] {
				for _, k := range m.Keys {
					if pt.keys[k] && len(k) >= 4 && !generic[k] {
						key = k
						break
					}
				}
			}
			if pt.keys[key] && (!pt.andOnly || m.First == first && (strings.Contains(key, " ") || pt.amp)) {
				matched[i][key] = true
				hit = true
				if m.ID < w.ID && !strings.Contains(m.Title, " / ") && !strings.Contains(m.Title, ";") {
					above[i] = true // (a part that itself lists titles is a set, not a book)
				}
			}
		}
		if hit {
			comps = append(comps, m)
		}
	}
	// an " and " / comma list also needs one listed part ranked above the set: "Nancy Drew and the
	// Hardy Boys, Super Sleuths!" (rank 25,649) is an original collection whose "parts" are two
	// series-name records ranked below it (or a set record, "The Hardy Boys (Caribbean Cruise
	// Caper / …)"); "East of Eden and The Wayward Bus" has East of Eden
	for i, mm := range matched {
		if len(mm) >= 2 && (!parts[i].andOnly || above[i]) {
			list = true
		}
	}
	// a volume of one book ("Les Miserables, 3 Bde., Tome.3, Gavroche") is not a list
	if list && (volRe.MatchString(w.Title+" "+w.Sub) || oneVolRe.MatchString(pad(w.Title+" "+w.Sub))) {
		list = false
	}
	return comps, list
}

// SeriesAboutStem: the main key of the head without its series word, when the title ends with a
// series word that seriesAboutRe excused because of a preposition ("A Good Girl's Guide to Murder
// The Collection" -> "good girl s guide to murder"). The caller makes it an S omnibus only when a
// work by the same first author has exactly that main key (the preposition is then part of the
// series name, not "about": "Music from the Star Wars Trilogy" has no work "Music from the Star
// Wars"). "" otherwise.
func SeriesAboutStem(w *Work) (key, word string) {
	np := parenRe.ReplaceAllString(w.Title, " ")
	head := np
	if loc := headCutRe.FindStringIndex(np); loc != nil && loc[0] > 0 {
		head = np[:loc[0]]
	}
	head = strings.TrimSpace(head)
	m := seriesEndRe.FindStringSubmatchIndex(head)
	if m == nil || !seriesAboutRe.MatchString(head) || oneVolRe.MatchString(pad(w.Title+" "+w.Sub)) || volRe.MatchString(w.Title+" "+w.Sub) {
		return "", ""
	}
	f := strings.Fields(mainKey(head[:m[0]]))
	for len(f) > 1 && articles[f[len(f)-1]] {
		f = f[:len(f)-1] // "… to Murder The Collection"
	}
	return strings.Join(f, " "), strings.ToLower(head[m[2]:m[3]])
}

// ampSplitRe: the strong separators and " & " only (fix round 1).
var ampSplitRe = regexp.MustCompile(`\s+/\s+|\s*;\s*|\s+&\s+`)

// slashSplitRe: the strong separators only (fix round 2).
var slashSplitRe = regexp.MustCompile(`\s+/\s+|\s*;\s*`)

// strongListRe: a part that lists titles with " / " or ";" (not only " and " or commas).
var strongListRe = regexp.MustCompile(`\s/\s|;`)

// parenInner returns the text inside each "(...)" / "[...]".
func parenInner(s string) []string {
	var out []string
	for _, p := range parenRe.FindAllString(s, -1) {
		p = strings.Trim(p, "()[] ")
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ReadAsOneBook: a named S/L omnibus that people log, or that is printed, at least as often as
// its most popular part is kept (The New York Trilogy, The Forsyte Saga).
func ReadAsOneBook(w *Work, comps []*Member) bool {
	br, be := 0, 0
	for _, c := range comps {
		if c.Readers > br {
			br = c.Readers
		}
		if c.Editions > be {
			be = c.Editions
		}
	}
	return w.Readers > 0 && w.Readers >= br || w.Editions >= be && w.Editions >= 5
}

// EditionCounts classifies the work's English/French edition titles: set (a packaging or series
// word, a range, or two or more of the components' titles) or single (exactly one component's
// title). A work whose editions are mostly one component is a mis-titled single book
// ("Confessions of a Shopaholic, Shopaholic Takes Manhattan, and …" holds 7 editions of the
// first book and 1 of the set).
func EditionCounts(w *Work, comps []*Member) (set, single, n int) {
	for _, e := range w.EdTitles {
		n++
		pe := pad(e)
		if packRe.MatchString(pe) || packWeakRe.MatchString(pe) && !integraleNotRe.MatchString(pe) || HasRange(e) || HasVolRange(e) {
			set++
			continue
		}
		head := parenRe.ReplaceAllString(e, " ")
		if loc := headCutRe.FindStringIndex(head); loc != nil && loc[0] > 0 {
			head = head[:loc[0]]
		}
		if seriesEndRe.MatchString(strings.TrimSpace(head)) && !oneVolRe.MatchString(pe) {
			set++
			continue
		}
		c := 0
		for _, m := range comps {
			if strings.Contains(pe, " "+m.Main+" ") {
				c++
			}
		}
		if c >= 2 {
			set++
			continue
		}
		mk := mainKey(e)
		for _, m := range comps {
			if m.Main == mk {
				single++
				break
			}
		}
	}
	return
}

// Mistitled: most of the editions are one of the components.
func Mistitled(set, single int) bool { return single >= 2 && single > set }

// collWords: generic compilation titles that name no book ("Novels", "Three Complete Novels",
// "Works", "Plays", "Box Set").
var collWordRe = regexp.MustCompile(`^(the )?((selected|complete|collected|best|great|major|early|later|short|classic|famous|favorite|favourite|essential|\d+|two|three|four|five|six|seven|eight|nine|ten|deux|trois|quatre|cinq|oeuvres|romans|theatre|novels|works|plays|tales|stories|poems|writings|books|novellas|tragedies|comedies|histories|dialogues|trilogy|trilogie|quartet|omnibus|collection|complete|in|one|volume|of|and|the|a|de|des|et|en|un)\s*)+$`)

// NamedCompilation returns the edition title under which the work is published as a book of its
// own ("The Last Days of Socrates", "Bulfinch's Mythology"): the most frequent English/French
// edition title that is not a component, not a list of components, not a series name the
// components carry, and not a generic compilation word. "" if none reaches 3 editions and 15 %.
func NamedCompilation(w *Work, comps []*Member) (string, int) {
	best, bn := "", 0
	for k, c := range w.EdKeys {
		if c < bn || c == bn && k > best || len(k) < 4 || IsGeneric(k) || collWordRe.MatchString(k) {
			continue
		}
		pk := " " + k + " "
		if packRe.MatchString(pk) || packWeakRe.MatchString(pk) || seriesEndRe.MatchString(k) {
			continue
		}
		hit := 0
		inSeries := false
		for _, m := range comps {
			if m.Main == k || strings.Contains(m.Text, pk) {
				inSeries = true
				break
			}
			if strings.Contains(pk, " "+m.Main+" ") {
				hit++
			}
		}
		if inSeries || hit >= 1 {
			continue
		}
		best, bn = k, c
	}
	if bn >= 3 && bn*100 >= 15*w.EdN {
		return best, bn
	}
	return "", 0
}

// NamedBookKept: a named compilation stays when it is read as a book of its own: at least a
// quarter of the readers of its most read part, or 50+ editions and a quarter of its most
// published part's editions ("Bulfinch's Mythology"). Series names ("A Song of Ice and Fire",
// 2 % of "A Game of Thrones") fail this test and go.
func NamedBookKept(w *Work, comps []*Member) bool {
	br, be := 0, 0
	for _, c := range comps {
		br = max(br, c.Readers)
		be = max(be, c.Editions)
	}
	return 4*w.Readers >= br || w.Editions >= 50 && 4*w.Editions >= be
}

// storyHeadRe: a story, poem or essay collection ("The Pit and the Pendulum and Other Stories",
// "Nouvelles histoires extraordinaires", "Poems (…)"): its parts are pieces, not books, and the
// collection is the book. Matched on the folded head of the title (before ':' '(' '/').
var storyHeadRe = regexp.MustCompile(`\b(stories|story|tales|short fiction|novellas|nouvelles|contes|histoires|recits|poems|poemes|poesies|sonnets|essays|essais|letters|lettres|fables|ballads)\b`)

// StoryCollection reports whether the head of w's title names a story/poem/essay collection. The
// parts' own titles are removed first ("Mere Christianity and The Screwtape Letters" is two books).
func StoryCollection(w *Work, comps []*Member) bool {
	np := parenRe.ReplaceAllString(w.Title, " ")
	head := np
	if loc := headCutRe.FindStringIndex(np); loc != nil && loc[0] > 0 {
		head = np[:loc[0]]
	}
	h := pad(head)
	for _, m := range comps {
		h = strings.ReplaceAll(h, " "+m.Main+" ", "  ")
	}
	return storyHeadRe.MatchString(h)
}

// SameBook returns the component that the set is one book of, sold in parts ("The Destruction of
// the European Jews, 3 Volume Set", "Les Misérables intégrale", "Algorithms in C, Parts 1-4" if
// "Algorithms in C" were in the file). Such a record is merged into that book: its ISBNs and alt
// title move to it. 0 if none. Strict on purpose (verifier, round 4): a wrong merge puts a set's
// ISBNs on the wrong book, a miss only sends them to the online fallback. All of these must hold:
//   - the set word is "N volume set", "parts 1-N" (range starting at 1) or a bare "intégrale"
//     with no set number ("Thorgal, L'intégrale 2", "Elric: Intégrale 1" are numbered series
//     volumes) and no title list;
//   - no omnibus / collection / coffret word (manga omnibuses, "Love Comes Softly Collection");
//   - the part's main key without set words is the set's stem;
//   - the part's title has no volume marker ("Attack On Titan, Vol. 1", "Thorgal, tome 15",
//     "Fire force: 04", "Le Trône de Fer - 1");
//   - the part's title has no "+" or "#" the set's lacks ("Algorithms in C++" for "Algorithms in C");
//   - the set's first author is one of the part's authors.
func SameBook(w *Work, kind, stem string, comps []*Member) int {
	if stem == "" || !strings.HasPrefix(kind, "W:") || len(w.AuthorIDs) == 0 {
		return 0
	}
	s := pad(w.Title + " " + w.Sub)
	switch {
	case volSetKindRe.MatchString(kind):
	case kind == "W:volume range" && partsFromOneRe.MatchString(w.Title+" "+w.Sub):
	case (kind == "W:integrale" || kind == "W:l integrale") && !integraleNumRe.MatchString(s) &&
		!strings.Contains(w.Title+" "+w.Sub, " / ") && !strings.Contains(w.Title+" "+w.Sub, ";"):
	default:
		return 0
	}
	if setNoMergeRe.MatchString(s) {
		return 0
	}
	first := w.AuthorIDs[0]
	for _, m := range comps {
		var keep []string
		for _, x := range strings.Fields(m.Main) {
			if !stemDrop[x] && !isNum(x) {
				keep = append(keep, x)
			}
		}
		if strings.Join(keep, " ") != stem || HasVolMarker(m.Title, m.Sub) || extraSigil(m.Title, w.Title) {
			continue
		}
		for _, a := range m.AuthorIDs {
			if a == first {
				return m.ID
			}
		}
	}
	return 0
}

// volSetKindRe: the packWeakRe match is "N volume set" ("3 volume set", "two vols set", "volume set").
var volSetKindRe = regexp.MustCompile(`^W:((\d+|two|three|four|five|six|seven|eight|nine|ten) )?(volume|volumes|vol|vols) set$`)

// partsFromOneRe: "Parts 1-4", "Parts 1 to 5" (raw title + subtitle).
var partsFromOneRe = regexp.MustCompile(`(?i)\bparts?\s*1\s*(-|–|—|to|à|and|&|et)\s*\d{1,2}\b`)

// integraleNumRe: a numbered intégrale ("l'intégrale 3", "intégrale tome 2", "2e intégrale").
var integraleNumRe = regexp.MustCompile(`\bintegrale\s+(t\s*|tome\s+|vol\s+|volume\s+|n\s+)?(\d{1,3}|[ivx]{1,4})\b|\b\d{1,3}(e|eme|er)?\s+integrale\b`)

// setNoMergeRe: words that name a set of separate volumes, never one book in parts.
var setNoMergeRe = regexp.MustCompile(`\b(omnibus|collection|collections|coffret|box|boxed|boxset|series|serie|trilogy|trilogie|saga)\b`)

// HasVolMarker: the title names one volume of something: a volume marker ("Vol. 1", "tome 15",
// "#4", "[8/8]", "T03"), a trailing number ("Le Trône de Fer - 1", "Your lie in April. 1"), a
// subtitle that is only a number ("Fire force: 04") or a written-out one ("Book One").
func HasVolMarker(title, sub string) bool {
	if strings.HasPrefix(volTag(title, sub), "v") || oneVolRe.MatchString(pad(title+" "+sub)) {
		return true
	}
	t := strings.TrimSpace(sub)
	return t != "" && isNum(t)
}

// extraSigil: a has "+" or "#" and b does not ("Algorithms in C++" vs "Algorithms in C"; fold
// drops both).
func extraSigil(a, b string) bool {
	for _, c := range []string{"+", "#"} {
		if strings.Contains(a, c) && !strings.Contains(b, c) {
			return true
		}
	}
	return false
}

// rangeWordRe: a range of books named with a word ("Books 1-3", "Livres 1 à 3"), allowed inside a
// parenthetical; a bare "#1-2" series note there is not (a combined book published as one).
var rangeWordRe = regexp.MustCompile(`(?i)(\b(books?|bks?\.?|livres?|episodes?|novels?|romans?)\s*#?\d{1,2}\s*(-|–|—|to|à|a|and|&|et)\s*#?\d{1,2}\b|\b(books?)\s*\d{1,2}\s*,\s*\d{1,2}\s*,?\s*(&|and|et)\s*\d{1,2}\b)`)

// seriesStartRe: a French series word that starts the main title.
var seriesStartRe = regexp.MustCompile(`^ (?:la |le |l )?(trilogie|tetralogie) (?:de |du |des |d )?[a-z]`)
