package build

import (
	"database/sql"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/genre"
	"github.com/Aiteta/book-search/builder/internal/stage"
)

// writeMaster writes every final work, in rank order, with its children, to master.db, plus the
// master-only tables dropped (spec §6) and mmeta (counters copied into each tier's meta).
func writeMaster(c *Config, d *candData, all, dropped []*gRec, M *genre.Model, stats map[string]any) (map[string]any, error) {
	p := c.path("master.db")
	os.Remove(p)
	db, err := stage.OpenWrite(p)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	for _, s := range []string{
		`create table mw(id integer primary key, ol int, ark text, title text, subtitle text, year int, year_kind int, cover int, pages int,
			pages_n int, langs int, form text, audience text, fiction int, edition_count int, best_isbn int, isbn_n int,
			authors text, score real, bnf_only int, paris int, genre_src int, fts_title text, fts_authors text,
			title_en text, title_fr text, grp int, ctitle text, csub text, switched int)`,
		`create table mi(isbn int, work int, ed int, pages int, cover int, lang int, year int, logs int, erank int, part text)`,
		`create table malt(work int, title text, lang int)`,
		`create table mauth(id integer primary key, ol int, name text, name_fr text, olname text)`,
		`create table mauth_alt(author int, name text)`,
		`create table mwa(work int, author int, pos int)`,
		`create table mg(work int, genre int, score int)`,
		`create table mt(work int, theme int)`,
		`create table mmem(ol int, work int, part text)`,
		`create table mgenre(id integer primary key, name text, shelf text)`,
		`create table mtheme(id integer primary key, name text)`,
		`create table dropped(key text primary key, rule text not null, stage text not null, pos integer) without rowid`,
		`create table mmeta(key text primary key, value text)`,
	} {
		if _, err := db.Exec(s); err != nil {
			return nil, err
		}
	}
	genreID := map[string]int{}
	ins := stage.NewInserter(db, "mgenre", 3)
	for i, g := range M.Genres {
		genreID[g] = i + 1
		ins.Add([]any{i + 1, g, M.Shelf[g]})
	}
	if _, err := ins.Close(); err != nil {
		return nil, err
	}
	themeID := map[string]int{}
	ins = stage.NewInserter(db, "mtheme", 2)
	for i, t := range M.Themes() {
		themeID[t] = i + 1
		ins.Add([]any{i + 1, t})
	}
	if _, err := ins.Close(); err != nil {
		return nil, err
	}

	type aRow struct {
		id   int
		ol   uint32
		name string
	}
	authorID := map[string]int{}
	var aRows []aRow
	getA := func(key string, ol uint32, name string) int {
		if id, ok := authorID[key]; ok {
			return id
		}
		id := len(aRows) + 1
		authorID[key] = id
		aRows = append(aRows, aRow{id, ol, nfc(name)})
		return id
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	prep := func(t string, n int) *sql.Stmt {
		q := "insert into " + t + " values (?" + strings.Repeat(",?", n-1) + ")"
		st, e := tx.Prepare(q)
		if e != nil && err == nil {
			err = e
		}
		return st
	}
	stW, stI, stA, stWA, stG, stT, stM, stD := prep("mw", 30), prep("mi", 10), prep("malt", 3), prep("mwa", 3), prep("mg", 3), prep("mt", 2), prep("mmem", 3), prep("dropped", 4)
	if err != nil {
		return nil, err
	}
	exec := func(st *sql.Stmt, args ...any) {
		if _, e := st.Exec(args...); e != nil && err == nil {
			err = e
		}
	}
	out := map[string]any{}
	nISBN, nAlt, nAlias := 0, 0, 0
	kidsN, yk := 0, map[int]int{}
	shipped := map[uint32]bool{}
	for _, g := range all {
		if !g.bnfOnly {
			shipped[g.ol] = true
		}
	}
	for i, g := range all {
		id := i + 1
		finishISBNs(g)
		// composed (NFC) text for display and search
		g.dTitle, g.dSub, g.titleEN, g.titleFR, g.title, g.sub = nfc(g.dTitle), nfc(g.dSub), nfc(g.titleEN), nfc(g.titleFR), nfc(g.title), nfc(g.sub)
		for j := range g.alts {
			g.alts[j].Title = nfc(g.alts[j].Title)
		}
		var names []string
		var aids []int
		if g.bnfOnly {
			if g.bnfAuthor != "" {
				aids = append(aids, getA("bnf:"+g.bnfAuthor, 0, g.bnfAuthor))
				names = append(names, nfc(g.bnfAuthor))
			}
		} else {
			for j, a := range g.authors {
				if j >= 5 {
					break
				}
				aids = append(aids, getA("ol:"+itoa(int(a)), a, d.dispName(a)))
				names = append(names, nfc(d.dispName(a)))
			}
		}
		disp := names
		if len(disp) > 3 {
			disp = disp[:3]
		}
		// FTS authors: the work_author names and their author_alt names (dropped translators are not indexed)
		ftsA := append([]string(nil), names...)
		if !g.bnfOnly {
			for j, a := range g.authors {
				if j >= 5 {
					break
				}
				if ar := d.authors[a]; ar != nil {
					ftsA = append(ftsA, authorAlts(ar, d.dispName(a))...)
				}
			}
		}
		// FTS title: display title + subtitle + the alt titles (+ R4 series-style titles)
		ftsT := []string{g.dTitle}
		if g.dSub != "" {
			ftsT = append(ftsT, g.dSub)
		}
		for _, a := range g.alts {
			ftsT = append(ftsT, a.Title)
		}
		ftsT = append(ftsT, g.ftsExtra...)
		fic := any(nil)
		switch g.fiction {
		case "fiction":
			fic = 1
		case "nonfiction":
			fic = 0
		}
		aud := any(nil)
		if g.audience == "ya" || g.audience == "children" {
			aud = "kids"
			kidsN++
		}
		yk[g.yearKind]++
		exec(stW, id, g.ol, nullS(g.ark), g.dTitle, nullS(g.dSub), nullI(g.year), nullI(g.yearKind), nullI64(g.cover), nullI(g.pages), g.pagesN,
			g.langs, nullS(g.form), aud, fic, g.edCount, nullI64(g.bestISBN), len(g.isbns), strings.Join(disp, " & "),
			math.Round(g.score*1000)/1000, b2i(g.bnfOnly), b2i(g.paris), g.genreSrc, nfc(strings.Join(ftsT, " ")), nfc(strings.Join(ftsA, " ")),
			nullS(g.titleEN), nullS(g.titleFR), nullI(g.grp), g.title, nullS(g.sub), b2i(g.switched))
		if !g.bnfOnly {
			seen := map[uint32]bool{}
			for _, m := range g.members {
				ol := d.ws[m].work
				seen[ol] = true
				exec(stM, ol, id, nullS(g.partLbl[m]))
				if ol != g.ol {
					nAlias++
				}
			}
			for _, ol := range g.aliasKeys {
				if !seen[ol] && !shipped[ol] {
					seen[ol] = true
					exec(stM, ol, id, nil)
					nAlias++
				}
			}
		}
		for _, r := range g.isbns {
			exec(stI, r.isbn, id, r.ed, nullI(r.pages), nullI64(r.cover), r.lang, nullI(r.year), r.logs, r.erank, nullS(r.part))
			nISBN++
		}
		for _, a := range g.alts {
			exec(stA, id, a.Title, a.Lang)
			nAlt++
		}
		for pos, a := range aids {
			exec(stWA, id, a, pos+1)
		}
		for j, x := range g.genres {
			if gid := genreID[x]; gid > 0 {
				sc := 0
				if j < len(g.gscores) {
					sc = int(math.Round(g.gscores[j] * 10))
				}
				exec(stG, id, gid, sc)
			}
		}
		for _, x := range g.themes {
			if tid := themeID[x]; tid > 0 {
				exec(stT, id, tid)
			}
		}
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		all[i] = nil // free as we go
	}
	nDrop := 0
	dseen := map[string]bool{}
	for _, g := range dropped {
		if g.dropStage == "M10merge" || g.dropStage == "M11merge" {
			continue
		}
		var keys []string
		if g.bnfOnly {
			keys = []string{g.ark}
		} else {
			for _, m := range g.members {
				if ol := d.ws[m].work; !shipped[ol] {
					keys = append(keys, "/works/OL"+itoa(int(ol))+"W")
				}
			}
			if g.drop == "textbook" || g.drop == "study" { // it left after the merges: its other records go with it
				for _, ol := range g.aliasKeys {
					if !shipped[ol] {
						keys = append(keys, "/works/OL"+itoa(int(ol))+"W")
					}
				}
			}
		}
		for _, k := range keys {
			if k == "" || dseen[k] {
				continue
			}
			dseen[k] = true
			exec(stD, k, g.drop, strings.TrimSuffix(g.dropStage, "merge"), g.dropPos)
			nDrop++
		}
	}
	for _, st := range []*sql.Stmt{stW, stI, stA, stWA, stG, stT, stM, stD} {
		st.Close()
	}
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	var aa, ga []any
	ins = stage.NewInserter(db, "mauth", 5)
	for _, a := range aRows {
		var nf, oln any
		if a.ol != 0 {
			if ar := d.authors[a.ol]; ar != nil {
				nf, oln = nullS(ar.nameFR), ar.name
			}
		}
		if s, ok := nf.(string); ok {
			nf = nfc(s)
		}
		aa = append(aa, a.id, a.ol, a.name, nf, oln)
	}
	ins.Add(aa)
	if _, err := ins.Close(); err != nil {
		return nil, err
	}
	ins = stage.NewInserter(db, "mauth_alt", 2)
	nAltA := 0
	for _, a := range aRows {
		if a.ol == 0 {
			continue
		}
		if ar := d.authors[a.ol]; ar != nil {
			for _, n := range authorAlts(ar, a.name) {
				ga = append(ga, a.id, nfc(n))
				nAltA++
			}
		}
	}
	ins.Add(ga)
	if _, err := ins.Close(); err != nil {
		return nil, err
	}
	// counters for the tier meta (spec §6)
	meta := map[string]string{"rules_enabled": RulesString(c.Rules), "omnibus_ref_cut": itoa(c.RefCut)}
	if dc, ok := stats["drops"].(map[string]int); ok {
		for k, v := range dc {
			meta["drops_"+k] = itoa(v)
		}
	}
	if dc, ok := stats["drops_ref"].(map[string]int); ok {
		for k, v := range dc {
			meta["drops_"+k+"_ref"] = itoa(v)
		}
	}
	if ps, ok := stats["parts"].(map[string]int); ok {
		meta["parts_merged"] = itoa(ps["parts merged"])
		meta["parts_merged_ref"] = itoa(ps["parts merged (position <= N_ref)"])
	}
	if b, ok := stats["bnf"].(map[string]any); ok {
		meta["blocked_isbns"] = fmt.Sprint(b["blocked isbns"])
		meta["blocked_ol_claims"] = fmt.Sprint(b["blocked isbns claimed by open library groups"])
		meta["blocked_bnf_refused"] = fmt.Sprint(b["bnf records refused (blocked isbn)"])
	}
	var mk []string
	for k := range meta {
		mk = append(mk, k)
	}
	sort.Strings(mk)
	ins = stage.NewInserter(db, "mmeta", 2)
	var ma []any
	for _, k := range mk {
		ma = append(ma, k, meta[k])
	}
	ins.Add(ma)
	if _, err := ins.Close(); err != nil {
		return nil, err
	}
	for _, s := range []string{"create index mi_work on mi(work)", "create index malt_work on malt(work)",
		"create index mwa_work on mwa(work)", "create index mg_work on mg(work)", "create index mt_work on mt(work)",
		"create index mauth_alt_a on mauth_alt(author)", "create index mmem_ol on mmem(ol)", "create index mmem_work on mmem(work)",
		"create index mw_ol on mw(ol)"} {
		if _, err := db.Exec(s); err != nil {
			return nil, err
		}
	}
	out["works"] = len(all)
	out["isbn rows"] = nISBN
	out["alt titles"] = nAlt
	out["authors"] = len(aRows)
	out["author alt names"] = nAltA
	out["member keys that are not the work key (work_alias candidates)"] = nAlias
	out["dropped keys"] = nDrop
	out["audience kids"] = kidsN
	out["year_kind"] = yk
	return out, nil
}

// authorAlts: the author_alt names: the OL name when it differs from the display name, then the
// Wikidata names that fold differently, at most 10 (spec §4.6.1: search still finds every name).
func authorAlts(a *authorRec, display string) []string {
	seen := map[string]bool{strings.Join(strings.Fields(dedupe.Fold(display)), " "): true}
	var out []string
	add := func(n string) {
		f := strings.Join(strings.Fields(dedupe.Fold(n)), " ")
		if f == "" || seen[f] || len(out) >= 10 {
			return
		}
		seen[f] = true
		out = append(out, n)
	}
	add(a.name)
	for _, n := range a.wdNames {
		add(n)
	}
	return out
}

func itoa(n int) string { return strconv.Itoa(n) }

func nullS(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func nullI(n int) any {
	if n == 0 {
		return nil
	}
	return n
}
func nullI64(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
