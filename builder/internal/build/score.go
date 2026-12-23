package build

import (
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Aiteta/book-search/builder/internal/stage"
)

// Index builds the indexes the later steps join on, one goroutine per staging file.
func Index(c *Config) (any, error) {
	jobs := map[string][]string{
		"ed.db":      {"create index if not exists ed_work on ed(work)"},
		"ed_isbn.db": {"create index if not exists ed_isbn_isbn on ed_isbn(isbn)"},
		"ed_subj.db": {"create index if not exists ed_subj_ed on ed_subj(ed)"},
		"wk.db":      {"create index if not exists wk_id on wk(id)"},
		"au.db":      {"create index if not exists au_id on au(id)"},
		"wd.db":      {"create index if not exists wd_author on wd(author)"},
		"cov.db":     {"create index if not exists cov_id on cov(id)"},
		"edo.db":     {"create index if not exists edo_work on edo(work)"},
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	out := map[string]string{}
	var firstErr error
	for f, qs := range jobs {
		wg.Add(1)
		go func(f string, qs []string) {
			defer wg.Done()
			t := time.Now()
			db, err := stage.OpenWrite(c.path(f))
			if err == nil {
				for _, q := range qs {
					if _, err = db.Exec(q); err != nil {
						break
					}
				}
				db.Close()
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil && firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", f, err)
			}
			out[f] = time.Since(t).Round(time.Second).String()
		}(f, qs)
	}
	wg.Wait()
	return out, firstErr
}

// Score parameters (score v4 = v3 with Paris loans/copies replacing part of the French boost,
// and author fame as a small tie-breaker).
const (
	frBoostV4 = 8.0 // French-only works with an ISBN and a cover, a reader or a Paris signal (v3: 15)
	parisLoan = 6.0 // × log10(1 + Paris loans 2024+2025)
	parisCopy = 3.0 // × log10(1 + Paris copies)
	fameW     = 3.0 // × log10(1 + max author sitelinks)
	recentW   = 20.0
)

// ScoreV4 computes the score from features.
type Feat struct {
	Eng, Fre, Nolang, ISBNEds int
	Cover, Reader             bool
	Logs, Done, Y             int
	Loans, Copies, Fame       int
}

// OLScore is Open Library's own search boost.
func OLScore(f *Feat) float64 {
	return 20*math.Log10(float64(3+f.Eng+f.Fre+f.Nolang)) + math.Min(50, float64(f.Done)) + 35*math.Log10(float64(4+f.Logs)/4)
}

// V3 is the round-1 score (kept for comparison).
func V3(f *Feat, dumpYear int) float64 {
	s := OLScore(f)
	isbn := f.ISBNEds > 0
	if isbn {
		s += 5
	}
	if f.Cover {
		s += 5
	}
	if f.Y >= dumpYear-3 && isbn && (f.Cover || f.Reader) {
		s += recentW
	}
	if f.Fre > 0 && f.Eng == 0 && isbn && (f.Cover || f.Reader) {
		s += 15
	}
	if f.Eng == 0 && f.Fre == 0 {
		s -= 10
	}
	return s
}

// V4 is the score used for ranking.
func V4(f *Feat, dumpYear int) float64 {
	s := OLScore(f)
	isbn := f.ISBNEds > 0
	paris := f.Loans > 0 || f.Copies >= 5
	if isbn {
		s += 5
	}
	if f.Cover {
		s += 5
	}
	if f.Y >= dumpYear-3 && isbn && (f.Cover || f.Reader || paris) {
		s += recentW
	}
	if f.Fre > 0 && f.Eng == 0 && isbn && (f.Cover || f.Reader || paris) {
		s += frBoostV4
	}
	if f.Eng == 0 && f.Fre == 0 {
		s -= 10
	}
	s += parisLoan*math.Log10(1+float64(f.Loans)) + parisCopy*math.Log10(1+float64(f.Copies))
	s += fameW * math.Log10(1+float64(f.Fame))
	return s
}

// Score aggregates editions per work, adds popularity, Paris and fame, scores every work that
// has an English, French or no-language edition, and ranks them (feat.db: feat, rank).
func Score(c *Config) (any, error) {
	stats := map[string]any{}
	db, err := stage.OpenWrite(c.path("feat.db.tmp"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	for _, s := range []string{"drop table if exists wagg", "drop table if exists feat", "drop table if exists rnk"} {
		db.Exec(s)
	}
	for _, f := range []string{"ed", "wk", "pop", "wd", "ed_isbn", "au"} {
		if _, err := db.Exec(fmt.Sprintf("attach '%s' as %s", c.path(f+".db"), f)); err != nil {
			return nil, err
		}
	}
	if _, err := db.Exec(fmt.Sprintf("attach '%s' as paris", c.Root+"/work/fr/paris.db")); err != nil {
		return nil, err
	}
	t := time.Now()
	if _, err := db.Exec(`create table wagg as select work, sum(lang&1>0) eng, sum(lang&2>0) fre, sum(lang=0) nolang,
		sum(isbns is not null) isbn_eds, sum(cover is not null) cover_eds, min(year) miny
		from ed.ed group by work`); err != nil {
		return nil, err
	}
	c.Logf("  wagg %s", time.Since(t).Round(time.Second))

	// Paris loans and copies per work, each (work, isbn) counted once.
	t = time.Now()
	type pv struct{ loans, copies int }
	paris := map[uint32]*pv{}
	rows, err := db.Query(`select distinct e.work, p.loans_2024+p.loans_2025, p.copies
		from paris.paris_isbn p join ed_isbn.ed_isbn e on e.isbn = cast(p.isbn13 as integer)`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var w uint32
		var l, cp int
		rows.Scan(&w, &l, &cp)
		p := paris[w]
		if p == nil {
			p = &pv{}
			paris[w] = p
		}
		p.loans += l
		p.copies += cp
	}
	rows.Close()
	stats["works with Paris data"] = len(paris)
	c.Logf("  paris %d works %s", len(paris), time.Since(t).Round(time.Second))

	fame := map[uint32]int{}
	rows, err = db.Query(`select author, max(sitelinks) from wd.wd group by author`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a uint32
		var s int
		rows.Scan(&a, &s)
		fame[a] = s
	}
	rows.Close()

	type pp struct{ logs, done int }
	pop := map[uint32]pp{}
	rows, err = db.Query(`select work, logs, done from pop.pop`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var w uint32
		var p pp
		rows.Scan(&w, &p.logs, &p.done)
		pop[w] = p
	}
	rows.Close()

	t = time.Now()
	type sc struct {
		work   uint32
		s4, s3 float64
		f      Feat
	}
	var all []sc
	if _, err := db.Exec(`create table feat(work integer primary key, eng int, fre int, nolang int, isbn_eds int,
		cover int, y int, logs int, done int, loans int, copies int, fame int, s3 real, s4 real)`); err != nil {
		return nil, err
	}
	rows, err = db.Query(`select a.work, a.eng, a.fre, a.nolang, a.isbn_eds, a.cover_eds, coalesce(a.miny,0),
		coalesce(w.year,0), coalesce(w.cover,0), coalesce(w.authors,'')
		from wagg a join wk.wk w on w.id = a.work`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var w uint32
		var f Feat
		var coverEds, miny, wy int
		var wcover int64
		var authors string
		if err := rows.Scan(&w, &f.Eng, &f.Fre, &f.Nolang, &f.ISBNEds, &coverEds, &miny, &wy, &wcover, &authors); err != nil {
			return nil, err
		}
		f.Y = miny
		if wy > 0 && (f.Y == 0 || wy < f.Y) {
			f.Y = wy
		}
		f.Cover = coverEds > 0 || wcover > 0
		p := pop[w]
		f.Logs, f.Done = p.logs, p.done
		f.Reader = p.logs > 0 || p.done > 0
		if x := paris[w]; x != nil {
			f.Loans, f.Copies = x.loans, x.copies
		}
		for _, a := range strings.Fields(authors) {
			id, _ := strconv.ParseUint(a, 10, 32)
			if s := fame[uint32(id)]; s > f.Fame {
				f.Fame = s
			}
		}
		s3, s4 := V3(&f, c.DumpYear), V4(&f, c.DumpYear)
		all = append(all, sc{w, s4, s3, f})
	}
	rows.Close()
	ins := stage.NewInserter(db, "feat", 14)
	var batch []any
	for _, x := range all {
		f := &x.f
		batch = append(batch, x.work, f.Eng, f.Fre, f.Nolang, f.ISBNEds, f.Cover, f.Y, f.Logs, f.Done, f.Loans, f.Copies, f.Fame, x.s3, x.s4)
		if len(batch) >= 14*20000 {
			ins.Add(batch)
			batch = nil
		}
	}
	ins.Add(batch)
	if _, err := ins.Close(); err != nil {
		return nil, err
	}
	c.Logf("  feat %d works %s", len(all), time.Since(t).Round(time.Second))
	stats["candidate works (English, French or no-language edition)"] = len(all)
	sort.Slice(all, func(i, j int) bool {
		if all[i].s4 != all[j].s4 {
			return all[i].s4 > all[j].s4
		}
		return all[i].work < all[j].work
	})
	if _, err := db.Exec(`create table rnk(rank integer primary key, work integer, s4 real)`); err != nil {
		return nil, err
	}
	ins = stage.NewInserter(db, "rnk", 3)
	batch = nil
	for i, x := range all {
		batch = append(batch, i+1, x.work, x.s4)
		if len(batch) >= 3*50000 {
			ins.Add(batch)
			batch = nil
		}
	}
	ins.Add(batch)
	if _, err := ins.Close(); err != nil {
		return nil, err
	}
	db.Exec("create index rnk_work on rnk(work)")
	db.Exec("drop table wagg")
	for _, f := range []string{"ed", "wk", "pop", "wd", "ed_isbn", "au", "paris"} {
		db.Exec("detach " + f)
	}
	db.Close()
	if err := renameDB(c.path("feat.db.tmp"), c.path("feat.db")); err != nil {
		return nil, err
	}
	return stats, nil
}

var _ = sql.ErrNoRows
