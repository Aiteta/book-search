package build

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/Aiteta/book-search/builder/internal/rules/firstyear"
)

// labYear: the rule over a trace row's parts.
func labYear(r *yearTraceRow, parts []yearPart, o firstyear.Options) (int, string) {
	best, bk := 0, firstyear.KindNone
	for i := range parts {
		y, k := firstyear.YearOpt(parts[i].input(r.Born, r.HasBorn, r.Died, r.HasDied), 2026, o)
		if y != 0 && (best == 0 || y < best) {
			best, bk = y, k
		}
	}
	return best, string(bk)
}

// LabRow is one work under each set of switches (d = year_dates, q = year_dates2, r = year_round, c = year_recount, s = year_second).
type LabRow struct {
	Rank    int            `json:"rank"`
	OL      uint32         `json:"ol"`
	Title   string         `json:"title"`
	Authors []string       `json:"authors"`
	Set     bool           `json:"set"`
	Kind    int            `json:"kind"`
	Year    int            `json:"year"`
	Y       map[string]int `json:"y"`
	Born    int            `json:"born"`
	Died    int            `json:"died"`
	Merged  []string       `json:"merged,omitempty"`
	Votes   []string       `json:"votes"`            // the first 60 votes of the recount input, oldest first
	Votes2  []string       `json:"votes2,omitempty"` // the same with the corrected reader, where it differs
	Next    int            `json:"next"`
}

type labDates struct {
	u     *undatedSet
	read  map[uint32]string
	oread map[[2]uint32][2]int // work, year -> records read, records dated
}

// labRead reads dates.tsv with the verdicts of one column: 8 = the first reader, 10 = the corrected one.
func labRead(dates string, col int) labDates {
	u := &undatedSet{ed: map[uint32]bool{}, o: map[[2]uint32]int{}}
	read := map[uint32]string{}
	oread := map[[2]uint32][2]int{}
	if b, err := os.ReadFile(dates); err == nil {
		seen := map[string]bool{}
		for _, l := range strings.Split(string(b), "\n") {
			p := strings.Split(l, "\t")
			if len(p) <= col || seen[p[0]] {
				continue
			}
			seen[p[0]] = true
			e, _ := strconv.Atoi(p[0])
			wk, _ := strconv.Atoi(p[1])
			y, _ := strconv.Atoi(p[2])
			k := [2]uint32{uint32(wk), uint32(y)}
			if p[3] == "o" {
				x := oread[k]
				x[0]++
				if p[col] == "undated" {
					u.o[k]++
				} else if p[col] == "dated" {
					x[1]++
				}
				oread[k] = x
			} else {
				read[uint32(e)] = p[col]
				if p[col] == "undated" {
					u.ed[uint32(e)] = true
				}
			}
		}
	}
	return labDates{u, read, oread}
}

// YearLab is the work of cmd/yearlab.
func YearLab(mode, trace, dates string, n int, w io.Writer) error {
	first, corrected := labRead(dates, 8), labRead(dates, 10)
	f, err := os.Open(trace)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 256<<20)
	var rows []*yearTraceRow
	for sc.Scan() {
		r := &yearTraceRow{}
		if err := json.Unmarshal(sc.Bytes(), r); err != nil {
			return err
		}
		if r.Rank > n {
			break
		}
		rows = append(rows, r)
	}
	bw := bufio.NewWriterSize(w, 1<<20)
	defer bw.Flush()
	out := make([][]byte, len(rows))
	var wg sync.WaitGroup
	sem := make(chan bool, 12)
	for i, r := range rows {
		wg.Add(1)
		sem <- true
		go func(i int, r *yearTraceRow) {
			defer func() { <-sem; wg.Done() }()
			all := r.All
			if all == nil {
				all = r.Own
			}
			mark := func(u *undatedSet) {
				u.mark(r.Own)
				if r.All != nil {
					u.mark(r.All)
				}
			}
			if mode == "want" || mode == "want2" {
				x := first
				if mode == "want2" {
					x = corrected
				}
				mark(x.u)
				if !r.Set && r.Kind == 0 {
					out[i] = labWant(r, all, x.read, x.oread)
				}
				return
			}
			l := LabRow{Rank: r.Rank, OL: r.OL, Title: r.Title, Authors: r.Authors, Set: r.Set, Kind: r.Kind, Year: r.Year, Born: r.Born, Died: r.Died, Merged: r.Merged, Y: map[string]int{}}
			mark(first.u)
			l.Votes, l.Next = labVotes(all, r.Year)
			calc := func(m int, date string) {
				o := firstyear.Options{Dates: m&1 != 0, Round: m&2 != 0, Second: m&8 != 0}
				name := ""
				for b, s := range []string{date, "r", "c", "s"} {
					if m&(1<<b) != 0 {
						name += s
					}
				}
				if name == "" {
					name = "own"
				}
				parts := r.Own
				if m&4 != 0 {
					parts = all
				}
				l.Y[name], _ = labYear(r, parts, o)
			}
			for m := 0; m < 16; m++ {
				calc(m, "d")
			}
			mark(corrected.u)
			if v, _ := labVotes(all, r.Year); strings.Join(v, " ") != strings.Join(l.Votes, " ") {
				l.Votes2 = v
			}
			for m := 1; m < 16; m += 2 { // the sets with d again, with the corrected reader
				calc(m, "q")
			}
			own := l.Y["own"]
			for k := range l.Y { // as yearPass: what the pass leaves alone keeps its year
				if r.Set || r.Kind != 0 || !strings.Contains(k, "c") && own != r.Year {
					l.Y[k] = r.Year
				}
			}
			b, _ := json.Marshal(l)
			out[i] = append(b, '\n')
		}(i, r)
	}
	wg.Wait()
	for _, b := range out {
		bw.Write(b)
	}
	return nil
}

func labVotes(parts []yearPart, year int) ([]string, int) {
	type yv struct {
		y int
		s string
	}
	var vs []yv
	for i := range parts {
		in := parts[i].input(0, false, 0, false)
		for j, v := range parts[i].Votes {
			s := ""
			for _, f := range []struct {
				on bool
				s  string
			}{{v.Ed == 0, "o"}, {v.Source && !v.Scan, "m"}, {v.Source && v.Scan, "c"}, {v.ISBN, "i"}, {v.Anachr, "a"}, {in.Editions[j].TitleMatch, "t"}, {v.Undated, "?"}} {
				if f.on {
					s += f.s
				}
			}
			vs = append(vs, yv{v.Y, s})
		}
		for _, b := range parts[i].BnF {
			vs = append(vs, yv{b, "B"})
		}
	}
	n := map[yv]int{}
	next := 0
	for _, v := range vs {
		n[v]++
		if v.y > year && (next == 0 || v.y < next) {
			next = v.y
		}
	}
	var keys []yv
	for k := range n {
		keys = append(keys, k)
	}
	sortSlice(keys, func(a, b yv) bool { return a.y < b.y || a.y == b.y && a.s < b.s })
	var out []string
	for i, k := range keys {
		if i >= 60 {
			break
		}
		out = append(out, fmt.Sprintf("%d%sx%d", k.y, k.s, n[k]))
	}
	return out, next
}

// labWant: the library records at the deciding year that still have to be read, for the year with and
// without the merged works. None when a dated record already backs the year, when three records agree
// on a year that does not end in 0, or when the year would stand without them.
func labWant(r *yearTraceRow, all []yearPart, read map[uint32]string, oread map[[2]uint32][2]int) []byte {
	var out []byte
	seen := map[string]bool{}
	for _, parts := range [][]yearPart{r.Own, all} {
		y, _ := labYear(r, parts, firstyear.Options{Dates: true})
		if y < 1450 || y >= 1990 || y >= 1950 && y%10 != 0 {
			continue
		}
		// below the top 10,000 only where undated records are common: before 1900, and 1900, 1910 ... 1940
		if r.Rank > 10000 && y >= 1900 && (y%10 != 0 || y >= 1950) {
			continue
		}
		type rec struct {
			ed, work uint32
			o        bool
		}
		var unread []rec
		dated, lib, bnf := 0, 0, 0
		cut := make([]yearPart, len(parts))
		for i, p := range parts {
			cut[i] = p
			cut[i].Votes = nil
			for _, b := range p.BnF {
				if b == y {
					bnf++
				}
			}
			for _, v := range p.Votes {
				if v.Y != y || !v.Source || v.Undated {
					cut[i].Votes = append(cut[i].Votes, v)
					continue
				}
				lib++
				if v.Ed == 0 {
					x := oread[[2]uint32{v.Work, uint32(y)}]
					if x[1] > 0 {
						dated++
					} else if x[0] == 0 {
						unread = append(unread, rec{0, v.Work, true})
					}
					continue
				}
				switch read[v.Ed] {
				case "dated":
					dated++
				case "":
					unread = append(unread, rec{v.Ed, v.Work, false})
				}
			}
		}
		if dated > 0 || bnf > 0 || len(unread) == 0 || y%10 != 0 && lib >= 3 {
			continue
		}
		if y2, _ := labYear(r, cut, firstyear.Options{Dates: true}); y2 == y {
			continue
		}
		k := 1
		if y%50 == 0 {
			k = 3
		} else if y%10 == 0 {
			k = 2
		}
		for i, x := range unread {
			if i >= k {
				break
			}
			l := "k"
			if x.o {
				l = "o"
			}
			s := fmt.Sprintf("%d\t%d\t%d\t%s\n", x.ed, x.work, y, l)
			if !seen[s] {
				seen[s] = true
				out = append(out, s...)
			}
		}
	}
	return out
}

func sortSlice[T any](xs []T, less func(a, b T) bool) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && less(xs[j], xs[j-1]); j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}
