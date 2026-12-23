package stage

// Round 5: the signs of the textbook rule (rule textbook_two), staged from the editions dump into
// signs.db by their own pass, so the layout of the other staged files stays as it was.
//
//	edn(id, n)    edition number (OL{id}M) and the number of its printed edition statement
//	              ("edition_name": "5th ed.", "2e édition"); editions without one are not written
//	comp(k, n)    a book title (groups.BookKey) and how many works are a solutions manual, study guide,
//	              test bank, lab manual or workbook for that title
//
// It reads four fields of each edition: edition_name, title, subtitle, works. It runs as the stager
// "signs" of the stage step, and alone as cmd/textsigns (for a scratch folder staged before round 5).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sync"

	"github.com/Aiteta/book-search/builder/internal/rules/groups"
)

// SignsFile is the name of the staged file.
const SignsFile = "signs.db"

// signHints: a cheap test on the raw line, before it is parsed.
var signHints = func() (out [][]byte) {
	for _, w := range []string{"anual", "ANUAL", "olutions", "OLUTIONS", "tudy ", "TUDY ", "est bank", "est Bank", "EST BANK", "est item", "est Item",
		"orkbook", "ORKBOOK", "ram101", "RAM101", "ighlights", "nstructor", "NSTRUCTOR"} {
		out = append(out, []byte(w))
	}
	return out
}()

func signHint(l []byte) bool {
	for _, w := range signHints {
		if bytes.Contains(l, w) {
			return true
		}
	}
	return false
}

// compHint: a title worth reading for the book it accompanies.
var compHint = regexp.MustCompile(`(?i)manual|solutions|study guide|test bank|test item|workbook|cram101|highlights|instructor`)

type signsJSON struct {
	E json.RawMessage `json:"edition_name"`
	T json.RawMessage `json:"title"`
	S json.RawMessage `json:"subtitle"`
	W []struct {
		K string `json:"key"`
	} `json:"works"`
}

// signsOf reads one edition record: its edition number (0 = none), and the titles it is a companion
// to with its work (0 = no work).
func signsOf(js []byte) (n int, work uint32, keys []string, ok bool) {
	var j signsJSON
	if json.Unmarshal(js, &j) != nil {
		return 0, 0, nil, false
	}
	str := func(r json.RawMessage) (x string) { json.Unmarshal(r, &x); return }
	n = groups.EditionNumber(str(j.E))
	if t, sub := str(j.T), str(j.S); len(j.W) > 0 && compHint.MatchString(t+" "+sub) {
		if work = KeyNum(j.W[0].K); work > 0 {
			keys = groups.CompanionOf(t, sub)
		}
	}
	return n, work, keys, true
}

// StageSigns writes <out> (signs.db) from the editions dump at path.
func StageSigns(path, out string) (map[string]int64, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("the editions dump is the input of the textbook signs: %w", err)
	}
	tmp := out + ".tmp"
	os.Remove(tmp)
	db, err := OpenWrite(tmp)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if _, err := db.Exec(`create table edn(id integer primary key, n integer);
		create table comp(k text primary key, n integer) without rowid`); err != nil {
		return nil, err
	}
	ins := NewInserter(db, "edn", 2)
	var mu sync.Mutex
	comp := map[string]map[uint32]bool{}
	var numbered int64
	read, err := Lines(path, 0, func(_ int, lines [][]byte) {
		var rows []any
		type c struct {
			k string
			w uint32
		}
		var cs []c
		for _, l := range lines {
			if !bytes.Contains(l, []byte(`"edition_name"`)) && !signHint(l) {
				continue
			}
			_, key, js, ok := Fields(l)
			if !ok {
				continue
			}
			n, work, keys, ok := signsOf(js)
			if !ok {
				continue
			}
			if id := KeyNum(string(key)); id > 0 && n > 0 {
				rows = append(rows, id, n)
			}
			for _, k := range keys {
				cs = append(cs, c{k, work})
			}
		}
		ins.Add(rows)
		mu.Lock()
		numbered += int64(len(rows) / 2)
		for _, x := range cs {
			if comp[x.k] == nil {
				comp[x.k] = map[uint32]bool{}
			}
			comp[x.k][x.w] = true
		}
		mu.Unlock()
	})
	if _, e := ins.Close(); e != nil && err == nil {
		err = e
	}
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	st, err := tx.Prepare(`insert into comp values(?,?)`)
	if err != nil {
		return nil, err
	}
	for k, w := range comp {
		if _, err := st.Exec(k, len(w)); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if numbered == 0 || len(comp) == 0 {
		return nil, fmt.Errorf("no signs found in %s: is it the editions dump?", path)
	}
	if err := db.Close(); err != nil {
		return nil, err
	}
	return map[string]int64{"read": read, "numbered editions": numbered, "companion titles": int64(len(comp))}, os.Rename(tmp, out)
}
