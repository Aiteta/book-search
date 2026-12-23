// ingest-fr loads the French inputs into staging SQLite files:
//
//	work/fr/bnf.db    bnf_editions (+ bnf_isbn, bnf_dropped) from the BnF "BNF Livres" UNIMARC files
//	work/fr/paris.db  paris_isbn from the Paris libraries catalogue CSV
//
// Each file is built as <name>.new and renamed over the old one, so a rerun gives the same
// result and a failed run keeps the previous file.
//
//	ingest-fr -retro dumps/bnf/retro-2025 -monthly dumps/bnf/monthly -paris dumps/paris/x.csv -out work/fr
package main

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Aiteta/book-search/builder/internal/bnf"
	"github.com/Aiteta/book-search/builder/internal/paris"
)

func main() {
	retro := flag.String("retro", "", "directory of yearly BNF Livres UNIMARC UTF-8 files (P174_*)")
	monthly := flag.String("monthly", "", "directory of monthly mon_livres_YYMM_utf8.not files")
	parisCSV := flag.String("paris", "", "Paris catalogue CSV export")
	out := flag.String("out", "work/fr", "output directory")
	flag.Parse()
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	if *retro != "" || *monthly != "" {
		files, err := bnfFiles(*retro, *monthly)
		if err != nil {
			log.Fatal(err)
		}
		if err := build(filepath.Join(*out, "bnf.db"), func(db *sql.DB) error { return ingestBnF(db, files) }); err != nil {
			log.Fatal(err)
		}
	}
	if *parisCSV != "" {
		if err := build(filepath.Join(*out, "paris.db"), func(db *sql.DB) error { return ingestParis(db, *parisCSV) }); err != nil {
			log.Fatal(err)
		}
	}
}

// build creates path+".new", runs fill, then renames it over path.
func build(path string, fill func(*sql.DB) error) error {
	tmp := path + ".new"
	for _, p := range []string{tmp, tmp + "-journal", tmp + "-wal", tmp + "-shm"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	db, err := sql.Open("sqlite", tmp+"?_pragma=journal_mode(OFF)&_pragma=synchronous(OFF)")
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	if err := fill(db); err != nil {
		db.Close()
		return err
	}
	if _, err := db.Exec("VACUUM"); err != nil {
		return err
	}
	if err := db.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

var retroNum = regexp.MustCompile(`P174_(\d+)_`)

// bnfFiles lists the yearly files in numeric order, then the monthly files in date order.
func bnfFiles(retro, monthly string) ([]string, error) {
	var files []string
	if retro != "" {
		m, err := filepath.Glob(filepath.Join(retro, "P174_*_*.Unimarc_2709.UTF8"))
		if err != nil {
			return nil, err
		}
		n := func(p string) int {
			x, _ := strconv.Atoi(retroNum.FindStringSubmatch(filepath.Base(p))[1])
			return x
		}
		sort.Slice(m, func(i, j int) bool { return n(m[i]) < n(m[j]) })
		files = append(files, m...)
	}
	if monthly != "" {
		m, err := filepath.Glob(filepath.Join(monthly, "mon_livres_[0-9][0-9][0-9][0-9]_utf8.not"))
		if err != nil {
			return nil, err
		}
		sort.Strings(m)
		files = append(files, m...)
	}
	if len(files) == 0 {
		return nil, errors.New("no BnF input files found")
	}
	return files, nil
}

type counts struct {
	records, parseErrors, notMonograph, notFrench, noTitle, kept, keptISBN, keptPages int
	dropped                                                                           map[string]int
}

func ingestBnF(db *sql.DB, files []string) error {
	if _, err := db.Exec(bnf.Schema); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	w, err := bnf.NewWriter(tx)
	if err != nil {
		return err
	}
	total := counts{dropped: map[string]int{}}
	meta := map[string]string{"built": time.Now().UTC().Format(time.RFC3339),
		"attribution": "Données bibliographiques : Bibliothèque nationale de France (Bibliographie nationale française – Livres), Licence Ouverte"}
	fmt.Printf("%-42s %9s %7s %8s %8s %9s %8s\n", "file", "records", "errors", "not mono", "not fre", "kept", "dropped")
	for _, path := range files {
		c, err := ingestFile(w, path)
		if err != nil {
			return err
		}
		nd := 0
		for k, v := range c.dropped {
			total.dropped[k] += v
			nd += v
		}
		fmt.Printf("%-42s %9d %7d %8d %8d %9d %8d\n", filepath.Base(path), c.records, c.parseErrors, c.notMonograph, c.notFrench, c.kept, nd)
		total.records += c.records
		total.parseErrors += c.parseErrors
		total.notMonograph += c.notMonograph
		total.notFrench += c.notFrench
		total.noTitle += c.noTitle
		total.kept += c.kept
		if fi, err := os.Stat(path); err == nil {
			meta["source:"+filepath.Base(path)] = fmt.Sprintf("%d bytes, %d records, %d parse errors", fi.Size(), c.records, c.parseErrors)
		}
	}
	if err := writeMeta(tx, meta); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if _, err := db.Exec(bnf.PostLoad); err != nil {
		return err
	}
	var rows, withISBN, withPages, reading, isbns, sparse int
	db.QueryRow(`SELECT count(*), count(isbn13), count(pages), sum(reading), sum(status='sparse') FROM bnf_editions`).Scan(&rows, &withISBN, &withPages, &reading, &sparse)
	db.QueryRow(`SELECT count(*) FROM bnf_isbn`).Scan(&isbns)
	fmt.Printf("\ntotal records %d, parse errors %d (%.4f%%), not printed monograph %d, not French %d, no title %d\n",
		total.records, total.parseErrors, 100*float64(total.parseErrors)/float64(max(total.records, 1)), total.notMonograph, total.notFrench, total.noTitle)
	fmt.Printf("dropped: %v\n", total.dropped)
	fmt.Printf("bnf_editions %d distinct records (later files replace earlier ones): with ISBN %d, with pages %d, reading class %d, sparse %d; bnf_isbn %d\n",
		rows, withISBN, withPages, reading, sparse, isbns)
	return nil
}

func ingestFile(w *bnf.Writer, path string) (counts, error) {
	c := counts{dropped: map[string]int{}}
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	src := filepath.Base(path)
	rd := bnf.NewReader(f)
	for {
		rec, err := rd.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(err, bnf.ErrSkip) {
				c.records++
				c.parseErrors++
				if c.parseErrors <= 5 {
					log.Printf("%s: %v", src, err)
				}
				continue
			}
			return c, err
		}
		c.records++
		e := bnf.FromRecord(rec)
		switch {
		case !e.IsMonograph():
			c.notMonograph++
			continue
		case !e.IsFrench():
			c.notFrench++
			continue
		case e.Title == "" || e.ARK == "":
			c.noTitle++
			continue
		}
		if reason := bnf.DropReason(e); reason != "" {
			c.dropped[reason]++
			if err := w.Drop(e, reason, src); err != nil {
				return c, err
			}
			continue
		}
		c.kept++
		if err := w.Keep(e, src); err != nil {
			return c, err
		}
	}
	return c, nil
}

func ingestParis(db *sql.DB, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	rows, st, err := paris.Load(f)
	if err != nil {
		return err
	}
	if _, err := db.Exec(paris.Schema); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if err := paris.Write(tx, rows); err != nil {
		return err
	}
	fi, _ := f.Stat()
	if err := writeMeta(tx, map[string]string{
		"built":       time.Now().UTC().Format(time.RFC3339),
		"source":      fmt.Sprintf("%s, %d bytes, %d rows", filepath.Base(path), fi.Size(), st.Rows),
		"attribution": "Ville de Paris, bibliothèques de prêt, « Tous les documents des bibliothèques de prêt », ODbL",
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	fmt.Printf("paris: %d CSV rows (%d unreadable), %d printed books, %d with an ISBN; %d distinct ISBN-13s, %d with pages; loans 2024 %d, 2025 %d\n",
		st.Rows, st.BadRows, st.Books, st.BooksWithISBN, st.ISBNs, st.WithPages, st.Loans2024, st.Loans2025)
	type kv struct {
		k string
		v int
	}
	var ts []kv
	for k, v := range st.ByType {
		ts = append(ts, kv{k, v})
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].v > ts[j].v })
	for _, t := range ts {
		fmt.Printf("  %-40s %d\n", t.k, t.v)
	}
	return nil
}

// writeMeta inserts key/value pairs in key order, so reruns give identical tables.
func writeMeta(tx *sql.Tx, m map[string]string) error {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, err := tx.Exec(`INSERT INTO meta VALUES (?,?)`, k, m[k]); err != nil {
			return err
		}
	}
	return nil
}
