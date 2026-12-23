package study

import (
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
)

// "Sophocles' Oedipus Rex", "Dickens’ Hard Times": a name on s, x or z may carry the bare apostrophe. It
// is written out before folding, so every possessive reads "<name> s <title>".
var bareApos = regexp.MustCompile(`([sxz])['’ʼ´](\s)`)

// words folds a text to its words (no accents, no punctuation).
func words(s string) []string {
	return strings.Fields(dedupe.Fold(bareApos.ReplaceAllString(s, "$1's$2")))
}

func fold(s string) string { return strings.Join(words(s), " ") }

// pad: folded, single-spaced, with a space at each end, for the patterns below.
func pad(s string) string { return " " + fold(s) + " " }

func re(words ...string) *regexp.Regexp {
	return regexp.MustCompile(` (?:` + strings.Join(words, "|") + `) `)
}

var article = map[string]bool{"the": true, "a": true, "an": true, "le": true, "la": true, "les": true, "l": true}

// key: the words of a title without a leading article.
func key(w []string) []string {
	if len(w) > 1 && article[w[0]] {
		return w[1:]
	}
	return w
}

var mainCut = regexp.MustCompile(`\s*(?::|;|\(|\[|\s/\s|\s[-–—]\s)`)

// cut splits a title into what stands before the first colon, bracket or dash, and the rest.
func cut(t string) (string, string) {
	if i := mainCut.FindStringIndex(t); i != nil && i[0] > 0 {
		return t[:i[0]], t[i[0]:]
	}
	return t, ""
}
