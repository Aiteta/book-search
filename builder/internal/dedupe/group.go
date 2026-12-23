package dedupe

// Group applies the dedupe rule of research/dedupe (group.go there, run with its default
// flags): title edges by author key, then by name key, then ISBN edges, through a constrained
// union-find. Works must be given in rank order (index 0 = best score).

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Edition is what the rule reads from an edition.
type Edition struct {
	Title, Sub string
	EF         bool   // English or French edition
	Author     uint32 // first author (resolved), 0 if none
	ISBNs      []int64
}

// Work is one candidate work, in rank order.
type Work struct {
	Title, Sub string
	Authors    []uint32 // resolved author ids, in order
	Y          int
	Editions   []Edition
}

// Result: Canon[i] is the index of the canonical work of i's group (i itself when alone).
type Result struct {
	Canon []int32
	Via   []string // the edge kind that joined each non-canonical work
	Stats map[string]int
}

const (
	altMin        = 0.5
	maxIsbnWorks  = 2
	maxAltHolders = 5
	maxAu         = 3
)

var adapterRe = regexp.MustCompile(`(?i)\badapt|\bretold|\babridg|\billustrated by|\bsparknotes|\bcliffs|\bbookrags|\bacademic industries`)

type gwork struct {
	main         string
	keys, rems   []string
	rem          string
	akeys, nkeys []string
	vol, flag    string
}

func remSimilar(a, b string) bool {
	return a == b || tokJaccard(a, b) >= 0.5 || tokPrefix(a, b)
}

func remCompatible(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	for _, x := range a {
		for _, y := range b {
			if remSimilar(x, y) {
				return true
			}
		}
	}
	return false
}

func addRem(set []string, r string) []string {
	if r == "" {
		return set
	}
	for _, x := range set {
		if x == r {
			return set
		}
	}
	if len(set) >= 16 {
		return set
	}
	return append(set, r)
}

func intersects(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

func tokJaccard(a, b string) float64 {
	A, B := map[string]bool{}, map[string]bool{}
	for _, t := range strings.Fields(a) {
		A[t] = true
	}
	for _, t := range strings.Fields(b) {
		B[t] = true
	}
	in := 0
	for t := range A {
		if B[t] {
			in++
		}
	}
	un := len(A) + len(B) - in
	if un == 0 {
		return 0
	}
	return float64(in) / float64(un)
}

func editRatio(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 || len(rb) == 0 {
		return 1
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			c := prev[j-1]
			if ra[i-1] != rb[j-1] {
				c++
			}
			cur[j] = min(c, prev[j]+1, cur[j-1]+1)
		}
		prev, cur = cur, prev
	}
	return float64(prev[len(rb)]) / float64(max(len(ra), len(rb)))
}

func tokPrefix(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return strings.Contains(a, " ") && strings.HasPrefix(b+" ", a+" ")
}

func akey(a uint32) string { return strconv.FormatUint(uint64(a), 10) }

// Group runs the rule. names maps an author id to its display name plus Wikidata alternative
// names (used for name keys and the adapter check).
func Group(works []Work, names map[uint32][]string) *Result {
	n := len(works)
	stats := map[string]int{}
	akeyNames := map[string][]string{}
	adapter := map[string]bool{}
	nameKeysOf := func(a uint32) []string {
		k := akey(a)
		if v, ok := akeyNames[k]; ok {
			return v
		}
		set := map[string]bool{}
		ns := names[a]
		if len(ns) > 0 && adapterRe.MatchString(ns[0]) {
			adapter[k] = true
		}
		var out []string
		for _, nm := range ns {
			for _, x := range nameKeys(nm) {
				if !set[x] {
					set[x] = true
					out = append(out, x)
				}
			}
		}
		akeyNames[k] = out
		return out
	}
	ws := make([]*gwork, n)
	isbnWorks := map[int64][]int32{}
	for i := range works {
		src := &works[i]
		w := &gwork{main: mainKey(src.Title), rem: remKey(src.Title, src.Sub), vol: volTag(src.Title, src.Sub), flag: flags(src.Title, src.Sub)}
		for j, a := range src.Authors {
			if j >= maxAu {
				break
			}
			w.akeys = append(w.akeys, akey(a))
			nameKeysOf(a)
		}
		altCnt := map[string]int{}
		altRem := map[string]map[string]int{}
		ownTitleEF := false
		nEF := 0
		edAuthors := map[string]bool{}
		for _, e := range src.Editions {
			if e.EF {
				nEF++
				if k := mainKey(e.Title); k != "" {
					if k == w.main {
						ownTitleEF = true
					}
					altCnt[k]++
					if altRem[k] == nil {
						altRem[k] = map[string]int{}
					}
					altRem[k][remKey(e.Title, e.Sub)]++
				}
			}
			if e.Author != 0 {
				edAuthors[akey(e.Author)] = true
				nameKeysOf(e.Author)
			}
			for _, x := range e.ISBNs {
				l := isbnWorks[x]
				if len(l) == 0 || l[len(l)-1] != int32(i) {
					if len(l) <= maxIsbnWorks { // more holders are ignored anyway
						isbnWorks[x] = append(l, int32(i))
					}
				}
			}
		}
		if w.main != "" {
			w.keys = append(w.keys, w.main)
			w.rems = append(w.rems, w.rem)
		}
		if !ownTitleEF && !generic[w.main] && !strings.Contains(src.Title, " / ") {
			ks := make([]string, 0, len(altCnt))
			for k := range altCnt {
				ks = append(ks, k)
			}
			sort.Strings(ks)
			for _, k := range ks {
				c := altCnt[k]
				if k == w.main || generic[k] {
					continue
				}
				if float64(c) >= altMin*float64(nEF) && (c >= 2 || nEF <= 2) {
					best, bn := "", -1
					for r, m := range altRem[k] {
						if m > bn || m == bn && r < best {
							best, bn = r, m
						}
					}
					w.keys = append(w.keys, k)
					w.rems = append(w.rems, best)
				}
			}
		}
		if len(w.akeys) == 0 {
			for k := range edAuthors {
				w.akeys = append(w.akeys, k)
			}
			sort.Strings(w.akeys)
		}
		set := map[string]bool{}
		for _, a := range w.akeys {
			for _, x := range akeyNames[a] {
				if !set[x] {
					set[x] = true
					w.nkeys = append(w.nkeys, x)
				}
			}
		}
		for _, a := range w.akeys {
			if adapter[a] && !strings.Contains(w.flag, "a:adapter") {
				if w.flag != "" {
					w.flag += ","
				}
				w.flag += "a:adapter"
			}
		}
		ws[i] = w
	}
	altHolders := map[string]int{}
	for _, w := range ws {
		for _, k := range w.keys[min(1, len(w.keys)):] {
			altHolders[k]++
		}
	}
	for _, w := range ws {
		if len(w.keys) <= 1 {
			continue
		}
		k2, r2 := w.keys[:1], w.rems[:1]
		for j := 1; j < len(w.keys); j++ {
			if altHolders[w.keys[j]] > maxAltHolders {
				stats["alt keys dropped as series names"]++
				continue
			}
			k2, r2 = append(k2, w.keys[j]), append(r2, w.rems[j])
		}
		w.keys, w.rems = k2, r2
	}

	parent := make([]int32, n)
	gVol := make([]string, n)
	gFlag := make([]string, n)
	gRem := make([][]string, n)
	for i := range parent {
		parent[i] = int32(i)
		gVol[i] = ws[i].vol
		gFlag[i] = ws[i].flag
		gRem[i] = addRem(nil, ws[i].rem)
	}
	find := func(x int32) int32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	firstCompatible := func(a, b *gwork) bool {
		if len(a.akeys) == 0 || len(b.akeys) == 0 {
			return true
		}
		fa, fb := a.akeys[0], b.akeys[0]
		if fa == fb {
			return true
		}
		return intersects(akeyNames[fa], akeyNames[fb])
	}
	via := make([]string, n)
	union := func(a, b int32, kind string, remA, remB string, checkRem bool) bool {
		ra, rb := find(a), find(b)
		if ra == rb {
			return true
		}
		sa, sb := addRem(append([]string(nil), gRem[ra]...), remA), addRem(append([]string(nil), gRem[rb]...), remB)
		if checkRem && !remCompatible(sa, sb) {
			stats["refused rem"]++
			return false
		}
		if gFlag[ra] != gFlag[rb] {
			stats["refused flag"]++
			return false
		}
		if gVol[ra] != gVol[rb] {
			stats["refused vol"]++
			return false
		}
		if !firstCompatible(ws[a], ws[b]) {
			stats["refused first author"]++
			return false
		}
		if rb < ra {
			ra, rb = rb, ra
		}
		parent[rb] = ra
		if gVol[ra] == "" {
			gVol[ra] = gVol[rb]
		}
		m := sa
		for _, x := range sb {
			m = addRem(m, x)
		}
		gRem[ra] = m
		gRem[rb] = nil
		j := a
		if b > a {
			j = b
		}
		if via[j] == "" {
			via[j] = kind
		}
		stats["union "+kind]++
		return true
	}

	type bk struct{ t, a string }
	type ent struct {
		i   int32
		rem string
	}
	buckets := map[bk][]ent{}
	for i, w := range ws {
		for ki, t := range w.keys {
			if generic[t] {
				continue
			}
			e := ent{int32(i), w.rems[ki]}
			for _, a := range w.akeys {
				buckets[bk{t, "k:" + a}] = append(buckets[bk{t, "k:" + a}], e)
			}
			for _, x := range w.nkeys {
				buckets[bk{t, "n:" + x}] = append(buckets[bk{t, "n:" + x}], e)
			}
		}
	}
	for pass := 0; pass < 2; pass++ {
		var bks []bk
		for b, l := range buckets {
			if len(l) < 2 {
				continue
			}
			if (pass == 0) != strings.HasPrefix(b.a, "k:") {
				continue
			}
			bks = append(bks, b)
		}
		sort.Slice(bks, func(i, j int) bool {
			if bks[i].t != bks[j].t {
				return bks[i].t < bks[j].t
			}
			return bks[i].a < bks[j].a
		})
		for _, b := range bks {
			l := buckets[b]
			sort.Slice(l, func(i, j int) bool { return l[i].i < l[j].i })
			amb := false
			var rs []string
			for _, e := range l {
				if e.rem != "" {
					rs = addRem(rs, e.rem)
				}
			}
		outer:
			for p := 0; p < len(rs); p++ {
				for q := p + 1; q < len(rs); q++ {
					if !remSimilar(rs[p], rs[q]) {
						amb = true
						break outer
					}
				}
			}
			if amb {
				stats["ambiguous buckets"]++
			}
			for x := 1; x < len(l); x++ {
				if l[x].i == l[x-1].i {
					continue
				}
				for y := 0; y < x && y < 50; y++ {
					if amb {
						ry, rx := l[y].rem, l[x].rem
						if (ry == "") != (rx == "") || ry != "" && !remSimilar(ry, rx) {
							continue
						}
					}
					kind := "title"
					if ws[l[x].i].main != b.t || ws[l[y].i].main != b.t {
						kind = "alt"
					}
					if pass == 1 {
						kind += "+name"
					}
					if union(l[y].i, l[x].i, kind, l[y].rem, l[x].rem, true) {
						break
					}
				}
			}
		}
	}
	buckets = nil

	var isbns []int64
	for x, l := range isbnWorks {
		if len(l) >= 2 && len(l) <= maxIsbnWorks {
			isbns = append(isbns, x)
		} else if len(l) > maxIsbnWorks {
			stats["isbn over max"]++
		}
	}
	sort.Slice(isbns, func(i, j int) bool { return isbns[i] < isbns[j] })
	for _, x := range isbns {
		l := isbnWorks[x]
		for p := 0; p < len(l); p++ {
			for q := p + 1; q < len(l); q++ {
				a, b := ws[l[p]], ws[l[q]]
				keyA := intersects(a.akeys, b.akeys)
				nameA := intersects(a.nkeys, b.nkeys)
				if !keyA && !nameA {
					stats["isbn no author"]++
					continue
				}
				sim := intersects(a.keys, b.keys) || editRatio(a.main, b.main) <= 0.2 || (tokPrefix(a.main, b.main) && min(len(a.main), len(b.main)) >= 5)
				if !sim {
					stats["isbn title differs"]++
					continue
				}
				union(l[p], l[q], "isbn", "", "", false)
			}
		}
	}
	res := &Result{Canon: make([]int32, n), Via: via, Stats: stats}
	size := map[int32]int{}
	for i := range parent {
		r := find(int32(i))
		res.Canon[i] = r
		size[r]++
	}
	for _, s := range size {
		if s >= 2 {
			stats["groups"]++
			stats["works in groups"] += s
		}
	}
	stats["works removed"] = stats["works in groups"] - stats["groups"]
	return res
}
