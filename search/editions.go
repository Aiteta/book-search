package search

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// EditionInfo is one edition of a work, with only what the file knows about
// the edition itself: unlike Edition, nothing is filled in from the work.
type EditionInfo struct {
	ISBN13   string   `json:"isbn13"`
	Year     int      `json:"year,omitempty"`  // when this edition came out
	Pages    int      `json:"pages,omitempty"` // 0 when it isn't known
	CoverID  int64    `json:"cover_id,omitempty"`
	CoverURL string   `json:"cover_url,omitempty"`
	Langs    []string `json:"langs,omitempty"` // "eng", "fre", as Work.Langs; empty for any other language, or an unknown one
	Part     string   `json:"part,omitempty"`  // volume of a book sold in parts ("2/3", "t.2")
}

// Editions lists every edition of a work the file has an ISBN for, by
// ISBN, so a reader can pick the one they own. A classic has thousands (the
// file's largest, near 5,000, takes a few milliseconds): sort, filter and cut the
// list before showing it. It returns nil for a work the file doesn't have.
// The file doesn't know an edition's publisher or format (hardback, audio).
func (ix *Index) Editions(ctx context.Context, key string) ([]EditionInfo, error) {
	id := ix.RowID(key)
	if id == 0 {
		return nil, nil
	}
	return ix.editionRows(ctx, ix.isbnsOf(ctx, id))
}

// EditionsByISBN describes the editions with these ISBNs, by ISBN, leaving
// out the ones that aren't ISBNs or that the file doesn't have.
func (ix *Index) EditionsByISBN(ctx context.Context, isbns ...string) ([]EditionInfo, error) {
	var nums []int64
	for _, s := range isbns {
		if isbn, ok := NormalizeISBN(s); ok {
			n, _ := strconv.ParseInt(isbn, 10, 64)
			nums = append(nums, n)
		}
	}
	return ix.editionRows(ctx, nums)
}

func (ix *Index) editionRows(ctx context.Context, isbns []int64) ([]EditionInfo, error) {
	col := func(has bool, name, none string) string {
		if has {
			return "coalesce(" + name + "," + none + ")"
		}
		return none
	}
	cols := "isbn13, coalesce(pages,0), coalesce(cover,0), " + col(ix.feat.ISBNYear, "year", "0") + ", " +
		col(ix.feat.ISBNLang, "lang", "0") + ", " + col(ix.feat.ISBNPart, "part", "''")
	out := make([]EditionInfo, 0, len(isbns))
	for len(isbns) > 0 {
		n := min(len(isbns), maxEditions)
		args := make([]any, n)
		for i, v := range isbns[:n] {
			args[i] = v
		}
		isbns = isbns[n:]
		rows, err := ix.db.QueryContext(ctx, "SELECT "+cols+" FROM isbn WHERE isbn13 IN (?"+strings.Repeat(",?", n-1)+
			") ORDER BY isbn13", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var e EditionInfo
			var isbn int64
			var lang int
			if err := rows.Scan(&isbn, &e.Pages, &e.CoverID, &e.Year, &lang, &e.Part); err != nil {
				rows.Close()
				return nil, err
			}
			e.ISBN13 = strconv.FormatInt(isbn, 10)
			if e.CoverID > 0 {
				e.CoverURL = CoverURL(e.CoverID, "M")
			}
			if lang&1 != 0 {
				e.Langs = append(e.Langs, "eng")
			}
			if lang&2 != 0 {
				e.Langs = append(e.Langs, "fre")
			}
			out = append(out, e)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
	}
	return out, nil
}
