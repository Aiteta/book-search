// Copied from builder/internal/dedupe/norm.go (round-4 start) so the rules use the builder's own
// normalisation. Package renamed; nothing else changed.
// Package dedupe groups duplicate Open Library works (spec: research/dedupe/REPORT.md §3)
// and flags low-content books (§6).
package display

// Normalisation for the dedupe rule (copied from research/dedupe/norm.go; keep in step).
// The fold map is the one used by research/fuzzy-real (same accents, same casing).

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

var foldMap = map[rune]string{}

func init() {
	groups := map[string]string{
		"a": "àáâãäåāăąǎȁȃạảấầẩẫậắằẳẵặ", "c": "çćĉċč", "d": "ďđ", "e": "èéêëēĕėęěȅȇẹẻẽếềểễệ",
		"g": "ĝğġģ", "h": "ĥħ", "i": "ìíîïĩīĭįıǐȉȋịỉ", "j": "ĵ", "k": "ķ", "l": "ĺļľŀł",
		"n": "ñńņňŉ", "o": "òóôõöøōŏőǒȍȏọỏốồổỗộớờởỡợơ", "r": "ŕŗř", "s": "śŝşšș",
		"t": "ţťŧț", "u": "ùúûüũūŭůűųǔưụủứừửữự", "w": "ŵ", "y": "ýÿŷỳỹ", "z": "źżž",
	}
	for to, from := range groups {
		for _, r := range from {
			foldMap[r] = to
			foldMap[unicode.ToUpper(r)] = to
		}
	}
	for k, v := range map[rune]string{'œ': "oe", 'Œ': "oe", 'æ': "ae", 'Æ': "ae", 'ß': "ss"} {
		foldMap[k] = v
	}
}

// fold: lower-case, strip accents, '&' -> and; apostrophes vanish ("l'etranger" ->
// "l etranger" via the article step), every other non letter/digit is a space.
func fold(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r):
			// combining accent from decomposed (NFD) text: "franc\u0327ais" -> "francais"
		case r == '&':
			b.WriteString(" and ")
		case r < 128 && (r >= 'a' && r <= 'z' || r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r < 128 && r >= 'A' && r <= 'Z':
			b.WriteRune(r + 32)
		default:
			if f, ok := foldMap[r]; ok {
				b.WriteString(f)
			} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(unicode.ToLower(r))
			} else {
				b.WriteByte(' ')
			}
		}
	}
	return b.String()
}

var articles = map[string]bool{"the": true, "a": true, "an": true, "le": true, "la": true, "les": true,
	"l": true, "un": true, "une": true, "der": true, "die": true, "das": true, "el": true, "los": true,
	"las": true, "il": true, "lo": true, "gli": true}

// cut points: anything after these is a subtitle or a series/edition note.
var cutRe = regexp.MustCompile(`\s*(:|;|\s/\s|\(|\[|\s[-–—]\s|\.\s\s*[-–—])`)

// volume markers: "vol. 2", "tome II", "book 3", "part 1", "no. 4", "#5", "t. 2", "bd 3".
var volRe = regexp.MustCompile(`(?i)(?:\b(?:vol|vols|volume|volumes|tome|tomes|t|book|bk|part|pt|partie|livre|band|bd|no|nr|number|numero|n°|cahier|episode|ep)\.?\s*|#\s*)(\d{1,3}|[ivxlc]{1,6})\b`)

// edition noise removed from the main title text.
var noiseRe = regexp.MustCompile(`(?i)\b(a novel|novel|roman|a memoir|memoir|a thriller|a mystery|a romance|unabridged|abridged|illustrated|annotated|complete and unabridged|large print|deluxe edition|special edition|anniversary edition|edition)\b`)

var romans = map[string]int{"i": 1, "ii": 2, "iii": 3, "iv": 4, "v": 5, "vi": 6, "vii": 7, "viii": 8, "ix": 9, "x": 10,
	"xi": 11, "xii": 12, "xiii": 13, "xiv": 14, "xv": 15, "xvi": 16, "xvii": 17, "xviii": 18, "xix": 19, "xx": 20}

var yearSpanRe = regexp.MustCompile(`\b(1[0-9]\d\d|20[0-2]\d)\b`)
var slashVolRe = regexp.MustCompile(`\[(\d{1,2})\s*/\s*\d{1,2}\]|[.,]\s*(\d{1,2})\s*/\s*\d{1,2}\s*$`)
var parenRe = regexp.MustCompile(`\([^)]*(\)|$)|\[[^\]]*(\]|$)`)

func numTag(v string) string {
	v = strings.ToLower(v)
	if n, err := strconv.Atoi(v); err == nil {
		return "v" + strconv.Itoa(n)
	}
	if n, ok := romans[v]; ok {
		return "v" + strconv.Itoa(n)
	}
	return ""
}

// splitTitle: head = main part of the title, rest = what follows the first cut point
// (subtitle, series), without parenthetical/bracketed notes.
func splitTitle(title string) (head, rest string) {
	head = title
	if loc := cutRe.FindStringIndex(title); loc != nil && loc[0] > 0 {
		if len(strings.Fields(fold(title[:loc[0]]))) >= 1 {
			head, rest = title[:loc[0]], title[loc[0]:]
		}
	}
	rest = parenRe.ReplaceAllString(rest, " ")
	return
}

// volTag: a tag that tells different volumes / periods apart. "" means none.
// Explicit volume markers ("vol. 2", "tome II", "[1/2]", "#3") anywhere in title or subtitle,
// a trailing number (<= 3 digits) or roman numeral II-XX on the main title ("Naruto 01",
// "Monster Blood II"), else the years in the subtitle ("1485-1603").
func volTag(title, subtitle string) string {
	if m := slashVolRe.FindStringSubmatch(title); m != nil {
		return numTag(m[1] + m[2])
	}
	// a parenthetical with more than the marker is a series note: "(Hunger Games, #1)"
	title = parenRe.ReplaceAllStringFunc(title, func(p string) string {
		rest := volRe.ReplaceAllString(p, " ")
		if len(strings.Fields(fold(rest))) > 0 {
			return " "
		}
		return p
	})
	subtitle = parenRe.ReplaceAllStringFunc(subtitle, func(p string) string {
		rest := volRe.ReplaceAllString(p, " ")
		if len(strings.Fields(fold(rest))) > 0 {
			return " "
		}
		return p
	})
	for _, s := range []string{title, subtitle} {
		if m := volRe.FindStringSubmatch(s); m != nil {
			if t := numTag(m[1]); t != "" {
				return t
			}
		}
	}
	head, rest := splitTitle(title)
	f := strings.Fields(fold(parenRe.ReplaceAllString(head, " ")))
	if len(f) >= 2 {
		last := f[len(f)-1]
		if len(last) <= 3 {
			if _, err := strconv.Atoi(last); err == nil {
				return numTag(last)
			}
		}
		if romans[last] >= 2 {
			return numTag(last)
		}
	}
	if ys := yearSpanRe.FindAllString(rest+" "+subtitle, 3); len(ys) > 0 {
		return "y" + strings.Join(ys, "-")
	}
	return ""
}

// mainKey: the normalised main title: cut subtitle/series parts, drop volume markers,
// a trailing volume number, edition noise, leading article, punctuation and accents.
func mainKey(title string) string {
	head, _ := splitTitle(title)
	t := slashVolRe.ReplaceAllString(head, " ")
	t = parenRe.ReplaceAllString(t, " ")
	t = volRe.ReplaceAllString(t, " ")
	t = noiseRe.ReplaceAllString(t, " ")
	f := strings.Fields(fold(t))
	for len(f) > 1 && articles[f[0]] {
		f = f[1:]
	}
	if len(f) >= 2 {
		last := f[len(f)-1]
		if _, err := strconv.Atoi(last); err == nil && len(last) <= 3 {
			f = f[:len(f)-1]
		} else if romans[last] >= 2 {
			f = f[:len(f)-1]
		}
	}
	return strings.Join(f, " ")
}

// remKey: the distinguishing rest of a title: text after the cut point plus the subtitle,
// without parenthetical notes, volume markers, numbers, edition noise or leading articles.
// "Star Wars: Heir to the Empire" -> "heir to the empire"; "Sapiens" -> "".
func remKey(title, subtitle string) string {
	_, rest := splitTitle(title)
	t := rest + " " + parenRe.ReplaceAllString(subtitle, " ")
	t = volRe.ReplaceAllString(t, " ")
	t = noiseRe.ReplaceAllString(t, " ")
	var g []string
	for _, w := range strings.Fields(fold(t)) {
		if _, err := strconv.Atoi(w); err == nil {
			continue
		}
		g = append(g, w)
	}
	for len(g) > 0 && articles[g[0]] {
		g = g[1:]
	}
	// alternative titles ("; or, The Modern Prometheus") and edition notes are not
	// distinguishing: treat them as no rest.
	if len(g) > 0 && (g[0] == "or" || g[0] == "ou") {
		return ""
	}
	for _, w := range g {
		if editionWords[w] {
			return ""
		}
	}
	return strings.Join(g, " ")
}

var editionWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`edition editions edicion classic classics classique classiques annotated illustrated
		unabridged abridged text texte version translated translation traduction traduit introduction notes
		penguin oxford vintage signet bantam wordsworth everyman dover collins puffin folio pocket poche
		livre deluxe collector collectors original complete integrale paperback hardcover hardback kindle
		ebook audiobook audio large print french english spanish german italian edited
		anniversary centennial bicentennial reprint facsimile volume`) {
		editionWords[w] = true
	}
}

// generic titles never merge on title alone (different selections by one author).
var generic = map[string]bool{}

func init() {
	for _, s := range strings.Split(`poems|poetry|selected poems|collected poems|complete poems|works|complete works|selected works|collected works|oeuvres|oeuvres completes|letters|selected letters|correspondance|correspondence|stories|short stories|collected stories|selected stories|complete stories|novels|plays|essays|selected essays|collected essays|writings|selected writings|journal|diary|journals|diaries|notebook|notebooks|carnet|carnets|untitled|book|books|title|poesies|poemes|nouvelles|contes|romans|theatre|selections|selected|anthology|readings|reader|collection|memoirs|memoires|autobiography|biography|novel|fiction|short fiction|tales|fables|sermons|speeches|lectures|history|histoire|introduction|dictionary|dictionnaire|atlas|bible|holy bible|la bible|the bible|cookbook|recipes|guide|handbook|manual|workbook|textbook|annual report|report|proceedings|catalogue|catalog|calendar|agenda|planner|log book|logbook|sketchbook|composition book|address book|password book|guest book|livre de compte|carnet de commandes|cahier|study guide|study guides|summary|summaries|resume|analysis|guide|notes|fiche de lecture`, "|") {
		generic[s] = true
	}
}

// guide / adaptation flags: a work with one never merges with a work without.
var guideRe = regexp.MustCompile(`\b(study guide|studyguide|study guides|sparknotes|spark notes|cliffsnotes|cliffs notes|cliff notes|cliffs complete|york notes|coles notes|monarch notes|maxnotes|bookrags|gradesaver|shmoop|course hero|lit charts|litcharts|novel units|summary|summaries|analysis|analyse|resume|readers guide|reader s guide|teachers guide|teacher s guide|teaching guide|literature guide|reading guide|discussion guide|critical essays|critical companion|critical guide|casebook|workbook|questions and answers|test prep|fiche de lecture|fiches de lecture|profil d une oeuvre|commentaire|dossier pedagogique|etude de l oeuvre|lecture analytique|bac francais|reussir|unofficial guide|trivia|quiz|lesson plans|cahier d activites)\b`)

var adaptRe = regexp.MustCompile(`\b(graphic novel|graphic adaptation|graphic horror|graphic classics|graphic revolve|graphic library|playscript|playscripts|a play|stage adaptation|bande dessinee|roman graphique|manga|adapted|adaptation|adapte|retold|retelling|young readers edition|young reader s edition|for young readers|for kids|coloring book|colouring book|activity book|screenplay|shooting script|the play|libretto|the musical|movie novelization|novelization|the movie|picture book|easy reader|level \d reader|ladybird|penguin readers|oxford bookworms|cambridge english readers|graded reader|lectures cle|lecture facile|abrege)\b`)

// flags: the guide/adaptation keywords found in a title. Two works merge only if their
// keyword sets are equal, so "The Hitchhiker's Guide to the Galaxy" (guide to) still
// merges with itself but never with "... : a study guide".
var omnibusRe = regexp.MustCompile(`\b(and other|et autres|y otros|und andere|trilogy|tetralogy|quartet|quintet|series|collection|box set|boxed set|boxset|omnibus|books \d+\s*(and|to|\d)|volumes \d+\s*(and|to|\d)|integrale|coffret|the complete [a-z]+ (series|saga|novels))\b`)

func flags(title, subtitle string) string {
	s := " " + strings.Join(strings.Fields(fold(title+" "+subtitle)), " ") + " "
	set := map[string]bool{}
	for _, m := range guideRe.FindAllString(s, -1) {
		set["g:"+m] = true
	}
	for _, m := range adaptRe.FindAllString(s, -1) {
		set["a:"+m] = true
	}
	// omnibus: two titles in one ("The Doubtful Marriage / Secret Wedding"), or a set
	// ("The Complete Trilogy", "Box Set"); parenthetical series names don't count.
	np := parenRe.ReplaceAllString(title, " ")
	if strings.Contains(np, " / ") {
		set["o:omnibus"] = true
	}
	if m := omnibusRe.FindString(" " + strings.Join(strings.Fields(fold(np+" "+parenRe.ReplaceAllString(subtitle, " "))), " ") + " "); m != "" {
		set["o:"+strings.TrimSpace(m)] = true
	}
	if len(set) == 0 {
		return ""
	}
	var ks []string
	for k := range set {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return strings.Join(ks, ",")
}

// nameKeys: author name -> "surname initial" (and the full folded name). Handles
// "Last, First". A single-token name (e.g. CJK) keys on itself.
func nameKeys(name string) []string {
	name = strings.TrimSpace(parenRe.ReplaceAllString(name, " "))
	if name == "" {
		return nil
	}
	if i := strings.Index(name, ","); i > 0 {
		rest := strings.TrimSpace(name[i+1:])
		// drop dates after a second comma: "Hugo, Victor, 1802-1885"
		if j := strings.Index(rest, ","); j >= 0 {
			rest = rest[:j]
		}
		name = rest + " " + name[:i]
	}
	f := strings.Fields(fold(name))
	// drop pure digits (dates) and suffixes
	var g []string
	for _, w := range f {
		if w == "jr" || w == "sr" || w == "ii" || w == "iii" || w == "dr" || w == "sir" || w == "mrs" || w == "mr" {
			continue
		}
		if _, err := strconv.Atoi(w); err == nil {
			continue
		}
		g = append(g, w)
	}
	if len(g) == 0 {
		return nil
	}
	sur := g[len(g)-1]
	if len([]rune(sur)) < 2 {
		return nil
	}
	if len(g) == 1 {
		return []string{sur}
	}
	return []string{sur + " " + string([]rune(g[0])[:1])}
}

// Fold exposes the dedupe fold (lower-case, accents folded, punctuation to spaces).
func Fold(s string) string { return strings.Join(strings.Fields(fold(s)), " ") }

// MainKey exposes mainKey.
func MainKey(title string) string { return mainKey(title) }

// NameKeys exposes nameKeys.
func NameKeys(name string) []string { return nameKeys(name) }

// VolTag exposes volTag.
func VolTag(title, subtitle string) string { return volTag(title, subtitle) }

// IsGeneric reports whether a main key never merges on title alone.
func IsGeneric(k string) bool { return generic[k] }
