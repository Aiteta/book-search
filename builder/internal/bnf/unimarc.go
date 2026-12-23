package bnf

import (
	"strconv"
	"strings"
)

// Edition is the flat view of one BnF UNIMARC record that the builder needs.
type Edition struct {
	ARK       string   // record ARK, "ark:/12148/cb47521717m"
	FRBNF     string   // 001
	ISBN13    string   // first valid ISBN (010 $a, then 073 $a), normalised to ISBN-13
	ISBNs     []string // every valid ISBN-13 of the record, de-duplicated, first = ISBN13
	Title     string   // 200 $a (+ $h part number, $i part title)
	Subtitle  string   // 200 $e (first)
	Author    string   // first 700, else 701, else 710; "Forename Surname"
	AuthorID  string   // BnF authority number of that author (7xx $3)
	Publisher string   // 214 $c with ind2 != 3 (not the printer), else 210 $c
	Printer   string   // 214 $c with ind2 = 3, else 210 $g
	Year      int      // 100 date 1, else first year in 214/210 $d
	PagesRaw  string   // 215 $a
	Pages     int      // parsed from 215 $a, 0 = unknown
	Lang      string   // 101 $a (first)
	Langs     []string // every 101 $a
	OrigLang  string   // 101 $c (original language of a translation)
	Class     string   // 686 $a, BNF classification ("803" novels, "805" comics, "AE" …)
	WorkARK   string   // 500 $3 as an ARK, "ark:/12148/cb20032229n"
	Series    string   // 225 $a
	SeriesNum string   // 225 $v
	Created   string   // 100 entry date, YYYYMMDD
	Status    string   // "full" or "sparse" (heuristic, see statusOf)
	Leader05  string   // record status letter (n new, c corrected)
	TypeLevel string   // leader/06-07, "am" = printed monograph
	DepositID string   // 021 $b, legal deposit number ("DLE-20240723-47767")
	CoverRefs int      // number of 856 "Première de couverture" references (internal ids, not URLs)
}

// IsMonograph reports a printed-text monograph (leader/06 'a', leader/07 'm').
func (e *Edition) IsMonograph() bool { return e.TypeLevel == "am" }

// IsFrench reports a record with French among its 101 $a languages.
func (e *Edition) IsFrench() bool {
	for _, l := range e.Langs {
		if l == "fre" {
			return true
		}
	}
	return false
}

// FromRecord builds an Edition from a parsed UNIMARC record.
func FromRecord(r *Record) *Edition {
	e := &Edition{}
	if len(r.Leader) >= 18 {
		e.Leader05 = r.Leader[5:6]
		e.TypeLevel = r.Leader[6:8]
	}
	if f := r.First("001"); f != nil {
		e.FRBNF = strings.TrimSpace(f.Data)
	}
	if f := r.First("003"); f != nil {
		if i := strings.Index(f.Data, "ark:/"); i >= 0 {
			e.ARK = strings.TrimSpace(f.Data[i:])
		}
	}
	if e.ARK == "" && len(e.FRBNF) >= 13 && strings.HasPrefix(e.FRBNF, "FRBNF") {
		e.ARK = ArkFromID(e.FRBNF[5:13])
	}

	// ISBNs: 010 $a (valid ones; $z holds wrong ISBNs), then 073 $a (EAN).
	seen := map[string]bool{}
	add := func(s string) {
		if i := ISBN13(s); i != "" && !seen[i] {
			seen[i] = true
			e.ISBNs = append(e.ISBNs, i)
		}
	}
	for _, f := range r.All("010") {
		for _, v := range f.Subs('a') {
			add(v)
		}
	}
	for _, f := range r.All("073") {
		for _, v := range f.Subs('a') {
			add(v)
		}
	}
	if len(e.ISBNs) > 0 {
		e.ISBN13 = e.ISBNs[0]
	}

	if f := r.First("200"); f != nil {
		t := clean(f.Sub('a'))
		for _, s := range f.Subfields {
			if s.Code == 'h' || s.Code == 'i' {
				if strings.HasSuffix(t, ".") {
					t += " " + clean(s.Value)
				} else {
					t += ". " + clean(s.Value)
				}
			}
		}
		e.Title = strings.TrimSpace(t)
		e.Subtitle = clean(f.Sub('e'))
	}

	e.Author, e.AuthorID = firstAuthor(r)

	for _, f := range r.All("214") {
		if f.Ind2 == '3' { // manufacturer (printer)
			if e.Printer == "" {
				e.Printer = clean(f.Sub('c'))
			}
			continue
		}
		if c := f.Sub('c'); c != "" && e.Publisher == "" {
			e.Publisher = clean(c)
		}
		if e.Year == 0 {
			e.Year = yearFrom(f.Sub('d'))
		}
	}
	for _, f := range r.All("210") {
		if c := f.Sub('c'); c != "" && e.Publisher == "" {
			e.Publisher = clean(c)
		}
		if g := f.Sub('g'); g != "" && e.Printer == "" {
			e.Printer = clean(g)
		}
		if y := yearFrom(f.Sub('d')); y != 0 && e.Year == 0 {
			e.Year = y
		}
	}
	if f := r.First("100"); f != nil {
		a := f.Sub('a')
		if len(a) >= 8 {
			e.Created = a[:8]
		}
		if len(a) >= 13 {
			if y, err := strconv.Atoi(a[9:13]); err == nil && y >= 1450 && y <= 2100 {
				e.Year = y // 100 date 1 is the coded publication date: prefer it
			}
		}
	}

	if f := r.First("215"); f != nil {
		e.PagesRaw = clean(f.Sub('a'))
		e.Pages = Pages(e.PagesRaw)
	}
	for _, f := range r.All("101") {
		for _, v := range f.Subs('a') {
			v = strings.TrimSpace(v)
			if e.Lang == "" {
				e.Lang = v
			}
			e.Langs = append(e.Langs, v)
		}
		if c := f.Sub('c'); c != "" && e.OrigLang == "" {
			e.OrigLang = strings.TrimSpace(c)
		}
	}
	for _, f := range r.All("686") {
		if a := strings.TrimSpace(f.Sub('a')); a != "" {
			e.Class = a
			break
		}
	}
	for _, f := range r.All("500") {
		if id := strings.TrimSpace(f.Sub('3')); id != "" {
			e.WorkARK = ArkFromID(id)
			break
		}
	}
	if f := r.First("225"); f != nil {
		e.Series = clean(f.Sub('a'))
		e.SeriesNum = clean(f.Sub('v'))
	}
	if f := r.First("021"); f != nil {
		e.DepositID = strings.TrimSpace(f.Sub('b'))
	}
	for _, f := range r.All("856") {
		if strings.Contains(f.Sub('b'), "couverture") && strings.HasPrefix(f.Sub('b'), "Premi") {
			e.CoverRefs++
		}
	}
	e.Status = statusOf(r)
	return e
}

// statusOf: the UNIMARC files do not carry the catalogue's sparse/pending/validated status.
// Sparse records fetched from SRU (2026-12-18) had neither a 686 class nor a 930 copy field, while
// validated ones had 930 on every record. So: no 686 and no 930 means "sparse". A heuristic.
func statusOf(r *Record) string {
	if r.First("686") == nil && r.First("930") == nil {
		return "sparse"
	}
	return "full"
}

func firstAuthor(r *Record) (name, id string) {
	for _, tag := range []string{"700", "701"} {
		for _, f := range r.All(tag) {
			sur, fore := clean(f.Sub('a')), clean(f.Sub('b'))
			if sur == "" {
				continue
			}
			if fore != "" {
				return fore + " " + sur, f.Sub('3')
			}
			return sur, f.Sub('3')
		}
	}
	for _, f := range r.All("710") {
		if a := clean(f.Sub('a')); a != "" {
			return a, f.Sub('3')
		}
	}
	return "", ""
}

const noidAlphabet = "0123456789bcdfghjkmnpqrstvwxz"

// ArkFromID turns a BnF record number (8 digits, as in FRBNF47521717 or an authority 7xx/500 $3)
// into its ARK, adding the NOID check character: "47521717" -> "ark:/12148/cb47521717m".
func ArkFromID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) < 8 {
		return ""
	}
	id = id[:8]
	for i := 0; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			return ""
		}
	}
	s := "cb" + id
	sum := 0
	for i := 0; i < len(s); i++ {
		sum += (i + 1) * strings.IndexByte(noidAlphabet, s[i])
	}
	return "ark:/12148/" + s + string(noidAlphabet[sum%29])
}
