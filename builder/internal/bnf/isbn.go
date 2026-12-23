package bnf

import (
	"regexp"
	"strconv"
	"strings"
)

// ISBN13 normalises an ISBN-10, ISBN-13 or 978/979 EAN string (hyphens, spaces, trailing text
// allowed) to a checked ISBN-13. It returns "" when the string holds no valid ISBN.
func ISBN13(s string) string {
	var d []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			d = append(d, c)
		case c == 'X' || c == 'x':
			d = append(d, 'X')
		case c == '-' || c == ' ' || c == '.':
		default:
			if len(d) >= 10 {
				i = len(s) // stop at the first other character once we have enough digits
			}
		}
	}
	switch len(d) {
	case 13:
		if d[12] == 'X' || (string(d[:3]) != "978" && string(d[:3]) != "979") {
			return ""
		}
		if check13(d[:12]) != d[12] {
			return ""
		}
		return string(d)
	case 10:
		for _, c := range d[:9] {
			if c == 'X' {
				return ""
			}
		}
		if check10(d[:9]) != d[9] {
			return ""
		}
		b := append([]byte("978"), d[:9]...)
		return string(append(b, check13(b)))
	}
	return ""
}

func check13(d []byte) byte {
	sum := 0
	for i, c := range d {
		w := 1
		if i%2 == 1 {
			w = 3
		}
		sum += int(c-'0') * w
	}
	return byte('0' + (10-sum%10)%10)
}

func check10(d []byte) byte {
	sum := 0
	for i, c := range d {
		sum += int(c-'0') * (10 - i)
	}
	r := (11 - sum%11) % 11
	if r == 10 {
		return 'X'
	}
	return byte('0' + r)
}

// "1 vol. (743 p.)", "1 volume/227 pages", "1 volume 79 p", "XII-320 p.", "[12] p."
var pagesRe = regexp.MustCompile(`(\d{1,5})\]?\s*(?:p\.|p\b|pages?\b|pp\.)`)

// Pages reads a page count from a UNIMARC 215 $a (or a library "format" string). Both the old
// "(743 p.)" and the 2026 "1 volume/227 pages" styles are read. When several numbers are followed
// by "p" (multi-volume sets, "XII-320 p."), the largest is kept. 0 means unknown or implausible.
func Pages(s string) int {
	best := 0
	for _, m := range pagesRe.FindAllStringSubmatch(s, -1) {
		n, _ := strconv.Atoi(m[1])
		if n > best {
			best = n
		}
	}
	if best < 1 || best > 9999 {
		return 0
	}
	return best
}

var yearRe = regexp.MustCompile(`\b(1[5-9]\d\d|20\d\d)\b`)

// yearFrom finds the first plausible year in a free-text date such as "DL 2024" or "impr. 2005".
func yearFrom(s string) int {
	m := yearRe.FindString(s)
	if m == "" {
		return 0
	}
	y, _ := strconv.Atoi(m)
	return y
}

// clean removes the non-sorting markers (U+0098, U+009C) and collapses whitespace.
func clean(s string) string {
	s = strings.NewReplacer("\u0098", "", "\u009c", "", "\u0089", "", "\u0088", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}
