// Package clean holds the field-cleaning rules: page counts, years, formats and ISBNs.
package clean

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/bnf"
)

// MinPages and MaxPages bound a usable page count (round 1).
const MinPages, MaxPages = 20, 3000

var (
	placeholderRe = regexp.MustCompile(`(?i)^\s*(\d+\s*v\.|p\.\s*cm\.?|unpaged|\[?unp\.?\]?|1 v\. \(unpaged\))`)
	pAfterRe      = regexp.MustCompile(`\d+\s*p`)
	numRe         = regexp.MustCompile(`(?i)\[?(\d{1,5})\]?\s*(?:p\b|pp\b|pages?\b|leaves|$|[,;:)])`)
)

// Pagination reads a cataloguing string such as "xii, 320 p." (port of scripts/pages.py).
// Roman prefaces are ignored, the largest arabic number followed by p/pages/end is the body
// count; "1 v.", "p. cm." and "unpaged" give 0. Results outside 20..3000 give 0.
func Pagination(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if placeholderRe.MatchString(s) {
		parts := strings.Split(s, "v.")
		if !pAfterRe.MatchString(parts[len(parts)-1]) {
			return 0
		}
	}
	best := -1
	for _, m := range numRe.FindAllStringSubmatch(s, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > best {
			best = n
		}
	}
	if best < MinPages || best > MaxPages {
		return 0
	}
	return best
}

// Pages chooses an edition page count: number_of_pages when 20..3000, else the pagination
// string.
func Pages(numberOfPages int, pagination string) int {
	if numberOfPages >= MinPages && numberOfPages <= MaxPages {
		return numberOfPages
	}
	return Pagination(pagination)
}

// Format classes.
const (
	FmtOK         = 0
	FmtLargePrint = 1 // pages are real for this edition but not typical of the work
	FmtNoPages    = 2 // microform, ebook, audio, ...: no page count at all
)

var (
	noPagesRe = regexp.MustCompile(`(?i)micro(form|fiche|film|opaque)|electronic|e-?book|kindle|audio|\bcd\b|cd-rom|cassette|mp3|\bdvd\b|online|digital|\bmap\b|sound|\bepub\b|\bpdf\b`)
	largeRe   = regexp.MustCompile(`(?i)large (print|type)|grands? caract`)
)

// Format classifies a physical_format string.
func Format(s string) int {
	switch {
	case s == "":
		return FmtOK
	case noPagesRe.MatchString(s):
		return FmtNoPages
	case largeRe.MatchString(s):
		return FmtLargePrint
	}
	return FmtOK
}

var yearRe = regexp.MustCompile(`(^|[^0-9])(1[4-9][0-9][0-9]|20[0-9][0-9])($|[^0-9])`)

// Year reads the earliest plausible year from a free-text date ("c1998", "Spring 2003",
// "1998, c1997" -> 1997). Years before 1450 or after maxYear are rejected; 0 = none.
func Year(s string, maxYear int) int {
	best := 0
	for len(s) > 0 {
		loc := yearRe.FindStringSubmatchIndex(s)
		if loc == nil {
			break
		}
		y, _ := strconv.Atoi(s[loc[4]:loc[5]])
		if y >= 1450 && y <= maxYear && (best == 0 || y < best) {
			best = y
		}
		s = s[loc[5]:]
	}
	return best
}

// ISBN13 returns a checksum-validated ISBN-13 as a number (ISBN-10 converted), or 0.
func ISBN13(s string) int64 {
	v := bnf.ISBN13(s)
	if v == "" {
		return 0
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}
