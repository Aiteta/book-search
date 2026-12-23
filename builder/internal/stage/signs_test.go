package stage

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStageSigns: edition numbers and companion titles from an editions dump; a missing or empty
// input is an error and leaves no file.
func TestStageSigns(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "ed.txt.gz"), filepath.Join(dir, SignsFile)
	write := func(lines ...string) {
		f, _ := os.Create(in)
		z := gzip.NewWriter(f)
		z.Write([]byte(strings.Join(lines, "\n") + "\n"))
		z.Close()
		f.Close()
	}
	if _, err := StageSigns(in, out); err == nil {
		t.Error("a missing dump should be refused")
	}
	write("/type/edition\t/books/OL1M\t1\t2020\t{\"title\": \"A novel\"}")
	if _, err := StageSigns(in, out); err == nil {
		t.Error("a dump without signs should be refused")
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a failed step left a file")
	}
	write(`/type/edition	/books/OL1M	1	2020	{"key": "/books/OL1M", "title": "Organic Chemistry", "edition_name": "5th ed.", "works": [{"key": "/works/OL9W"}]}`,
		`/type/edition	/books/OL2M	1	2020	{"key": "/books/OL2M", "title": "Study Guide for Organic Chemistry", "works": [{"key": "/works/OL7W"}]}`,
		`/type/edition	/books/OL3M	1	2020	{"key": "/books/OL3M", "title": "Study Guide for Organic Chemistry", "works": [{"key": "/works/OL7W"}]}`,
		`/type/edition	/books/OL4M	1	2020	{"key": "/books/OL4M", "title": "Dune", "works": [{"key": "/works/OL8W"}]}`)
	st, err := StageSigns(in, out)
	if err != nil || st["numbered editions"] != 1 || st["companion titles"] == 0 {
		t.Fatalf("%v %v", st, err)
	}
	db, err := OpenRO(out)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var id, n int
	if db.QueryRow("select id, n from edn").Scan(&id, &n); id != 1 || n != 5 {
		t.Errorf("edn: %d %d", id, n)
	}
	if db.QueryRow("select n from comp where k = 'organic chemistry'").Scan(&n); n != 1 {
		t.Errorf("one work is a companion, got %d", n)
	}
}
