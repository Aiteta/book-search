package groups

import (
	"regexp"
	"strconv"
	"strings"
)

// Edition statements ("5th ed.", "2nd edition, revised", "Third edition", "2e édition", "7. Aufl.").
var edNumRe = regexp.MustCompile(` (\d{1,2}) ?(?:st|nd|rd|th|e|eme|ed|d)? (?:[a-z]+ ){0,3}?(?:ed|edn|edition|editions|aufl|auflage) `)
var edNumRe2 = regexp.MustCompile(` (?:ed|edition) (\d{1,2}) `)
var edWordRe = regexp.MustCompile(` (first|second|third|fourth|fifth|sixth|seventh|eighth|ninth|tenth|eleventh|twelfth|thirteenth|fourteenth|fifteenth|deuxieme|troisieme|quatrieme|cinquieme|sixieme|septieme|huitieme) (?:[a-z]+ ){0,3}?(?:ed|edn|edition) `)
var edWords = map[string]int{"first": 1, "second": 2, "third": 3, "fourth": 4, "fifth": 5, "sixth": 6, "seventh": 7, "eighth": 8,
	"ninth": 9, "tenth": 10, "eleventh": 11, "twelfth": 12, "thirteenth": 13, "fourteenth": 14, "fifteenth": 15,
	"deuxieme": 2, "troisieme": 3, "quatrieme": 4, "cinquieme": 5, "sixieme": 6, "septieme": 7, "huitieme": 8}

// EditionNumber reads the number of an edition statement or title; 0 = none. A year ("2005 ed.") is no number.
func EditionNumber(s string) int {
	if s == "" {
		return 0
	}
	f := fold(s)
	if strings.Contains(f, "annivers") {
		return 0 // "20th anniversary edition" is a reprint, not a revision
	}
	if m := edNumRe.FindStringSubmatch(f); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	if m := edWordRe.FindStringSubmatch(f); m != nil {
		return edWords[m[1]]
	}
	if m := edNumRe2.FindStringSubmatch(f); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}
