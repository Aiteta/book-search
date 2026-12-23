package build

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/stage"
)

// edRec is one staged edition of a candidate work.
type edRec struct {
	id, author              uint32
	lang, fmt               uint8
	src, tr                 bool // source_records has marc:/ia:; a translation (translated_from not English, or translation_of)
	pages, year             uint16
	logs                    int32
	cover                   int64
	title, prefix, sub, pub string
	bs, contrib, fmtRaw     string   // by_statement (<= 300 bytes), contributors ("role\x1ename\x1f..."), raw physical_format
	authors                 []uint32 // every edition author (the first is author)
	isbns                   []int64
	subj                    []string
	mk                      string // MainKey(title), filled lazily by edMK
	// fix round 2 (edx.db): scan = source records are scans or trade feeds only (no "marc:");
	// series = the edition's first series string; trof = translation_of
	scan         bool
	series, trof string
}

// edoRec is one edition in another language (year rule only).
type edoRec struct {
	year  uint16
	flags uint8
	mk    string
}

// wRec is one candidate work (rank order).
type wRec struct {
	work                      uint32
	score                     float64
	title, sub                string
	wyear                     int
	cover                     int64
	authors                   []uint32
	subjects                  []string
	logs, done, loans, copies int
	eds                       []*edRec
	edo                       []edoRec
	mk                        string // MainKey(title), set in M1
}

func mainKeyCached(w *wRec) string { return w.mk }

type authorRec struct {
	name     string
	born     int // OL birth year (ParseLifeYear); valid when hasBorn
	died     int
	hasBorn  bool
	hasDied  bool
	personal string
	altOL    []string
	wdNames  []string
	sitelink int
	// Wikidata (highest-sitelinks entity)
	hasWD                  bool
	wdEn, wdFr, wdMul, occ string
	wdBorn, wdBornPrec     int
	wdDied, wdDiedPrec     int
	hasWDBorn, hasWDDied   bool
	// display (M2)
	disp, nameFR, nameRule string
	bySurname              map[string]int
}

// candData is everything the merge step reads from the staging files.
type candData struct {
	ws      []*wRec
	byWork  map[uint32]int32
	authors map[uint32]*authorRec
	tiny    map[int64]bool // covers too small to show (covers_metadata)
	signs   *dropSigns     // round 5: the signs of the textbook rule (nil = rule off)
	hand    handLists      // round 5: rows of work_overrides.tsv that the drop rules read (repairs.go)
}

func openRO(c *Config, name string) (*sql.DB, error) { return stage.OpenRO(c.path(name)) }

func loadCandidates(c *Config) (*candData, map[string]any, error) {
	stats := map[string]any{}
	t := time.Now()
	feat, err := openRO(c, "feat.db")
	if err != nil {
		return nil, nil, err
	}
	defer feat.Close()
	d := &candData{byWork: map[uint32]int32{}, authors: map[uint32]*authorRec{}, tiny: map[int64]bool{}}
	rows, err := feat.Query(`select r.work, r.s4, f.logs, f.done, f.loans, f.copies from rnk r join feat f on f.work = r.work
		where r.rank <= ? order by r.rank`, c.CandN)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		w := &wRec{}
		rows.Scan(&w.work, &w.score, &w.logs, &w.done, &w.loans, &w.copies)
		d.byWork[w.work] = int32(len(d.ws))
		d.ws = append(d.ws, w)
	}
	rows.Close()
	c.Logf("  ranked candidates %d (%s)", len(d.ws), time.Since(t).Round(time.Second))

	var wg sync.WaitGroup
	errs := make([]error, 3)
	edByID := map[uint32]*edRec{}
	var edMu sync.Mutex
	wg.Add(3)
	go func() { // works
		defer wg.Done()
		db, err := openRO(c, "wk.db")
		if err != nil {
			errs[0] = err
			return
		}
		defer db.Close()
		rows, err := db.Query(`select id, title, coalesce(subtitle,''), coalesce(cover,0), coalesce(year,0), coalesce(authors,''), coalesce(subjects,'') from wk`)
		if err != nil {
			errs[0] = err
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id uint32
			var title, sub, au, subj string
			var cover int64
			var y int
			rows.Scan(&id, &title, &sub, &cover, &y, &au, &subj)
			i, ok := d.byWork[id]
			if !ok {
				continue
			}
			w := d.ws[i]
			w.title, w.sub, w.cover, w.wyear = title, sub, cover, y
			for _, a := range strings.Fields(au) {
				x, _ := strconv.ParseUint(a, 10, 32)
				w.authors = append(w.authors, uint32(x))
			}
			w.subjects = stage.SplitSubjects(subj)
		}
		errs[0] = rows.Err()
	}()
	go func() { // editions
		defer wg.Done()
		db, err := openRO(c, "ed.db")
		if err != nil {
			errs[1] = err
			return
		}
		defer db.Close()
		rows, err := db.Query(`select id, work, lang, coalesce(title,''), coalesce(prefix,''), coalesce(subtitle,''), coalesce(pages,0), fmt,
			coalesce(year,0), coalesce(cover,0), coalesce(publisher,''), coalesce(author,0), coalesce(isbns,''),
			coalesce(src,0), coalesce(bs,''), coalesce(contrib,''), coalesce(authors,''), coalesce(tr,0), coalesce(fmtraw,'') from ed`)
		if err != nil {
			errs[1] = err
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id, work, author uint32
			var lang, fm uint8
			var pages, year int
			var cover int64
			var title, prefix, sub, pub, isbns, bs, contrib, eauth, fmtRaw string
			var src, tr int
			rows.Scan(&id, &work, &lang, &title, &prefix, &sub, &pages, &fm, &year, &cover, &pub, &author, &isbns,
				&src, &bs, &contrib, &eauth, &tr, &fmtRaw)
			i, ok := d.byWork[work]
			if !ok {
				continue
			}
			e := &edRec{id: id, author: author, lang: lang, fmt: fm, pages: uint16(pages), year: uint16(year), cover: cover,
				title: title, prefix: prefix, sub: sub, pub: pub, src: src == 1, tr: tr == 1, bs: bs, contrib: contrib, fmtRaw: fmtRaw}
			for _, a := range strings.Fields(eauth) {
				x, _ := strconv.ParseUint(a, 10, 32)
				if x != 0 {
					e.authors = append(e.authors, uint32(x))
				}
			}
			for _, s := range strings.Fields(isbns) {
				n, _ := strconv.ParseInt(s, 10, 64)
				e.isbns = append(e.isbns, n)
			}
			d.ws[i].eds = append(d.ws[i].eds, e)
			edMu.Lock()
			edByID[id] = e
			edMu.Unlock()
		}
		errs[1] = rows.Err()
	}()
	go func() { // tiny covers
		defer wg.Done()
		db, err := openRO(c, "cov.db")
		if err != nil {
			errs[2] = err
			return
		}
		defer db.Close()
		rows, err := db.Query(`select id from cov where w < 60 or h < 60`)
		if err != nil {
			errs[2] = err
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			rows.Scan(&id)
			d.tiny[id] = true
		}
	}()
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			return nil, nil, e
		}
	}
	stats["candidate editions"] = len(edByID)
	c.Logf("  works and %d editions read (%s)", len(edByID), time.Since(t).Round(time.Second))

	// edition subjects, reading-log counts, editions in other languages
	var edoN int
	errs = append(errs, nil)
	wg.Add(3)
	go func() {
		defer wg.Done()
		db, err := openRO(c, "edo.db")
		if err != nil {
			errs[3] = err
			return
		}
		defer db.Close()
		rows, err := db.Query(`select work, year, flags, coalesce(mk,'') from edo`)
		if err != nil {
			errs[3] = err
			return
		}
		defer rows.Close()
		for rows.Next() {
			var work uint32
			var y, fl int
			var mk string
			rows.Scan(&work, &y, &fl, &mk)
			if i, ok := d.byWork[work]; ok {
				w := d.ws[i]
				w.edo = append(w.edo, edoRec{uint16(y), uint8(fl), mk})
				edoN++
			}
		}
		errs[3] = rows.Err()
	}()
	go func() {
		defer wg.Done()
		db, err := openRO(c, "ed_subj.db")
		if err != nil {
			errs[0] = err
			return
		}
		defer db.Close()
		rows, err := db.Query(`select ed, subj from ed_subj`)
		if err != nil {
			errs[0] = err
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id uint32
			var s string
			rows.Scan(&id, &s)
			if e := edByID[id]; e != nil {
				e.subj = stage.SplitSubjects(s)
			}
		}
	}()
	go func() {
		defer wg.Done()
		db, err := openRO(c, "pop.db")
		if err != nil {
			errs[1] = err
			return
		}
		defer db.Close()
		rows, err := db.Query(`select ed, n from edlog`)
		if err != nil {
			errs[1] = err
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id uint32
			var n int32
			rows.Scan(&id, &n)
			if e := edByID[id]; e != nil {
				e.logs = n
			}
		}
	}()
	wg.Wait()
	for _, e := range []error{errs[0], errs[1], errs[3]} {
		if e != nil {
			return nil, nil, e
		}
	}
	stats["candidate editions in other languages"] = edoN
	// fix round 2: edition extras (source kind, series, translation_of), when staged
	if fileExistsBuild(c.path("edx.db")) {
		db, err := openRO(c, "edx.db")
		if err != nil {
			return nil, nil, err
		}
		rows, err := db.Query(`select id, src, coalesce(series,''), coalesce(trof,'') from edx`)
		if err != nil {
			db.Close()
			return nil, nil, err
		}
		n, scan := 0, 0
		for rows.Next() {
			var id uint32
			var src int
			var ser, to string
			rows.Scan(&id, &src, &ser, &to)
			if e := edByID[id]; e != nil {
				n++
				e.scan = src != 0 && src&stage.EdxMarc == 0
				if e.scan {
					scan++
				}
				e.series, e.trof = ser, to
			}
		}
		err = rows.Err()
		rows.Close()
		db.Close()
		if err != nil {
			return nil, nil, err
		}
		stats["candidate editions with extras (edx)"] = n
		stats["candidate editions sourced from scans or trade feeds only"] = scan
	} else {
		c.Logf("  edx.db not staged: the year rule treats every sourced record as a catalogue record")
	}
	// authors of works and editions
	need := map[uint32]bool{}
	for _, w := range d.ws {
		for _, a := range w.authors {
			need[a] = true
		}
		for _, e := range w.eds {
			if e.author != 0 {
				need[e.author] = true
			}
			for _, a := range e.authors {
				need[a] = true
			}
		}
	}
	au, err := openRO(c, "au.db")
	if err != nil {
		return nil, nil, err
	}
	defer au.Close()
	rows, err = au.Query(`select id, coalesce(name,''), born, died, coalesce(personal,''), coalesce(alt,'') from au`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id uint32
		var name, personal, alt string
		var born, died sql.NullInt64
		rows.Scan(&id, &name, &born, &died, &personal, &alt)
		if need[id] {
			d.authors[id] = &authorRec{name: name, born: int(born.Int64), hasBorn: born.Valid, died: int(died.Int64), hasDied: died.Valid,
				personal: personal, altOL: stage.SplitSubjects(alt)}
		}
	}
	rows.Close()
	wd, err := openRO(c, "wd.db")
	if err != nil {
		return nil, nil, err
	}
	defer wd.Close()
	rows, err = wd.Query(`select author, sitelinks, coalesce(names,''), coalesce(en,''), coalesce(fr,''), coalesce(mul,''), coalesce(occ,''),
		born, coalesce(born_prec,0), died, coalesce(died_prec,0) from wd order by sitelinks desc, qid`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id uint32
		var sl, bp, dp int
		var names, en, fr, mul, occ string
		var b, dd sql.NullInt64
		rows.Scan(&id, &sl, &names, &en, &fr, &mul, &occ, &b, &bp, &dd, &dp)
		if a := d.authors[id]; a != nil && !a.hasWD {
			a.hasWD = true
			a.sitelink = sl
			a.wdNames = stage.SplitSubjects(names)
			a.wdEn, a.wdFr, a.wdMul, a.occ = en, fr, mul, occ
			a.wdBorn, a.wdBornPrec, a.hasWDBorn = int(b.Int64), bp, b.Valid
			a.wdDied, a.wdDiedPrec, a.hasWDDied = int(dd.Int64), dp, dd.Valid
		}
	}
	rows.Close()
	stats["authors"] = len(d.authors)
	stats["tiny covers"] = len(d.tiny)
	c.Logf("  subjects, logs, %d authors read (%s)", len(d.authors), time.Since(t).Round(time.Second))
	return d, stats, nil
}

var _ = fmt.Sprintf

// edMK is the cached MainKey of an edition title.
func edMK(e *edRec) string {
	if e.mk == "" && e.title != "" {
		e.mk = dedupe.MainKey(e.title)
		if e.mk == "" {
			e.mk = "\x00"
		}
	}
	if e.mk == "\x00" {
		return ""
	}
	return e.mk
}

func fileExistsBuild(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
