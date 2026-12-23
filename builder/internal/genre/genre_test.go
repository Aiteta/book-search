package genre

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestGolden(t *testing.T) {
	M := Load()
	if len(M.Genres) != 236 {
		t.Fatalf("genres: %d", len(M.Genres))
	}
	f, err := os.Open("testdata/golden_cases.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(bufio.NewReader(f))
	r.Comma = '\t'
	r.LazyQuotes = true
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	bad := 0
	for _, rec := range recs[1:] {
		year, _ := strconv.Atoi(rec[1])
		rank, _ := strconv.Atoi(rec[2])
		var subj []any
		json.Unmarshal([]byte(rec[3]), &subj)
		var ss []string
		for _, s := range subj {
			if x, ok := s.(string); ok {
				ss = append(ss, x)
			}
		}
		got := M.Score(ss, year, rank)
		g := strings.Join(got.Genres, ";")
		th := strings.Join(got.Themes, ";")
		if got.Fiction != rec[4] || got.Audience != rec[5] || got.Form != rec[6] || g != rec[7] || th != rec[8] {
			bad++
			t.Errorf("%s: got %s/%s/%s [%s] [%s], want %s/%s/%s [%s] [%s]", rec[0], got.Fiction, got.Audience, got.Form, g, th,
				rec[4], rec[5], rec[6], rec[7], rec[8])
		}
	}
	t.Logf("%d cases, %d differ", len(recs)-1, bad)
}
