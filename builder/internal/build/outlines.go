package build

// Round 5, switch outline_press: Academic Internet Publishers (AIPI, brand Cram101) prints outlines of
// textbooks under the textbook's own title and the surname of its author ("Molecular Biology of the Cell",
// Alberts). By title and author such a record is the textbook, so it joined it. A record whose every
// edition is from this publisher counts as a study guide: it is taken out of its duplicate group (M3) and
// dropped as "guide" in M7, before any other step can join it. A single such edition inside a real book's
// record stays where it is.

import (
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
)

var outlinePressRe = regexp.MustCompile(`^(aipi|academic internet publish(ers?|ing)?( inc(orporated)?)?|cram ?101( inc(orporated)?| textbook (reviews|outlines))?)$`)

// outlineOnly: the record has editions, and all of them are from the publisher of outlines.
func outlineOnly(w *wRec) bool {
	for _, e := range w.eds {
		if !outlinePressRe.MatchString(strings.TrimSpace(dedupe.Fold(e.pub))) {
			return false
		}
	}
	return len(w.eds) > 0
}

// splitOutlines (M3, after dedupe) makes each outline record a group of its own. canon[i] is the main record of
// i's group; a group whose main record is an outline gets its first other record instead.
func splitOutlines(ws []*wRec, canon []int32) int {
	n, alone := 0, make([]bool, len(ws))
	size := map[int32]int{}
	for i, w := range ws {
		alone[i] = outlineOnly(w)
		size[canon[i]]++
	}
	next := map[int32]int32{} // outline main record -> new main record
	for i, r := range canon {
		if _, ok := next[r]; alone[r] && !alone[i] && !ok {
			next[r] = int32(i)
		}
	}
	old := append([]int32(nil), canon...)
	for i, r := range old {
		if alone[i] {
			if size[r] > 1 {
				n++
			}
			canon[i] = int32(i)
		} else if x, ok := next[r]; ok {
			canon[i] = x
		}
	}
	return n
}

// outlineGroup: every record of the group is an outline.
func outlineGroup(d *candData, g *gRec) bool {
	for _, m := range g.members {
		if !outlineOnly(d.ws[m]) {
			return false
		}
	}
	return len(g.members) > 0
}
