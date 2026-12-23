// Package paris loads the City of Paris lending-libraries catalogue ("Tous les documents des
// bibliothèques de prêt", ODbL) into a table keyed by ISBN-13: loans 2024-25, copies, pages, type.
package paris

import (
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/bnf"
)

// Schema of work/fr/paris.db.
const Schema = `
CREATE TABLE paris_isbn (
  isbn13     TEXT PRIMARY KEY,
  notices    INTEGER NOT NULL,  -- catalogue records carrying this ISBN
  loans_2024 INTEGER NOT NULL,
  loans_2025 INTEGER NOT NULL,
  copies     INTEGER NOT NULL,  -- nombre_d_exemplaires, summed over records
  branches   INTEGER NOT NULL,  -- nombre_de_localisations, summed over records
  pages      INTEGER,           -- from "format", largest over records; NULL if unknown
  type       TEXT,              -- libelle_v_smart_et_webopac of the record with most copies
  lang       TEXT,
  title      TEXT,
  author     TEXT,
  year       INTEGER,
  category   TEXT,              -- categorie_statistique_1 (shelving: "LFRA Litterature francaise")
  notice_ids TEXT               -- space-separated ndeg_de_notice
) WITHOUT ROWID;
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);
`

// IsBook reports a printed-book document type (adult, youth and teen books, comics, foreign
// language and large print, new-arrival shelves). Audio books, DVDs, scores, games and
// periodicals are left out.
func IsBook(t string) bool {
	switch {
	case strings.HasPrefix(t, "Livre sonore"), strings.HasPrefix(t, "Livres et périodiques"):
		return false
	case strings.HasPrefix(t, "Livre"), strings.HasPrefix(t, "Bande dessinée"), strings.HasPrefix(t, "BD "):
		return true
	case t == "Nouveauté", t == "Nouveauté jeunesse":
		return true
	}
	return false
}

// Row is one aggregated ISBN.
type Row struct {
	ISBN13                         string
	Notices, Loans2024, Loans2025  int
	Copies, Branches, Pages, Year  int
	Type, Lang, Title, Author, Cat string
	NoticeIDs                      []string
	bestCopies                     int
}

// Stats counts what Load saw.
type Stats struct {
	Rows, BadRows, Books, BooksWithISBN, ISBNs, WithPages, Loans2024, Loans2025 int
	ByType                                                                      map[string]int
}

var isbnSplit = regexp.MustCompile(`[;,]`)
var yearRe = regexp.MustCompile(`\b(1[5-9]\d\d|20\d\d)\b`)

// Load reads the CSV export (';'-separated, header row) and returns one Row per ISBN-13.
func Load(r io.Reader) (map[string]*Row, Stats, error) {
	st := Stats{ByType: map[string]int{}}
	cr := csv.NewReader(r)
	cr.Comma = ';'
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true
	head, err := cr.Read()
	if err != nil {
		return nil, st, err
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.TrimPrefix(h, "\ufeff")] = i
	}
	need := []string{"ndeg_de_notice", "isbn", "ean", "langue", "titre", "date", "format", "auteur_nom",
		"auteur_prenom", "libelle_v_smart_et_webopac", "nombre_de_localisations", "nombre_de_prets_2024",
		"nombre_de_prets_2025", "nombre_d_exemplaires", "categorie_statistique_1"}
	for _, n := range need {
		if _, ok := col[n]; !ok {
			return nil, st, fmt.Errorf("column %q missing", n)
		}
	}
	out := map[string]*Row{}
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		st.Rows++
		if err != nil || len(rec) < len(head) {
			st.BadRows++
			continue
		}
		get := func(n string) string { return strings.TrimSpace(rec[col[n]]) }
		typ := get("libelle_v_smart_et_webopac")
		if !IsBook(typ) {
			continue
		}
		st.Books++
		var isbns []string
		seen := map[string]bool{}
		for _, s := range isbnSplit.Split(get("isbn")+";"+get("ean"), -1) {
			if i := bnf.ISBN13(s); i != "" && !seen[i] {
				seen[i] = true
				isbns = append(isbns, i)
			}
		}
		if len(isbns) == 0 {
			continue
		}
		st.BooksWithISBN++
		st.ByType[typ]++
		l24, l25 := num(get("nombre_de_prets_2024")), num(get("nombre_de_prets_2025"))
		copies, branches := num(get("nombre_d_exemplaires")), num(get("nombre_de_localisations"))
		pages := bnf.Pages(get("format"))
		title := strings.TrimSpace(strings.SplitN(get("titre"), " | ", 2)[0])
		author := strings.TrimSpace(get("auteur_prenom") + " " + get("auteur_nom"))
		year := 0
		if m := yearRe.FindString(get("date")); m != "" {
			year, _ = strconv.Atoi(m)
		}
		for _, i := range isbns {
			row := out[i]
			if row == nil {
				row = &Row{ISBN13: i, bestCopies: -1}
				out[i] = row
			}
			row.Notices++
			row.Loans2024 += l24
			row.Loans2025 += l25
			row.Copies += copies
			row.Branches += branches
			if pages > row.Pages {
				row.Pages = pages
			}
			row.NoticeIDs = append(row.NoticeIDs, get("ndeg_de_notice"))
			if copies > row.bestCopies {
				row.bestCopies = copies
				row.Type, row.Lang, row.Title, row.Author, row.Cat = typ, get("langue"), title, author, get("categorie_statistique_1")
				row.Year = year
			}
		}
	}
	st.ISBNs = len(out)
	for _, r := range out {
		if r.Pages > 0 {
			st.WithPages++
		}
		st.Loans2024 += r.Loans2024
		st.Loans2025 += r.Loans2025
	}
	return out, st, nil
}

// num reads "12" or "12.0"; anything else is 0.
func num(s string) int {
	if s == "" {
		return 0
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int(f)
}

// Write inserts rows (sorted by ISBN) into paris_isbn inside tx.
func Write(tx *sql.Tx, rows map[string]*Row) error {
	ins, err := tx.Prepare(`INSERT INTO paris_isbn VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer ins.Close()
	keys := make([]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r := rows[k]
		var pages, year any
		if r.Pages > 0 {
			pages = r.Pages
		}
		if r.Year > 0 {
			year = r.Year
		}
		if _, err := ins.Exec(r.ISBN13, r.Notices, r.Loans2024, r.Loans2025, r.Copies, r.Branches, pages,
			r.Type, r.Lang, r.Title, r.Author, year, r.Cat, strings.Join(r.NoticeIDs, " ")); err != nil {
			return err
		}
	}
	return nil
}
