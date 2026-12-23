package stage

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type popRow struct {
	logs, want, reading, done, stopped, ratings, starSum int
}

// StagePopularity aggregates the reading-log and ratings dumps per resolved work, and the
// reading log per resolved edition, into side.db: pop(work, logs, want, reading, done, ratings, stars)
// and edlog(ed, n).
func StagePopularity(readingLog, ratings, dir string, keys *Keys) (map[string]int64, error) {
	pop := map[uint32]*popRow{}
	edlog := map[uint32]int{}
	var mu sync.Mutex
	stats := map[string]int64{}
	_, err := Lines(readingLog, 4, func(_ int, lines [][]byte) {
		type one struct {
			w, e  uint32
			shelf byte
		}
		var xs []one
		var dropped int64
		for _, l := range lines {
			f := bytes.Split(l, []byte("\t"))
			if len(f) < 3 {
				dropped++
				continue
			}
			w := keys.Resolve('W', KeyNum(string(f[0])))
			if w == 0 {
				dropped++
				continue
			}
			var e uint32
			if len(f[1]) > 2 && f[1][0] == '/' {
				e = keys.Resolve('M', KeyNum(string(f[1])))
			}
			var s byte
			switch string(f[2]) {
			case "Want to Read":
				s = 'w'
			case "Currently Reading":
				s = 'r'
			case "Already Read":
				s = 'd'
			default:
				s = 's'
			}
			xs = append(xs, one{w, e, s})
		}
		mu.Lock()
		stats["reading-log dropped"] += dropped
		for _, x := range xs {
			p := pop[x.w]
			if p == nil {
				p = &popRow{}
				pop[x.w] = p
			}
			p.logs++
			switch x.shelf {
			case 'w':
				p.want++
			case 'r':
				p.reading++
			case 'd':
				p.done++
			default:
				p.stopped++
			}
			if x.e != 0 {
				edlog[x.e]++
			}
		}
		stats["reading-log entries"] += int64(len(xs))
		mu.Unlock()
	})
	if err != nil {
		return nil, err
	}
	_, err = Lines(ratings, 4, func(_ int, lines [][]byte) {
		type one struct {
			w uint32
			s int
		}
		var xs []one
		var dropped int64
		for _, l := range lines {
			f := bytes.Split(l, []byte("\t"))
			if len(f) < 3 {
				dropped++
				continue
			}
			w := keys.Resolve('W', KeyNum(string(f[0])))
			s, _ := strconv.Atoi(string(f[2]))
			if w == 0 || s < 1 || s > 5 {
				dropped++
				continue
			}
			xs = append(xs, one{w, s})
		}
		mu.Lock()
		stats["ratings dropped"] += dropped
		for _, x := range xs {
			p := pop[x.w]
			if p == nil {
				p = &popRow{}
				pop[x.w] = p
			}
			p.ratings++
			p.starSum += x.s
		}
		stats["ratings"] += int64(len(xs))
		mu.Unlock()
	})
	if err != nil {
		return nil, err
	}
	db, err := OpenWrite(dir + "/pop.db")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	for _, s := range []string{
		`create table pop(work integer primary key, logs int, want int, reading int, done int, ratings int, stars real)`,
		`create table edlog(ed integer primary key, n int)`} {
		if _, err := db.Exec(s); err != nil {
			return nil, err
		}
	}
	ws := make([]uint32, 0, len(pop))
	for w := range pop {
		ws = append(ws, w)
	}
	sort.Slice(ws, func(i, j int) bool { return ws[i] < ws[j] })
	ins := NewInserter(db, "pop", 7)
	batch := []any{}
	for _, w := range ws {
		p := pop[w]
		var stars any
		if p.ratings > 0 {
			stars = float64(p.starSum) / float64(p.ratings)
		}
		batch = append(batch, w, p.logs, p.want, p.reading, p.done, p.ratings, stars)
		if len(batch) >= 70000 {
			ins.Add(batch)
			batch = []any{}
		}
	}
	ins.Add(batch)
	if _, err := ins.Close(); err != nil {
		return nil, err
	}
	es := make([]uint32, 0, len(edlog))
	for e := range edlog {
		es = append(es, e)
	}
	sort.Slice(es, func(i, j int) bool { return es[i] < es[j] })
	ins = NewInserter(db, "edlog", 2)
	batch = []any{}
	for _, e := range es {
		batch = append(batch, e, edlog[e])
		if len(batch) >= 100000 {
			ins.Add(batch)
			batch = []any{}
		}
	}
	ins.Add(batch)
	if _, err := ins.Close(); err != nil {
		return nil, err
	}
	stats["works with popularity"] = int64(len(pop))
	stats["editions logged"] = int64(len(edlog))
	return stats, nil
}

// StageCovers loads covers_metadata (id, width, height) into cov.db.
func StageCovers(path, dir string) (int64, error) {
	db, err := OpenWrite(dir + "/cov.db")
	if err != nil {
		return 0, err
	}
	defer db.Close()
	if _, err := db.Exec(`create table cov(id integer, w integer, h integer)`); err != nil {
		return 0, err
	}
	ins := NewInserter(db, "cov", 3)
	_, err = Lines(path, 4, func(_ int, lines [][]byte) {
		rows := make([]any, 0, len(lines)*3)
		for _, l := range lines {
			f := bytes.Split(l, []byte("\t"))
			if len(f) < 3 {
				continue
			}
			id, e1 := strconv.ParseInt(string(f[0]), 10, 64)
			w, e2 := strconv.Atoi(string(f[1]))
			h, e3 := strconv.Atoi(string(f[2]))
			if e1 != nil || e2 != nil || e3 != nil {
				continue
			}
			rows = append(rows, id, w, h)
		}
		ins.Add(rows)
	})
	n, e2 := ins.Close()
	if err == nil {
		err = e2
	}
	return n, err
}

type wdEntity struct {
	ID         string                       `json:"id"`
	Labels     map[string]json.RawMessage   `json:"labels"`
	Aliases    map[string][]json.RawMessage `json:"aliases"`
	Statements map[string][]struct {
		Rank  string `json:"rank"`
		Value struct {
			Content json.RawMessage `json:"content"`
		} `json:"value"`
	} `json:"statements"`
	Sitelinks map[string]json.RawMessage `json:"sitelinks"`
}

// StageWikidata loads ol_dump_wikidata (one Wikidata entity per line, CSV-quoted JSON) into
// wd.db: wd(author, qid, sitelinks, awards, names) for entities with an Open Library author id
// (P648 ending in A). names: English and French labels and aliases first, then the others,
// distinct, at most 30, joined with U+001F.
func StageWikidata(path, dir string, keys *Keys) (map[string]int64, error) {
	db, err := OpenWrite(dir + "/wd.db")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if _, err := db.Exec(`create table wd(author integer, qid text, sitelinks int, awards int, names text,
		en text, fr text, mul text, occ text, born int, born_prec int, died int, died_prec int)`); err != nil {
		return nil, err
	}
	ins := NewInserter(db, "wd", 13)
	var mu sync.Mutex
	stats := map[string]int64{}
	_, err = Lines(path, 0, func(_ int, lines [][]byte) {
		var rows []any
		var bad, links int64
		for _, l := range lines {
			i := bytes.IndexByte(l, '\t')
			if i < 0 {
				bad++
				continue
			}
			js := l[i+1:]
			if j := bytes.LastIndexByte(js, '\t'); j > 0 && js[0] == '"' {
				js = js[:j] // qid, JSON, last-modified
			}
			if len(js) >= 2 && js[0] == '"' && js[len(js)-1] == '"' {
				js = bytes.ReplaceAll(js[1:len(js)-1], []byte(`""`), []byte(`"`))
			}
			var e wdEntity
			if json.Unmarshal(js, &e) != nil {
				bad++
				continue
			}
			var ols []uint32
			for _, s := range e.Statements["P648"] {
				v := Str(s.Value.Content)
				if strings.HasSuffix(v, "A") && strings.HasPrefix(v, "OL") {
					if a := keys.Resolve('A', KeyNum("/authors/"+v)); a != 0 {
						ols = append(ols, a)
					}
				}
			}
			if len(ols) == 0 {
				continue
			}
			var names []string
			seen := map[string]bool{}
			add := func(s string) {
				s = strings.TrimSpace(s)
				if s != "" && !seen[s] && len(names) < 30 {
					seen[s] = true
					names = append(names, s)
				}
			}
			label := func(raw json.RawMessage) string {
				// REST format: "en": "Tim Winton"; older format: {"language":..,"value":..}
				return Str(raw)
			}
			for _, lang := range []string{"en", "fr"} {
				add(label(e.Labels[lang]))
				for _, a := range e.Aliases[lang] {
					add(label(a))
				}
			}
			langs := make([]string, 0, len(e.Labels))
			for k := range e.Labels {
				langs = append(langs, k)
			}
			sort.Strings(langs)
			for _, k := range langs {
				add(label(e.Labels[k]))
			}
			langs = langs[:0]
			for k := range e.Aliases {
				langs = append(langs, k)
			}
			sort.Strings(langs)
			for _, k := range langs {
				for _, a := range e.Aliases[k] {
					add(label(a))
				}
			}
			var occ []string
			for _, st := range e.Statements["P106"] {
				if v := Str(st.Value.Content); v != "" {
					occ = append(occ, v)
				}
			}
			// birth / death: the most precise non-deprecated statement (research/display/years-ids/scripts/wd_dates.py)
			lifeYear := func(p string) (any, any) {
				best, bp, ok := 0, -1, false
				for _, st := range e.Statements[p] {
					if st.Rank == "deprecated" {
						continue
					}
					var c struct {
						Time      string `json:"time"`
						Precision *int   `json:"precision"`
					}
					if json.Unmarshal(st.Value.Content, &c) != nil || len(c.Time) < 3 {
						continue
					}
					sign := 1
					t := c.Time
					if t[0] == '-' {
						sign = -1
					}
					if t[0] == '-' || t[0] == '+' {
						t = t[1:]
					}
					j := strings.IndexByte(t, '-')
					if j <= 0 {
						continue
					}
					y, err := strconv.Atoi(t[:j])
					if err != nil {
						continue
					}
					pr := 9
					if c.Precision != nil {
						pr = *c.Precision
					}
					if !ok || pr > bp {
						best, bp, ok = sign*y, pr, true
					}
				}
				if !ok {
					return nil, nil
				}
				return best, bp
			}
			b, bp := lifeYear("P569")
			dd, dp := lifeYear("P570")
			for _, a := range ols {
				rows = append(rows, a, e.ID, len(e.Sitelinks), len(e.Statements["P166"]), JoinSubjects(names),
					nullStr(label(e.Labels["en"])), nullStr(label(e.Labels["fr"])), nullStr(label(e.Labels["mul"])),
					nullStr(strings.Join(occ, " ")), b, bp, dd, dp)
				links++
			}
		}
		ins.Add(rows)
		mu.Lock()
		stats["bad"] += bad
		stats["author links"] += links
		mu.Unlock()
	})
	_, e2 := ins.Close()
	if err == nil {
		err = e2
	}
	return stats, err
}

var _ = sql.ErrNoRows
