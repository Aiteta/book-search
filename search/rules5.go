package search

// Round 5 search rules, each behind its own switch. The bundle "api" (blind
// test search-1) is the default; "none" is the search as it was before (then
// searchRules is never entered).
//
//	connector  the word by / de / par / d' between a title and its author is ignored
//	initials   "jk rowling" is J. K. Rowling, "j p delaney" is JP Delaney
//	letters    œ = oe, æ = ae, ß = ss, ø = o, ł = l, đ ð = d, þ = th, ı = i
//	numbers    "80 days" is "eighty days", "5th" is "fifth" (English and French)
//	amp        a typed "&" reads as "and" and as "et"
//	glued      "letranger" is L'Étranger, "spiderman" is Spider-Man
//	diary      a book also counts as "starts like the typed text" when one of its other titles holds the author's name;
//	           it then goes before a less known version by others, with that author credited later, whose title is the typed text (namesAuthorOf)
//	typogate   no typo search when a popular work already matches every typed word: whole title and author
//	samesigns  a title equal to the typed text, sign for sign, goes before books found by a looser reading; NOT in "api": measured on the dev half only, never blind-tested

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Rules are the switches.
type Rules struct {
	Connector, Initials, Letters, Numbers, Amp, Glued, Diary, TypoGate bool
	SameSigns                                                          bool
}

// On: some switch is on.
func (r Rules) On() bool { return r != Rules{} }

var ruleBundles = map[string]string{
	"none": "",
	"api":  "connector,initials,letters,numbers,amp,glued,diary,typogate",
}

// DefaultRules: the bundle used when OpenOptions names none.
const DefaultRules = "api"

// ParseRules reads a bundle name (none, api) or a comma list of switches;
// "-name" takes one away ("api,-numbers").
func ParseRules(s string) (Rules, error) {
	var r Rules
	for _, x := range strings.Split(s, ",") {
		x = strings.TrimSpace(x)
		on := !strings.HasPrefix(x, "-")
		x = strings.TrimPrefix(x, "-")
		if b, ok := ruleBundles[x]; ok && on {
			if b == "" {
				continue
			}
			y, err := ParseRules(b)
			if err != nil {
				return r, err
			}
			r = r.or(y)
			continue
		}
		switch x {
		case "":
		case "connector":
			r.Connector = on
		case "initials":
			r.Initials = on
		case "letters":
			r.Letters = on
		case "numbers":
			r.Numbers = on
		case "amp":
			r.Amp = on
		case "glued":
			r.Glued = on
		case "diary":
			r.Diary = on
		case "typogate":
			r.TypoGate = on
		case "samesigns":
			r.SameSigns = on
		default:
			return r, fmt.Errorf("unknown search rule %q", x)
		}
	}
	return r, nil
}

func (r Rules) or(o Rules) Rules {
	return Rules{r.Connector || o.Connector, r.Initials || o.Initials, r.Letters || o.Letters, r.Numbers || o.Numbers, r.Amp || o.Amp,
		r.Glued || o.Glued, r.Diary || o.Diary, r.TypoGate || o.TypoGate, r.SameSigns || o.SameSigns}
}

// ---- letters ---------------------------------------------------------------

var plainRepl = strings.NewReplacer("œ", "oe", "Œ", "Oe", "æ", "ae", "Æ", "Ae", "ß", "ss", "ẞ", "Ss", "ø", "o", "Ø", "O", "ł", "l", "Ł", "L",
	"đ", "d", "Đ", "D", "ð", "d", "Ð", "D", "þ", "th", "Þ", "Th", "ı", "i")

// Plain spells the letters the index does not fold in plain letters.
func Plain(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return plainRepl.Replace(s)
		}
	}
	return s
}

// special: one index word with such a letter, and its plain spelling.
type special struct{ plain, w string }

func specials(v *Vocab) []special {
	var out []special
	for _, es := range v.byFirst {
		for _, e := range es {
			if p := Plain(e.w); p != e.w {
				out = append(out, special{p, e.w})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].plain != out[j].plain {
			return out[i].plain < out[j].plain
		}
		return out[i].w < out[j].w
	})
	return out
}

const maxSpecial = 8 // other spellings tried per typed word

// letterAlts: index spellings of t with special letters ("coeur" -> cœur).
// While t is being typed (prefix), the start of such words, as far as typed.
func (ix *Index) letterAlts(t string, prefix bool) (out []string) {
	p := Plain(t)
	if p != t {
		out = append(out, p) // typed with the letter: the plain spelling too
	}
	if len(p) < 3 {
		return out
	}
	i := sort.Search(len(ix.special), func(i int) bool { return ix.special[i].plain >= p })
	seen := map[string]bool{t: true, p: true}
	for ; i < len(ix.special) && strings.HasPrefix(ix.special[i].plain, p); i++ {
		s := ix.special[i]
		w := s.w
		if s.plain != p {
			if !prefix {
				break
			}
			w = ""
			for k := range s.w { // the shortest start of the word that reads like the typed letters
				if k > 0 && Plain(s.w[:k]) == p {
					w = s.w[:k]
					break
				}
			}
			if w == "" {
				continue
			}
		}
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
			if len(out) >= maxSpecial {
				break
			}
		}
	}
	return out
}

// ---- numbers ---------------------------------------------------------------

// num5: number words -> digits, more forms than numPhrases ("one hundred and
// one", "four fifty one", "a thousand"); ord5: ordinals -> one spelling.
var num5 = map[string]string{}
var ord5 = map[string]string{}
var ordWords = map[string][]string{} // "5th" -> [fifth]
var maxNum5 = 1

func init() {
	add := func(p string, n int) {
		if p == "" || p == "zero" || p == "un" || p == "one" {
			return
		}
		num5[p] = strconv.Itoa(n)
		if k := len(strings.Fields(p)); k > maxNum5 {
			maxNum5 = k
		}
	}
	for p, d := range numPhrases {
		n, _ := strconv.Atoi(d)
		add(p, n)
	}
	for n := 100; n < 1000; n++ {
		if r := n % 100; r != 0 {
			add(enOnes[n/100]+" hundred and "+enWords(r), n)
			if r > 9 {
				add(enOnes[n/100]+" "+enWords(r), n)
			}
		}
	}
	add("a hundred", 100)
	add("a thousand", 1000)
	add("a million", 1000000)
	add("one million", 1000000)
	add("un million", 1000000)
	for i, w := range strings.Fields("first second third fourth fifth sixth seventh eighth ninth tenth eleventh twelfth thirteenth fourteenth fifteenth sixteenth seventeenth eighteenth nineteenth twentieth") {
		suf := "th"
		if i < 3 {
			suf = []string{"st", "nd", "rd"}[i]
		}
		d := strconv.Itoa(i+1) + suf
		ord5[w], ord5[d] = d, d
		ordWords[d] = append(ordWords[d], w)
	}
	fr := strings.Fields("premier deuxieme troisieme quatrieme cinquieme sixieme septieme huitieme neuvieme dixieme onzieme douzieme treizieme")
	for i, w := range fr {
		n := strconv.Itoa(i + 1)
		d := n + "e"
		if i == 0 {
			d = "1er"
		}
		for _, x := range []string{w, d, n + "eme"} {
			ord5[x] = d
			if x != w {
				ordWords[x] = append(ordWords[x], w)
			}
		}
	}
	ord5["premiere"], ord5["1ere"] = "1ere", "1ere"
	ordWords["1ere"] = []string{"premiere"}
}

// digits5: the number phrase starting at toks[i], longest first.
func digits5(toks []string, i int) (d string, k int) {
	for k = min(maxNum5, len(toks)-i); k >= 1; k-- {
		if d, ok := num5[strings.Join(toks[i:i+k], " ")]; ok {
			return d, k
		}
	}
	return "", 0
}

// Canon spells every number of toks one way (digits), so that two titles can
// be compared.
func Canon(toks []string) []string {
	out := make([]string, 0, len(toks))
	for i := 0; i < len(toks); i++ {
		if d, k := digits5(toks, i); k > 0 {
			out = append(out, d)
			i += k - 1
			continue
		}
		if d, ok := ord5[toks[i]]; ok {
			out = append(out, d)
			continue
		}
		out = append(out, toks[i])
	}
	return out
}

// spell5: the ways to write a number typed in digits, as words.
func spell5(t string) (out [][]string) {
	if ws := ordWords[t]; len(ws) > 0 {
		for _, w := range ws {
			out = append(out, []string{w})
		}
		return out
	}
	if !isDigits(t) || len(t) > 6 {
		return nil
	}
	n, err := strconv.Atoi(t)
	if err != nil || n < 2 || n > 100000 {
		return nil
	}
	for _, p := range []string{enWords(n), enYear(n), frWords(n)} {
		if p != "" {
			out = append(out, strings.Fields(p))
		}
	}
	if n > 100 && n < 1000 && n%100 > 9 {
		out = append(out, strings.Fields(enOnes[n/100]+" "+enWords(n%100)))
	}
	return out
}

// numberTokens: extra words a title answers to because of its numbers.
func numberTokens(toks []string) []string {
	var out []string
	for i := 0; i < len(toks); i++ {
		for _, w := range spell5(toks[i]) {
			out = append(out, w...)
		}
		if d, k := digits5(toks, i); k > 0 {
			out = append(out, d)
			i += k - 1
		} else if d, ok := ord5[toks[i]]; ok && d != toks[i] {
			out = append(out, d)
			if n := strings.TrimSuffix(d, "e"); n != d && isDigits(n) {
				out = append(out, n+"eme")
			}
		}
	}
	return out
}

// ---- glued words -----------------------------------------------------------

// joinedParts: the words of s glued by an apostrophe, hyphen or dot, with
// their parts: "l'étranger" -> letranger: [l etranger].
func joinedParts(s string, into map[string][]string) {
	if !strings.ContainsAny(s, "'’ʼ‘`-‐‑.") {
		return
	}
	for _, w := range strings.Fields(s) {
		var parts []string
		for _, seg := range strings.FieldsFunc(w, isJoiner) {
			parts = append(parts, Tokens(seg)...)
		}
		if j := strings.Join(parts, ""); len(parts) > 1 && !articles[j] { // "l'É tranger" holds no word "le"
			into[j] = parts
		}
	}
}

var gluedMiddle = map[string]bool{"en": true, "de": true, "la": true, "et": true, "of": true, "in": true, "the": true, "to": true, "and": true, "a": true, "d": true, "l": true, "o": true}

const (
	gluedDF    = 50 // a typed word found in this many works or more is taken as it is
	maxGlued   = 4  // ways to split one word
	minGlued   = 5  // letters
	gluedMinDF = 2  // each half must be a word of this many works
)

func isVowelStart(s string) bool {
	return s != "" && strings.IndexByte("aeiouyh", s[0]) >= 0 || strings.HasPrefix(s, "œ")
}

// splitGlued: ways to read t as words glued together, best first. Only the
// words worth looking up are returned (not the l of l'). The re-ranker then
// checks that the title really holds them joined by ' or -.
func (ix *Index) splitGlued(t string, prefix bool) [][]string {
	if len(t) < minGlued || isDigits(t) || !asciiWord(t) {
		return nil
	}
	if ix.known(t, prefix) {
		return nil
	}
	right := func(w string) int {
		if prefix {
			return ix.vocab.prefixDF(w, 1<<30)
		}
		return ix.vocab.DF(w)
	}
	type sp struct {
		w  []string
		df int
	}
	var out []sp
	for _, e := range elisions {
		if r := strings.TrimPrefix(t, e); r != t && len(r) >= 2 && isVowelStart(r) {
			if df := right(r); df >= 1 {
				out = append(out, sp{[]string{r}, df + 1<<20}) // French elision first
			}
		}
	}
	for i := 2; i <= len(t)-2; i++ {
		a, r := t[:i], t[i:]
		da := ix.vocab.DF(a)
		if da < gluedMinDF {
			continue
		}
		if dr := right(r); dr >= gluedMinDF {
			out = append(out, sp{[]string{a, r}, min(da, dr)})
		}
		for m := 1; m <= 3 && i+m <= len(t)-2; m++ {
			if gluedMiddle[t[i:i+m]] {
				if dr := right(t[i+m:]); dr >= gluedMinDF {
					out = append(out, sp{[]string{a, t[i+m:]}, min(da, dr)})
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].df > out[j].df })
	if len(out) > maxGlued {
		out = out[:maxGlued]
	}
	ws := make([][]string, len(out))
	for i := range out {
		ws[i] = out[i].w
	}
	return ws
}

func asciiWord(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func asciiLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return s != ""
}

// prefixDF: works holding a word that starts with p (words counted apart), up to stop.
func (v *Vocab) prefixDF(p string, stop int) int {
	es := v.byFirst[p[0]]
	n := 0
	for i := sort.Search(len(es), func(i int) bool { return es[i].w >= p }); i < len(es) && strings.HasPrefix(es[i].w, p); i++ {
		if n += es[i].df; n >= stop {
			break
		}
	}
	return n
}

// ---- initials --------------------------------------------------------------

// initialsOf: the runs of single letters in an author name, joined, and the
// surname: "J. K. Rowling" -> jk, rowling. "JP Delaney" -> jp, delaney.
func initialsOf(name string) (ini, sur string) {
	if i := strings.Index(name, ","); i > 0 {
		if rest := Tokens(name[i+1:]); len(rest) > 0 && rest[0] != "jr" && rest[0] != "sr" {
			name = name[i+1:] + " " + name[:i]
		} else {
			name = name[:i]
		}
	}
	t := Tokens(name)
	if len(t) < 2 {
		return "", ""
	}
	sur = t[len(t)-1]
	for i := 0; i < len(t)-1; i++ {
		if len(t[i]) == 1 && asciiLetters(t[i]) {
			ini += t[i]
		} else if len(ini) >= 2 {
			break
		} else {
			ini = ""
		}
	}
	if len(ini) < 2 || len(ini) > 4 {
		ini = ""
	}
	return ini, Plain(sur)
}

// capitals: "JP Delaney" -> "jp": a first word of 2-3 capitals in a name that is not all capitals.
func capitals(name string) string {
	f := strings.Fields(name)
	if len(f) < 2 || len(f[0]) < 2 || len(f[0]) > 3 || strings.ToUpper(name) == name {
		return ""
	}
	for i := 0; i < len(f[0]); i++ {
		if f[0][i] < 'A' || f[0][i] > 'Z' {
			return ""
		}
	}
	return strings.ToLower(f[0])
}

// loadInitials: joined initials -> sorted surnames of the authors that have them.
func (ix *Index) loadInitials() error {
	ix.initials = map[string][]string{}
	if !ix.feat.AuthorAlt {
		return nil
	}
	rows, err := ix.db.Query("SELECT coalesce(name,'') FROM author WHERE name GLOB '*[A-Z][. ]*[A-Z][. ]*' UNION SELECT name FROM author_alt WHERE name GLOB '*[A-Z][. ]*[A-Z][. ]*'")
	if err != nil {
		return err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return err
		}
		if ini, sur := initialsOf(n); ini != "" && !seen[ini+" "+sur] {
			seen[ini+" "+sur] = true
			ix.initials[ini] = append(ix.initials[ini], sur)
		}
	}
	for _, s := range ix.initials {
		sort.Strings(s)
	}
	return rows.Err()
}

// isInitials: qt[i] is typed like joined initials, and another typed word is
// the surname (or, half typed, its start) of an author with these initials.
func (ix *Index) isInitials(qt []string, i int, lastDone bool) bool {
	t := qt[i]
	if len(t) < 2 || len(t) > 4 || !asciiLetters(t) || (i == len(qt)-1 && !lastDone && len(t) < 2) {
		return false
	}
	sur := ix.initials[t]
	if len(sur) == 0 {
		return false
	}
	for j, q := range qt {
		if j == i {
			continue
		}
		q = Plain(q)
		k := sort.SearchStrings(sur, q)
		if k < len(sur) && (sur[k] == q || (j == len(qt)-1 && !lastDone && strings.HasPrefix(sur[k], q))) {
			return true
		}
	}
	return false
}

// connectors between a title and its author.
var connectors = map[string]bool{"by": true, "de": true, "par": true, "d": true}
