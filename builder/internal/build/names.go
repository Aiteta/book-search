package build

// M2: author display names (spec §4.6.1), once per author, before any group exists. Ported from
// research/display/titles-authors/scripts/tadisplay/main.go (the "names" rule).

import (
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Aiteta/book-search/builder/internal/rules/display"
)

var undiffRe = regexp.MustCompile(`(?i)\s*[-–(]\s*undifferentiated\s*\)?\s*$`)

// authorInfo builds the display rules' view of one author.
func authorInfo(a *authorRec) display.AuthorInfo {
	in := display.AuthorInfo{Name: a.name, AltOL: a.altOL, Personal: a.personal, BySurname: a.bySurname}
	if a.hasWD {
		in.WDen, in.WDfr, in.WDmul = a.wdEn, a.wdFr, a.wdMul
		set := map[string]bool{}
		var lat []string
		for _, n := range a.wdNames {
			set[display.Fold(n)] = true
			if !display.NonLatin(n) {
				lat = append(lat, n)
			}
		}
		in.WDnames, in.WDlatin = set, lat
	}
	return in
}

// displayNames sets disp / nameFR / nameRule for every author, with the N4 surname counts taken
// from the English/French by_statements of the candidate works the author is listed on.
func displayNames(d *candData) map[string]int {
	st := map[string]int{}
	// N4: candidate surnames per author (only authors with 2+ spellings need counts)
	cands := map[uint32]map[string]bool{}
	for id, a := range d.authors {
		m := map[string]bool{}
		for _, v := range display.Variants(authorInfo(a)) {
			if s := display.Surname(v); len([]rune(s)) >= 3 {
				m[s] = true
			}
		}
		if len(m) > 1 {
			cands[id] = m
		}
	}
	var mu sync.Mutex
	parallel(len(d.ws), 8, func(i int) {
		w := d.ws[i]
		var mine []uint32
		for j, a := range w.authors {
			if j < 5 && cands[a] != nil {
				mine = append(mine, a)
			}
		}
		if len(mine) == 0 {
			return
		}
		local := map[uint32]map[string]int{}
		for _, e := range w.eds {
			if e.lang&3 == 0 || e.bs == "" {
				continue
			}
			set := map[string]bool{}
			for _, t := range display.Toks(e.bs) {
				set[t] = true
			}
			for _, a := range mine {
				for s := range cands[a] {
					if set[s] {
						if local[a] == nil {
							local[a] = map[string]int{}
						}
						local[a][s]++
					}
				}
			}
		}
		if len(local) == 0 {
			return
		}
		mu.Lock()
		for a, m := range local {
			ar := d.authors[a]
			if ar.bySurname == nil {
				ar.bySurname = map[string]int{}
			}
			for s, n := range m {
				ar.bySurname[s] += n
			}
		}
		mu.Unlock()
	})
	for _, a := range d.authors {
		a.disp = a.name
		in := authorInfo(a)
		n, rule := display.DisplayName(in)
		if n != "" {
			a.disp, a.nameRule = n, rule
		}
		if c := undiffRe.ReplaceAllString(a.disp, ""); c != a.disp && c != "" {
			a.disp, a.nameRule = c, "undifferentiated"
		}
		if in.WDfr != "" && !display.NonLatin(in.WDfr) && in.WDnames != nil && (in.WDnames[display.Fold(a.name)] || a.nameRule != "") {
			if tn, tf := display.Toks(a.disp), display.Toks(in.WDfr); len(tn) > 0 && len(tf) > 0 && tn[len(tn)-1] != tf[len(tf)-1] {
				a.nameFR = in.WDfr
			}
		}
		if a.nameRule != "" {
			st["name changed: "+a.nameRule]++
		}
		if a.nameFR != "" {
			st["name_fr set"]++
		}
	}
	return st
}

// parallel runs f(0..n-1) on k goroutines (interleaved).
func parallel(n, k int, f func(i int)) {
	var wg sync.WaitGroup
	var next atomic.Int64
	next.Store(-1)
	for j := 0; j < k; j++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1))
				if i >= n {
					return
				}
				f(i)
			}
		}()
	}
	wg.Wait()
}

// dispName: the display name of an OL author ("" when unknown).
func (d *candData) dispName(a uint32) string {
	if ar := d.authors[a]; ar != nil {
		if ar.disp != "" {
			return ar.disp
		}
		return ar.name
	}
	return ""
}

var _ = strings.TrimSpace
