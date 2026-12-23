package stage

// Fix round 2: edition extras, staged by their own pass so the ed.db layout stays as it was.
//
//   edx(id, src, series, trof)
//     src     bit 1: a library catalogue record ("marc:" in source_records);
//             bit 2: a scan record ("ia:"); bit 4: a trade feed (amazon, bwb, promise, ...).
//             The year rule trusts a lone early record from a library catalogue more than one
//             typed from a scan (Slaughterhouse-Five "1956", an "ia:" scan of a later printing).
//     series  the edition's first "series" string ("Throne of Glass", "Le Trône de fer, 1")
//     trof    "translation_of": the original title of a translated edition
//
// Only editions with at least one of these are written.

import (
	"encoding/json"
	"strings"
	"sync/atomic"
)

const (
	EdxMarc  = 1
	EdxScan  = 2
	EdxTrade = 4
)

type edxJSON struct {
	Key           string          `json:"key"`
	SourceRecords json.RawMessage `json:"source_records"`
	Series        json.RawMessage `json:"series"`
	TranslationOf json.RawMessage `json:"translation_of"`
}

// SourceBits reads source_records into EdxMarc | EdxScan | EdxTrade.
func SourceBits(srcs []string) int {
	b := 0
	for _, x := range srcs {
		switch {
		case strings.HasPrefix(x, "marc:"):
			b |= EdxMarc
		case strings.HasPrefix(x, "ia:"):
			b |= EdxScan
		case x != "":
			b |= EdxTrade
		}
	}
	return b
}

// StageEditionExtras writes edx.db from the editions dump.
func StageEditionExtras(path, dir string, keys *Keys) (map[string]int64, error) {
	db, err := OpenWrite(dir + "/edx.db")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if _, err := db.Exec(`create table edx(id integer primary key, src integer, series text, trof text)`); err != nil {
		return nil, err
	}
	ins := NewInserter(db, "edx", 4)
	var rowsN, marc, scanOnly, series, trof, bad int64
	read, err := Lines(path, 0, func(_ int, lines [][]byte) {
		var rows []any
		var n, m, s, se, tr, b int64
		for _, l := range lines {
			_, _, js, ok := Fields(l)
			if !ok {
				b++
				continue
			}
			var e edxJSON
			if json.Unmarshal(js, &e) != nil {
				b++
				continue
			}
			id := KeyNum(e.Key)
			if id == 0 || keys.Deleted('M', id) {
				continue
			}
			bits := SourceBits(Strs(e.SourceRecords))
			ser := ""
			if xs := Strs(e.Series); len(xs) > 0 {
				ser = cutUTF8(strings.TrimSpace(xs[0]), 160)
			}
			to := cutUTF8(strings.TrimSpace(Str(e.TranslationOf)), 200)
			if bits == 0 && ser == "" && to == "" {
				continue
			}
			rows = append(rows, id, bits, nullStr(ser), nullStr(to))
			n++
			if bits&EdxMarc != 0 {
				m++
			} else if bits&EdxScan != 0 {
				s++
			}
			if ser != "" {
				se++
			}
			if to != "" {
				tr++
			}
		}
		ins.Add(rows)
		atomic.AddInt64(&rowsN, n)
		atomic.AddInt64(&marc, m)
		atomic.AddInt64(&scanOnly, s)
		atomic.AddInt64(&series, se)
		atomic.AddInt64(&trof, tr)
		atomic.AddInt64(&bad, b)
	})
	if _, e := ins.Close(); e != nil && err == nil {
		err = e
	}
	return map[string]int64{"read": read, "rows": rowsN, "marc": marc, "scan without marc": scanOnly,
		"series": series, "translation_of": trof, "bad": bad}, err
}
