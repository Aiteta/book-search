package build

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// tierSpec says what goes into one size tier.
type tierSpec struct {
	mb       int
	target   int64 // bytes (decimal megabytes)
	isbnTop  int   // 0 = every ISBN; else the ISBNs of the top-k most-logged editions per work
	bnfMode  string
	bnfCap   int // BnF-only works allowed (bnfMode "cap")
	estBytes float64
}

func specFor(mb int) tierSpec {
	s := tierSpec{mb: mb, target: int64(mb) * 1000 * 1000}
	switch {
	case mb <= 64:
		s.isbnTop, s.bnfMode, s.estBytes = 5, "paris", 120
	case mb <= 256:
		s.bnfMode, s.bnfCap, s.estBytes = "cap", 150000, 190
	default:
		s.bnfMode, s.estBytes = "all", 190
	}
	return s
}

var schema = []string{
	`create table work(id integer primary key, ol integer, title text not null, subtitle text, authors text,
		year integer, year_kind integer, cover integer, pages integer, pages_n integer, langs integer, form text, audience text,
		fiction integer, edition_count integer, isbn_n integer, best_isbn integer, genre_src integer, ark text,
		title_en text, title_fr text, grp integer)`,
	`create table author(id integer primary key, ol integer, name text, name_fr text)`,
	`create table author_alt(author integer, name text, primary key(author, name)) without rowid`,
	`create table work_author(work integer, author integer, pos integer, primary key(work, pos)) without rowid`,
	`create table isbn(isbn13 integer primary key, work integer, pages integer, cover integer, lang integer, year integer, part text) without rowid`,
	`create table work_alias(ol integer primary key, work integer not null) without rowid`,
	`create table alt_title(work integer, title text, lang integer, primary key(work, title)) without rowid`,
	`create table genre(id integer primary key, name text, shelf text)`,
	`create table work_genre(work integer, genre integer, score integer, primary key(work, genre)) without rowid`,
	`create table theme(id integer primary key, name text)`,
	`create table work_theme(work integer, theme integer, primary key(work, theme)) without rowid`,
	`create table meta(key text primary key, value text)`,
	`create virtual table work_fts using fts5(title, authors, content='', contentless_delete=0, detail=none,
		columnsize=0, prefix='2 3', tokenize="unicode61 remove_diacritics 2")`,
}

const schemaText = "work.id = popularity rank; work.ol = Open Library work number (OL{ol}W), 0 = BnF-only work keyed by work.ark " +
	"(ark of its earliest-created BnF record; NULL for Open Library works); work_alias maps other Open Library work numbers " +
	"merged into a shipped work (dedupe members, parts, one-book sets); year_kind NULL = from editions, 1 = ancient " +
	"(author died before printing), 2 = year of the French edition; audience 'kids' (children and young adult) or NULL; " +
	"title_en/title_fr = English/French title when it differs from the display title; author.name_fr = French name when " +
	"it differs; grp = id of the first work with the same main title and first-author surname (NULL = its own group); " +
	"isbn.part = volume label when the edition is one volume of the book; langs bitmask 1 = English, 2 = French; fiction 1/0; " +
	"genre_src 1 work subjects, 2 edition subjects, 3 author's other works (a suggestion), 4 BnF class; " +
	"work_genre.score: order by score desc; covers: https://covers.openlibrary.org/b/id/<cover>-M.jpg"

// buildTier writes one file with the first n eligible works and returns its size.
func buildTier(c *Config, s tierSpec, n int, path string, meta map[string]string) (int64, map[string]int64, error) {
	os.Remove(path)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return 0, nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range []string{"pragma page_size=4096", "pragma journal_mode=off", "pragma synchronous=off",
		"pragma cache_size=-1000000", "pragma temp_store=memory"} {
		db.Exec(q)
	}
	for _, q := range schema {
		if _, err := db.Exec(q); err != nil {
			return 0, nil, fmt.Errorf("%s: %w", q[:30], err)
		}
	}
	if _, err := db.Exec(fmt.Sprintf("attach 'file:%s?mode=ro' as m", c.path("master.db"))); err != nil {
		return 0, nil, err
	}
	filter := "1"
	switch s.bnfMode {
	case "paris":
		filter = "(bnf_only = 0 or paris = 1)"
	case "cap":
		filter = fmt.Sprintf("(bnf_only = 0 or bo <= %d)", s.bnfCap)
	}
	isbnWhere := ""
	if s.isbnTop > 0 {
		isbnWhere = fmt.Sprintf(" and i.erank <= %d", s.isbnTop)
	}
	qs := []string{
		`create temp table idmap(old integer primary key, new integer)`,
		fmt.Sprintf(`insert into temp.idmap select id, row_number() over (order by id) from
			(select id, bnf_only, paris, sum(bnf_only) over (order by id) bo from m.mw) where %s order by id limit %d`, filter, n),
		`insert into work select x.new, w.ol, w.title, w.subtitle, w.authors, w.year, w.year_kind, w.cover, w.pages, w.pages_n,
			w.langs, w.form, w.audience, w.fiction, w.edition_count, 0, w.best_isbn, w.genre_src, w.ark, w.title_en, w.title_fr,
			(select g.new from temp.idmap g where g.old = w.grp)
			from temp.idmap x join m.mw w on w.id = x.old order by x.new`,
		`insert or ignore into isbn select i.isbn, x.new, i.pages, i.cover, i.lang, i.year, i.part from m.mi i join temp.idmap x on x.old = i.work
			where 1` + isbnWhere + ` order by i.isbn`,
		`create temp table iw(work integer primary key, old int, n int, best int)`,
		`insert into temp.iw select x.new, x.old, count(*), null from m.mi i join temp.idmap x on x.old = i.work
			where 1` + isbnWhere + ` group by x.old`,
		// best remaining ISBN by the finishISBNs order (erank, then master row order), not min(isbn13)
		`update temp.iw set best = (select i.isbn from m.mi i where i.work = iw.old` + isbnWhere + ` order by i.erank, i.rowid limit 1)`,
		`update work set isbn_n = coalesce((select n from temp.iw where iw.work = work.id), 0)`,
		`update work set best_isbn = null where best_isbn not in (select isbn13 from isbn)`,
		`update work set best_isbn = (select best from temp.iw where iw.work = work.id) where best_isbn is null and isbn_n > 0`,
		`drop table temp.iw`,
		`insert or ignore into work_alias select mm.ol, x.new from m.mmem mm join temp.idmap x on x.old = mm.work join m.mw w on w.id = mm.work
			where mm.ol <> w.ol order by mm.ol`,
		`insert into work_author select x.new, a.author, a.pos from m.mwa a join temp.idmap x on x.old = a.work order by x.new, a.pos`,
		`insert into author select id, nullif(ol,0), name, name_fr from m.mauth where id in (select author from work_author) order by id`,
		`insert or ignore into author_alt select author, name from m.mauth_alt where author in (select id from author) order by author, name`,
		`insert or ignore into alt_title select x.new, a.title, a.lang from m.malt a join temp.idmap x on x.old = a.work order by x.new, a.title`,
		`insert into genre select * from m.mgenre`,
		`insert into theme select * from m.mtheme`,
		`insert or ignore into work_genre select x.new, g.genre, g.score from m.mg g join temp.idmap x on x.old = g.work order by x.new, g.genre`,
		`insert or ignore into work_theme select x.new, t.theme from m.mt t join temp.idmap x on x.old = t.work order by x.new, t.theme`,
		`insert into work_fts(rowid, title, authors) select x.new, w.fts_title, w.fts_authors from temp.idmap x join m.mw w on w.id = x.old order by x.new`,
		`insert into work_fts(work_fts) values('optimize')`,
		`insert or replace into meta select key, value from m.mmeta`,
	}
	if c.ISBNWorkIndex {
		qs = append(qs, `create index isbn_work on isbn(work)`)
	}
	for _, q := range qs {
		if _, err := db.Exec(q); err != nil {
			return 0, nil, fmt.Errorf("%.60s: %w", strings.Join(strings.Fields(q), " "), err)
		}
	}
	counts := map[string]int64{}
	for _, t := range []string{"work", "author", "author_alt", "work_author", "isbn", "work_alias", "alt_title", "genre", "work_genre", "theme", "work_theme"} {
		var k int64
		db.QueryRow("select count(*) from " + t).Scan(&k)
		counts[t] = k
	}
	var bnfOnly int64
	db.QueryRow(`select count(*) from work where ol = 0`).Scan(&bnfOnly)
	counts["bnf-only works"] = bnfOnly
	meta["works"] = fmt.Sprint(counts["work"])
	meta["isbns"] = fmt.Sprint(counts["isbn"])
	meta["authors"] = fmt.Sprint(counts["author"])
	meta["bnf_only_works"] = fmt.Sprint(bnfOnly)
	for k, v := range meta {
		if _, err := db.Exec(`insert or replace into meta values (?,?)`, k, v); err != nil {
			return 0, nil, err
		}
	}
	db.Exec("drop table temp.idmap")
	db.Exec("detach m")
	if _, err := db.Exec("vacuum"); err != nil {
		return 0, nil, err
	}
	db.Close()
	fi, err := os.Stat(path)
	if err != nil {
		return 0, nil, err
	}
	return fi.Size(), counts, nil
}

// tableSizes reads dbstat (bytes per table and index).
func tableSizes(path string) (map[string]int64, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`select name, sum(pgsize) from dbstat group by name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var n string
		var s int64
		rows.Scan(&n, &s)
		out[n] = s
	}
	return out, nil
}

// knownBook is a §8.3 check: Open Library work, title (folded, "" = any non-empty), author surname, year (0 = any).
type knownBook struct {
	ol            int64
	title, author string
	year          int
}

var builtinBooks = []knownBook{
	{66554, "pride and prejudice", "austen", 0},
	{27448, "the lord of the rings", "tolkien", 0},
	{166894, "crime and punishment", "dostoevsky", 0}, // title only when display_switch is on
	{36287, "le comte de monte cristo", "dumas", 0},
	{1063588, "les miserables", "hugo", 0},
	{468431, "the great gatsby", "fitzgerald", 1925},
	{41943074, "onyx storm", "yarros", 2025},
}

// readChecks reads checks.local.tsv: ol_work, title word, author surname (no header; # comments).
func readChecks(path string) []knownBook {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []knownBook
	for _, ln := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(ln, "#") || strings.TrimSpace(ln) == "" {
			continue
		}
		f := strings.Split(ln, "\t")
		ol := olOf(strings.TrimSpace(f[0]))
		if ol == 0 {
			ol, _ = strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(f[0]), "OL"), "W"), 10, 64)
		}
		if ol == 0 {
			continue
		}
		k := knownBook{ol: ol}
		if len(f) > 1 {
			k.title = fold1(f[1])
		}
		if len(f) > 2 {
			k.author = fold1(f[2])
		}
		out = append(out, k)
	}
	return out
}

// checkTier runs the per-file checks (8.1, 8.2, 8.3, 8.7); it returns the problems found.
func checkTier(c *Config, path string, s tierSpec, counts map[string]int64, size int64, allIn bool) (map[string]any, []string) {
	var bad []string
	out := map[string]any{}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, []string{err.Error()}
	}
	defer db.Close()
	one := func(q string) int64 {
		var n int64
		if err := db.QueryRow(q).Scan(&n); err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", q, err))
		}
		return n
	}
	// 8.1
	var ic string
	db.QueryRow("pragma quick_check").Scan(&ic)
	if ic != "ok" {
		bad = append(bad, "quick_check: "+ic)
	}
	if size > s.target || size < s.target*97/100 && !allIn {
		bad = append(bad, fmt.Sprintf("size %d not within 97-100%% of %d", size, s.target))
	}
	fk := map[string]string{
		"isbn.work":          `select count(*) from isbn where work not in (select id from work)`,
		"work_author.work":   `select count(*) from work_author where work not in (select id from work)`,
		"work_author.author": `select count(*) from work_author where author not in (select id from author)`,
		"author_alt.author":  `select count(*) from author_alt where author not in (select id from author)`,
		"alt_title.work":     `select count(*) from alt_title where work not in (select id from work)`,
		"work_genre.work":    `select count(*) from work_genre where work not in (select id from work)`,
		"work_genre.genre":   `select count(*) from work_genre where genre not in (select id from genre)`,
		"work_theme.theme":   `select count(*) from work_theme where theme not in (select id from theme)`,
		"work ids 1..n":      `select count(*) from work where id > (select count(*) from work)`,
		"work.grp":           `select count(*) from work where grp is not null and grp not in (select id from work)`,
	}
	// 8.2
	keys := map[string]string{
		"ol > 0 xor ark":                 `select count(*) from work where (ol > 0) = (coalesce(ark,'') <> '')`,
		"duplicate ark":                  `select count(*) from (select ark from work where ark is not null group by ark having count(*) > 1)`,
		"work_alias.ol is a work.ol":     `select count(*) from work_alias where ol in (select ol from work where ol > 0)`,
		"work_alias.work missing":        `select count(*) from work_alias where work not in (select id from work)`,
		"best_isbn not one of its ISBNs": `select count(*) from work w where best_isbn is not null and not exists (select 1 from isbn i where i.isbn13 = w.best_isbn and i.work = w.id)`,
		"year 0 or > dump year + 1":      fmt.Sprintf(`select count(*) from work where year = 0 or year > %d`, c.DumpYear+1),
		"year_kind not in (1,2)":         `select count(*) from work where year_kind is not null and year_kind not in (1,2)`,
		"audience not 'kids'":            `select count(*) from work where audience is not null and audience <> 'kids'`,
	}
	for k, q := range fk {
		if n := one(q); n != 0 {
			bad = append(bad, fmt.Sprintf("foreign key %s: %d orphans", k, n))
		}
	}
	for k, q := range keys {
		if n := one(q); n != 0 {
			bad = append(bad, fmt.Sprintf("key check %s: %d rows", k, n))
		}
	}
	n := one(`select count(*) from work`)
	if n < 100000 {
		bad = append(bad, fmt.Sprintf("only %d works", n))
	}
	if g := one(`select count(*) from genre`); g != 236 {
		bad = append(bad, fmt.Sprintf("genre table has %d rows, want 236", g))
	}
	// 8.7 coverage (blocking at 256 MB; reported elsewhere)
	share := func(name, cond string, min float64) {
		k := one(`select count(*) from work where ` + cond)
		f := float64(k) / float64(max(n, 1))
		out[name] = fmt.Sprintf("%.2f%%", 100*f)
		if s.mb == 256 && f < min {
			bad = append(bad, fmt.Sprintf("%s: %.2f%% < %.0f%%", name, 100*f, 100*min))
		}
	}
	share("works with an author", "authors is not null and authors <> ''", 0.98)
	share("works with a year", "year is not null", 0.99)
	share("works with an ISBN", "isbn_n > 0", 0.95)
	share("works with pages", "pages is not null", 0.90)
	share("works with a cover", "cover is not null", 0.85)
	share("works with a genre", "id in (select work from work_genre)", 0)
	share("works with an English or French edition", "langs > 0", 0)
	nl := one(`select count(*) from work where id <= 10000 and title glob '*[^ -~À-ɏ‐-⁯]*' and title not glob '*[A-Za-z]*'`)
	nl2 := 0
	rows, _ := db.Query(`select title from work where id <= 10000`)
	for rows.Next() {
		var t string
		rows.Scan(&t)
		if nonLatinTitle(t) {
			nl2++
		}
	}
	rows.Close()
	_ = nl
	out["non-Latin display titles in the top 10k"] = nl2
	if s.mb == 256 && c.on("display_switch") && nl2 > 5 {
		bad = append(bad, fmt.Sprintf("non-Latin display titles in the top 10k: %d > 5", nl2))
	}
	multi := one(`select count(*) from (select work from work_author where work <= 10000 group by work having count(*) >= 2)`)
	top := min(n, 10000)
	out["works showing 2+ authors in the top 10k"] = fmt.Sprintf("%d (%.1f%%)", multi, 100*float64(multi)/float64(max(top, 1)))
	if s.mb == 256 && float64(multi) > 0.08*float64(top) {
		bad = append(bad, fmt.Sprintf("2+ authors in the top 10k: %d > 8%%", multi))
	}
	// 8.3 known books (blocking in the 256 MB and 1 GB tiers)
	books := append([]knownBook(nil), builtinBooks...)
	local := c.ChecksFile
	if local == "" {
		local = filepath.Join(c.Root, "checks.local.tsv")
	}
	books = append(books, readChecks(local)...)
	var shelf []string
	for _, b := range books {
		var id, year, pages, cover, isbns sql.NullInt64
		var title, authors sql.NullString
		err := db.QueryRow(`select id, title, authors, year, pages, cover, isbn_n from work where ol = ?
			union all select w.id, w.title, w.authors, w.year, w.pages, w.cover, w.isbn_n from work_alias a join work w on w.id = a.work where a.ol = ? limit 1`, b.ol, b.ol).
			Scan(&id, &title, &authors, &year, &pages, &cover, &isbns)
		if err != nil {
			if s.mb >= 256 {
				bad = append(bad, fmt.Sprintf("known book OL%dW missing", b.ol))
			}
			continue
		}
		line := fmt.Sprintf("OL%dW #%d %s / %s / %d / %d p / cover %d / %d ISBNs", b.ol, id.Int64, title.String, authors.String,
			year.Int64, pages.Int64, cover.Int64, isbns.Int64)
		shelf = append(shelf, line)
		wantTitle := b.title
		if b.ol == 166894 && !c.on("display_switch") {
			wantTitle = ""
		}
		ft := fold1(title.String)
		ok := title.String != "" && (wantTitle == "" || strings.Contains(ft, wantTitle)) &&
			(b.author == "" || strings.Contains(fold1(authors.String), b.author)) &&
			year.Int64 != 0 && pages.Int64 != 0 && cover.Int64 != 0 && isbns.Int64 != 0 &&
			(b.year == 0 || int(year.Int64) == b.year)
		if !ok && s.mb >= 256 {
			bad = append(bad, "known book not sane: "+line)
		}
	}
	out["known books"] = shelf
	return out, bad
}

func nonLatinTitle(t string) bool {
	letters, latin := 0, 0
	for _, r := range t {
		if unicode.IsLetter(r) {
			letters++
			if unicode.Is(unicode.Latin, r) {
				latin++
			}
		}
	}
	return letters > 0 && latin*2 < letters
}

func ftsIntegrity(path string) error {
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(`insert into work_fts(work_fts, rank) values('integrity-check', 0)`)
	return err
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func gzip9(src, dst string) error {
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	cmd := exec.Command("gzip", "-9", "-c", "-n", src)
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	out.Close()
	return os.Rename(tmp, dst)
}

// driftBands (8.6) on the master counters (positions <= N_ref) and the 256 MB alt-title rows.
func driftBands(c *Config, altRows int64) (map[string]any, []string) {
	out := map[string]any{}
	var bad []string
	db, err := sql.Open("sqlite", "file:"+c.path("master.db")+"?mode=ro")
	if err != nil {
		return nil, []string{err.Error()}
	}
	defer db.Close()
	meta := map[string]int{}
	rows, err := db.Query(`select key, value from mmeta`)
	if err != nil {
		return nil, []string{err.Error()}
	}
	for rows.Next() {
		var k, v string
		rows.Scan(&k, &v)
		meta[k], _ = strconv.Atoi(v)
	}
	rows.Close()
	band := func(name string, got, lo, hi int, on bool) {
		out[name] = fmt.Sprintf("%d (band %d-%d)", got, lo, hi)
		if on && (got < lo || got > hi) {
			bad = append(bad, fmt.Sprintf("drift band %s: %d outside %d-%d", name, got, lo, hi))
		}
	}
	band("guides (position <= N_ref)", meta["drops_guide_ref"], 580, 1080, c.on("guides"))
	band("omnibus (position <= N_ref)", meta["drops_omnibus_ref"], 2230, 4150, c.on("omnibus"))
	band("parts merged (position <= N_ref)", meta["parts_merged_ref"], 670, 1250, c.on("parts"))
	appr := 0
	allOn := true
	for _, g := range []string{"colouring", "puzzle", "examprep", "junk"} {
		appr += meta["drops_"+g+"_ref"]
		allOn = allOn && c.on(g)
	}
	out["approved groups, all (position <= N_ref)"] = appr
	band("approved groups not already removed by the round-3 junk rule (position <= N_ref)", meta["drops_approved_not_round3_junk_ref"], 1620, 3000, allOn)
	// round 5: the new drop groups have no band yet (no full build has measured them): figures only
	extra := map[string]int{}
	for k, v := range meta {
		if g, ok := strings.CutPrefix(k, "drops_"); ok && strings.HasSuffix(g, "_ref") {
			switch g = strings.TrimSuffix(g, "_ref"); g {
			case "guide", "omnibus", "colouring", "puzzle", "examprep", "junk", "approved_not_round3_junk":
			default:
				extra[g] = v
			}
		}
	}
	out["other drops, no band yet (position <= N_ref)"] = extra
	if altRows >= 0 {
		band("alt-title rows at 256 MB", int(altRows), 35000, 70000, true)
	}
	return out, bad
}

// noticeInfo reads the dates and attributions for the NOTICE from the ingest metadata (spec §7.1).
type noticeInfo struct {
	bnfAttr, bnfYearly, bnfMonthly, bnfBuilt, parisAttr, parisDate string
}

func readNoticeInfo(c *Config) noticeInfo {
	var ni noticeInfo
	if db, err := sql.Open("sqlite", "file:"+c.Root+"/work/fr/bnf.db?mode=ro"); err == nil {
		db.QueryRow(`select value from meta where key='attribution'`).Scan(&ni.bnfAttr)
		db.QueryRow(`select value from meta where key='built'`).Scan(&ni.bnfBuilt)
		if len(ni.bnfBuilt) >= 10 {
			ni.bnfBuilt = ni.bnfBuilt[:10]
		}
		rows, err := db.Query(`select key from meta where key like 'source:%'`)
		if err == nil {
			var months []string
			yearly := map[string]bool{}
			for rows.Next() {
				var k string
				rows.Scan(&k)
				if m := yearlyRe.FindStringSubmatch(k); m != nil {
					yearly[m[1][:4]+"-"+m[1][4:6]+"-"+m[1][6:]] = true
				}
				if m := monthlyRe.FindStringSubmatch(k); m != nil {
					months = append(months, "20"+m[1][:2]+"-"+m[1][2:])
				}
			}
			rows.Close()
			var ys []string
			for y := range yearly {
				ys = append(ys, y)
			}
			sort.Strings(ys)
			ni.bnfYearly = strings.Join(ys, ", ")
			ni.bnfMonthly = monthRanges(months)
		}
		db.Close()
	}
	if db, err := sql.Open("sqlite", "file:"+c.Root+"/work/fr/paris.db?mode=ro"); err == nil {
		db.QueryRow(`select value from meta where key='attribution'`).Scan(&ni.parisAttr)
		var src string
		db.QueryRow(`select value from meta where key='source'`).Scan(&src)
		if m := dateRe.FindString(src); m != "" {
			ni.parisDate = m
		}
		db.Close()
	}
	return ni
}

var (
	yearlyRe  = regexp.MustCompile(`^source:P174_\d+_(\d{8})`)
	monthlyRe = regexp.MustCompile(`^source:mon_livres_(\d{4})_`)
	dateRe    = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
)

// monthRanges: ["2026-01","2026-02","2026-03","2026-06"] -> "2026-01 to 2026-03 and 2026-06".
func monthRanges(ms []string) string {
	sort.Strings(ms)
	idx := func(m string) int {
		y, _ := strconv.Atoi(m[:4])
		mo, _ := strconv.Atoi(m[5:])
		return y*12 + mo
	}
	var parts []string
	for i := 0; i < len(ms); {
		j := i
		for j+1 < len(ms) && idx(ms[j+1]) == idx(ms[j])+1 {
			j++
		}
		if j > i {
			parts = append(parts, ms[i]+" to "+ms[j])
		} else {
			parts = append(parts, ms[i])
		}
		i = j + 1
	}
	if len(parts) <= 1 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func noticeText(date, buildDate string, ni noticeInfo) string {
	return strings.Join([]string{
		"Open Library lookup file, built " + buildDate + " from the Open Library data dumps of " + date + ".",
		"",
		"This database is made available under the Open Database License (ODbL 1.0):",
		"https://opendatacommons.org/licenses/odbl/1-0/ . Rights in individual contents are licensed under",
		"the Database Contents License: https://opendatacommons.org/licenses/dbcl/1-0/ . It contains data",
		"from the Ville de Paris (ODbL), so the whole file is published under ODbL.",
		"",
		"Sources and credits:",
		"- Open Library (https://openlibrary.org), Internet Archive: data dumps of " + date + " (editions,",
		"  works, authors, redirects, deletes, ratings, reading log, covers metadata). The Internet Archive",
		"  asserts no new copyright over the Open Library data",
		"  (https://openlibrary.org/developers/licensing); the catalogue is described as public domain and",
		"  contributors' edits are dedicated to the public domain. Some contributions may carry existing rights.",
		"- " + orDefault(ni.bnfAttr, "Bibliothèque nationale de France") + ": Bibliographie nationale française, yearly files extracted " +
			orDefault(ni.bnfYearly, "(unknown)") + ",",
		"  monthly files " + orDefault(ni.bnfMonthly, "(none)") + ", ingested " + orDefault(ni.bnfBuilt, "(unknown)") +
			". Licence Ouverte / Open Licence (Etalab).",
		"- " + orDefault(ni.parisAttr, "Ville de Paris, bibliothèques de prêt, ODbL") + ": snapshot " + orDefault(ni.parisDate, "(unknown)") +
			"; loans and copies, used to rank French books.",
		"- Wikidata (https://www.wikidata.org), via ol_dump_wikidata " + date + ": author names, dates and",
		"  fame. CC0 1.0.",
		"",
		"Covers are not included: the cover column holds Open Library cover ids, shown from",
		"https://covers.openlibrary.org/b/id/<id>-M.jpg. Please link back to Open Library.",
	}, "\n")
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// writeSums rewrites SHA256SUMS-<date> from every dated file of that date in out/ (spec §7.6) and
// verifies it (8.8).
func writeSums(c *Config) ([]string, error) {
	ents, err := os.ReadDir(c.Out)
	if err != nil {
		return nil, err
	}
	var names []string
	pre := "openlibrary-" + c.Date + "-"
	for _, e := range ents {
		n := e.Name()
		if strings.HasPrefix(n, pre) && (strings.HasSuffix(n, ".db") || strings.HasSuffix(n, ".db.gz")) && !strings.Contains(n, ".new.") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	var lines []string
	for _, n := range names {
		h, err := fileSHA256(filepath.Join(c.Out, n))
		if err != nil {
			return nil, err
		}
		lines = append(lines, h+"  "+n)
	}
	p := filepath.Join(c.Out, "SHA256SUMS-"+c.Date)
	if err := writeAtomic(p, []byte(strings.Join(lines, "\n")+"\n")); err != nil {
		return nil, err
	}
	return names, nil
}

// publishChecks (8.8): every file in SHA256SUMS exists and verifies; NOTICE names the dates and
// has no CC0 claim for Open Library; no home path in any published file's meta.
func publishChecks(c *Config, notice string, ni noticeInfo) []string {
	var bad []string
	b, err := os.ReadFile(filepath.Join(c.Out, "SHA256SUMS-"+c.Date))
	if err != nil {
		return []string{"SHA256SUMS missing"}
	}
	for _, ln := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		f := strings.Fields(ln)
		if len(f) != 2 {
			continue
		}
		h, err := fileSHA256(filepath.Join(c.Out, f[1]))
		if err != nil || h != f[0] {
			bad = append(bad, "SHA256SUMS does not verify: "+f[1])
		}
		if strings.HasSuffix(f[1], ".db") {
			db, err := sql.Open("sqlite", "file:"+filepath.Join(c.Out, f[1])+"?mode=ro")
			if err == nil {
				var k int
				db.QueryRow(`select count(*) from meta where value like '%/Users/%' or value like '%/home/%'`).Scan(&k)
				if k > 0 {
					bad = append(bad, "home path in meta of "+f[1])
				}
				db.Close()
			}
		}
	}
	for _, want := range []string{c.Date, ni.bnfYearly, ni.parisDate} {
		if want == "" || !strings.Contains(notice, want) {
			bad = append(bad, "NOTICE lacks date "+want)
		}
	}
	for _, ln := range strings.Split(notice, "\n") {
		if strings.Contains(ln, "CC0") && !strings.Contains(ln, "Wikidata") && !strings.HasPrefix(ln, "  fame") {
			bad = append(bad, "NOTICE has a CC0 claim: "+ln)
		}
	}
	return bad
}

// Tiers builds every tier into *.new.db, checks them all (and the golden cases on master + the
// 256 MB tier), then publishes the tiers that passed. An error in one tier does not stop the others.
func Tiers(c *Config) (any, error) {
	stats := map[string]any{}
	ni := readNoticeInfo(c)
	notice := noticeText(c.Date, time.Now().UTC().Format("2006-01-02"), ni)
	prevFile := c.path("tiers-fit.json")
	prev := map[string]int{}
	if b, err := os.ReadFile(prevFile); err == nil {
		json.Unmarshal(b, &prev)
	}
	type built struct {
		mb        int
		name, tmp string
		ent       map[string]any
		bad       []string
	}
	var bs []*built
	var errs []string
	for _, mb := range c.Tiers {
		s := specFor(mb)
		name := TierName(c.Date, mb)
		fitKey := strings.Replace(name, "-"+c.Date, "", 1)
		tmp := filepath.Join(c.Out, name+".new.db")
		ts := time.Now()
		meta := map[string]string{
			"dump_date": c.Date, "build_time": time.Now().UTC().Format(time.RFC3339), "tier": name,
			"size_target_bytes": fmt.Sprint(s.target), "licence": "ODbL 1.0 (Open Database License)",
			"credits": notice, "bnf_extraction": ni.bnfBuilt, "builder": "olbuild (openlibrary-data/builder)",
			"schema":      schemaText,
			"isbn_policy": map[bool]string{true: fmt.Sprintf("ISBNs of the %d most-logged editions per work", s.isbnTop), false: "every ISBN"}[s.isbnTop > 0],
		}
		n := prev[fitKey]
		if n == 0 {
			n = int(float64(s.target) / s.estBytes)
		}
		var size int64
		var counts map[string]int64
		var err error
		var tries []string
		type pt struct {
			n    int
			size int64
		}
		var hist []pt
		maxWorks := 0
		for it := 0; it < 6; it++ {
			if maxWorks > 0 && n > maxWorks {
				n = maxWorks
			}
			size, counts, err = buildTier(c, s, n, tmp, meta)
			if err != nil {
				break
			}
			tries = append(tries, fmt.Sprintf("%d works -> %d bytes", n, size))
			c.Logf("  %s: %d works -> %.1f MB", name, n, float64(size)/1e6)
			if int64(counts["work"]) < int64(n) {
				maxWorks = int(counts["work"])
				n = maxWorks
				if size <= s.target {
					break
				}
			}
			if size <= s.target && size >= s.target*97/100 {
				break
			}
			hist = append(hist, pt{n, size})
			aim := float64(s.target) * 0.99
			next := float64(n) * aim / float64(size)
			if len(hist) >= 2 {
				a, b := hist[len(hist)-2], hist[len(hist)-1]
				if b.size != a.size && b.n != a.n {
					slope := float64(b.size-a.size) / float64(b.n-a.n)
					if slope > 0 {
						next = float64(b.n) + (aim-float64(b.size))/slope
					}
				}
			}
			n = int(next)
		}
		ent := map[string]any{"fit": tries}
		stats[name] = ent
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", name, err))
			ent["problems"] = []string{err.Error()}
			continue
		}
		prev[fitKey] = int(counts["work"])
		sizes, _ := tableSizes(tmp)
		chk, bad := checkTier(c, tmp, s, counts, size, maxWorks > 0)
		if err := ftsIntegrity(tmp); err != nil {
			bad = append(bad, "fts integrity-check: "+err.Error())
		}
		ent["bytes"], ent["rows"], ent["table bytes"], ent["checks"] = size, counts, sizes, chk
		ent["time"] = time.Since(ts).Round(time.Second).String()
		bs = append(bs, &built{mb, name, tmp, ent, bad})
	}
	b, _ := json.Marshal(prev)
	os.WriteFile(prevFile, b, 0o644)

	// build-wide gates: drift bands (8.6) and golden cases (8.4), on master + the 256 MB tier
	var global []string
	var t256 *built
	for _, x := range bs {
		if x.mb == 256 {
			t256 = x
		}
	}
	altRows := int64(-1)
	if t256 != nil {
		altRows = t256.ent["rows"].(map[string]int64)["alt_title"]
	}
	db, dbad := driftBands(c, altRows)
	stats["drift bands"] = db
	global = append(global, dbad...)
	if c.GoldenFile != "" && t256 != nil {
		cases, err := ReadGolden(c.GoldenFile)
		if err != nil {
			global = append(global, "golden cases: "+err.Error())
		} else {
			res, gate, track, err := RunGolden(cases, c.Rules, c.path("master.db"), t256.tmp)
			if err != nil {
				global = append(global, "golden cases: "+err.Error())
			} else {
				WriteGoldenReport(c.path("golden-report.tsv"), res)
				cnt := map[string]int{}
				for _, r := range res {
					cnt[r.Outcome]++
				}
				stats["golden"] = map[string]any{"outcomes": cnt, "by track (evaluated, rate failures, core failures)": track, "gate": gate}
				global = append(global, gate...)
			}
		}
	}
	stats["build-wide problems"] = global
	for _, x := range bs {
		bad := append(append([]string(nil), x.bad...), global...)
		if len(bad) > 0 {
			x.ent["problems"] = bad
			errs = append(errs, fmt.Sprintf("%s: checks failed", x.name))
			c.Logf("  %s: CHECKS FAILED, not published: %v", x.name, bad)
			continue
		}
		final := filepath.Join(c.Out, x.name+".db")
		if err := os.Rename(x.tmp, final); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if err := gzip9(final, final+".gz"); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if fi, err := os.Stat(final + ".gz"); err == nil {
			x.ent["gzip bytes"] = fi.Size()
		}
		link := filepath.Join(c.Out, strings.Replace(x.name, "-"+c.Date, "", 1)+".db")
		os.Remove(link + ".tmp")
		if err := os.Symlink(filepath.Base(final), link+".tmp"); err == nil {
			os.Rename(link+".tmp", link)
		}
		c.Logf("  %s published", x.name)
	}
	writeAtomic(filepath.Join(c.Out, "NOTICE-"+c.Date+".txt"), []byte(notice+"\n"))
	if names, err := writeSums(c); err != nil {
		errs = append(errs, "SHA256SUMS: "+err.Error())
	} else {
		stats["SHA256SUMS files"] = names
	}
	if pb := publishChecks(c, notice, ni); len(pb) > 0 {
		stats["publishing problems"] = pb
		errs = append(errs, pb...)
	}
	if len(errs) > 0 {
		return stats, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return stats, nil
}

// writeAtomic writes a new file and renames it over the old one (never rewrites a file in place,
// so a hard-linked copy of last month's file keeps its content).
func writeAtomic(p string, b []byte) error {
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}
