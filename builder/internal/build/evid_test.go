package build

import (
	"database/sql"
	"fmt"
	"os"
	"testing"

	"github.com/Aiteta/book-search/builder/internal/stage"
)

// TestEvidenceDump (design work only): storyEvidence for the top 100,000 works of a trial, without a new trial.
// OLB_EVID=out.tsv OLB_EVID_IN=staged folder OLB_EVID_MASTER=master.db go test ./internal/build -run EvidenceDump
func TestEvidenceDump(t *testing.T) {
	out := os.Getenv("OLB_EVID")
	if out == "" {
		t.Skip("OLB_EVID is not set")
	}
	db, err := stage.OpenRO(os.Getenv("OLB_EVID_MASTER"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// a small candidate set would do, but the loader reads by rank; the staged folder is already cut down
	d, _, err := loadCandidates(&Config{Scratch: os.Getenv("OLB_EVID_IN"), CandN: 5500000, Logf: func(string, ...any) {}})
	if err != nil {
		t.Fatal(err)
	}
	mem := map[int][]int32{}
	rows, err := db.Query("select ol, work from mmem where work <= 100000")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var ol uint32
		var w int
		rows.Scan(&ol, &w)
		if i, ok := d.byWork[ol]; ok {
			mem[w] = append(mem[w], i)
		}
	}
	rows.Close()
	f, _ := os.Create(out)
	defer f.Close()
	fmt.Fprintln(f, "work\tevidence\tcounts")
	rows, err = db.Query("select id, ol, title, subtitle from mw where id <= 100000 and ol > 0 order by id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var ol uint32
		var ti string
		var sub sql.NullString
		rows.Scan(&id, &ol, &ti, &sub)
		if i, ok := d.byWork[ol]; ok {
			subj, headed := 0, 0
			own := storyHeadings(d.ws[i].subjects)
			for _, m := range mem[id] {
				for _, e := range d.ws[m].eds {
					if len(e.subj) > 0 {
						subj++
						if storyHeadings(e.subj) > 0 {
							headed++
						}
					}
				}
			}
			fmt.Fprintf(f, "OL%dW\t%s\t%d %d %d\n", ol, storyEvidence(d, &gRec{canon: i, members: mem[id], dTitle: ti, dSub: sub.String}), own, headed, subj)
		}
	}
}
