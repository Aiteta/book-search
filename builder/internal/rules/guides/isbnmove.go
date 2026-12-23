package guides

// ISBN move for dropped omnibus records (spec: REPORT.md §4.5).
//
// An ISBN of a dropped omnibus moves to one of its parts only when the edition that carries it is
// that one part filed under the set ("Dracula Illustrated" under "Bram Stoker's Dracula omnibus").
// Everything else is dropped and goes to the online fallback. A wrong move fills in the wrong book
// and author, a drop only costs an online lookup, so every check below errs towards dropping.

import (
	"regexp"
	"sort"
	"strings"
)

// MoveTarget is a candidate part: a kept work that the omnibus rule found as a component.
type MoveTarget struct {
	ID          int // rank (lower = more popular)
	Title, Sub  string
	Alts        []string // alternative titles of the work (any language)
	AuthorIDs   []int64  // first author first
	AuthorNames []string
}

// MoveOmnibus is the dropped set.
type MoveOmnibus struct {
	ID          int // rank; 0 = unknown (no rank check)
	Title       string
	AuthorIDs   []int64
	AuthorNames []string
}

type moveCand struct {
	t    *MoveTarget
	head string // folded title (or alt title) the key came from, without parentheses
	alt  bool   // the key came from an alt title
	src  string // that title, raw
}

// MoveIndex finds the part an edition title names, for one omnibus.
type MoveIndex struct {
	byKey    map[string][]moveCand
	Rejected map[int]string // target id -> why it can never receive an ISBN
	oMain    string         // the omnibus's main key and series key ("\x00" for list titles)
	oSeries  string
	listed   map[string]bool
	names    map[string]bool // folded author names of the omnibus and its targets
}

// SeriesKey: the head of a title (cut at ':' '(' '[' ' / ' ';' ',' ' - '), folded, without set
// words, articles and numbers ("Deltora Quest, Special Edition Books 1-4" -> "deltora quest";
// "Sherlock Holmes (Hound … / …)" -> "sherlock holmes"; "Bram Stoker's Dracula omnibus" ->
// "bram stoker dracula").
func SeriesKey(title string) string {
	np := parenRe.ReplaceAllString(title, " ")
	if loc := seriesCutRe.FindStringIndex(np); loc != nil && loc[0] > 0 {
		np = np[:loc[0]]
	}
	var keep []string
	for _, x := range strings.Fields(fold(np)) {
		if stemDrop[x] || isNum(x) {
			continue
		}
		keep = append(keep, x)
	}
	return strings.Join(keep, " ")
}

var seriesCutRe = regexp.MustCompile(`\s*(:|\(|\[|\s/\s|;|,|\s[-–—]\s)`)

// NewMoveIndex keeps the targets that may receive an ISBN of omnibus o and indexes them by the
// main key of their title and of each alt title. A target is never used when:
//   - it ranks below the omnibus;
//   - its first author is not one of the omnibus's authors (Alice -> the Helfand graphic novel);
//   - its main key or series key is the omnibus's series name (not for list titles), or a leading part of it
//     ("Sherlock Holmes" for "Sherlock Holmes (Hound … / …)", "Deltora quest" for "Deltora Quest,
//     Special Edition Books 1-4", "Halo" for "Halo Kilo-Five Trilogy");
//   - its main key is an author's name ("Jane Austen", "Stephen King 8");
//   - its title lists works (" / " or ";").
func NewMoveIndex(o MoveOmnibus, targets []*MoveTarget) *MoveIndex {
	x := &MoveIndex{byKey: map[string][]moveCand{}, Rejected: map[int]string{}}
	oSeries := SeriesKey(o.Title)
	oMain := mainKey(o.Title)
	// a list title ("Alice's Adventures in Wonderland / Through the Looking Glass", "Dracula / Sign
	// of Four") starts with a part, not a series name
	if np := parenRe.ReplaceAllString(o.Title, " "); strings.Contains(np, " / ") || strings.Contains(np, ";") {
		oSeries, oMain = "\x00", "\x00"
	}
	// a list title ("Novels (The Call of the Wild / White Fang)", "Five go to Mystery Moor / Five
	// Have Plenty of Fun / …"): a part must be one of the listed titles, not a series name the
	// list leaves out ("The Famous Five", "Gods and Monsters")
	listed := listedKeys(o.Title)
	names := map[string]bool{}
	for _, n := range o.AuthorNames {
		names[Fold(n)] = true
	}
	for _, t := range targets {
		why := ""
		tMain, tSeries := mainKey(t.Title), SeriesKey(t.Title)
		for _, n := range t.AuthorNames {
			names[Fold(n)] = true
		}
		switch {
		case o.ID > 0 && t.ID > o.ID:
			// the part is the book people read; one ranked below its own set is a series name, a
			// companion or another compilation ("Sherlock Holmes. The Major Stories …" for the
			// "Sherlock Holmes (Hound … / …)" set, "The Legend of Drizzt", "Nancy Drew files")
			why = "rank"
		case len(t.AuthorIDs) == 0 || !hasID(o.AuthorIDs, t.AuthorIDs[0]):
			why = "author"
		case tMain == oMain || tSeries != "" && (tSeries == oSeries || strings.HasPrefix(oSeries, tSeries+" ")):
			why = "series"
		case names[tMain]:
			why = "authorname"
		case listed != nil && !isListed(listed, tMain, t.Alts):
			why = "notlisted"
		case strings.Contains(t.Title, " / ") || strings.Contains(t.Title, ";") || countNoteRe.MatchString(t.Title) || HasRange(t.Title) || HasVolRange(t.Title):
			why = "list" // "Dialogues [24 works]", "Horse Crazy & Horse Shy (Saddle Club #1-2)"
		}
		if why != "" {
			x.Rejected[t.ID] = why
			continue
		}
		seen := map[string]bool{tMain: true}
		x.byKey[tMain] = append(x.byKey[tMain], moveCand{t, Fold(parenRe.ReplaceAllString(t.Title, " ")), false, t.Title})
		for _, s := range t.Alts {
			// an alt title is used only when it is a short form of the work's own title (its words
			// are all in the title: "Alice in Wonderland" for "Alice's Adventures in Wonderland",
			// "Dracula's Guest" for "Dracula's Guest and Other Weird Stories"); never an unrelated
			// alt ("Sherlock Holmes" on "A Scandal in Bohemia") or a longer one ("Walden and Civil
			// Disobedience" on "Walden": a combined edition)
			// and starts with the same word ("Malory Towers" is a series name on "First Term at
			// Malory Towers", "Captain Underpants" on "The Adventures of Captain Underpants")
			k := mainKey(s)
			if k == "" || seen[k] || !wordSubset(k, tMain) || firstWord(k) != firstWord(tMain) {
				continue
			}
			seen[k] = true
			x.byKey[k] = append(x.byKey[k], moveCand{t, Fold(parenRe.ReplaceAllString(s, " ")), true, s})
		}
	}
	// own titles before alt titles, then the best-ranked part
	x.oMain, x.oSeries, x.listed, x.names = oMain, oSeries, listed, names
	for _, cs := range x.byKey {
		sort.Slice(cs, func(i, j int) bool {
			if cs[i].alt != cs[j].alt {
				return !cs[i].alt
			}
			return cs[i].t.ID < cs[j].t.ID
		})
	}
	return x
}

// listedKeys: the main keys of the titles an omnibus lists (" / " or ";" in its title or inside its
// parentheses); nil if it lists none.
func listedKeys(title string) map[string]bool {
	var segs []string
	for _, p := range append([]string{parenRe.ReplaceAllString(title, " ")}, parenInner(title)...) {
		if strings.Contains(p, " / ") || strings.Contains(p, ";") {
			segs = append(segs, listSlashRe.Split(p, -1)...)
		}
	}
	if len(segs) == 0 {
		return nil
	}
	ks := map[string]bool{}
	for _, x := range segs {
		if k := mainKey(x); k != "" {
			ks[k] = true
		}
	}
	return ks
}

var listSlashRe = regexp.MustCompile(`\s*/\s*|\s*;\s*`)

// isListed: the part's main key (or one of its alt titles') is a listed title, or starts with one
// ("Memoir of Jane Austen, by her nephew" for "Memoir of Jane Austen / Lady Susan / Watsons").
func isListed(listed map[string]bool, main string, alts []string) bool {
	for _, k := range append([]string{main}, alts...) {
		if k != main {
			k = mainKey(k)
		}
		for l := range listed {
			if k == l || strings.HasPrefix(k, l+" ") {
				return true
			}
		}
	}
	return false
}

// countNoteRe: a compilation's count note ("[24 works]", "[12 plays]", "[5 volumes]").
var countNoteRe = regexp.MustCompile(`(?i)\[\s*\d+\s+(works|stories|plays|poems|volumes|vols|novels|tales|books|essays|dialogues)\s*\]`)

func firstWord(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// wordSubset: every word of a is a word of b.
func wordSubset(a, b string) bool {
	bw := map[string]bool{}
	for _, x := range strings.Fields(b) {
		bw[x] = true
	}
	for _, x := range strings.Fields(a) {
		if !bw[x] {
			return false
		}
	}
	return true
}

func hasID(ids []int64, a int64) bool {
	for _, x := range ids {
		if x == a {
			return true
		}
	}
	return false
}

// Match returns the part that one edition title names, or nil. The edition title must name no
// set (no range, list or set word), share the part's main key (title or alt title; the best
// ranked part wins), start like it with at most 3 extra words, and carry the same volume
// marker as the part, or none on both ("TOKYO REVENGERS 07" is not "Tokyo Revengers";
// "Magic Tree House" is not "Magic Tree House #4").
func (x *MoveIndex) Match(ed string) *MoveTarget {
	if HasRange(ed) || HasVolRange(ed) || strings.Contains(ed, " / ") || strings.Contains(ed, ";") || moveSetWordRe.MatchString(pad(ed)) {
		return nil
	}
	ef := Fold(parenRe.ReplaceAllString(ed, " "))
	ev := volTag(ed, "")
	ek := mainKey(ed)
	for _, c := range x.byKey[ek] {
		// an edition titled with the set's own name is the set ("Night World" under "Night World",
		// "Artemis Fowl" under "Artemis Fowl 3-Book Boxed Set"), unless that name is a short title
		// of a part the set lists word for word ("Alice in Wonderland (Alice's Adventures in
		// Wonderland / Through the Looking Glass / …)": "Alice in Wonderland" is Alice)
		if (ek == x.oMain || ek == x.oSeries) && !x.listed[mainKey(c.t.Title)] {
			continue
		}
		if !strings.HasPrefix(ef, c.head) && !strings.HasPrefix(c.head, ef) || len(strings.Fields(ef))-len(strings.Fields(c.head)) > 3 {
			continue
		}
		// the edition title is the part's title or longer, never a shorter form of it ("Elric" is
		// not "Elric of Melniboné", "Goosebumps" is not "Goosebumps - Deep Trouble")
		if len(ef) < len(c.head) {
			continue
		}
		// and adds no subtitle of its own ("Hamlet - Othello - Macbeth", "The Black Company:
		// Glittering Stone II", "Sherlock Holmes : obras inmortales"); edition notes ("Dracula:
		// Illustrated Edition", "Walden; or, Life in the Woods") are not subtitles (remKey)
		// (an author's name is no subtitle: "Dracula - Bram Stoker")
		if r := remKey(ed, ""); r != "" && r != remKey(c.src, c.t.Sub) && r != remKey(c.src, "") && !x.names[r] {
			continue
		}
		tv := volTag(c.t.Title, c.t.Sub)
		if HasVolMarker(c.t.Title, c.t.Sub) && !strings.HasPrefix(tv, "v") {
			tv = "vX" // a marker volTag cannot number ("Book One", "Fire force: 04")
		}
		if strings.HasPrefix(tv, "v") || strings.HasPrefix(ev, "v") {
			if tv != ev {
				continue
			}
		}
		return c.t
	}
	return nil
}

// moveSetWordRe: an edition title that names a compilation even when its main key is one part's
// ("The Annotated Alice", "Complete Alice").
var moveSetWordRe = regexp.MustCompile(`\b(annotated|complete|collected|works|omnibus|novels|stories|selected|tales|books|trilogy|collection|integrale|oeuvres|box|boxed|boxset|set|coffret|bundle)\b`)
