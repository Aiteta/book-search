package display

// The display rules (spec in ../../REPORT.md, "Rule specs"). Pure functions over one work's data, so
// they can be moved into builder/internal/build almost as they are. Normalisation comes from the
// builder's dedupe package (copied in dnorm.go): Fold, MainKey, NameKeys, editionWords, IsGeneric.

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// ---------- shared helpers ----------

// NonLatin: the string has a letter that is neither Latin script nor a modifier letter
// (ʻ ʹ count as neutral: "Nikolaĭ Vasilʹevich Gogolʹ" is Latin).
func NonLatin(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) && !unicode.Is(unicode.Lm, r) {
			return true
		}
	}
	return false
}

func toks(s string) []string { return strings.Fields(fold(s)) }

// word is one run of letters/digits in a surface string, with its byte span and folded form.
type word struct {
	start, end int
	f          string
}

func words(s string) []word {
	var out []word
	start := -1
	flush := func(end int) {
		if start >= 0 {
			if f := strings.Join(strings.Fields(fold(s[start:end])), " "); f != "" {
				for _, p := range strings.Fields(f) { // "œuvre" folds to one token; keep spans coarse
					out = append(out, word{start, end, p})
				}
			}
			start = -1
		}
	}
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) {
			if start < 0 {
				start = i
			}
		} else {
			flush(i)
		}
	}
	flush(len(s))
	return out
}

// ---------- author name tokens (for alt-title cleaning) ----------

// NameSet holds the tokens of a work's author names: Surnames trigger a cut, Given tokens extend it.
type NameSet struct {
	Surnames map[string]bool
	Given    map[string]bool
}

var creditWords = map[string]bool{"by": true, "par": true, "de": true, "von": true, "di": true, "da": true, "door": true,
	"af": true, "por": true, "from": true, "written": true, "ecrit": true, "and": true, "et": true, "with": true}

// surnameStop: tokens never treated as surnames (too common in titles).
var surnameStop = map[string]bool{"the": true, "and": true, "of": true, "de": true, "la": true, "le": true, "les": true,
	"van": true, "von": true, "der": true, "den": true, "del": true, "des": true, "du": true, "jr": true, "sr": true,
	"ii": true, "iii": true, "md": true, "phd": true, "dr": true, "sir": true, "bible": true, "anonymous": true,
	"unknown": true, "various": true, "staff": true, "press": true, "publishing": true, "books": true, "editors": true}

// NewNameSet builds the name tokens of a work's authors. primary: Open Library and display names
// (surnames and given names); others: Latin Wikidata names (surnames only).
func NewNameSet(primary, others []string) NameSet {
	ns := NameSet{map[string]bool{}, map[string]bool{}}
	for i, n := range append(append([]string(nil), primary...), others...) {
		n = parenRe.ReplaceAllString(n, " ")
		if NonLatin(n) {
			continue
		}
		var t []string
		if i := strings.Index(n, ","); i > 0 { // "Austen, Jane"
			sur := toks(n[:i])
			rest := toks(n[i+1:])
			t = append(rest, sur...)
		} else {
			t = toks(n)
		}
		for len(t) > 0 && (surnameStop[t[len(t)-1]] || isNum(t[len(t)-1])) {
			t = t[:len(t)-1]
		}
		if len(t) == 0 {
			continue
		}
		s := t[len(t)-1]
		if len([]rune(s)) >= 3 && !surnameStop[s] {
			ns.Surnames[s] = true
		}
		if i < len(primary) {
			for _, g := range t[:len(t)-1] {
				if !surnameStop[g] && !creditWords[g] {
					ns.Given[g] = true
				}
			}
		}
	}
	return ns
}

func isNum(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

var trailPunct = " \t-–—/:;,.(|&+"

// StripAuthor removes author-name credits from a title: "Pride and Prejudice by Jane Austen" ->
// "Pride and Prejudice"; "Fahrenheit 451 Ray Bradbury" -> "Fahrenheit 451"; "Mary Shelley's Frankenstein"
// -> "Frankenstein"; "Walt Whitman" -> "". Tokens that are also in keep (the main title) never trigger.
//
// aggressive=false (display titles): only a trailing credit is cut, and only when it follows "by"/"par"
// or a separator, or is a full name of 2+ words at the end ("The Odyssey of Homer" and "Grimm's Fairy
// Tales" stay). aggressive=true (alt titles): any credit goes, a leading name and its "'s" too.
func StripAuthor(s string, ns NameSet, keep map[string]bool, aggressive bool) string {
	for iter := 0; iter < 3; iter++ {
		ws := words(s)
		i := -1
		for k, w := range ws {
			if ns.Surnames[w.f] && !keep[w.f] {
				i = k
				break
			}
		}
		if i < 0 {
			return s
		}
		j := i
		for j > 0 && !keep[ws[j-1].f] && (ns.Given[ws[j-1].f] || len([]rune(ws[j-1].f)) == 1 && !isNum(ws[j-1].f)) {
			j--
		}
		if aggressive && j > 0 && creditWords[ws[j-1].f] {
			j--
		}
		k := i
		for k+1 < len(ws) && (ns.Given[ws[k+1].f] || ns.Surnames[ws[k+1].f] || ws[k+1].f == "jr" || ws[k+1].f == "s") && !keep[ws[k+1].f] {
			k++
		}
		if !aggressive {
			sepBefore := j > 0 && (creditWords[ws[j-1].f] && ws[j-1].f != "and" && ws[j-1].f != "et" && ws[j-1].f != "de" ||
				strings.ContainsAny(s[ws[j-1].end:ws[j].start], "-–—/:;,|"))
			atEnd := k == len(ws)-1
			genitive := j > 0 && (ws[j-1].f == "of" || ws[j-1].f == "de" || ws[j-1].f == "d" || ws[j-1].f == "du")
			if j == 0 || genitive || !(sepBefore || atEnd && k > j) {
				return s
			}
			if j > 0 && creditWords[ws[j-1].f] {
				j--
			}
			s = strings.TrimSpace(strings.TrimRight(s[:ws[j].start], trailPunct))
			if s == "" {
				return ""
			}
			continue
		}
		if j == 0 { // name first: "Mary Shelley's Frankenstein", "Sun Tzu on the Art of War"
			rest := s[ws[k].end:]
			s = strings.TrimLeft(rest, trailPunct+"'’s")
			if strings.HasPrefix(strings.ToLower(rest), "'s ") || strings.HasPrefix(strings.ToLower(rest), "’s ") {
				s = strings.TrimLeft(rest[3:], trailPunct)
			}
		} else {
			s = trimDangling(strings.TrimRight(s[:ws[j].start], trailPunct))
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return ""
		}
	}
	return s
}

var dangling = map[string]bool{"of": true, "de": true, "du": true, "des": true, "d": true, "the": true, "a": true, "an": true,
	"and": true, "et": true, "by": true, "par": true, "from": true, "to": true, "with": true, "le": true, "la": true, "les": true, "l": true}

// trimDangling: "The Odyssey of" -> "The Odyssey" after a name was cut off.
func trimDangling(s string) string {
	for i := 0; i < 3; i++ {
		ws := words(s)
		if len(ws) < 2 || !dangling[ws[len(ws)-1].f] {
			break
		}
		s = strings.TrimRight(s[:ws[len(ws)-1].start], trailPunct+"'’")
	}
	return s
}

// noiseTail: words stripped from the end of a title ("Wuthering Heights Annotated"); editionMod: words
// stripped together with a final "edition" ("Hunger Games Special Edition").
var noiseTail = map[string]bool{}
var editionMod = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`annotated annote annotee illustrated illustre illustree unabridged abridged edition`) {
		noiseTail[w] = true
	}
	for _, w := range strings.Fields(`special anniversary deluxe collector collectors illustrated annotated enhanced gift revised new
		expanded definitive complete international student teacher kindle large print school library movie tie in media
		first 1st 2nd 3rd second third numbered lettered limited signed paperback hardcover`) {
		editionMod[w] = true
	}
}

// CleanTitle: the clean form of an edition or member-work title used as a display or alt title.
// Bracketed notes go, author credits go, edition noise at the end goes, a final period goes.
func CleanTitle(s string, ns NameSet, keep map[string]bool, aggressive bool) string {
	s = parenRe.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	s = StripAuthor(s, ns, keep, aggressive)
	prevEdition := false
	for it := 0; it < 5; it++ {
		ws := words(s)
		if len(ws) < 2 {
			break
		}
		last := ws[len(ws)-1].f
		if !(noiseTail[last] || prevEdition && editionMod[last]) {
			break
		}
		// never strip down to nothing or to a lone article
		rest := strings.TrimRight(s[:ws[len(ws)-1].start], trailPunct)
		if r := toks(rest); len(r) == 0 || len(r) == 1 && articles[r[0]] {
			break
		}
		prevEdition = last == "edition"
		s = rest
	}
	s = strings.TrimRight(strings.TrimSpace(s), " .,;:/-")
	return s
}

// ---------- titles ----------

// Ed is one English/French/no-language edition of a work's group.
type Ed struct {
	Lang          int // bit 1 English, bit 2 French, 0 none
	Title, Prefix string
	Sub           string
	Logs          int
	ID            int64 // edition id: last tie-break ("lowest id wins"), so the output does not depend on row order
}

type keyStat struct {
	key      string
	nEN, nFR int
	nMem     int // member works and no-language editions with this title
	nUnt     int // no-language editions only
	logs     int
	lang     int
	altForms map[string]int // aggressive clean form -> editions, weighted 1 + reading logs
	dispEN   map[string]int // display clean form -> English editions, weighted 1 + reading logs
	dispFR   map[string]int
	subsEN   map[string]int // folded subtitle -> editions
	subsFR   map[string]int
	subForm  map[string]string
	subLogs  map[string]int   // folded subtitle -> reading logs of its editions (tie-break)
	subID    map[string]int64 // folded subtitle -> lowest edition id carrying it (last tie-break)
	named    map[string]bool  // display forms that still carry an author's name ("The Iliad of Homer")
}

func (k *keyStat) n() int { return k.nEN + k.nFR + k.nMem }

// TitleResult is what the title rules decide for one work.
type TitleResult struct {
	Title, Sub  string
	Switched    bool
	Lang        string // "en"/"fr" when switched
	TitleEN     string // dominant English edition title when its key differs from Title's ("" otherwise)
	TitleFR     string
	Alts        []Alt
	CanonInEF   int // EN/FR editions whose main key equals the canonical title's
	TopEF       int // editions of the most common EN/FR main key
	DisplayInEF int // the same for the title shown after the rule
	HasEF       bool
	AuthorCut   int // edition/member titles that carried an author credit
}

// Alt is one kept alternative title.
type Alt struct {
	Title string
	Lang  int // 1 English, 2 French, 3 both, 0 member work / no-language edition / original title
}

// Parameters of the title rules.
const (
	switchRatio      = 10 // switch when canonical-key EN/FR editions * switchRatio < top-key editions
	altCap           = 5  // alt titles kept per work
	genericSwitchMin = 20 // a generic-looking title ("The Reader", "Poems") replaces one with no EN/FR editions only from 20 editions
	altMinEF         = 3  // EN/FR editions needed by an alt that is not the original or top English/French title
	altMinShare      = 2  // ... and at least this % of the work's EN/FR editions
)

func joinPrefixT(p, t string) string {
	if p == "" {
		return t
	}
	if strings.HasSuffix(p, " ") || strings.HasSuffix(p, "'") || strings.HasSuffix(p, "’") || strings.HasSuffix(p, "-") {
		return p + t
	}
	return p + " " + t
}

// bestForm picks how a title is written. The most common surface form wins (mixed case beats ALL CAPS
// and all lower-case at equal counts); then
//   - a leading article that bulk imports dropped comes back when at least 10% of the editions have it
//     ("Trial" 380, "The Trial"/"The trial" 81 -> "The ...");
//   - for English, Title Case wins over sentence case when at least a quarter as common
//     ("The trial" 36, "The Trial" 31 -> "The Trial"). French keeps its sentence case.
func bestForm(m map[string]int, english bool) string {
	// fix round 1: a form that names one volume ("Anna Karénine - Tome II", "1Q84 [1/3]") never
	// names the book while a form without a volume marker exists
	if nv := withoutVolume(m); len(nv) > 0 && len(nv) < len(m) {
		m = nv
	}
	best, bn := "", -1
	for f, n := range m {
		score := n * 4
		if f != strings.ToLower(f) && f != strings.ToUpper(f) {
			score += 2
		}
		if score > bn || score == bn && (len(f) < len(best) || len(f) == len(best) && f < best) {
			best, bn = f, score
		}
	}
	if best == "" {
		return ""
	}
	bf := Fold(best)
	same := map[string]int{} // forms written the same way as the chosen one, give or take case and punctuation
	total := 0
	for f, n := range m {
		if Fold(f) == bf {
			same[f] = n
			total += n
		}
	}
	if bt := strings.Fields(bf); len(bt) > 0 && !articles[bt[0]] {
		withArt := map[string]int{}
		na := 0
		for f, n := range m {
			t := toks(f)
			if len(t) == len(bt)+1 && articles[t[0]] && strings.Join(t[1:], " ") == bf {
				withArt[f] = n
				na += n
			}
		}
		if na > 0 && 10*na >= total {
			same = withArt
		}
	}
	pick, pn := "", -1
	for f, n := range same {
		if n > pn || n == pn && f < pick {
			pick, pn = f, n
		}
	}
	if english && !titleCase(pick) {
		tc, tn := "", -1
		for f, n := range same {
			if titleCase(f) && (n > tn || n == tn && f < tc) {
				tc, tn = f, n
			}
		}
		if tn > 0 && 4*tn >= pn {
			pick = tc
		}
	}
	return pick
}

// HasVolumeMarker: an explicit volume marker ("tome 2", "vol. III", "part 1", "#3", "[1/3]").
func HasVolumeMarker(t string) bool { return volRe.MatchString(t) || slashVolRe.MatchString(t) }

func withoutVolume(m map[string]int) map[string]int {
	out := map[string]int{}
	for f, n := range m {
		if !HasVolumeMarker(f) {
			out[f] = n
		}
	}
	return out
}

var smallWords = map[string]bool{"a": true, "an": true, "the": true, "and": true, "or": true, "of": true, "in": true,
	"on": true, "at": true, "to": true, "for": true, "by": true, "with": true, "from": true, "as": true, "but": true, "nor": true}

// titleCase: every word of 4+ letters that is not a small word starts with a capital, and there is one.
func titleCase(s string) bool {
	n := 0
	for _, w := range strings.Fields(s) {
		r := []rune(strings.Trim(w, "\"'“”‘’(),.:;!?-"))
		if len(r) < 4 || smallWords[strings.ToLower(string(r))] || !unicode.IsLetter(r[0]) {
			continue
		}
		if !unicode.IsUpper(r[0]) {
			return false
		}
		n++
	}
	return n > 0
}

// noDigits: the key without numbers, so that "Persepolis 1-4" is not switched to "Persepolis 2".
func noDigits(k string) string {
	var out []string
	for _, w := range strings.Fields(k) {
		if strings.Trim(w, "0123456789") != "" && !volWord[w] {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// articleForm: the title with the leading article that its editions use, when the title has none and the
// editions with the same words that carry one weigh at least a third of those without, i.e. 25% of all
// (weighted 1 + logs): "Wager" -> "The Wager" (27%), "Metamorphosis" -> "The Metamorphosis" (47%); not
// "The Concepts of physics" (16%), "The World of Ptavvs" (10%), "The Agamemnon" (23%). Only forms in the display title's language count: English editions and
// the/a/an when the title's key has at least as many English as French editions, else French editions
// and le/la/les/l'/un/une (so no "L'Edda" or "Die Fröhliche Wissenschaft" on English-shown titles).
// Generic titles ("Poems") get no article. The article is written with a capital and lower case after it
// ("THE" -> "The"); the title's own spelling is kept after it, except that a French title whose editions
// write the next word lower-case gets it lower-case ("La psychologie de l'enfant").
func articleForm(title string, s *keyStat) string {
	tt := toks(title)
	if len(tt) == 0 || articles[tt[0]] || tt[0] == "l" || IsGeneric(MainKey(title)) {
		return ""
	}
	french := s.nFR > s.nEN
	forms, arts := s.dispEN, enArticles
	if french {
		forms, arts = s.dispFR, frArticles
	}
	ft := Fold(title)
	same, with, lower := 0, map[string]int{}, map[string]int{}
	for f, n := range forms {
		t := toks(f)
		switch {
		case Fold(f) == ft:
			same += n
		case len(t) == len(tt)+1 && arts[t[0]] && strings.Join(t[1:], " ") == strings.Join(tt, " "):
			fw := strings.Fields(f)
			w, next := fw[0], ""
			if len(fw) > 1 {
				next = fw[1]
			}
			if t[0] == "l" { // "L'étranger": the article is glued to the word
				w = string([]rune(f)[:2])
				next = string([]rune(f)[2:])
			}
			w = strings.ToLower(w)
			with[w] += n
			if r := []rune(next); len(r) > 0 && unicode.IsLower(r[0]) {
				lower[w] += n
			}
		}
	}
	best, bn, total := "", 0, 0
	for w, n := range with {
		total += n
		if n > bn || n == bn && w < best {
			best, bn = w, n
		}
	}
	if total == 0 || 3*total < same { // T4: the article forms weigh >= 1/3 of the forms without (25%; T2 uses 10%)
		return ""
	}
	r := []rune(best)
	r[0] = unicode.ToUpper(r[0])
	rest := title
	if french && 2*lower[best] > bn {
		tr := []rune(rest)
		tr[0] = unicode.ToLower(tr[0])
		rest = string(tr)
	}
	if strings.HasSuffix(string(r), "'") || strings.HasSuffix(string(r), "’") {
		return string(r) + rest
	}
	return string(r) + " " + rest
}

var enArticles = map[string]bool{"the": true, "a": true, "an": true}
var frArticles = map[string]bool{"le": true, "la": true, "les": true, "l": true, "un": true, "une": true}

// unnamed drops display forms that keep an author's name when the forms without one are at least a
// quarter of the editions ("The Iliad" beats "The Iliad of Homer").
func unnamed(forms map[string]int, named map[string]bool) map[string]int {
	with, without := 0, 0
	for f, n := range forms {
		if named[f] {
			with += n
		} else {
			without += n
		}
	}
	if with == 0 || 4*without < with {
		return forms
	}
	out := map[string]int{}
	for f, n := range forms {
		if !named[f] {
			out[f] = n
		}
	}
	return out
}

// sentenceCase: library-catalogue style, only the first word (and proper nouns) capitalised:
// "The magic mountain", "A vindication of the rights of woman". True when 2+ words of 4+ letters
// that are not small words start lower-case.
func sentenceCase(s string) bool {
	lower := 0
	for i, w := range strings.Fields(s) {
		r := []rune(strings.Trim(w, "\"'“”‘’(),.:;!?-"))
		if i == 0 || len(r) < 4 || smallWords[strings.ToLower(string(r))] || !unicode.IsLetter(r[0]) {
			continue
		}
		if unicode.IsLower(r[0]) {
			lower++
		}
	}
	return lower >= 1
}

// toTitleCase capitalises the first letter of every word except small words (and keeps the first word
// and words after ":" capitalised). Letters after the first are left as they are.
func toTitleCase(s string) string {
	ws := strings.Fields(s)
	for i, w := range ws {
		r := []rune(w)
		if !unicode.IsLower(r[0]) {
			continue
		}
		if i > 0 && smallWords[strings.ToLower(w)] && !strings.HasSuffix(ws[i-1], ":") {
			continue
		}
		r[0] = unicode.ToUpper(r[0])
		ws[i] = string(r)
	}
	return strings.Join(ws, " ")
}

var frWords, otherWords = map[string]bool{}, map[string]bool{}

func init() {
	for _, w := range strings.Fields(`qui mon mes ton tes ses notre votre leur leurs les des du au aux et une est sont pas sur dans
		avec chez cette ces nous vous je ou`) {
		frWords[w] = true
	}
	for _, w := range strings.Fields(`el los las del y una il della dei degli gli di che nel nella delle os um uma do dos
		der die das und ein eine von zu mit im the of and`) {
		otherWords[w] = true
	}
}

// Frenchish: a title written in French, by its function words: at least one French-only word ("qui",
// "mon", "du", "et", "des") and no Spanish, Italian, Portuguese, German or English one.
func Frenchish(t string) bool {
	fr := false
	for _, w := range toks(t) {
		if otherWords[w] {
			return false
		}
		if frWords[w] {
			fr = true
		}
	}
	return fr
}

// markerRe: words that mark an omnibus, an adaptation or a book the round-4 drop rules remove (study
// guides, summaries, colouring books). A canonical title carrying one is never switched (T1 refusal):
// the switch would hide the marker from the drop rules and fold the record into the real book's row
// ("Bram Stoker's Dracula omnibus" -> "Dracula", "The Kite Runner--the graphic novel" -> "The Kite Runner").
// Matched on the folded title.
var markerRe = regexp.MustCompile(`\b(graphic novels?|manga|omnibus|works|novels|study guides?|summary|summaries|` +
	`box(ed)? set|boxset|sparknotes|cliffs ?notes|screenplay|adaptation|colou?ring|workbook|trilogy|collection|` +
	`roman graphique|bande dessinee|integrale|oeuvres|romans|resume|fiche de lecture)\b`)

// HasMarker reports whether a title carries one of the markerRe words.
func HasMarker(t string) bool { return markerRe.MatchString(Fold(t)) }

// strongMarkerRe: the markers that also count in a canonical subtitle. Weak ones ("works", "summaries",
// "collection") are common in edition subtitles of real books ("(Collected Works of Mary Wollstonecraft)",
// "Volume XIV, Summaries. Fragments" on Livy) and do not block a switch there.
var strongMarkerRe = regexp.MustCompile(`\b(graphic novels?|manga|omnibus|study guides?|box(ed)? set|boxset|sparknotes|` +
	`cliffs ?notes|screenplay|colou?ring|roman graphique|bande dessinee|fiche de lecture)\b`)

// markedCanon: the canonical title has a marker, or its subtitle a strong one.
func markedCanon(title, sub string) bool {
	return HasMarker(title) || strongMarkerRe.MatchString(Fold(sub))
}

var foreignWords, englishWords = map[string]bool{}, map[string]bool{}

func init() {
	for _, w := range strings.Fields(`el los las del y una unos il della dei degli gli di che nel nella delle os um uma do dos
		der die das und ein eine von zu mit im het een van els amb eta och af og`) {
		foreignWords[w] = true
	}
	for _, w := range strings.Fields(`the of and a an to in for with on my your`) {
		englishWords[w] = true
	}
}

// ForeignTitle: an untagged edition's title that is neither English nor French: another script, or a
// Spanish/Italian/Portuguese/German/Dutch/Catalan/Basque/Scandinavian function word and no English one
// ("Los únicos indios buenos", "Calibán y la bruja"). Credits on such editions do not count (U3).
func ForeignTitle(t string) bool {
	if NonLatin(t) {
		return true
	}
	f := false
	for _, w := range toks(t) {
		if englishWords[w] {
			return false
		}
		if foreignWords[w] {
			f = true
		}
	}
	return f
}

// onlyNames: the title is just an author's name ("Thea Stilton", "Walt Whitman").
func onlyNames(key string, ns NameSet) bool {
	t := strings.Fields(key)
	for _, w := range t {
		if !ns.Surnames[w] && !ns.Given[w] {
			return false
		}
	}
	return len(t) > 0
}

// Titles applies the display-title and alt-title rules to one work.
//
//	canon, canonSub: the work's current title and subtitle (canonical work's, prefix restored);
//	eds: the group's English/French/no-language editions; memberTitles: the other member works' titles;
//	oldAlts: the current alt titles (kept as they are when doAlt is false);
//	ns: the work's author name tokens; doTitle/doAlt switch the two rules on.
func Titles(canon, canonSub string, eds []Ed, memberTitles []string, oldAlts []Alt, ns NameSet, doTitle, doAlt bool) TitleResult {
	r := TitleResult{Title: canon, Sub: canonSub}
	keep := map[string]bool{}
	for _, t := range toks(canon + " " + canonSub) {
		keep[t] = true
	}
	stats := map[string]*keyStat{}
	get := func(k string) *keyStat {
		s := stats[k]
		if s == nil {
			s = &keyStat{key: k, altForms: map[string]int{}, dispEN: map[string]int{}, dispFR: map[string]int{},
				subsEN: map[string]int{}, subsFR: map[string]int{}, subForm: map[string]string{}, named: map[string]bool{},
				subLogs: map[string]int{}, subID: map[string]int64{}}
			stats[k] = s
		}
		return s
	}
	for _, e := range eds {
		full := joinPrefixT(e.Prefix, e.Title)
		ca := CleanTitle(full, ns, keep, true)
		cd := CleanTitle(full, ns, keep, false)
		if ca != CleanTitle(full, NameSet{}, keep, true) {
			r.AuthorCut++
		}
		k := MainKey(ca)
		if k == "" {
			continue
		}
		s := get(k)
		wt := 1 + e.Logs // how a title is written: the editions people read count more ("The metamorphosis" 30 editions / 1,593 logs vs "Metamorphosis" 622 / 932)
		s.altForms[ca] += wt
		s.logs += e.Logs
		s.lang |= e.Lang & 3
		if cd != ca {
			s.named[cd] = true
		}
		fs := Fold(e.Sub)
		if fs != "" {
			s.subLogs[fs] += e.Logs
			if id, ok := s.subID[fs]; !ok || e.ID < id {
				s.subID[fs] = e.ID
				s.subForm[fs] = e.Sub // the form of the lowest-id edition
			}
		}
		if e.Lang&1 != 0 {
			s.nEN++
			s.dispEN[cd] += wt
			if fs != "" {
				s.subsEN[fs]++
			}
		}
		if e.Lang&2 != 0 {
			s.nFR++
			s.dispFR[cd] += wt
			if fs != "" {
				s.subsFR[fs]++
			}
		}
		if e.Lang&3 == 0 {
			s.nMem++
			s.nUnt++
		} else {
			r.HasEF = true
		}
	}
	k0 := MainKey(canon)
	if s := stats[k0]; s != nil {
		r.CanonInEF = s.nEN + s.nFR
	}
	var topEN, topFR *keyStat
	for _, s := range stats {
		if s.nEN > 0 && (topEN == nil || s.nEN > topEN.nEN || s.nEN == topEN.nEN && (s.logs > topEN.logs || s.logs == topEN.logs && s.key < topEN.key)) {
			topEN = s
		}
		if s.nFR > 0 && (topFR == nil || s.nFR > topFR.nFR || s.nFR == topFR.nFR && (s.logs > topFR.logs || s.logs == topFR.logs && s.key < topFR.key)) {
			topFR = s
		}
	}
	top := 0
	if topEN != nil {
		top = topEN.nEN
	}
	if topFR != nil && topFR.nFR > top {
		top = topFR.nFR
	}
	r.TopEF = top
	// ---- display title ----
	if doTitle && top > 0 {
		nl := NonLatin(canon)
		need := 2
		if nl {
			need = 1
		}
		// a French book: the French editions use the canonical title, or the canonical title is French and
		// on at least one edition (French editions are often untagged: "La vérité sur l'affaire Harry Quebert")
		frenchFirst := !nl && (topFR != nil && topFR.key == k0 || Frenchish(canon) && stats[k0] != nil && stats[k0].n() > 0)
		if top >= need && (nl || r.CanonInEF*switchRatio < top) && !frenchFirst {
			ch, lang := topEN, "en"
			if topEN == nil || topFR != nil && topFR.nFR > topEN.nEN {
				ch, lang = topFR, "fr"
			}
			// T1 refusal: no switch away from (or to) a title with an omnibus / adaptation / drop marker
			marked := markedCanon(canon, canonSub) || ch != nil && HasMarker(ch.key)
			if ch != nil && !marked && ch.key != k0 && (!IsGeneric(ch.key) || r.CanonInEF == 0 && top >= genericSwitchMin) && !onlyNames(ch.key, ns) && noDigits(ch.key) != noDigits(k0) {
				forms, subs, n := ch.dispEN, ch.subsEN, ch.nEN
				if lang == "fr" {
					forms, subs, n = ch.dispFR, ch.subsFR, ch.nFR
				}
				r.Title = bestForm(unnamed(forms, ch.named), lang == "en")
				if lang == "en" && sentenceCase(r.Title) {
					r.Title = toTitleCase(r.Title)
				}
				r.Sub = ""
				// T3: most common subtitle; ties: more reading logs, then the lowest edition id
				bestSub, bestFS := 0, ""
				for fs, c := range subs {
					if 2*c < n || c < 2 {
						continue
					}
					if c > bestSub || c == bestSub && (ch.subLogs[fs] > ch.subLogs[bestFS] ||
						ch.subLogs[fs] == ch.subLogs[bestFS] && ch.subID[fs] < ch.subID[bestFS]) {
						bestSub, bestFS = c, fs
					}
				}
				if bestFS != "" {
					r.Sub = ch.subForm[bestFS]
				}
				r.Switched, r.Lang = true, lang
			}
		}
	}
	dk := MainKey(r.Title)
	artForm := ""
	if s := stats[dk]; s != nil {
		r.DisplayInEF = s.nEN + s.nFR
		if !r.Switched {
			artForm = articleForm(r.Title, s)
			if doTitle && artForm != "" {
				r.Title, artForm = artForm, ""
			}
		}
	}
	if topEN != nil && topEN.key != dk {
		r.TitleEN = bestForm(topEN.dispEN, true)
	}
	if topFR != nil && topFR.key != dk {
		r.TitleFR = bestForm(topFR.dispFR, false)
	}
	// ---- alt titles ----
	if !doAlt {
		r.Alts = oldAlts
		if r.Switched { // keep the original title findable even without the alt rule
			r.Alts = append([]Alt{{canon, 0}}, oldAlts...)
		}
		return r
	}
	for _, t := range memberTitles {
		c := CleanTitle(t, ns, keep, true)
		if c != CleanTitle(t, NameSet{}, keep, true) {
			r.AuthorCut++
		}
		k := MainKey(c)
		if k == "" {
			continue
		}
		s := get(k)
		s.altForms[c]++
		s.nMem++
	}
	used := map[string]bool{dk: true}
	kept := [][]string{strings.Fields(dk)}
	var out []Alt
	// strict=false (original title, top English/French title): only duplicates are refused.
	add := func(title string, lang int, strict bool) {
		k := MainKey(title)
		if k == "" || used[k] || len(out) >= altCap {
			return
		}
		if strict && (IsGeneric(k) || NonLatin(title) || redundant(strings.Fields(k), kept)) {
			return
		}
		used[k] = true
		kept = append(kept, strings.Fields(k))
		out = append(out, Alt{title, lang})
	}
	if artForm != "" { // alt rule alone: the title with its article stays searchable ("The Wager" for "Wager")
		used[""] = true
		out = append(out, Alt{artForm, 0})
	}
	efTotal := 0
	for _, s := range stats {
		efTotal += s.nEN + s.nFR
	}
	minTop := 1 // the top English / French title
	if efTotal >= 10 {
		minTop = 2
	}
	minEF := altMinEF // any other title: altMinEF editions and altMinShare of the work's EN/FR editions
	if m := (efTotal*altMinShare + 99) / 100; m > minEF {
		minEF = m
	}
	if r.Switched { // the original title stays findable, in any script, without author credits
		kd := map[string]bool{}
		for _, t := range toks(r.Title + " " + r.Sub) {
			kd[t] = true
		}
		orig := CleanTitle(canon, ns, kd, true)
		if orig == "" {
			orig = canon
		}
		add(orig, 0, false)
	}
	if topEN != nil && topEN.nEN >= minTop {
		add(bestForm(topEN.altForms, true), topEN.lang, false) // search forms: author credits cut
	}
	// A2, display = top English key (or tied with it): the best other English key stays when it has 2+
	// editions counting untagged ones with the same key, and at least half as many English editions as
	// the display key ("No One Writes to the Colonel", tied 2-2 with the Spanish display title; not "King
	// Kong Theory", 2 stray editions in Jane Eyre's group). Same refusals as A3.
	if topEN != nil && topEN.key == dk {
		var alt *keyStat
		for _, s := range stats {
			if s.key == dk || s.nEN == 0 || s.nEN+s.nUnt < 2 || 2*s.nEN < topEN.nEN {
				continue
			}
			if alt == nil || s.nEN > alt.nEN || s.nEN == alt.nEN && (s.nMem > alt.nMem || s.nMem == alt.nMem &&
				(s.logs > alt.logs || s.logs == alt.logs && s.key < alt.key)) {
				alt = s
			}
		}
		if alt != nil {
			add(bestForm(alt.altForms, true), alt.lang, true)
		}
	}
	if topFR != nil { // a French translation title is kept from one edition: French users type it
		add(bestForm(topFR.altForms, false), topFR.lang, false)
	}
	var rest []*keyStat
	for _, s := range stats {
		if r.HasEF && s.nEN+s.nFR < minEF { // with EN/FR editions, only titles that EN/FR editions use
			continue
		}
		rest = append(rest, s)
	}
	sort.Slice(rest, func(i, j int) bool {
		a, b := rest[i], rest[j]
		if a.nEN+a.nFR != b.nEN+b.nFR {
			return a.nEN+a.nFR > b.nEN+b.nFR
		}
		if a.n() != b.n() {
			return a.n() > b.n()
		}
		if a.logs != b.logs {
			return a.logs > b.logs
		}
		return a.key < b.key
	})
	for _, s := range rest {
		add(bestForm(s.altForms, s.lang&1 != 0), s.lang, true)
	}
	r.Alts = out
	return r
}

// redundant: an alt key that only repeats a kept title. kept[0] is the display title.
//   - shorter: all its words are in a kept title ("Harry Potter" for "Harry Potter et l'Ordre du Phénix",
//     "Confessions of a Shopaholic" for the omnibus "Confessions of a Shopaholic, Shopaholic Takes
//     Manhattan"), unless what it leaves out is only volume numbers ("Persepolis" for "Persepolis 1-4"
//     stays);
//   - longer: it starts with a kept title ("Emma Annotated and Illustrated Book", "Brave New World and
//     Brave New World Revisited"), unless the rest is an alternative title ("Becket ou l'honneur de Dieu",
//     "Frankenstein, or the Modern Prometheus").
func redundant(k []string, kept [][]string) bool {
	for _, t := range kept {
		in := map[string]bool{}
		for _, w := range t {
			in[w] = true
		}
		sub := true
		for _, w := range k {
			if !in[w] {
				sub = false
				break
			}
		}
		if sub {
			ka := map[string]bool{}
			for _, w := range k {
				ka[w] = true
			}
			onlyNums := true
			for _, w := range t {
				if !ka[w] && !volWord[w] && strings.Trim(w, "0123456789") != "" {
					onlyNums = false
					break
				}
			}
			if !onlyNums {
				return true
			}
		}
		if len(k) > len(t) && strings.Join(k[:len(t)], " ") == strings.Join(t, " ") && !altTitleWord[k[len(t)]] {
			return true
		}
	}
	return false
}

var volWord = map[string]bool{"and": true, "et": true, "i": true, "ii": true, "iii": true, "iv": true, "v": true, "vol": true,
	"volume": true, "volumes": true, "tome": true, "tomes": true, "book": true, "books": true, "part": true, "parts": true,
	"one": true, "two": true, "three": true, "four": true, "five": true}
var altTitleWord = map[string]bool{"or": true, "ou": true, "oder": true, "o": true}

// ---------- authors ----------

// AuthorEvidence counts how the group's English/French editions credit one listed author.
type AuthorEvidence struct {
	EdAuth   int  // editions listing the author (same OL id or same name key) in edition authors
	BsAuth   int  // editions whose by_statement names them outside any role phrase
	CtAuth   int  // editions whose contributors list them with an author-like role
	RoleTr   int  // editions crediting them as translator
	RoleIl   int  // ... as illustrator, cover artist, colourist, photographer
	RoleEd   int  // ... as editor, introduction, notes, adapter, narrator, compiler
	Creator  bool // Wikidata: comics artist / cartoonist / manga artist (illustration counts as authorship)
	TrOnly   bool // Wikidata occupations are only translator/editor
	Fame     int  // Wikidata sitelinks
	EFCredit int  // English/French editions crediting them as an author (any of the three ways)
	EFEds    int  // English/French editions of the group
}

func (e AuthorEvidence) Credit() int {
	c := max(e.EdAuth, e.BsAuth, e.CtAuth)
	if e.Creator { // comics: "texte de Goscinny ; dessins de Uderzo" credits both creators
		c = max(c, e.RoleIl)
	}
	return c
}

func (e AuthorEvidence) Role() int {
	r := e.RoleTr + e.RoleEd
	if !e.Creator {
		r += e.RoleIl
	}
	return r
}

// Listed is one listed author of a work, in order.
type Listed struct {
	ID   int64
	OL   int64
	Name string // display name (already Latinised)
	Key  string // name key (dedupe.NameKeys)
	Ev   AuthorEvidence
	Alts []string // other Latin names of the record (OL alternate names, verified Wikidata names): duplicates
}

// WorkCtx is what the author rules need to know about the work itself.
type WorkCtx struct {
	Title      string // display title + subtitle: a co-author made of title words is junk ("Make Your Make Your Bed")
	Translated bool   // the work is a translation (switched or non-Latin original title, non-Latin original
	// author name, or an edition with translated_from / translation_of)
}

// AuthorDecision: kept authors in display order, and why each other one was dropped.
type AuthorDecision struct {
	Kept    []Listed
	Dropped map[int64]string
	Swapped bool
}

const (
	shareMin   = 0.2 // a co-author is credited on >= 20% as many editions as the first author
	fameLow    = 5   // sitelinks below which a first author may yield to a famous co-author
	fameHigh   = 50
	displayMax = 3
)

// roleInName: a role written into the author record's name ("Christian Birmingham (illustrator)").
var roleInName = regexp.MustCompile(`(?i)[(\[,]\s*(illustrat|translat|editor|ed\.|trad|narrat|reader|foreword|introduction)`)

func compatibleFirst(a, b string) bool {
	if a == "" || b == "" || a == b {
		return true
	}
	ra, rb := []rune(a), []rune(b)
	return (len(ra) == 1 || len(rb) == 1) && ra[0] == rb[0]
}

// nameWordsDrop: honorifics and role words left out when names are compared (U1).
var nameWordsDrop = map[string]bool{"sir": true, "dame": true, "lord": true, "lady": true, "mrs": true, "mr": true,
	"ms": true, "dr": true, "prof": true, "professor": true, "rev": true, "reverend": true, "madame": true, "mme": true,
	"teacher": true, "author": true, "editor": true, "ed": true, "illustrator": true, "translator": true, "phd": true,
	"md": true, "undifferentiated": true, "jr": true, "sr": true}

// nameSig: a name's words, folded, after the N3 flip, without honorifics, role words and single letters,
// sorted: "Morris, Heather teacher." = "Morris Heather" = "Heather Morris"; "Sir Karl Raimund Popper" ->
// "karl popper raimund".
func nameSig(n string) []string {
	n = parenRe.ReplaceAllString(n, " ")
	var keep []string
	for _, w := range strings.Fields(n) {
		if !nameWordsDrop[Fold(w)] {
			keep = append(keep, w)
		}
	}
	var out []string
	for _, t := range toks(flipComma(strings.Join(keep, " "))) {
		if len([]rune(t)) > 1 && !nameWordsDrop[t] {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

// sameSig: equal signatures, or the shorter one (2+ words) inside the longer ("Karl Popper" vs "Karl Raimund
// Popper").
func sameSig(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	in := map[string]bool{}
	for _, w := range b {
		in[w] = true
	}
	for _, w := range a {
		if !in[w] {
			return false
		}
	}
	return len(a) >= 2 || len(a) == len(b)
}

var orgWord = map[string]bool{"books": true, "press": true, "publishing": true, "publishers": true, "publisher": true,
	"inc": true, "ltd": true, "llc": true, "company": true, "staff": true, "team": true, "studio": true, "studios": true,
	"verlag": true, "editions": true, "editorial": true, "group": true, "corporation": true, "corp": true}

// junkName: a co-author record that is not one person's name: two or more of , ; / ("Parrado, Nando;
// Rause, Vince", "Berger, Peter L., Luckmann, Thomas A."), ALL CAPS ("GIRARD JOE/BROWN"), a publisher word
// ("Chesterton Books"), or only words of the work's title with a word repeated ("Make Your Make Your Bed").
func junkName(n string, title map[string]bool) bool {
	if strings.Count(n, ",")+strings.Count(n, ";")+strings.Count(n, "/") >= 2 || strings.ContainsAny(n, ";/") {
		return true
	}
	letters, upper := 0, 0
	for _, r := range n {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		}
	}
	if letters >= 4 && upper == letters {
		return true
	}
	t := toks(n)
	allTitle, seen, repeat := len(t) > 0 && len(title) > 0, map[string]bool{}, false
	for _, w := range t {
		if orgWord[w] {
			return true
		}
		if !title[w] {
			allTitle = false
		}
		repeat = repeat || seen[w]
		seen[w] = true
	}
	return allTitle && repeat // "Make Your Make Your Bed"; not "Malcolm X" on "The Autobiography of Malcolm X"
}

// mergeEv: the evidence of two records of the same person, field by field the larger.
func mergeEv(a, b AuthorEvidence) AuthorEvidence {
	return AuthorEvidence{EdAuth: max(a.EdAuth, b.EdAuth), BsAuth: max(a.BsAuth, b.BsAuth), CtAuth: max(a.CtAuth, b.CtAuth),
		RoleTr: max(a.RoleTr, b.RoleTr), RoleIl: max(a.RoleIl, b.RoleIl), RoleEd: max(a.RoleEd, b.RoleEd),
		Creator: a.Creator || b.Creator, TrOnly: a.TrOnly && b.TrOnly, Fame: max(a.Fame, b.Fame),
		EFCredit: max(a.EFCredit, b.EFCredit), EFEds: max(a.EFEds, b.EFEds)}
}

// ChooseAuthors applies the author rules to a work's listed authors (canonical work order), with no
// knowledge of the work (tests).
func ChooseAuthors(ls []Listed) AuthorDecision { return ChooseAuthorsW(ls, WorkCtx{}) }

// ChooseAuthorsW applies the author rules to a work's listed authors (canonical work order).
func ChooseAuthorsW(ls []Listed, ctx WorkCtx) AuthorDecision {
	d := AuthorDecision{Dropped: map[int64]string{}}
	titleW := map[string]bool{}
	for _, t := range toks(ctx.Title) {
		titleW[t] = true
	}
	// 1. duplicates: same OL id, same name key, or a bare surname of an earlier author. A duplicate's
	// evidence is merged into the record kept (field-wise max), so the record kept is not the weaker one.
	// Junk co-author names are dropped first, so they do not swallow real names as "duplicates".
	var u []Listed
	seenKey := map[string]int{} // -> index in u
	seenSur := map[string]int{}
	seenWord := map[string]int{}
	firstOf := map[string]string{}
	var roleNamed []Listed
	type sigOwner struct {
		sig []string
		idx int
	}
	var seenSig []sigOwner
	for pos, a := range ls {
		if pos > 0 && junkName(a.Name, titleW) {
			d.Dropped[a.ID] = "junk name"
			continue
		}
		sig := nameSig(a.Name)
		// other names count only for a name still in another script: OL alternate names and Wikidata aliases
		// often hold co-authors or pen names ("James Patterson and Maxine Paetro", "Robert Galbraith")
		var altSigs [][]string
		if NonLatin(a.Name) {
			for _, x := range a.Alts {
				altSigs = append(altSigs, nameSig(x))
			}
		}
		owner := -1
		for _, so := range seenSig {
			if sameSig(sig, so.sig) {
				owner = so.idx
			}
			for _, as := range altSigs { // "村上 龍" whose alternate name is "Ryū Murakami"
				if len(as) >= 2 && sameSig(as, so.sig) {
					owner = so.idx
				}
			}
		}
		t := toks(a.Name)
		// same name key ("freeman e") is a duplicate only when the first names agree or one is an initial:
		// "Bruce D. Perry" = "Bruce Duncan Perry", but "Elisabeth Freeman" != "Eric Freeman"
		if k, ok := seenKey[a.Key]; ok && a.Key != "" && len(t) > 0 && compatibleFirst(firstOf[a.Key], t[0]) {
			owner = k
		}
		if len(t) == 1 { // a bare surname, or a bare word of an earlier name ("Jager" after "Marilyn Jager Adams")
			if k, ok := seenSur[t[0]]; ok {
				owner = k
			} else if k, ok := seenWord[t[0]]; ok {
				owner = k
			}
		}
		if owner >= 0 {
			d.Dropped[a.ID] = "duplicate"
			u[owner].Ev = mergeEv(u[owner].Ev, a.Ev)
			continue
		}
		if roleInName.MatchString(a.Name) {
			d.Dropped[a.ID] = "credited in a role"
			roleNamed = append(roleNamed, a)
			continue
		}
		idx := len(u)
		if _, ok := seenKey[a.Key]; !ok {
			seenKey[a.Key] = idx
		}
		seenSig = append(seenSig, sigOwner{sig, idx})
		for _, w := range t {
			if _, ok := seenWord[w]; !ok && len([]rune(w)) >= 3 {
				seenWord[w] = idx
			}
		}
		if len(t) > 0 && firstOf[a.Key] == "" {
			firstOf[a.Key] = t[0]
		}
		if len(t) > 0 {
			if _, ok := seenSur[t[len(t)-1]]; !ok {
				seenSur[t[len(t)-1]] = idx
			}
		}
		u = append(u, a)
	}
	if len(u) == 0 && len(roleNamed) > 0 { // never leave a work without an author: "Arthur Rackham (illustrator)"
		u = roleNamed[:1]
		delete(d.Dropped, u[0].ID)
	}
	if len(u) == 0 {
		return d
	}
	// 2. first author: a translator/adapter/editor first, or an unknown name before a famous one, yields
	f := u[0]
	best := -1
	for i := 1; i < len(u); i++ {
		y := u[i]
		if y.Ev.Credit() < 1 || y.Ev.Role() >= y.Ev.Credit() || 2*y.Ev.Credit() < f.Ev.Credit() {
			continue
		}
		roleFirst := f.Ev.Role() >= max(1, f.Ev.Credit())
		fame := f.Ev.Fame < fameLow && y.Ev.Fame >= fameHigh
		if roleFirst || fame {
			if best < 0 || y.Ev.Fame > u[best].Ev.Fame || y.Ev.Fame == u[best].Ev.Fame && y.Ev.Credit() > u[best].Ev.Credit() {
				best = i
			}
		}
	}
	if best > 0 {
		y := u[best]
		u = append([]Listed{y}, append(append([]Listed(nil), u[:best]...), u[best+1:]...)...)
		d.Swapped = true
	}
	// 3. the others: kept only when credited as an author on enough editions and not mostly in a role
	first := u[0]
	d.Kept = append(d.Kept, first)
	fc := first.Ev.Credit()
	thr := max(1, int(math.Ceil(shareMin*float64(fc))))
	if fc > 2 {
		thr = max(thr, 2)
	}
	for _, a := range u[1:] {
		c := a.Ev.Credit()
		switch {
		case ctx.Translated && a.Ev.BsAuth == 0 && a.Ev.CtAuth == 0 && (a.Ev.Fame < fameLow || a.Ev.RoleTr > 0) && !a.Ev.Creator:
			// a translation: a co-author who is only ever an edition-author entry, never named in a by_statement
			// or as an author contributor, and is little known or credited as a translator somewhere, is
			// almost always the translator (Philip Gabriel,
			// Anton Hur, Ginny Tapley Takemori, Stephen Snyder)
			d.Dropped[a.ID] = "translator (translated work, edition-author entries only)"
		case a.Ev.EFEds > 0 && first.Ev.EFCredit > 0 && a.Ev.EFCredit == 0 && !a.Ev.Creator:
			// credited only on untagged editions while the English/French ones credit the first author alone:
			// a translator of an untagged foreign edition ("Xavier Lloveras Puchercós" on Kundera)
			d.Dropped[a.ID] = "credited only on untagged editions"
		case c < thr:
			d.Dropped[a.ID] = "few editions"
		case a.Ev.Role() >= c:
			d.Dropped[a.ID] = "credited in a role"
		case a.Ev.TrOnly && a.Ev.RoleTr > 0:
			d.Dropped[a.ID] = "translator (Wikidata)"
		default:
			if len(d.Kept) < 5 {
				d.Kept = append(d.Kept, a)
			}
		}
	}
	return d
}

// ---------- author display names ----------

// AuthorInfo is what is known about one author record.
type AuthorInfo struct {
	Name       string   // Open Library name
	AltOL      []string // Open Library alternate_names
	Personal   string
	WDen, WDfr string
	WDmul      string
	WDnames    map[string]bool // folded names of the linked Wikidata entity, every language
	WDlatin    []string        // the entity's Latin-script labels and aliases, as written
	BySurname  map[string]int  // English/French by_statements of the author's books naming each candidate surname
}

// surname: the folded last word of a name ("Dostoevsky, Fyodor" -> "dostoevsky").
func surname(n string) string {
	t := toks(flipComma(parenRe.ReplaceAllString(n, " ")))
	if len(t) == 0 {
		return ""
	}
	return t[len(t)-1]
}

// Variants: the Latin spellings an author is known by (Open Library name and alternate names, and the
// Wikidata labels and aliases when the link is verified), "Last, First" flipped.
func Variants(a AuthorInfo) []string {
	var out []string
	seen := map[string]bool{}
	add := func(x string) {
		x = strings.TrimSpace(flipComma(strings.TrimSpace(x)))
		if x == "" || NonLatin(x) || seen[Fold(x)] || len(toks(x)) == 0 {
			return
		}
		seen[Fold(x)] = true
		out = append(out, x)
	}
	add(a.Name)
	for _, x := range a.AltOL {
		add(x)
	}
	if a.verified() {
		add(a.WDen)
		add(a.WDfr)
		add(a.WDmul)
		for _, x := range a.WDlatin {
			add(x)
		}
	}
	return out
}

func (a AuthorInfo) verified() bool {
	if a.WDnames == nil {
		return false
	}
	if a.WDnames[Fold(a.Name)] {
		return true
	}
	for _, x := range a.AltOL {
		if a.WDnames[Fold(x)] {
			return true
		}
	}
	return false
}

// UsualSpelling: when the books' own credits (by_statements of English/French editions) spell the
// surname differently, more often (and 3+ times), and the two spellings are variants of one name
// (edit distance <= 2 and <= a third of the length), the variant written that way is used:
// "Fyodor Dostoyevsky" (Wikidata label; 120 credits) -> "Fyodor Dostoevsky" (150 credits). The variant
// must have the same first word and the same number of words, no comma and not be ALL CAPS, so pen
// names ("Henry Patterson" / "Jack Higgins") and word-order flips are never picked up.
func UsualSpelling(chosen string, a AuthorInfo) (string, bool) {
	if len(a.BySurname) == 0 || NonLatin(chosen) {
		return chosen, false
	}
	cs := surname(chosen)
	ct := toks(chosen)
	best, bn := "", 0
	for s, n := range a.BySurname {
		if s != cs && closeSpelling(s, cs) && (n > bn || n == bn && s < best) {
			best, bn = s, n
		}
	}
	if best == "" || bn < 3 || bn <= a.BySurname[cs] {
		return chosen, false
	}
	for _, v := range Variants(a) {
		vt := toks(v)
		if surname(v) == best && len(vt) == len(ct) && vt[0] == ct[0] && !strings.Contains(v, ",") && v != strings.ToUpper(v) {
			return v, true
		}
	}
	return chosen, false
}

func closeSpelling(a, b string) bool {
	d := levenshtein(a, b)
	return d <= 2 && d*3 <= max(len([]rune(a)), len([]rune(b)))
}

var suffixAfterComma = map[string]bool{"jr": true, "sr": true, "ii": true, "iii": true, "iv": true, "md": true, "phd": true,
	"duke": true, "duchess": true, "baron": true, "baroness": true, "lord": true, "lady": true, "earl": true, "sir": true,
	"dr": true, "prince": true, "princess": true, "king": true, "queen": true, "count": true, "comte": true, "marquis": true,
	"viscount": true, "bart": true, "esq": true, "frs": true, "ma": true, "dd": true, "inc": true, "ltd": true, "llc": true}

var nameParticle = map[string]bool{"de": true, "du": true, "des": true, "d'": true, "la": true, "le": true, "van": true, "von": true,
	"der": true, "den": true, "ten": true, "ter": true, "da": true, "di": true, "del": true, "della": true, "dos": true, "das": true,
	"y": true, "e": true, "bin": true, "ibn": true, "al": true, "el": true, "zu": true, "af": true, "av": true}

var honorific = map[string]bool{"sir": true, "dame": true, "lord": true, "lady": true, "mrs": true, "mr": true, "dr": true,
	"rev": true, "madame": true, "mme": true}

var bracketLatin = regexp.MustCompile(`[\(\[]([^\)\]]+)[\)\]]`)

// flipComma: "Finley, James R." -> "James R. Finley"; leaves "Prince Harry, Duke of Sussex", "X, Jr." alone.
// Not flipped: a suffix or title before the comma ("M.D., Ben Carson"), a full name before it ("D T Niane,
// G. D. Pickett") or after it ("William, S.J. Reiser": initials then a surname). A trailing honorific moves
// to the front: "Fletcher, Banister Sir" -> "Sir Banister Fletcher".
func flipComma(n string) string {
	if strings.Count(n, ",") != 1 || strings.ContainsAny(n, ";/&") {
		return n
	}
	i := strings.Index(n, ",")
	last, first := strings.TrimSpace(n[:i]), strings.TrimSpace(n[i+1:])
	ft, lt := toks(first), toks(last)
	if len(ft) == 0 || len(ft) > 3 || len(lt) == 0 || len(lt) > 2 || suffixAfterComma[ft[0]] || suffixAfterComma[lt[0]] ||
		strings.Contains(" "+Fold(first)+" ", " of ") {
		return n
	}
	for _, t := range lt {
		if len([]rune(t)) == 1 {
			return n
		}
	}
	if strings.ContainsAny(n, "()[]") {
		return n
	}
	for _, w := range strings.Fields(first + " " + last) { // "Morris, Heather teacher.": a lower-case word is not a name
		r := []rune(strings.Trim(w, ".,"))
		if len(r) > 0 && unicode.IsLower(r[0]) && !nameParticle[strings.ToLower(string(r))] {
			return n
		}
	}
	for j := 0; j+1 < len(ft); j++ {
		if len([]rune(ft[j])) == 1 && len([]rune(ft[j+1])) >= 3 {
			return n
		}
	}
	if w := strings.Fields(first); len(w) > 1 && honorific[Fold(w[len(w)-1])] {
		first = w[len(w)-1] + " " + strings.Join(w[:len(w)-1], " ")
	}
	for _, t := range ft {
		if isNum(t) {
			return n
		}
	}
	return strings.TrimRight(first, ".") + map[bool]string{true: ".", false: ""}[strings.HasSuffix(first, ".") && len([]rune(ft[len(ft)-1])) == 1] + " " + last
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			c := 1
			if ra[i-1] == rb[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// sameNameish: two spellings of one name (shared token of 3+ letters, or close surnames).
func sameNameish(a, b string) bool {
	ta, tb := toks(parenRe.ReplaceAllString(a, " ")), toks(parenRe.ReplaceAllString(b, " "))
	if len(ta) == 0 || len(tb) == 0 {
		return false
	}
	set := map[string]bool{}
	for _, t := range ta {
		if len([]rune(t)) >= 3 {
			set[t] = true
		}
	}
	for _, t := range tb {
		if set[t] {
			return true
		}
	}
	sa, sb := ta[len(ta)-1], tb[len(tb)-1]
	d := levenshtein(sa, sb)
	return d <= 2 && d*3 <= max(len([]rune(sa)), len([]rune(sb)))
}

// DisplayName: the name shown for an author, in Latin script and (when Wikidata confirms the link)
// in its usual English form. Returns the name and the rule that chose it.
func DisplayName(a AuthorInfo) (string, string) {
	n, rule := displayName(a)
	if u, ok := UsualSpelling(n, a); ok {
		return u, "spelling used by the editions"
	}
	return n, rule
}

func displayName(a AuthorInfo) (string, string) {
	n := strings.TrimSpace(a.Name)
	verified := a.verified
	latin := func(s string) bool { return s != "" && !NonLatin(s) }
	if NonLatin(n) {
		if verified() {
			for _, c := range []string{a.WDen, a.WDfr, a.WDmul} {
				if latin(c) {
					return c, "wikidata label (non-Latin name)"
				}
			}
		}
		for _, m := range bracketLatin.FindAllStringSubmatch(n, -1) {
			if latin(m[1]) && len(toks(m[1])) > 0 {
				return strings.TrimSpace(m[1]), "Latin part of the name"
			}
		}
		for _, x := range a.AltOL {
			if latin(x) && len(toks(x)) > 0 {
				return flipComma(strings.TrimSpace(x)), "Open Library alternate name"
			}
		}
		if latin(a.Personal) {
			return flipComma(a.Personal), "Open Library personal name"
		}
		if !verified() && latin(a.WDen) && len(a.AltOL) == 0 {
			return a.WDen, "wikidata label (unverified link)"
		}
		return n, ""
	}
	if verified() && latin(a.WDen) && Fold(a.WDen) != Fold(n) && sameNameish(n, a.WDen) {
		// the usual English form, when the surname is spelt differently ("Fiódor Dostoievski" -> "Fyodor
		// Dostoyevsky"), the word order differs ("Lukács György" -> "György Lukács") or the label abbreviates
		// a middle name with the same number of words ("Jerome Klapka Jérôme" -> "Jerome K. Jerome").
		// Left alone: labels that drop words ("Thomas S. Kuhn" -> "Thomas Kuhn": covers keep the initial),
		// longer labels ("Spencer Johnson" -> "Patrick Spencer Johnson"), other surnames (pen names: "Darren
		// Shan" / "Darren O'Shaughnessy", "Henry Patterson" / "Jack Higgins") and unverified links.
		tn, te := toks(flipComma(n)), toks(a.WDen)
		order := len(tn) >= 2 && len(te) >= 2 && tn[0] == te[len(te)-1] && te[0] == tn[len(tn)-1]
		// a respelt surname only when the books' credits do not prefer the Open Library spelling
		// ("Eça de Queiroz" stays: the editions write Queiroz, not the label's Queirós)
		spelling := tn[len(tn)-1] != te[len(te)-1] && closeSpelling(tn[len(tn)-1], te[len(te)-1]) &&
			a.BySurname[tn[len(tn)-1]] <= a.BySurname[te[len(te)-1]]
		abbrev := tn[len(tn)-1] == te[len(te)-1] && len(tn) == len(te) && len([]rune(a.WDen)) < len([]rune(flipComma(n)))
		for i := range te { // only names written as initials: "Pamela L. Travers" -> "P. L. Travers", not "Thomas" -> "Tom"
			if abbrev && te[i] != tn[i] && !(len([]rune(te[i])) == 1 && []rune(te[i])[0] == []rune(tn[i])[0]) {
				abbrev = false
			}
		}
		if spelling || order || abbrev {
			return a.WDen, "wikidata English label"
		}
	}
	if f := flipComma(n); f != n {
		return f, "Last, First flipped"
	}
	return n, ""
}
