package search

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
)

// NormalizeISBN accepts an ISBN-10 or ISBN-13 with or without hyphens and
// spaces ("978-2-07-036002-4", "2070360024", "207036002x") and returns the
// ISBN-13 digits. Checksums are verified.
func NormalizeISBN(s string) (string, bool) {
	var d []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			d = append(d, c)
		case c == 'x' || c == 'X':
			d = append(d, 'X')
		case c == '-' || c == ' ' || c == '\t':
		default:
			return "", false
		}
	}
	switch len(d) {
	case 10:
		sum := 0
		for i := 0; i < 10; i++ {
			v := int(d[i] - '0')
			if d[i] == 'X' {
				if i != 9 {
					return "", false
				}
				v = 10
			}
			sum += v * (10 - i)
		}
		if sum%11 != 0 {
			return "", false
		}
		b := append([]byte("978"), d[:9]...)
		return string(append(b, isbn13Check(b))), true
	case 13:
		if strings.IndexByte(string(d), 'X') >= 0 || !(strings.HasPrefix(string(d), "978") || strings.HasPrefix(string(d), "979")) {
			return "", false
		}
		if isbn13Check(d[:12]) != d[12] {
			return "", false
		}
		return string(d), true
	}
	return "", false
}

func isbn13Check(b []byte) byte {
	sum := 0
	for i := 0; i < 12; i++ {
		v := int(b[i] - '0')
		if i%2 == 1 {
			v *= 3
		}
		sum += v
	}
	return byte('0' + (10-sum%10)%10)
}

// Edition is what the file knows about one ISBN.
type Edition struct {
	ISBN13      string `json:"isbn13"`
	Key         string `json:"key,omitempty"` // "/books/OL123M" when the file has edition keys
	Pages       int    `json:"pages,omitempty"`
	PagesSource string `json:"pages_source,omitempty"` // "edition" or "work"
	CoverID     int64  `json:"cover_id,omitempty"`
	CoverURL    string `json:"cover_url,omitempty"`
	CoverSource string `json:"cover_source,omitempty"` // "edition" or "work"
	Part        string `json:"part,omitempty"`         // volume of a book sold in parts ("2/3", "t.2"), round-4 files
}

// ISBNResult is an exact ISBN hit: the edition and its work.
type ISBNResult struct {
	Source  string  `json:"source"` // "local"
	Edition Edition `json:"edition"`
	Work    Work    `json:"work"`
}

// ErrBadISBN is returned for a string that is not a valid ISBN.
var ErrBadISBN = errors.New("not a valid ISBN-10 or ISBN-13")

// ISBN looks an ISBN up exactly. It returns (nil, nil) when the file does not
// have it.
func (ix *Index) ISBN(ctx context.Context, s string) (*ISBNResult, error) {
	isbn, ok := NormalizeISBN(s)
	if !ok {
		return nil, ErrBadISBN
	}
	n, _ := strconv.ParseInt(isbn, 10, 64)
	cols := "work, coalesce(pages,0), coalesce(cover,0)"
	if ix.feat.EditionKey {
		cols += ", coalesce(edition,0)"
	} else {
		cols += ", 0"
	}
	if ix.feat.ISBNPart {
		cols += ", coalesce(part,'')"
	} else {
		cols += ", ''"
	}
	var work, cover, ed int64
	var pages int
	var part string
	err := ix.db.QueryRowContext(ctx, "SELECT "+cols+" FROM isbn WHERE isbn13=?", n).Scan(&work, &pages, &cover, &ed, &part)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ws, err := ix.fetch(ctx, []int64{work}, false)
	if err != nil || len(ws) == 0 {
		return nil, err
	}
	w := ws[0]
	if err := ix.finish(ctx, nil, false, ws); err != nil {
		return nil, err
	}
	w.DisplayTitle = w.Title
	r := &ISBNResult{Source: "local", Work: *w}
	r.Edition.ISBN13 = isbn
	r.Edition.Part = part
	if ed > 0 {
		r.Edition.Key = "/books/OL" + strconv.FormatInt(ed, 10) + "M"
	}
	switch {
	case pages > 0:
		r.Edition.Pages, r.Edition.PagesSource = pages, "edition"
	case w.Pages > 0:
		r.Edition.Pages, r.Edition.PagesSource = w.Pages, "work"
	}
	switch {
	case cover > 0:
		r.Edition.CoverID, r.Edition.CoverSource = cover, "edition"
	case w.CoverID > 0:
		r.Edition.CoverID, r.Edition.CoverSource = w.CoverID, "work"
	}
	if r.Edition.CoverID > 0 {
		r.Edition.CoverURL = CoverURL(r.Edition.CoverID, "M")
	}
	return r, nil
}

// maxEditions is the most ISBNs EditionIn puts in one query.
const maxEditions = 500

// EditionIn picks one edition of a work in a language ("en" or "fr"), for a
// member who typed the title in that language: BestISBN is often in the
// language the book was written in. It prefers editions that give their
// pages, then ones with a cover, then the page count closest to the work's
// typical one (so not large print or an abridgement), then the newest.
// Volumes of a book sold in parts are left out. It returns (nil, nil) when
// the file has no such edition or doesn't know its editions' languages.
func (ix *Index) EditionIn(ctx context.Context, key, lang string) (*Edition, error) {
	mask, ok := langMask(lang)
	id := ix.RowID(key)
	if !ok || mask == 0 || id == 0 || !ix.feat.ISBNLang {
		return nil, nil
	}
	ws, err := ix.fetch(ctx, []int64{id}, false)
	if err != nil || len(ws) == 0 {
		return nil, err
	}
	typical := ws[0].Pages
	where := " AND coalesce(lang,0)&?<>0"
	if ix.feat.ISBNPart {
		where += " AND coalesce(part,'')=''"
	}
	type edition struct{ isbn, pages, cover, year int64 }
	better := func(a, b edition) bool {
		if (a.pages > 0) != (b.pages > 0) {
			return a.pages > 0
		}
		if (a.cover > 0) != (b.cover > 0) {
			return a.cover > 0
		}
		if typical > 0 && a.pages > 0 {
			da, db := a.pages-int64(typical), b.pages-int64(typical)
			if da, db = max(da, -da), max(db, -db); da != db {
				return da < db
			}
		}
		if a.year != b.year {
			return a.year > b.year
		}
		return a.isbn < b.isbn
	}
	var best edition
	isbns := ix.isbnsOf(ctx, id)
	for len(isbns) > 0 {
		n := min(len(isbns), maxEditions)
		args := make([]any, 0, n+1)
		for _, v := range isbns[:n] {
			args = append(args, v)
		}
		isbns = isbns[n:]
		q := "SELECT isbn13, coalesce(pages,0), coalesce(cover,0), coalesce(year,0) FROM isbn WHERE isbn13 IN (?" +
			strings.Repeat(",?", n-1) + ")" + where
		rows, err := ix.db.QueryContext(ctx, q, append(args, mask)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var e edition
			if err := rows.Scan(&e.isbn, &e.pages, &e.cover, &e.year); err != nil {
				rows.Close()
				return nil, err
			}
			if best.isbn == 0 || better(e, best) {
				best = e
			}
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
	}
	if best.isbn == 0 {
		return nil, nil
	}
	r, err := ix.ISBN(ctx, strconv.FormatInt(best.isbn, 10))
	if err != nil || r == nil {
		return nil, err
	}
	return &r.Edition, nil
}

// WorkDetail is a work with its ISBN list.
type WorkDetail struct {
	Work
	// RequestedKey is the key asked for when it differs from Key: a work
	// merged into this one (work_alias). The client should store Key instead.
	RequestedKey string   `json:"requested_key,omitempty"`
	ISBNs        []string `json:"isbns"`
}

// Work returns one work by key (OL key, a merged OL key, or a BnF ark) with
// all its ISBNs, or (nil, nil).
func (ix *Index) Work(ctx context.Context, key string) (*WorkDetail, error) {
	id := ix.RowID(key)
	if id == 0 {
		return nil, nil
	}
	ws, err := ix.fetch(ctx, []int64{id}, false)
	if err != nil || len(ws) == 0 {
		return nil, err
	}
	if err := ix.finish(ctx, nil, false, ws); err != nil {
		return nil, err
	}
	d := &WorkDetail{Work: *ws[0], ISBNs: []string{}}
	d.DisplayTitle = d.Title
	if req := canonicalKey(key); req != "" && req != d.Key {
		d.RequestedKey = req
	}
	for _, v := range ix.isbnsOf(ctx, id) {
		d.ISBNs = append(d.ISBNs, strconv.FormatInt(v, 10))
	}
	return d, nil
}

// HasISBN reports whether the file has this ISBN-13, and its work key.
func (ix *Index) HasISBN(ctx context.Context, isbn13 string) (string, bool) {
	n, err := strconv.ParseInt(isbn13, 10, 64)
	if err != nil {
		return "", false
	}
	var work, ol int64
	var ark string
	if ix.db.QueryRowContext(ctx, "SELECT i.work, w.ol, coalesce(w.ark,'') FROM isbn i JOIN work w ON w.id = i.work WHERE i.isbn13=?", n).Scan(&work, &ol, &ark) != nil {
		return "", false
	}
	return WorkKey(ol, ark), true
}

// canonicalKey writes a key the way the API returns keys ("/works/OL123W" or
// the ark), or "" when it cannot be parsed.
func canonicalKey(key string) string {
	key = strings.TrimSpace(key)
	if strings.HasPrefix(key, "ark:/") {
		return key
	}
	if ol, ok := ParseWorkKey(key); ok {
		return WorkKey(ol, "")
	}
	return ""
}
