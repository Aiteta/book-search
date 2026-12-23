package build

import (
	_ "embed"
	"strconv"
	"strings"
)

// undatedTSV lists the library (MARC) records that give no definite year, read once per record from
// archive.org by research/round5/rules/years/marc_dates.py. Columns: edition, work, year, lang
// ("k" = English, French or no language, staged with its edition number; "o" = another language).
// Last column: "first" = only the first reader calls it undated (year_dates); "both" = the corrected one does too (year_dates2).
//
//go:embed data/undated_marc.tsv
var undatedTSV string

type undatedSet struct {
	ed map[uint32]bool
	o  map[[2]uint32]int // work, year -> number of undated records in other languages
	n  int
}

// parseUndated: corrected leaves out the records that only the first reader calls undated.
func parseUndated(s string, corrected bool) *undatedSet {
	u := &undatedSet{ed: map[uint32]bool{}, o: map[[2]uint32]int{}}
	for _, l := range strings.Split(s, "\n") {
		p := strings.Split(l, "\t")
		if len(p) < 4 || strings.HasPrefix(l, "#") {
			continue
		}
		if corrected && len(p) > 9 && p[9] == "first" {
			continue
		}
		e, err1 := strconv.ParseUint(p[0], 10, 32)
		w, err2 := strconv.ParseUint(p[1], 10, 32)
		y, err3 := strconv.ParseUint(p[2], 10, 32)
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		u.n++
		if p[3] == "o" {
			u.o[[2]uint32{uint32(w), uint32(y)}]++
		} else {
			u.ed[uint32(e)] = true
		}
	}
	return u
}

func loadUndated(corrected bool) *undatedSet { return parseUndated(undatedTSV, corrected) }

// mark sets Undated on the votes of the listed records. Editions in other languages have no number
// in the staged file: as many records of that work and year are marked as the list holds, sourced ones first.
func (u *undatedSet) mark(parts []yearPart) {
	left := map[[2]uint32]int{}
	for i := range parts {
		for j := range parts[i].Votes {
			v := &parts[i].Votes[j]
			if v.Ed != 0 {
				v.Undated = u.ed[v.Ed]
				continue
			}
			v.Undated = false
			k := [2]uint32{v.Work, uint32(v.Y)}
			if n, ok := u.o[k]; ok && v.Source {
				if _, seen := left[k]; !seen {
					left[k] = n
				}
				if left[k] > 0 {
					left[k]--
					v.Undated = true
				}
			}
		}
	}
}
