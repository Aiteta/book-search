package groups

// Drop rules for non-reading groups (round 4). Reference implementation for the Go builder:
// Classify takes one final (post-dedupe) work and returns the group it belongs to, or "".
// Everything is matched on fold()ed text padded with spaces, so " word " is a whole word.

import (
	"regexp"
	"strings"
	"unicode"
)

// Rec is what the rules read for one final work (canonical + merged members).
type Rec struct {
	Title, Sub string
	Shown      string   // round 5: display title and subtitle ("Lehrbuch der Dogmengeschichte" is shown as "History of Dogma")
	EdTitles   []string // distinct English/French/no-language edition titles ("title: subtitle")
	Subjects   []string // work subjects of all members (raw)
	Pubs       []string // distinct edition publishers
	Fmts       []string // distinct raw physical_format strings
	Authors    string   // display author names joined by " & "
	Year       int      // first year (0 = unknown)
	Readers    int      // reading-log + already-read entries, summed over members
	Fiction    int      // 1 fiction, 0 non-fiction, -1 unknown (genre scorer)
	Form       string   // novel, graphic, poetry, drama, reference, ...
	Genres     []string // assigned genres
	NEd        int      // member editions
	NFmt       int      // member editions with a physical_format
	NMf        int      // member editions whose physical_format is a microform
	EdNums     int      // distinct printed edition numbers ("5th ed."), signs.db
	Series     []string // distinct series of the editions, filled for the rule lang_b only
	NoCourse   bool     // listed by hand as no language course: CourseReason does not apply
	NoGroup    bool     // listed by hand as no member of a group (drops_guarded)
	BnFClass   string   // records of the French national library only: their class ("910" = travel) ...
	BnFTop     string   // ... the class of the edition whose title and subtitle are shown ...
	BnFPubs    []string // ... and the publisher of every edition (ClassifyGuides)
	Companions int      // works that are a solutions manual, study guide, ... for this title, signs.db
}

// ---------- folding ----------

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

// fold is the dedupe fold (lower-case, accents off, & -> and, other non-alphanumerics -> space),
// with runs of spaces collapsed and one space added at each end.
func fold(s string) string {
	var b strings.Builder
	b.WriteByte(' ')
	sp := true
	put := func(x string) {
		for i := 0; i < len(x); i++ {
			if x[i] == ' ' {
				if !sp {
					b.WriteByte(' ')
					sp = true
				}
			} else {
				b.WriteByte(x[i])
				sp = false
			}
		}
	}
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r == '&':
			put(" and ")
		case r < 128 && (r >= 'a' && r <= 'z' || r >= '0' && r <= '9'):
			b.WriteRune(r)
			sp = false
		case r < 128 && r >= 'A' && r <= 'Z':
			b.WriteRune(r + 32)
			sp = false
		default:
			if f, ok := foldMap[r]; ok {
				put(f)
			} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(unicode.ToLower(r))
				sp = false
			} else {
				put(" ")
			}
		}
	}
	if !sp {
		b.WriteByte(' ')
	}
	return b.String()
}

func re(s string) *regexp.Regexp { return regexp.MustCompile(s) }

// w builds a whole-word alternation: w("a b", "c") matches " a b " or " c " in folded text.
func w(words ...string) *regexp.Regexp {
	return regexp.MustCompile(` (?:` + strings.Join(words, "|") + `) `)
}
