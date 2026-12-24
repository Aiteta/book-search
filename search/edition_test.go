package search

import (
	"context"
	"database/sql"
	"net/url"
	"path/filepath"
	"testing"
)

// editionFile writes a small lookup file: one translated book with several
// editions, and returns it opened.
func editionFile(t *testing.T, isbnTable string, rows ...string) *Index {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ed.db")
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath())
	if err != nil {
		t.Fatal(err)
	}
	stmts := append([]string{
		`create table work(id integer primary key, ol integer, title text not null, authors text, year integer, cover integer,
		  pages integer, langs integer, best_isbn integer, title_en text, title_fr text)`,
		isbnTable,
		`create virtual table work_fts using fts5(title, authors, content='', contentless_delete=0, detail=none,
		  columnsize=0, prefix='2 3', tokenize="unicode61 remove_diacritics 2")`,
		`insert into work values (1, 10, 'La Peste', 'Albert Camus', 1947, 5, 278, 3, 9782070360420, 'The Plague', null)`,
		`insert into work_fts(rowid, title, authors) values (1, 'La Peste The Plague', 'Albert Camus')`,
	}, rows...)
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
	t.Cleanup(func() { ix.Close() })
	return ix
}

func TestEditionIn(t *testing.T) {
	ix := editionFile(t,
		`create table isbn(isbn13 integer primary key, work integer, pages integer, cover integer, lang integer, year integer, part text) without rowid`,
		`insert into isbn values
		  (9782070360420, 1, 279, 7, 2, 1972, null),
		  (9780075536499, 1, 278, 8, 1, 1965, null),
		  (9780679720218, 1, 308, 9, 1, 1991, null),
		  (9780141185132, 1, 278, 0, 1, 2010, null),
		  (9780307827807, 1, null, 9, 1, 2012, null),
		  (9780140180206, 1, 278, 9, 1, 2020, '1/2')`)
	ctx := context.Background()
	for _, c := range []struct{ key, lang, want string }{
		{"/works/OL10W", "en", "9780075536499"}, // pages, a cover, closest to 278; the part and the one without a cover lose
		{"/works/OL10W", "fr", "9782070360420"},
		{"/works/OL10W", "de", ""}, // a language the file doesn't know
		{"/works/OL10W", "", ""},
		{"/works/OL99W", "en", ""}, // no such work
	} {
		e, err := ix.EditionIn(ctx, c.key, c.lang)
		if err != nil {
			t.Fatalf("%s %s: %v", c.key, c.lang, err)
		}
		got := ""
		if e != nil {
			got = e.ISBN13
		}
		if got != c.want {
			t.Errorf("EditionIn(%s, %q) = %q, want %q", c.key, c.lang, got, c.want)
		}
	}
	if e, _ := ix.EditionIn(ctx, "/works/OL10W", "en"); e.Pages != 278 || e.PagesSource != "edition" || e.CoverID != 8 {
		t.Errorf("edition %+v", e)
	}
}

// A file whose isbn table has no languages answers nothing rather than
// failing.
func TestEditionInWithoutLanguages(t *testing.T) {
	ix := editionFile(t, `create table isbn(isbn13 integer primary key, work integer, pages integer, cover integer) without rowid`,
		`insert into isbn values (9780075536499, 1, 278, 8)`)
	if e, err := ix.EditionIn(context.Background(), "/works/OL10W", "en"); e != nil || err != nil {
		t.Errorf("got %+v, %v", e, err)
	}
}
