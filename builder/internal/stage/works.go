package stage

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Aiteta/book-search/builder/internal/clean"
	"github.com/Aiteta/book-search/builder/internal/rules/firstyear"
)

type wkJSON struct {
	Key      string          `json:"key"`
	Title    json.RawMessage `json:"title"`
	Subtitle json.RawMessage `json:"subtitle"`
	Authors  json.RawMessage `json:"authors"`
	Covers   json.RawMessage `json:"covers"`
	Subjects json.RawMessage `json:"subjects"`
	FirstPub json.RawMessage `json:"first_publish_date"`
}

// workAuthors reads [{"author": {"key": ...}}] or [{"author": "/authors/..."}].
func workAuthors(raw json.RawMessage) []string {
	var items []map[string]json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		a := bytes.TrimSpace(it["author"])
		if len(a) == 0 {
			continue
		}
		if a[0] == '{' {
			var r Ref
			if json.Unmarshal(a, &r) == nil && r.Key != "" {
				out = append(out, r.Key)
			}
		} else if s := Str(a); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// StageWorks writes wk(id, title, subtitle, cover, year, authors, subjects): authors are the
// resolved author ids, space-separated, in order, without duplicates.
func StageWorks(path, dir string, keys *Keys, maxYear int) (map[string]int64, error) {
	db, err := OpenWrite(dir + "/wk.db")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if _, err := db.Exec(`create table wk(id integer, title text, subtitle text, cover integer, year integer, authors text, subjects text)`); err != nil {
		return nil, err
	}
	ins := NewInserter(db, "wk", 7)
	var bad, del, kept int64
	n, err := Lines(path, 0, func(_ int, lines [][]byte) {
		var rows []any
		var b, d, k int64
		for _, l := range lines {
			_, _, js, ok := Fields(l)
			if !ok {
				b++
				continue
			}
			var w wkJSON
			if json.Unmarshal(js, &w) != nil {
				b++
				continue
			}
			id := KeyNum(w.Key)
			if id == 0 {
				b++
				continue
			}
			if keys.Deleted('W', id) {
				d++
				continue
			}
			k++
			var cover int64
			for _, c := range Ints(w.Covers) {
				if c > 0 {
					cover = c
					break
				}
			}
			var as []string
			seen := map[uint32]bool{}
			for _, a := range workAuthors(w.Authors) {
				if x := keys.Resolve('A', KeyNum(a)); x != 0 && !seen[x] {
					seen[x] = true
					as = append(as, strconv.FormatUint(uint64(x), 10))
				}
			}
			rows = append(rows, id, Str(w.Title), nullStr(Str(w.Subtitle)), nullInt64(cover),
				nullInt(clean.Year(Str(w.FirstPub), maxYear)), nullStr(strings.Join(as, " ")),
				nullStr(JoinSubjects(Strs(w.Subjects))))
		}
		ins.Add(rows)
		atomic.AddInt64(&bad, b)
		atomic.AddInt64(&del, d)
		atomic.AddInt64(&kept, k)
	})
	_, e2 := ins.Close()
	if err == nil {
		err = e2
	}
	return map[string]int64{"read": n, "bad": bad, "deleted": del, "kept": kept}, err
}

type auJSON struct {
	Key            string          `json:"key"`
	Name           json.RawMessage `json:"name"`
	BirthDate      json.RawMessage `json:"birth_date"`
	DeathDate      json.RawMessage `json:"death_date"`
	PersonalName   json.RawMessage `json:"personal_name"`
	AlternateNames json.RawMessage `json:"alternate_names"`
}

// StageAuthors writes au(id, name, born, died, personal, alt): born/died are the years read by
// firstyear.ParseLifeYear (BCE negative, NULL = unknown); alt holds the alternate names (U+001F).
func StageAuthors(path, dir string, keys *Keys) (map[string]int64, error) {
	db, err := OpenWrite(dir + "/au.db")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if _, err := db.Exec(`create table au(id integer, name text, born integer, died integer, personal text, alt text)`); err != nil {
		return nil, err
	}
	ins := NewInserter(db, "au", 6)
	var bad, del, kept int64
	n, err := Lines(path, 0, func(_ int, lines [][]byte) {
		var rows []any
		var b, d, k int64
		for _, l := range lines {
			_, _, js, ok := Fields(l)
			if !ok {
				b++
				continue
			}
			var a auJSON
			if json.Unmarshal(js, &a) != nil {
				b++
				continue
			}
			id := KeyNum(a.Key)
			if id == 0 {
				b++
				continue
			}
			if keys.Deleted('A', id) {
				d++
				continue
			}
			k++
			var born, died any
			if y, ok := firstyear.ParseLifeYear(Str(a.BirthDate)); ok {
				born = y
			}
			if y, ok := firstyear.ParseLifeYear(Str(a.DeathDate)); ok {
				died = y
			}
			var alts []string
			for _, x := range Strs(a.AlternateNames) {
				if len(alts) < 20 {
					alts = append(alts, x)
				}
			}
			rows = append(rows, id, nullStr(Str(a.Name)), born, died, nullStr(Str(a.PersonalName)), nullStr(JoinSubjects(alts)))
		}
		ins.Add(rows)
		atomic.AddInt64(&bad, b)
		atomic.AddInt64(&del, d)
		atomic.AddInt64(&kept, k)
	})
	_, e2 := ins.Close()
	if err == nil {
		err = e2
	}
	return map[string]int64{"read": n, "bad": bad, "deleted": del, "kept": kept}, err
}

// birthYear: the first 3-4 digit number in a birth date ("26 February 1802", "1802", "c. 1340").
func birthYear(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			continue
		}
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j-i == 4 || j-i == 3 {
			y, _ := strconv.Atoi(s[i:j])
			if y > 0 && y < 2030 {
				return y
			}
		}
		i = j
	}
	return 0
}

var _ = sync.Mutex{}
