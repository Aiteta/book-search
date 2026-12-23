package bnf

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

// Schema of work/fr/bnf.db. bnf_editions holds kept French monographs (one row per record ARK);
// bnf_isbn lists every ISBN-13 of each kept record; bnf_dropped keeps what the filter removed,
// for audit.
const Schema = `
CREATE TABLE bnf_editions (
  ark        TEXT PRIMARY KEY,  -- record ARK
  frbnf      TEXT,
  isbn13     TEXT,              -- first valid ISBN-13 (NULL if none)
  isbns      TEXT,              -- JSON array of every valid ISBN-13
  title      TEXT NOT NULL,
  subtitle   TEXT,
  author     TEXT,              -- first author, "Forename Surname"
  author_id  TEXT,              -- BnF authority number
  publisher  TEXT,              -- 214 $c (not the printer) or 210 $c
  year       INTEGER,
  pages      INTEGER,           -- NULL if unknown
  pages_raw  TEXT,
  lang       TEXT,              -- 101 $a (first)
  langs      TEXT,              -- every 101 $a, space-separated
  orig_lang  TEXT,              -- 101 $c
  class      TEXT,              -- 686 $a as catalogued
  class_norm TEXT,              -- class mapped onto the 2008 list (NormClass; approximate for old codes)
  reading    INTEGER NOT NULL,  -- 1 if class_norm is a reading class
  work_ark   TEXT,              -- 500 $3 as an ARK
  series     TEXT,
  series_num TEXT,
  created    TEXT,              -- record creation date, YYYYMMDD
  status     TEXT,              -- full | sparse (heuristic)
  deposit_id TEXT,
  cover_refs INTEGER,
  source     TEXT NOT NULL      -- input file name
) WITHOUT ROWID;
CREATE TABLE bnf_dropped (
  ark TEXT PRIMARY KEY, isbn13 TEXT, reason TEXT, class TEXT, publisher TEXT, year INTEGER, title TEXT, source TEXT
) WITHOUT ROWID;
CREATE TABLE bnf_isbn (isbn13 TEXT NOT NULL, ark TEXT NOT NULL, PRIMARY KEY (isbn13, ark)) WITHOUT ROWID;
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);
`

// PostLoad builds the ISBN table and indexes once all rows are in.
const PostLoad = `
INSERT OR IGNORE INTO bnf_isbn SELECT j.value, e.ark FROM bnf_editions e, json_each(e.isbns) j;
CREATE INDEX bnf_editions_isbn13 ON bnf_editions(isbn13);
CREATE INDEX bnf_editions_class ON bnf_editions(class_norm);
CREATE INDEX bnf_editions_work ON bnf_editions(work_ark);
CREATE INDEX bnf_isbn_ark ON bnf_isbn(ark);
`

// Writer upserts editions inside one transaction. A later file wins for the same ARK, so
// the monthly files override the yearly set when loaded after it.
type Writer struct {
	tx                         *sql.Tx
	ins, insDrop, del, delDrop *sql.Stmt
}

// NewWriter prepares statements on tx.
func NewWriter(tx *sql.Tx) (*Writer, error) {
	w := &Writer{tx: tx}
	var err error
	prep := func(q string) *sql.Stmt {
		if err != nil {
			return nil
		}
		var s *sql.Stmt
		s, err = tx.Prepare(q)
		return s
	}
	w.ins = prep(`INSERT OR REPLACE INTO bnf_editions VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	w.insDrop = prep(`INSERT OR REPLACE INTO bnf_dropped VALUES (?,?,?,?,?,?,?,?)`)
	w.del = prep(`DELETE FROM bnf_editions WHERE ark = ?`)
	w.delDrop = prep(`DELETE FROM bnf_dropped WHERE ark = ?`)
	return w, err
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(i int) any {
	if i == 0 {
		return nil
	}
	return i
}

// Keep stores a kept edition (and removes an older dropped copy of the same ARK).
func (w *Writer) Keep(e *Edition, source string) error {
	isbns, _ := json.Marshal(e.ISBNs)
	if e.ISBNs == nil {
		isbns = []byte("[]")
	}
	langs := ""
	for i, l := range e.Langs {
		if i > 0 {
			langs += " "
		}
		langs += l
	}
	reading := 0
	if IsReading(e.Class) {
		reading = 1
	}
	if _, err := w.delDrop.Exec(e.ARK); err != nil {
		return err
	}
	_, err := w.ins.Exec(e.ARK, e.FRBNF, nullStr(e.ISBN13), string(isbns), e.Title, nullStr(e.Subtitle),
		nullStr(e.Author), nullStr(e.AuthorID), nullStr(e.Publisher), nullInt(e.Year), nullInt(e.Pages),
		nullStr(e.PagesRaw), nullStr(e.Lang), langs, nullStr(e.OrigLang), nullStr(e.Class), nullStr(NormClass(e.Class)), reading,
		nullStr(e.WorkARK), nullStr(e.Series), nullStr(e.SeriesNum), nullStr(e.Created), e.Status,
		nullStr(e.DepositID), e.CoverRefs, source)
	if err != nil {
		return fmt.Errorf("insert %s: %w", e.ARK, err)
	}
	return nil
}

// Drop records a filtered-out edition (and removes an older kept copy of the same ARK).
func (w *Writer) Drop(e *Edition, reason, source string) error {
	if _, err := w.del.Exec(e.ARK); err != nil {
		return err
	}
	_, err := w.insDrop.Exec(e.ARK, nullStr(e.ISBN13), reason, nullStr(e.Class), nullStr(e.Publisher), nullInt(e.Year), e.Title, source)
	return err
}
