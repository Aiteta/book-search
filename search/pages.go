package search

import (
	"regexp"
	"strconv"
	"strings"
)

var pagesRe = regexp.MustCompile(`(?i)\[?(\d{1,5})\]?\s*(?:p\b|p\.|pp\b|pp\.|pages?\b|pages?\.|s\.|ff\.)`)

// ParsePages reads a page count from cataloguing text: "xii, 320 p.",
// "1 vol. (743 p.) ; 19 cm", "[320] p.", "320 pages" or a bare "320".
// It returns 0 when none is found or the value is implausible.
func ParsePages(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if n, err := strconv.Atoi(s); err == nil {
		return plausible(n)
	}
	best := 0
	for _, m := range pagesRe.FindAllStringSubmatch(s, -1) {
		if n, _ := strconv.Atoi(m[1]); n > best {
			best = n
		}
	}
	return plausible(best)
}

func plausible(n int) int {
	if n < 1 || n > 10000 {
		return 0
	}
	return n
}
