package stage

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync/atomic"

	"unicode/utf8"

	"github.com/Aiteta/book-search/builder/internal/clean"
	"github.com/Aiteta/book-search/builder/internal/dedupe"
	"github.com/Aiteta/book-search/builder/internal/rules/firstyear"
)

// Language bits.
const (
	LangEng   = 1
	LangFre   = 2
	LangOther = 4
)

type edJSON struct {
	Key            string          `json:"key"`
	Works          json.RawMessage `json:"works"`
	Languages      json.RawMessage `json:"languages"`
	Title          json.RawMessage `json:"title"`
	TitlePrefix    json.RawMessage `json:"title_prefix"`
	Subtitle       json.RawMessage `json:"subtitle"`
	NumberOfPages  json.RawMessage `json:"number_of_pages"`
	Pagination     json.RawMessage `json:"pagination"`
	PublishDate    json.RawMessage `json:"publish_date"`
	PhysicalFormat json.RawMessage `json:"physical_format"`
	Publishers     json.RawMessage `json:"publishers"`
	ISBN13         json.RawMessage `json:"isbn_13"`
	ISBN10         json.RawMessage `json:"isbn_10"`
	Covers         json.RawMessage `json:"covers"`
	Authors        json.RawMessage `json:"authors"`
	Subjects       json.RawMessage `json:"subjects"`
	Genres         json.RawMessage `json:"genres"`
	ByStatement    json.RawMessage `json:"by_statement"`
	Contributors   json.RawMessage `json:"contributors"`
	TranslatedFrom json.RawMessage `json:"translated_from"`
	TranslationOf  json.RawMessage `json:"translation_of"`
	SourceRecords  json.RawMessage `json:"source_records"`
}

// cutUTF8 cuts s to at most n bytes on a UTF-8 boundary.
func cutUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// libSource: source_records has a library ("marc:") or scan ("ia:") record.
func libSource(raw json.RawMessage) bool {
	for _, x := range Strs(raw) {
		if strings.HasPrefix(x, "marc:") || strings.HasPrefix(x, "ia:") {
			return true
		}
	}
	return false
}

// contributors: [{"role": ..., "name": ...}] -> "role\x1ename\x1f..." ("" when none).
func contributors(raw json.RawMessage) string {
	var cs []struct {
		Role json.RawMessage `json:"role"`
		Name json.RawMessage `json:"name"`
	}
	if json.Unmarshal(raw, &cs) != nil {
		return ""
	}
	var out []string
	for _, c := range cs {
		n := Str(c.Name)
		if n == "" {
			continue
		}
		out = append(out, cutUTF8(Str(c.Role), 60)+"\x1e"+cutUTF8(n, 120))
		if len(out) >= 10 {
			break
		}
	}
	return strings.Join(out, "\x1f")
}

// Edition flags of the year rule (firstyear.Edition) for editions in other languages (edo.db).
const (
	EdoSource = 1 // source_records has marc: or ia:
	EdoISBN   = 2 // has an ISBN
	EdoAnachr = 4 // firstyear.Anachronic
)

// EditionStats are counted while staging editions.
type EditionStats struct {
	Read, Bad, Deleted, NoWork, OtherLang, Kept, ISBNRows, ISBNBad, Pages, PagesFromPagination int64
}

// LangBits maps Open Library language keys to bits.
func LangBits(keys []string) int {
	b := 0
	for _, k := range keys {
		switch k {
		case "/languages/eng":
			b |= LangEng
		case "/languages/fre":
			b |= LangFre
		default:
			b |= LangOther
		}
	}
	return b
}

// StageEditions streams the editions dump into four files: ed (one row per kept edition),
// ed_isbn (isbn13, ed, work), ed_subj (ed, subjects) and edo (work, year, flags, mk): the editions
// in other languages, kept only as a compact tuple for the first-published-year rule. Only editions
// in English, French or with no language are kept in full; work keys are resolved through redirects.
func StageEditions(path, dir string, keys *Keys, maxYear int) (*EditionStats, error) {
	edDB, err := OpenWrite(dir + "/ed.db")
	if err != nil {
		return nil, err
	}
	defer edDB.Close()
	isDB, err := OpenWrite(dir + "/ed_isbn.db")
	if err != nil {
		return nil, err
	}
	defer isDB.Close()
	suDB, err := OpenWrite(dir + "/ed_subj.db")
	if err != nil {
		return nil, err
	}
	defer suDB.Close()
	oDB, err := OpenWrite(dir + "/edo.db")
	if err != nil {
		return nil, err
	}
	defer oDB.Close()
	if _, err := oDB.Exec(`create table edo(work integer, year integer, flags integer, mk text)`); err != nil {
		return nil, err
	}
	if _, err := edDB.Exec(`create table ed(id integer, work integer, lang integer, title text, prefix text, subtitle text,
			pages integer, fmt integer, year integer, cover integer, publisher text, author integer, isbns text,
			src integer, bs text, contrib text, authors text, tr integer, fmtraw text)`); err != nil {
		return nil, err
	}
	if _, err := isDB.Exec(`create table ed_isbn(isbn integer, ed integer, work integer)`); err != nil {
		return nil, err
	}
	if _, err := suDB.Exec(`create table ed_subj(ed integer, subj text)`); err != nil {
		return nil, err
	}
	insE := NewInserter(edDB, "ed", 19)
	insO := NewInserter(oDB, "edo", 4)
	insI := NewInserter(isDB, "ed_isbn", 3)
	insS := NewInserter(suDB, "ed_subj", 2)
	var st EditionStats
	read, err := Lines(path, 0, func(_ int, lines [][]byte) {
		var rowsE, rowsI, rowsS, rowsO []any
		var bad, del, nowork, other, kept, isbnRows, isbnBad, pg, pgp int64
		for _, l := range lines {
			_, _, js, ok := Fields(l)
			if !ok {
				bad++
				continue
			}
			var e edJSON
			if json.Unmarshal(js, &e) != nil {
				bad++
				continue
			}
			id := KeyNum(e.Key)
			if id == 0 {
				bad++
				continue
			}
			if keys.Deleted('M', id) {
				del++
				continue
			}
			lang := LangBits(Refs(e.Languages))
			var work uint32
			if ws := Refs(e.Works); len(ws) > 0 {
				work = keys.Resolve('W', KeyNum(ws[0]))
			}
			if lang != 0 && lang&(LangEng|LangFre) == 0 {
				other++
				if work != 0 {
					y := clean.Year(Str(e.PublishDate), maxYear)
					fl := 0
					if libSource(e.SourceRecords) {
						fl |= EdoSource
					}
					var xs []string
					for _, x := range append(Strs(e.ISBN13), Strs(e.ISBN10)...) {
						if n := clean.ISBN13(x); n != 0 {
							xs = append(xs, strconv.FormatInt(n, 10))
						}
					}
					if len(xs) > 0 {
						fl |= EdoISBN
					}
					if firstyear.Anachronic(y, xs) {
						fl |= EdoAnachr
					}
					if y > 0 {
						rowsO = append(rowsO, work, y, fl, nullStr(dedupe.MainKey(Str(e.Title))))
					}
				}
				continue
			}
			if work == 0 {
				nowork++
				continue
			}
			kept++
			fm := clean.Format(Str(e.PhysicalFormat))
			pages := 0
			if fm != clean.FmtNoPages {
				np := Int(e.NumberOfPages)
				pages = clean.Pages(np, Str(e.Pagination))
				if pages > 0 {
					pg++
					if !(np >= clean.MinPages && np <= clean.MaxPages) {
						pgp++
					}
				}
			}
			var cover int64
			for _, c := range Ints(e.Covers) {
				if c > 0 {
					cover = c
					break
				}
			}
			var author uint32
			var allAuthors []string
			for _, k := range Refs(e.Authors) {
				if a := keys.Resolve('A', KeyNum(k)); a != 0 {
					if author == 0 {
						author = a
					}
					if len(allAuthors) < 10 {
						allAuthors = append(allAuthors, strconv.FormatUint(uint64(a), 10))
					}
				}
			}
			tr := 0 // a translation: translated_from names a language other than English, or translation_of is set
			if tf := Refs(e.TranslatedFrom); len(tf) > 0 {
				eng := false
				for _, x := range tf {
					if x == "/languages/eng" {
						eng = true
					}
				}
				if !eng {
					tr = 1
				}
			}
			if Str(e.TranslationOf) != "" {
				tr = 1
			}
			src := 0
			if libSource(e.SourceRecords) {
				src = 1
			}
			rawFmt := strings.ToLower(strings.TrimSpace(Str(e.PhysicalFormat)))
			pub := ""
			if ps := Strs(e.Publishers); len(ps) > 0 {
				pub = ps[0]
			}
			seen := map[int64]bool{}
			var isb []string
			for _, s := range append(Strs(e.ISBN13), Strs(e.ISBN10)...) {
				n := clean.ISBN13(s)
				if n == 0 {
					isbnBad++
					continue
				}
				if seen[n] {
					continue
				}
				seen[n] = true
				isb = append(isb, strconv.FormatInt(n, 10))
				rowsI = append(rowsI, n, id, work)
				isbnRows++
			}
			rowsE = append(rowsE, id, work, lang, Str(e.Title), nullStr(Str(e.TitlePrefix)), nullStr(Str(e.Subtitle)),
				nullInt(pages), fm, nullInt(clean.Year(Str(e.PublishDate), maxYear)), nullInt64(cover), nullStr(pub),
				nullInt(int(author)), nullStr(strings.Join(isb, " ")),
				src, nullStr(cutUTF8(Str(e.ByStatement), 300)), nullStr(contributors(e.Contributors)), nullStr(strings.Join(allAuthors, " ")),
				tr, nullStr(cutUTF8(rawFmt, 80)))
			subj := append(Strs(e.Subjects), Strs(e.Genres)...)
			if len(subj) > 0 {
				rowsS = append(rowsS, id, JoinSubjects(subj))
			}
		}
		insE.Add(rowsE)
		insI.Add(rowsI)
		insS.Add(rowsS)
		insO.Add(rowsO)
		atomic.AddInt64(&st.Bad, bad)
		atomic.AddInt64(&st.Deleted, del)
		atomic.AddInt64(&st.NoWork, nowork)
		atomic.AddInt64(&st.OtherLang, other)
		atomic.AddInt64(&st.Kept, kept)
		atomic.AddInt64(&st.ISBNRows, isbnRows)
		atomic.AddInt64(&st.ISBNBad, isbnBad)
		atomic.AddInt64(&st.Pages, pg)
		atomic.AddInt64(&st.PagesFromPagination, pgp)
	})
	st.Read = read
	_, e1 := insE.Close()
	_, e2 := insI.Close()
	_, e3 := insS.Close()
	_, e4 := insO.Close()
	for _, e := range []error{err, e1, e2, e3, e4} {
		if e != nil {
			return nil, e
		}
	}
	return &st, nil
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func nullInt64(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}
