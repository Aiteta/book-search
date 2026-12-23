// Package genre scores genres, themes, audience, fiction and form for a work from its subject
// strings. It is a port of research/genres/scoring/genre_score.py (spec: SPEC.md there); the
// golden cases in testdata/ must keep matching.
package genre

import (
	"bufio"
	"bytes"
	"embed"
	"encoding/csv"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed data/*
var dataFS embed.FS

const (
	minScore   = 1.0
	relScore   = 0.30
	weakMin    = 0.6
	maxGenres  = 3
	themeMin   = 1.0
	maxThemes  = 3
	convertW   = 0.5
	parentW    = 0.5
	formShare  = 0.25
	youthShare = 0.20
	youthMin   = 1.0
	yaRatio    = 0.5
	trimCap    = 0.6
	classicYr  = 1950
	classicRk  = 10000
	classicW   = 1.0
	eps        = 1e-9
)

var conf = map[string]float64{"high": 1.0, "medium": 0.6, "low": 0.3}
var broad = map[string]float64{"Action & Adventure": 0.5}
var themeStop = map[string]bool{"Media tie-in": true, "Interviews": true, "First-person narration": true}
var themeAlias = map[string]string{"Family life": "Family", "Family relationships": "Family", "Love & relationships": "Relationships"}
var fictionForms = map[string]bool{"novel": true, "short-stories": true, "drama": true, "poetry": true}
var nonficForms = map[string]bool{"reference": true, "essays": true, "letters": true}
var formBound = map[string]string{"Plays & Drama": "drama", "Poetry": "poetry", "Graphic Novels & Comics": "graphic", "Short Stories": "short-stories"}
var formBoundGenre = map[string]string{"Picture Books": "picture-book", "Stories in Rhyme": "picture-book"}

var nfToF = map[string]string{
	"History": "Historical Fiction", "Ancient History": "Ancient World Fiction",
	"Medieval History": "Medieval Fiction", "Modern History": "Historical Fiction",
	"American History": "Historical Fiction", "British History": "Historical Fiction",
	"French History": "Historical Fiction", "European History": "Historical Fiction",
	"World War I": "War Fiction", "World War II": "World War II Fiction", "Holocaust": "World War II Fiction",
	"Military History": "War Fiction", "War & Conflict": "War Fiction",
	"Politics": "Political Fiction", "Philosophy": "Philosophical Fiction", "Ethics": "Philosophical Fiction",
	"Religion": "Religious Fiction", "Christianity": "Religious Fiction", "Spirituality": "Religious Fiction",
	"Humor (Nonfiction)": "Humorous Fiction", "True Crime": "Crime Fiction", "Serial Killers": "Crime Fiction",
	"Feminism & Gender": "Feminist Fiction", "Women's History": "Feminist Fiction",
	"LGBTQ+ Studies": "LGBTQ+ Fiction", "Letters & Diaries": "Epistolary Fiction",
	"Biography": "Biographical Fiction", "Literary Biography": "Biographical Fiction",
	"Sports": "Sports Fiction", "Law & Justice": "Legal Thriller",
	"Adventure & Exploration": "Action & Adventure", "Environment & Climate": "Climate Fiction",
}
var fToNF = map[string]string{
	"Historical Fiction": "History", "Biographical Fiction": "Biography", "War Fiction": "War & Conflict",
	"World War II Fiction": "World War II", "Political Fiction": "Politics", "Philosophical Fiction": "Philosophy",
	"Religious Fiction": "Religion", "Humorous Fiction": "Humor (Nonfiction)", "Crime Fiction": "True Crime",
	"Feminist Fiction": "Feminism & Gender", "LGBTQ+ Fiction": "LGBTQ+ Studies", "Autofiction": "Memoir",
	"Action & Adventure": "Adventure & Exploration", "Sports Fiction": "Sports",
}
var memoirSet = map[string]bool{"Memoir": true, "Autobiography": true, "Biography": true, "Letters & Diaries": true,
	"Political Memoir & Biography": true, "Literary Biography": true, "Entertainment & Music Biography": true,
	"Sports Biography": true, "Graphic Memoir": true}

type audG struct{ need, conv string }

var audGenres = map[string]audG{
	"YA Fiction": {"ya", ""}, "YA Fantasy": {"ya", "Fantasy"},
	"YA Science Fiction & Dystopian": {"ya", "Dystopian"}, "YA Romance": {"ya", "Romance"},
	"YA Contemporary": {"ya", "Contemporary Fiction"}, "YA Nonfiction": {"ya", ""},
	"Picture Books": {"children", ""}, "Early Readers": {"children", ""}, "Middle Grade": {"children", ""},
	"Children's Fantasy & Adventure": {"children", "Fantasy"}, "Children's Nonfiction": {"children", ""},
	"Stories in Rhyme": {"children", ""}, "Interactive Fiction": {"children", ""},
}
var nonficAudGenres = map[string]bool{"Children's Nonfiction": true, "YA Nonfiction": true, "Picture Books": true}
var heads = map[string]string{"Fantasy": "Fantasy", "Science Fiction": "Science Fiction", "Horror": "Horror", "Romance": "Romance",
	"Mystery & Crime": "Mystery", "Thriller & Suspense": "Thriller", "Historical Fiction": "Historical Fiction",
	"Poetry": "Poetry", "Plays & Drama": "Plays", "Graphic Novels & Comics": "Graphic Novels"}

type row struct {
	kind, target string
	w            float64
}

// Model holds the lookup tables.
type Model struct {
	m      map[string][]row
	names  map[string][]row
	gform  map[string]string
	tier   map[string]string
	Genres []string          // the 236 genres, in CSV order
	Shelf  map[string]string // genre -> shelf
}

var (
	fastRe   = regexp.MustCompile(`[\s\p{Zs}]*(fast[\s\p{Zs}]*)?\(ocolc\)[\s\p{Zs}]*fst\d+$`)
	yearsRe  = regexp.MustCompile(`[\s\p{Zs}]*\((\d{3,4}-\d{0,4})\)$`)
	spacesRe = regexp.MustCompile(`[\s\p{Zs}]+`)
	prefixRe = regexp.MustCompile(`^(genre|form|subject):[\s\p{Zs}]*`)
)

// Norm normalises a subject string (SPEC.md §2).
func Norm(s string) string {
	s = strings.ToLower(s)
	s = fastRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, " -- ", ", ")
	s = strings.ReplaceAll(s, "--", ", ")
	s = strings.ReplaceAll(s, " / ", ", ")
	s = strings.ReplaceAll(s, " - ", ", ")
	s = spacesRe.ReplaceAllString(s, " ")
	s = strings.Trim(s, " .")
	s = yearsRe.ReplaceAllString(s, ", $1")
	return s
}

func readTSV(name string) []map[string]string {
	b, _ := dataFS.ReadFile("data/" + name)
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var hdr []string
	var out []map[string]string
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if hdr == nil {
			hdr = f
			continue
		}
		m := map[string]string{}
		for i, h := range hdr {
			if i < len(f) {
				m[h] = f[i]
			}
		}
		out = append(out, m)
	}
	return out
}

// Load reads the embedded tables.
func Load() *Model {
	M := &Model{m: map[string][]row{}, names: map[string][]row{}, gform: map[string]string{}, tier: map[string]string{}, Shelf: map[string]string{}}
	for i, f := range []string{"subject_map.tsv", "map_fixes.tsv"} {
		fixed := map[string]bool{}
		for _, r := range readTSV(f) {
			rw := row{r["kind"], r["target"], conf[r["confidence"]]}
			k := Norm(r["subject"])
			if i == 1 && !fixed[k] {
				M.m[k] = nil
				fixed[k] = true
			}
			dup := false
			for _, x := range M.m[k] {
				if x == rw {
					dup = true
				}
			}
			if !dup {
				M.m[k] = append(M.m[k], rw)
			}
		}
	}
	b, _ := dataFS.ReadFile("data/genres_reviewed.csv")
	recs, _ := csv.NewReader(bytes.NewReader(b)).ReadAll()
	for _, r := range recs[1:] {
		g, f := r[1], r[2]
		if g == "Humor (Nonfiction)" {
			f = "nonfiction"
		}
		M.gform[g], M.tier[g] = f, r[0]
		M.Genres = append(M.Genres, g)
		n := strings.ToLower(g)
		vs := []string{n, strings.ReplaceAll(n, " & ", " and ")}
		if strings.HasSuffix(n, "s") {
			vs = append(vs, n[:len(n)-1])
		} else {
			vs = append(vs, n+"s")
		}
		if !strings.HasSuffix(n, " fiction") {
			vs = append(vs, n+" fiction")
		}
		seen := map[string]bool{}
		for _, v := range vs {
			if seen[v] {
				continue
			}
			seen[v] = true
			w := conf["medium"]
			if v == n {
				w = conf["high"]
			}
			M.names[v] = append(M.names[v], row{"genre", g, w})
		}
	}
	for _, r := range readTSV("shelves.tsv") {
		M.Shelf[r["genre"]] = r["shelf"]
	}
	return M
}

func (M *Model) exact(k string) []row {
	if r := M.m[k]; len(r) > 0 {
		return r
	}
	return M.names[k]
}

func (M *Model) lookup(s string) []row {
	k := Norm(s)
	if r := M.exact(k); len(r) > 0 {
		return r
	}
	k = prefixRe.ReplaceAllString(k, "")
	if r := M.exact(k); len(r) > 0 {
		return r
	}
	if strings.HasSuffix(k, " in fiction") {
		k = k[:len(k)-11] + ", fiction"
	}
	if r := M.exact(k); len(r) > 0 {
		return r
	}
	if strings.HasSuffix(k, ", fiction") {
		out := []row{{"form", "novel", conf["medium"]}}
		for _, r := range M.exact(k[:len(k)-9]) {
			if r.kind == "theme" || r.kind == "place" || r.kind == "period" {
				out = append(out, r)
			}
		}
		return out
	}
	parts := strings.Split(k, ", ")
	for cut := 1; cut <= 2; cut++ {
		if len(parts)-cut < 1 {
			break
		}
		if r := M.exact(strings.Join(parts[:len(parts)-cut], ", ")); len(r) > 0 {
			out := make([]row, len(r))
			for i, x := range r {
				out[i] = row{x.kind, x.target, math.Min(x.w, trimCap)}
			}
			return out
		}
	}
	return nil
}

// Result is the scored output for one work.
type Result struct {
	Genres   []string
	Scores   []float64
	Themes   []string
	Audience string  // adult | ya | children
	Youth    float64 // children + ya audience weight behind Audience (fix round 1: series/author audience rule)
	Fiction  string  // fiction | nonfiction | unknown
	Form     string
}

type kv struct {
	k string
	v float64
}

func sortedKV(m map[string]float64) []kv {
	out := make([]kv, 0, len(m))
	for k, v := range m {
		out = append(out, kv{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if math.Abs(out[i].v-out[j].v) > eps {
			return out[i].v > out[j].v
		}
		return out[i].k < out[j].k
	})
	return out
}

type ordered struct {
	keys []string
	m    map[string]float64
}

func newOrdered() *ordered { return &ordered{m: map[string]float64{}} }
func (o *ordered) add(k string, v float64) {
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] += v
}
func (o *ordered) max(k string, v float64) {
	if old, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
		o.m[k] = v
	} else if v > old {
		o.m[k] = v
	}
}

// Score runs the rule on raw subject strings. year 0 = unknown; rank 0 = unknown.
func (M *Model) Score(subjects []string, year, rank int) Result {
	votes, themes, formw := newOrdered(), newOrdered(), newOrdered()
	aud := map[string]float64{}
	var fic, nonfic, total float64
	seen := map[string]bool{}
	for _, s := range subjects {
		k := Norm(s)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		rows := M.lookup(s)
		if len(rows) == 0 {
			continue
		}
		genres, forms, auds, tw := newOrdered(), newOrdered(), newOrdered(), newOrdered()
		for _, r := range rows {
			t := r.target
			switch r.kind {
			case "theme":
				if a, ok := themeAlias[t]; ok {
					t = a
				}
				if themeStop[t] {
					continue
				}
				tw.max(t, r.w)
			case "genre":
				genres.max(t, r.w)
			case "form":
				forms.max(t, r.w)
			case "audience":
				auds.max(t, r.w)
			}
		}
		for _, t := range tw.keys {
			themes.add(t, tw.m[t])
		}
		div := 1.0
		if len(genres.keys) > 0 {
			div = math.Sqrt(float64(len(genres.keys)))
		}
		for _, t := range genres.keys {
			b := 1.0
			if x, ok := broad[t]; ok {
				b = x
			}
			votes.add(t, genres.m[t]/div*b)
		}
		for _, t := range forms.keys {
			formw.add(t, forms.m[t])
		}
		for _, t := range auds.keys {
			switch t {
			case "children", "middle-grade":
				aud["children"] += auds.m[t]
			case "ya":
				aud["ya"] += auds.m[t]
			}
		}
		f, n := 0.0, 0.0
		for _, t := range forms.keys {
			if fictionForms[t] {
				f = math.Max(f, forms.m[t])
			}
			if nonficForms[t] {
				n = math.Max(n, forms.m[t])
			}
		}
		for _, t := range genres.keys {
			switch M.gform[t] {
			case "fiction":
				f = math.Max(f, genres.m[t])
			case "nonfiction":
				n = math.Max(n, genres.m[t])
			}
		}
		if f > 0 {
			fic += f
		} else if n > 0 {
			nonfic += n
		}
		gfa := 0.0
		for _, o := range []*ordered{genres, forms, auds} {
			for _, t := range o.keys {
				gfa = math.Max(gfa, o.m[t])
			}
		}
		total += gfa
	}
	youth := aud["children"] + aud["ya"]
	audience := "adult"
	if youth >= youthMin-eps && youth >= youthShare*total-eps {
		if aud["ya"] >= yaRatio*aud["children"]-eps {
			audience = "ya"
		} else {
			audience = "children"
		}
	}
	memoir := 0.0
	for _, g := range votes.keys {
		if memoirSet[g] {
			memoir += votes.m[g]
		}
	}
	kind := "unknown"
	switch {
	case fic >= 1-eps && fic >= nonfic-eps && memoir < fic-eps:
		kind = "fiction"
	case (nonfic >= 1-eps && nonfic > fic+eps) || (memoir >= 1-eps && memoir >= fic-eps):
		kind = "nonfiction"
	}
	topForm, form := 0.0, ""
	fks := append([]string(nil), formw.keys...)
	sort.Strings(fks)
	for _, f := range fks {
		if formw.m[f] > topForm+eps {
			topForm, form = formw.m[f], f
		}
	}
	sc := newOrdered()
	for _, g := range votes.keys {
		v := votes.m[g]
		f := M.gform[g]
		if f == "" {
			f = "either"
		}
		bound := formBoundGenre[g]
		if bound == "" {
			bound = formBound[M.tier[g]]
		}
		if bound != "" && formw.m[bound] < formShare*topForm-eps {
			continue
		}
		if ag, ok := audGenres[g]; ok {
			if audience == ag.need {
				if kind == "fiction" && (g == "Children's Nonfiction" || g == "YA Nonfiction") {
					continue
				}
				if kind == "nonfiction" && !nonficAudGenres[g] {
					continue
				}
				sc.add(g, v)
			} else if ag.conv != "" && kind != "nonfiction" {
				sc.add(ag.conv, v*convertW)
			}
			continue
		}
		if kind == "fiction" && f == "nonfiction" {
			if c, ok := nfToF[g]; ok {
				sc.add(c, v*convertW)
			}
			continue
		}
		if kind == "nonfiction" && f == "fiction" {
			if c, ok := fToNF[g]; ok {
				sc.add(c, v*convertW)
			}
			continue
		}
		sc.add(g, v)
	}
	classic := kind == "fiction" && year > 0 && rank > 0 && year < classicYr && rank <= classicRk
	if classic {
		sc.add("Classics", classicW)
	}
	add := map[string]float64{}
	for _, g := range sc.keys {
		if h, ok := heads[M.tier[g]]; ok && h != g {
			add[h] += sc.m[g] * parentW
		}
	}
	for h, v := range add {
		sc.add(h, v)
	}
	ranked := sortedKV(sc.m)
	res := Result{Audience: audience, Fiction: kind, Form: form, Youth: youth}
	if len(ranked) > 0 {
		best := ranked[0].v
		for _, x := range ranked {
			if len(res.Genres) >= maxGenres {
				break
			}
			if x.v >= minScore-eps && x.v >= relScore*best-eps {
				res.Genres = append(res.Genres, x.k)
				res.Scores = append(res.Scores, x.v)
			}
		}
		if len(res.Genres) == 0 && best >= weakMin-eps {
			res.Genres = []string{ranked[0].k}
			res.Scores = []float64{ranked[0].v}
		}
	}
	if classic {
		has := false
		for _, g := range res.Genres {
			if g == "Classics" {
				has = true
			}
		}
		if !has {
			res.Genres = append(res.Genres, "Classics")
			res.Scores = append(res.Scores, sc.m["Classics"])
		}
	}
	for _, x := range sortedKV(themes.m) {
		if len(res.Themes) >= maxThemes {
			break
		}
		if x.v >= themeMin-eps {
			res.Themes = append(res.Themes, x.k)
		}
	}
	return res
}

// Themes lists every theme target in the map (for the theme table).
func (M *Model) Themes() []string {
	set := map[string]bool{}
	for _, rs := range M.m {
		for _, r := range rs {
			if r.kind == "theme" {
				t := r.target
				if a, ok := themeAlias[t]; ok {
					t = a
				}
				if !themeStop[t] {
					set[t] = true
				}
			}
		}
	}
	out := make([]string, 0, len(set))
	for t := range set {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// Overrides (fix round 3): per-work genre lists for famous books whose subjects mislead
// (data/genre_overrides.tsv: OL work key, comma-separated genres, note). Keyed by the OL work number.
//
// Rows after a line "#switch <rule>" count only when on(rule) (round 5).
func Overrides(on func(rule string) bool) (map[uint32][]string, error) {
	b, err := dataFS.ReadFile("data/genre_overrides.tsv")
	if err != nil {
		return nil, err
	}
	out := map[uint32][]string{}
	off := false
	for _, line := range strings.Split(string(b), "\n") {
		if r, ok := strings.CutPrefix(line, "#switch "); ok {
			off = !on(strings.TrimSpace(r))
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") || off {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 2 || !strings.HasPrefix(f[0], "OL") || !strings.HasSuffix(f[0], "W") {
			return nil, fmt.Errorf("genre_overrides.tsv: bad line %q", line)
		}
		n, err := strconv.ParseUint(f[0][2:len(f[0])-1], 10, 32)
		if err != nil {
			return nil, fmt.Errorf("genre_overrides.tsv: bad key %q", f[0])
		}
		for _, g := range strings.Split(f[1], ",") {
			if g = strings.TrimSpace(g); g != "" {
				out[uint32(n)] = append(out[uint32(n)], g)
			}
		}
	}
	return out, nil
}
