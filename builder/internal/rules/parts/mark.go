package parts

// Part markers: how a title says "this record is volume n of something".

import (
	"regexp"
	"strconv"
	"strings"
)

// Mark is the part marker found in a title (+ subtitle).
type Mark struct {
	N, M int    // part number n; m = number of parts when the title says "n/m" or "n of m"
	Kind string // "slash" ([n/m], ". n/m", "n of m"), "word" (tome/vol./part/book/livre/band n),
	//            "hash" (#n, no. n, n°), "trail" (bare trailing number or roman numeral),
	//            "range" (vol. 3-4, tomes 1 et 2: an omnibus, never a part), "" none
	Name string // the named part left over ("Cosette", "Golden Son"), folded
	Key  string // key of the title the marker is attached to ("miserables")
	// Attached: only the main title comes before the marker (not a series note)
	Attached bool
}

var (
	// [1/2], . 2/2, , 2/3   (n/m at the end or bracketed)
	mSlashRe = regexp.MustCompile(`\[\s*(\d{1,2})\s*/\s*(\d{1,2}|\?)\s*\]|[.,]\s*(\d{1,2})\s*/\s*(\d{1,2}|\?)\s*$`)
	// "part 1 of 3", "volume 2 of 2", "tome 1 sur 2"
	mOfRe = regexp.MustCompile(`(?i)\b(?:vol|volume|tome|t|part|pt|partie|book|bk|livre|band|bd|disc|cd)\.?\s*(\d{1,2}|[ivx]{1,4})\s+(?:of|sur|de|von)\s+(\d{1,2}|[ivx]{1,4})\b`)
	// ranges: "vol. 3-4", "tomes 1 et 2", "books 1 to 3", "1-4", "1 & 2" right after a marker or at the end
	mRangeRe = regexp.MustCompile(`(?i)(?:\b(?:vols?|volumes?|tomes?|t|parts?|books?|livres?|bde?|bd|nos?|#)\.?\s*(?:\d{1,3}|[ivx]{1,5})\s*(?:-|–|&|\+|,|and|et|und|to|a|à|au)\s*(?:\d{1,3}|[ivx]{1,5})\b)|(?:\b\d{1,2}\s*(?:-|–|&|\+|and|et|à)\s*\d{1,2}\s*$)`)
	// word markers: "tome 2", "vol. II", "part one", "book the first", "livre premier", "t.2", "bd. 3"
	mWordRe = regexp.MustCompile(`(?i)\b(vol|vols|volume|tome|t|part|pt|partie|book|bk|livre|band|bd|teil|deel|libro|parte|v)\.?\s*(\d{1,3}|[ivxlc]{1,6}|one|two|three|four|five|six|seven|eight|nine|ten|first|second|third|fourth|fifth|sixth|premier|premiere|seconde?|deuxieme|troisieme|quatrieme|cinquieme|sixieme|1st|2nd|3rd|[4-9]th|1er|1re|2e|3e|4e|5e|i\.|ii\.)(?:\b|$)`)
	// ordinal + noun: "première partie", "second volume", "first part", "deuxième époque"
	mOrdRe = regexp.MustCompile(`(?i)\b(premiere|premier|deuxieme|seconde?|troisieme|quatrieme|cinquieme|first|second|third|fourth|fifth)\s+(partie|part|volume|livre|book|tome|epoque)\b`)
	// series-style numbering: "#3", "no. 4", "n° 5", "nr. 6", "number 7"
	mHashRe = regexp.MustCompile(`(?i)(?:#\s*|\b(?:no|nr|n°|num|number|numero)\.?\s*)(\d{1,3})\b`)
)

var wordNum = map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8,
	"nine": 9, "ten": 10, "first": 1, "second": 2, "seconde": 2, "third": 3, "fourth": 4, "fifth": 5, "sixth": 6,
	"premier": 1, "premiere": 1, "deuxieme": 2, "troisieme": 3, "quatrieme": 4, "cinquieme": 5, "sixieme": 6,
	"1st": 1, "2nd": 2, "3rd": 3, "4th": 4, "5th": 5, "6th": 6, "7th": 7, "8th": 8, "9th": 9, "1er": 1, "1re": 1,
	"2e": 2, "3e": 3, "4e": 4, "5e": 5}

func numOf(s string) int {
	s = strings.ToLower(strings.TrimSuffix(s, "."))
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if n, ok := romans[s]; ok {
		return n
	}
	if s == "i" {
		return 1
	}
	return wordNum[s]
}

// foldKeep: fold() but keeps '#', '/' and '.' so the marker regexes still see them.
func foldKeep(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '#', '/', '.', '[', ']', '(', ')', ',', '-', '–', '&', '°':
			b.WriteRune(r)
		default:
			b.WriteString(fold(string(r)))
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// partMark finds the part marker of a title + subtitle, the key of the title it is attached to
// (the text before the marker) and the named part after it. A marker is "attached" when nothing
// but the main title comes before it: "Les Misérables, tome 2 : Cosette" (attached, key
// "miserables", name "cosette"), but not "City of Bones : The Mortal Instruments Book 1" (a series
// note on the book City of Bones).
func partMark(title, sub, _ string) Mark {
	full := title
	if sub != "" {
		full += " : " + sub
	}
	f := foldKeep(full)
	var mk0 Mark
	loc := []int(nil)
	switch {
	case mRangeRe.MatchString(f):
		return Mark{Kind: "range"}
	case mSlashRe.MatchString(full):
		m := mSlashRe.FindStringSubmatch(full)
		mk0 = Mark{N: atoi(m[1] + m[3]), M: atoi(m[2] + m[4]), Kind: "slash", Attached: true}
		t := mSlashRe.ReplaceAllString(title, " ")
		h, _ := splitTitle(t)
		mk0.Key = keyOf(h)
		mk0.Name = cleanName(restOf(t)+" "+sub, mk0.Key)
		return mk0
	case mOfRe.MatchString(f):
		m := mOfRe.FindStringSubmatchIndex(f)
		mk0 = Mark{N: numOf(f[m[2]:m[3]]), M: numOf(f[m[4]:m[5]]), Kind: "slash"}
		loc = m[:2]
	case mWordRe.MatchString(f):
		m := mWordRe.FindStringSubmatchIndex(f)
		w := strings.ToLower(f[m[2]:m[3]])
		num := f[m[4]:m[5]]
		n := numOf(num)
		// "t" and "bd" alone are only markers with a digit or a roman numeral: "t. 2", "bd 3"
		if (w == "t" || w == "bd" || w == "pt") && (n == 0 || n == 1 && !strings.Contains(f[m[0]:m[1]], ".") && !isDigit(num)) {
			break
		}
		// "v" alone only with digits: "Letters V1", "v. 2" (never "Henry V")
		if w == "v" && !isDigit(num) {
			break
		}
		mk0 = Mark{N: n, Kind: "word"}
		loc = m[:2]
	case mOrdRe.MatchString(f):
		m := mOrdRe.FindStringSubmatchIndex(f)
		mk0 = Mark{N: numOf(f[m[2]:m[3]]), Kind: "word"}
		loc = m[:2]
	case mHashRe.MatchString(f):
		m := mHashRe.FindStringSubmatchIndex(f)
		mk0 = Mark{N: atoi(f[m[2]:m[3]]), Kind: "hash"}
		loc = m[:2]
	}
	if loc != nil {
		prefix := f[:loc[0]]
		mk0.Key = keyOf(prefix)
		head, _ := splitTitle(title)
		hf := foldKeep(head)
		for _, re := range []*regexp.Regexp{mOfRe, mWordRe, mOrdRe, mHashRe} {
			hf = re.ReplaceAllString(hf, " ")
		}
		hk := keyOf(volRe.ReplaceAllString(hf, " "))
		// a marker inside parentheses is a series note: "Movie Star Pony (#26 Pony Pals)"
		mk0.Attached = mk0.Key != "" && mk0.Key == hk && !strings.Contains(prefix, "(")
		mk0.Name = cleanName(f[loc[1]:], mk0.Key)
		return mk0
	}
	// bare trailing number / roman numeral on the main title: "Les Miserables II", "Naruto 01"
	head, rest := splitTitle(title)
	w := strings.Fields(fold(parenRe.ReplaceAllString(head, " ")))
	if len(w) >= 2 {
		last := w[len(w)-1]
		n := 0
		if x, err := strconv.Atoi(last); err == nil && len(last) <= 3 && x >= 1 && x <= 12 {
			n = x
		} else if romans[last] >= 2 && romans[last] <= 10 {
			n = romans[last]
		}
		if n > 0 {
			mk0 = Mark{N: n, Kind: "trail", Attached: true, Key: keyOf(strings.Join(w[:len(w)-1], " "))}
			mk0.Name = cleanName(rest+" "+sub, mk0.Key)
		}
	}
	return mk0
}

// keyOf: main-title key without the dedupe rule's trailing-number strip ("Henry IV" stays "henry iv").
// nVolRe: "in two volumes", "en deux tomes", "in 3 vols." describe the edition, not the title
var nVolRe = regexp.MustCompile(`(?i)\b(in|en)\s+(two|three|four|five|six|seven|eight|ten|twelve|deux|trois|quatre|cinq|six|sept|huit|dix|douze|\d{1,2})\s+(volumes?|vols?\.?|parts?|tomes?|parties|books?|livres?)\b`)

func keyOf(s string) string {
	t := nVolRe.ReplaceAllString(s, " ")
	t = parenRe.ReplaceAllString(t, " ")
	t = noiseRe.ReplaceAllString(t, " ")
	f := strings.Fields(fold(t))
	for len(f) > 1 && articles[f[0]] {
		f = f[1:]
	}
	return strings.Join(f, " ")
}

func restOf(title string) string { _, r := splitTitle(title); return r }

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// cleanName: the named part ("Cosette") from the text after the marker: without the key words, the
// markers, numbers, roman numerals, edition noise and parenthetical notes. "" if what is left is an
// edition note ("illustrated", "texte intégral").
func cleanName(t, key string) string {
	t = parenRe.ReplaceAllString(t, " ")
	t = mSlashRe.ReplaceAllString(t, " ")
	t = foldKeep(t)
	for _, re := range []*regexp.Regexp{mOfRe, mWordRe, mOrdRe, mHashRe} {
		t = re.ReplaceAllString(t, " ")
	}
	t = noiseRe.ReplaceAllString(t, " ")
	t = " " + strings.Join(strings.Fields(fold(t)), " ") + " "
	if key != "" {
		for _, a := range []string{"", "the ", "a ", "an ", "le ", "la ", "les ", "l ", "un ", "une "} {
			t = strings.ReplaceAll(t, " "+a+key+" ", " ")
		}
	}
	var g []string
	for _, w := range strings.Fields(t) {
		if _, err := strconv.Atoi(w); err == nil {
			continue
		}
		if romans[w] > 0 || w == "i" {
			continue
		}
		g = append(g, w)
	}
	for len(g) > 0 && articles[g[0]] {
		g = g[1:]
	}
	for len(g) > 0 && articles[g[len(g)-1]] {
		g = g[:len(g)-1]
	}
	for _, w := range g {
		if editionWords[w] {
			return ""
		}
	}
	return strings.Join(g, " ")
}

func isDigit(s string) bool { _, err := strconv.Atoi(s); return err == nil }
