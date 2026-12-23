package search

// Round-4 ranking and output tests. The real-file tests use the default
// 256 MB file (OLSEARCH_DB256 overrides the path) and skip without it or with
// -short. TestRound4Schema builds a tiny file with the round-4 spec's schema
// (research/round4-spec/SPEC.md §6), so the new columns are tested before any
// builder writes them.

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	ix256     *Index
	ix256Once sync.Once
	ix256Err  error
)

// envRules: OLSEARCH_RULES runs the tests on the real file with other search
// rules ("none"); without it, the default rules.
func envRules(t *testing.T) *Rules {
	t.Helper()
	s := os.Getenv("OLSEARCH_RULES")
	if s == "" {
		return nil
	}
	r, err := ParseRules(s)
	if err != nil {
		t.Fatal(err)
	}
	return &r
}

func index256(t *testing.T) *Index {
	t.Helper()
	path := os.Getenv("OLSEARCH_DB256")
	if path == "" {
		path = "../../out/openlibrary-256mb.db"
	}
	if _, err := os.Stat(path); err != nil || testing.Short() {
		t.Skip("256 MB file not available")
	}
	ix256Once.Do(func() { ix256, ix256Err = Open(path, OpenOptions{Rules: envRules(t)}) })
	if ix256Err != nil {
		t.Fatal(ix256Err)
	}
	return ix256
}

// REVIEW H1 and H2: title + surname puts the main work first.
func TestRankTitleThenSurname(t *testing.T) {
	ix := index256(t)
	cases := []struct{ q, key string }{
		// H1: the surname is also in an edition title ("… by Jane Austen").
		{"dune herbert", "/works/OL893414W"},
		{"pride and prejudice austen", "/works/OL66554W"},
		{"1984 orwell", "/works/OL1168083W"},
		{"fahrenheit 451 bradbury", "/works/OL103123W"},
		{"the great gatsby fitzgerald", "/works/OL468431W"},
		{"jane eyre bronte", "/works/OL1095427W"},
		{"herbert dune", "/works/OL893414W"}, // surname first
		// H2: the English spelling is an alternative name (display "Fiódor Dostoievski").
		{"the idiot dostoevsky", "/works/OL166925W"},
		{"notes from underground dostoevsky", "/works/OL21025633W"},
		{"the brothers karamazov dostoevsky", "/works/OL10432709W"},
		{"crime and punishment dostoyevsky", "/works/OL166894W"},
		// Unchanged: title only.
		{"dune", "/works/OL893414W"},
		{"pride and prejudice", "/works/OL66554W"},
	}
	for _, c := range cases {
		r := top(t, ix, c.q, Options{})
		if len(r.Works) == 0 {
			t.Errorf("%q: no result", c.q)
			continue
		}
		w := r.Works[0]
		if w.Key != c.key {
			var got []string
			for i, x := range r.Works {
				if i < 5 {
					got = append(got, x.Key+" "+x.Title)
				}
			}
			t.Errorf("%q: first %s, want %s; top 5: %v", c.q, w.Key, c.key, got)
			continue
		}
		if !w.Match.Exact || w.Match.Typos != 0 {
			t.Errorf("%q: match %+v, want exact with no typos", c.q, w.Match)
		}
	}
}

// The trailing-surname move must not take a word from inside the title:
// "and" is also in an alternative name of Jane Austen ("Author of Sense and
// sensibility").
func TestScoreKeepsInnerWords(t *testing.T) {
	ix := &Index{n: 1000}
	w := &Work{id: 2, Title: "Pride and Prejudice", authors: "Jane Austen",
		alts:      []string{"Pride and Prejudice by Jane Austen", "Orgueil et préjugés"},
		authorTok: []string{"austen", "and", "sensibility"}}
	ix.score(Tokens("pride and prejudice austen"), false, w, Options{RecentBoost: -1})
	if !w.Match.Exact || w.Match.AuthorWords != 1 || w.Match.TitleWords != 3 {
		t.Errorf("match %+v, want exact, 3 title words + 1 author word", w.Match)
	}
	// Alternative surnames count only as whole words: a half-typed title word
	// is not an author word.
	w2 := &Work{id: 3, Title: "Some Other Book", authors: "A. Writer", authorTok: []string{"dostoevsky"}}
	ix.score(Tokens("some dostoev"), false, w2, Options{RecentBoost: -1})
	if w2.Match.AuthorWords != 0 {
		t.Errorf("prefix matched an alternative name: %+v", w2.Match)
	}
	ix.score(Tokens("some dostoevsky"), false, w2, Options{RecentBoost: -1})
	if w2.Match.AuthorWords != 1 || w2.Match.Typos != 0 {
		t.Errorf("whole alternative surname not matched: %+v", w2.Match)
	}
}

// REVIEW M1 + round-4 spec 4.8/4.9: genres best first, themes, audience,
// best ISBN, genre source, stable ids.
func TestOutputFields(t *testing.T) {
	ix := index256(t)
	ctx := context.Background()
	if !ix.feat.GenreScore || !ix.feat.Themes || !ix.feat.AuthorAlt {
		t.Fatalf("features %+v", ix.feat)
	}
	// Genres in score order, as stored.
	for _, key := range []string{"/works/OL20883297W", "/works/OL1168083W", "/works/OL893414W"} {
		d, err := ix.Work(ctx, key)
		if err != nil || d == nil {
			t.Fatalf("Work(%s): %v", key, err)
		}
		var want []string
		var wantSc []int
		rows, err := ix.db.Query("SELECT g.name, wg.score FROM work_genre wg JOIN genre g ON g.id = wg.genre WHERE wg.work = ? ORDER BY wg.score DESC, wg.genre", d.id)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var n string
			var sc int
			rows.Scan(&n, &sc)
			want = append(want, n)
			wantSc = append(wantSc, sc)
		}
		rows.Close()
		if strings.Join(d.Genres, "|") != strings.Join(want, "|") {
			t.Errorf("%s genres %v, want %v (score order)", key, d.Genres, want)
		}
		if fmt.Sprint(d.GenreScores) != fmt.Sprint(wantSc) {
			t.Errorf("%s genre_scores %v, want %v", key, d.GenreScores, wantSc)
		}
		if len(d.Genres) > 0 && d.GenreSource == "" {
			t.Errorf("%s: genres without genre_source", key)
		}
		t.Logf("%s %q: genres %v (%s, suggested %v), themes %v, audience %q, best_isbn %s", key, d.Title, d.Genres, d.GenreSource, d.GenreSuggested, d.Themes, d.Audience, d.BestISBN)
	}
	// Klara and the Sun: the builder's preferred ISBN (REVIEW M1).
	d, _ := ix.Work(ctx, "OL20883297W")
	if d.BestISBN != "9780593318171" {
		t.Errorf("Klara best_isbn %q", d.BestISBN)
	}
	// Some work has themes, and a children's book says "kids".
	var themed, kids int64
	ix.db.QueryRow("SELECT work FROM work_theme ORDER BY work LIMIT 1").Scan(&themed)
	ix.db.QueryRow("SELECT id FROM work WHERE audience IN ('children','ya','kids') ORDER BY id LIMIT 1").Scan(&kids)
	for _, id := range []int64{themed, kids} {
		ws, err := ix.fetch(ctx, []int64{id}, false)
		if err != nil || len(ws) != 1 {
			t.Fatalf("fetch %d: %v", id, err)
		}
		ix.finish(ctx, nil, false, ws)
		w := ws[0]
		if w.id == themed && len(w.Themes) == 0 {
			t.Errorf("work %d has no themes", themed)
		}
		if w.id == kids && w.Audience != "kids" {
			t.Errorf("work %d audience %q, want kids", kids, w.Audience)
		}
	}
	// An author-fallback genre is flagged as a suggestion.
	var sug int64
	ix.db.QueryRow("SELECT w.id FROM work w WHERE genre_src = 3 AND EXISTS (SELECT 1 FROM work_genre g WHERE g.work = w.id) ORDER BY w.id LIMIT 1").Scan(&sug)
	ws, _ := ix.fetch(ctx, []int64{sug}, false)
	ix.finish(ctx, nil, false, ws)
	if len(ws) != 1 || ws[0].GenreSource != "author" || !ws[0].GenreSuggested {
		t.Errorf("author-fallback genres not flagged: %+v", ws)
	}
}

// Stable ids: OL keys in every accepted form, BnF arks, and the round-4
// golden "ids" rows that this file can answer (research/round4-spec/golden_cases.tsv).
func TestStableIDs(t *testing.T) {
	ix := index256(t)
	ctx := context.Background()
	for _, k := range []string{"/works/OL41943074W", "OL41943074W", "41943074"} {
		if d, _ := ix.Work(ctx, k); d == nil || d.Key != "/works/OL41943074W" || d.RequestedKey != "" {
			t.Errorf("Work(%q) = %+v", k, d)
		}
	}
	// Every BnF-only work has its own ark as key, and the key resolves.
	var ark string
	var id int64
	ix.db.QueryRow("SELECT ark, id FROM work WHERE ol = 0 ORDER BY id LIMIT 1").Scan(&ark, &id)
	if d, _ := ix.Work(ctx, ark); d == nil || d.Key != ark || d.id != id {
		t.Errorf("ark %s: %+v", ark, d)
	}
	var dup int
	ix.db.QueryRow("SELECT count(*) - count(DISTINCT ark) FROM work WHERE ol = 0").Scan(&dup)
	if dup != 0 || len(ix.arkIDs) == 0 {
		t.Errorf("arks: %d shared, %d loaded", dup, len(ix.arkIDs))
	}
	for _, k := range []string{"/works/OL999999999W", "ark:/12148/cb00000000x", "", "nonsense"} {
		if ix.HasWork(k) || ix.LocalKey(k) != "" {
			t.Errorf("%q resolves locally", k)
		}
	}

	f, err := os.Open("../../research/round4-spec/golden_cases.tsv")
	if err != nil {
		t.Skip("golden cases not available")
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var pass, fail, skip int
	for sc.Scan() {
		c := strings.Split(sc.Text(), "\t")
		if len(c) < 12 || c[1] != "ids" || c[10] != "active" {
			continue
		}
		key, expect, target := c[2], c[4], c[5]
		got := ix.LocalKey(key)
		ok := false
		switch {
		case expect == "not_local":
			ok = got == ""
		case expect == "resolves_to" && target == "(one key per group)":
			ok = dup == 0
		case expect == "resolves_to":
			if got == "" {
				// Not in this file: a member key that needs work_alias (round-4
				// files), a work outside this tier, or an ark the round-4
				// builder picks differently.
				skip++
				t.Logf("skip %s %s: not in this file (work_alias %v)", c[0], key, ix.feat.WorkAlias)
				continue
			}
			ok = got == target
		default:
			continue
		}
		if ok {
			pass++
		} else {
			fail++
			t.Errorf("%s: %s %s %s, got %q", c[0], key, expect, target, got)
		}
	}
	t.Logf("golden ids rows: %d pass, %d fail, %d not answerable by this file", pass, fail, skip)
}

// A stale keystroke: the request context is cancelled, the search stops.
func TestSearchCancelled(t *testing.T) {
	ix := index256(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	t0 := time.Now()
	r, err := ix.Search(ctx, "the brothers karamazov dostoevsky", Options{})
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled search: %v, %v", r, err)
	}
	if d := time.Since(t0); d > 50*time.Millisecond {
		t.Errorf("cancelled search took %v", d)
	}
	// A deadline in the middle of a search also stops it.
	ctx, cancel2 := context.WithTimeout(context.Background(), time.Microsecond)
	defer cancel2()
	time.Sleep(time.Millisecond)
	if _, err := ix.Search(ctx, "harry potter", Options{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expired search: %v", err)
	}
}

// The round-4 spec's schema: work_alias, title_en/title_fr, year_kind,
// audience 'kids', isbn.part, genre scores and themes.
func TestRound4Schema(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "r4.db")
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath())
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`create table work(id integer primary key, ol integer, title text not null, subtitle text, authors text,
		  year integer, year_kind integer, cover integer, pages integer, pages_n integer, langs integer, form text,
		  audience text, fiction integer, edition_count integer, isbn_n integer, best_isbn integer, genre_src integer,
		  ark text, title_en text, title_fr text)`,
		`create table author(id integer primary key, ol integer, name text, name_fr text)`,
		`create table author_alt(author integer, name text, primary key(author, name)) without rowid`,
		`create table work_author(work integer, author integer, pos integer, primary key(work, pos)) without rowid`,
		`create table isbn(isbn13 integer primary key, work integer, pages integer, cover integer, lang integer, year integer, part text) without rowid`,
		`create table alt_title(work integer, title text, lang integer, primary key(work, title)) without rowid`,
		`create table work_alias(ol integer primary key, work integer not null) without rowid`,
		`create table genre(id integer primary key, name text, shelf text)`,
		`create table work_genre(work integer, genre integer, score integer, primary key(work, genre)) without rowid`,
		`create table theme(id integer primary key, name text)`,
		`create table work_theme(work integer, theme integer, primary key(work, theme)) without rowid`,
		`create virtual table work_fts using fts5(title, authors, content='', contentless_delete=0, detail=none,
		  columnsize=0, prefix='2 3', tokenize="unicode61 remove_diacritics 2")`,
		`insert into work values (1, 27448, 'The Lord of the Rings', null, 'J.R.R. Tolkien', 1954, null, 14625765, 1216, 40, 3, 'novel',
		  null, 1, 900, 2, 9780544003415, 1, null, null, 'Le Seigneur des anneaux')`,
		`insert into work values (2, 61982, 'Ὀδύσσεια', null, 'Homer', -700, 1, 0, 400, 10, 3, 'poetry',
		  null, 1, 500, 1, 9780140268867, 2, null, 'The Odyssey', null)`,
		`insert into work values (3, 0, 'Tenir debout', null, 'Mélissa Da Costa', 2021, 2, 0, 300, 1, 2, 'novel',
		  'kids', 1, 1, 1, 9782253251712, 4, 'ark:/12148/cb47529693c', null, null)`,
		`insert into author values (1, 26320, 'J.R.R. Tolkien', null), (2, 1, 'Homer', 'Homère'), (3, 0, 'Mélissa Da Costa', null)`,
		`insert into author_alt values (1, 'John Ronald Reuel Tolkien'), (2, 'Ὅμηρος'), (2, 'Omero')`,
		`insert into work_author values (1, 1, 1), (2, 2, 1), (3, 3, 1)`,
		`insert into isbn values (9780544003415, 1, 1216, 0, 1, 2012, null), (9782266282376, 1, 500, 0, 2, 2018, '2/3'),
		  (9780140268867, 2, 400, 0, 1, 1996, null), (9782253251712, 3, 300, 0, 2, 2022, null)`,
		`insert into alt_title values (2, 'The Odyssey', 1)`,
		`insert into work_alias values (27438, 1), (14933487, 1)`,
		`insert into genre values (1, 'Epic Fantasy', 'Fantasy'), (2, 'Classics', 'Literary'), (3, 'Epic Poetry', 'Poetry')`,
		`insert into work_genre values (1, 1, 50), (1, 2, 20), (2, 2, 10), (2, 3, 40)`,
		`insert into theme values (1, 'Quest'), (2, 'Friendship')`,
		`insert into work_theme values (1, 2), (1, 1)`,
		`insert into work_fts(rowid, title, authors) values (1, 'The Lord of the Rings', 'J.R.R. Tolkien John Ronald Reuel Tolkien'),
		  (2, 'Ὀδύσσεια The Odyssey', 'Homer Ὅμηρος Omero'), (3, 'Tenir debout', 'Mélissa Da Costa')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%v\n%s", err, s)
		}
	}
	db.Close()

	ix, err := Open(path, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	f := ix.Stats().Features
	if !f.WorkAlias || !f.ISBNPart || !f.GenreScore || !f.Themes || !f.AuthorAlt {
		t.Fatalf("features %+v", f)
	}
	ctx := context.Background()

	// A merged OL key (a part record of LotR) resolves to the work, and says so.
	d, err := ix.Work(ctx, "/works/OL27438W")
	if err != nil || d == nil || d.Key != "/works/OL27448W" || d.RequestedKey != "/works/OL27438W" {
		t.Fatalf("alias: %+v %v", d, err)
	}
	if d.TitleFR != "Le Seigneur des anneaux" || d.BestISBN != "9780544003415" || d.GenreSource != "work" {
		t.Errorf("LotR fields: %+v", d.Work)
	}
	if strings.Join(d.Genres, "|") != "Epic Fantasy|Classics" || strings.Join(d.Themes, "|") != "Quest|Friendship" {
		t.Errorf("LotR genres %v themes %v", d.Genres, d.Themes)
	}
	if ix.LocalKey("OL14933487W") != "/works/OL27448W" || ix.LocalKey("OL1W") != "" {
		t.Errorf("LocalKey via alias")
	}
	// Display fields of a switched title.
	r := top(t, ix, "the odyssey homer", Options{})
	if len(r.Works) == 0 || r.Works[0].Key != "/works/OL61982W" {
		t.Fatalf("odyssey: %+v", r)
	}
	w := r.Works[0]
	if w.TitleEN != "The Odyssey" || w.YearKind != "ancient" || strings.Join(w.Genres, "|") != "Epic Poetry|Classics" || w.GenreSource != "editions" {
		t.Errorf("odyssey fields: %+v", w)
	}
	// BnF-only work: ark key, Kids & YA, BnF genres source (no genres here).
	r = top(t, ix, "tenir debout", Options{})
	if len(r.Works) == 0 || r.Works[0].Key != "ark:/12148/cb47529693c" || r.Works[0].Audience != "kids" || r.Works[0].YearKind != "french_edition" {
		t.Fatalf("bnf-only: %+v", r.Works)
	}
	if d, _ := ix.Work(ctx, "ark:/12148/cb47529693c"); d == nil || d.RequestedKey != "" {
		t.Errorf("ark work: %+v", d)
	}
	// The volume of a book sold in parts.
	e, err := ix.ISBN(ctx, "9782266282376")
	if err != nil || e == nil || e.Edition.Part != "2/3" || e.Work.Key != "/works/OL27448W" {
		t.Errorf("isbn part: %+v %v", e, err)
	}
	// Alternative names: the full name is indexed, the surname ranks.
	r = top(t, ix, "lord of the rings tolkien", Options{})
	if len(r.Works) == 0 || !r.Works[0].Match.Exact || r.Works[0].Match.AuthorWords != 1 {
		t.Errorf("lotr tolkien: %+v", r.Works)
	}
}

// The author-name cache is shared by concurrent searches.
func TestConcurrentSearch(t *testing.T) {
	ix := index256(t)
	qs := []string{"the idiot dostoevsky", "dune herbert", "war and peace tolstoy", "harry potter rowling", "notes from underground dostoevsky", "l'etranger camus"}
	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				if _, err := ix.Search(context.Background(), qs[(g+i)%len(qs)], Options{}); err != nil {
					t.Error(err)
				}
			}
		}(g)
	}
	wg.Wait()
}

// Round-4 files group works by work.grp, which joins the volumes of a series
// ("Monstress, Vol. 1" … "Vol. 8"). Separate books of a series stay separate
// (owner, after round 3), so each volume keeps its own row.
func TestGroupKeepsVolumes(t *testing.T) {
	ix := index256(t)
	if !ix.feat.Groups {
		t.Skip("file has no work.grp")
	}
	r, err := ix.Search(context.Background(), "monstress", Options{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	vols := map[string]int{}
	for _, w := range r.Works {
		if strings.HasPrefix(w.Title, "Monstress, Vol.") {
			vols[VolumeOf(w.Title)]++
		}
	}
	if len(vols) < 2 {
		t.Errorf("monstress: volumes shown %v, want several", vols)
	}
	for v, n := range vols {
		if n > 1 {
			t.Errorf("volume %s shown %d times", v, n)
		}
	}
}

// The same text always gives the same answer (round 5: works were compared in
// the random order of a Go map; "rift" and "addiction" then changed their
// order from call to call).
func TestSameAnswerEveryTime(t *testing.T) {
	ix := index256(t)
	for _, q := range []string{"rift", "addiction", "quentin tarantino"} {
		first := ""
		for i := 0; i < 30; i++ {
			r, err := ix.Search(context.Background(), q, Options{})
			if err != nil {
				t.Fatal(err)
			}
			keys := ""
			for _, w := range r.Works {
				keys += w.Key + " "
			}
			if i == 0 {
				first = keys
			} else if keys != first {
				t.Errorf("%q: answer %d differs from the first", q, i+1)
				break
			}
		}
	}
}
