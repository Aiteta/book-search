package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aiteta/book-search/builder/internal/rules/display"
)

const goldenPath = "../../../research/round4-spec/golden_cases.tsv"

func TestReadGolden(t *testing.T) {
	cs, err := ReadGolden(goldenPath)
	if err != nil {
		t.Skip("golden_cases.tsv not found:", err)
	}
	if len(cs) != 1250 {
		t.Fatalf("golden rows: %d, want 1250 (1093 of round 4 + 157 of round 5)", len(cs))
	}
	gate := map[string]int{}
	for _, c := range cs {
		gate[c.Gate]++
	}
	if gate["core"] != 73 || gate["rate"] != 1166 || gate["report"] != 11 {
		t.Fatalf("gates %v, want core 73, rate 1166, report 11", gate)
	}
}

func TestParseRules(t *testing.T) {
	on, err := ParseRules(DefaultRules)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"guides", "omnibus", "parts", "display_switch", "memoir_as_biography", "colouring", "puzzle", "examprep", "junk"} {
		if !on[r] {
			t.Errorf("default rules lack %s", r)
		}
	}
	if on["unitext"] { // measured only
		t.Error("default rules include unitext")
	}
	old, _ := ParseRules("round4")
	for _, r := range []string{"school", "academic", "catalogue", "calendar", "music", "map", "travelguide", "govdoc", "language", "bible", "manual", "law", "microform", "unitext"} {
		if old[r] {
			t.Errorf("round4 rules include %s", r)
		}
	}
	on, _ = ParseRules("round4,measure,-display_switch")
	if !on["school"] || on["display_switch"] || !on["guides"] {
		t.Errorf("round4,measure,-display_switch: %v", RulesString(on))
	}
	if _, err := ParseRules("nonsense"); err == nil {
		t.Error("unknown rule accepted")
	}
	if !requiresOn(map[string]bool{"guides": true}, "guide(approved)") || requiresOn(map[string]bool{}, "school(measure)") || !requiresOn(nil, "") {
		t.Error("requiresOn")
	}
}

func TestMonthRanges(t *testing.T) {
	got := monthRanges([]string{"2026-03", "2026-01", "2026-02", "2026-06", "2026-07", "2026-08", "2026-09", "2026-10", "2026-11"})
	if got != "2026-01 to 2026-03 and 2026-06 to 2026-11" {
		t.Fatal(got)
	}
	if monthRanges([]string{"2026-05"}) != "2026-05" {
		t.Fatal("single month")
	}
}

func TestNotice(t *testing.T) {
	n := noticeText("2026-11-30", "2026-12-20", noticeInfo{bnfYearly: "2026-01-14", bnfMonthly: "2026-01 to 2026-03", parisDate: "2026-12-07"})
	for _, ln := range strings.Split(n, "\n") {
		if strings.Contains(ln, "CC0") && !strings.Contains(ln, "fame") {
			t.Errorf("CC0 claim outside Wikidata: %s", ln)
		}
	}
	for _, w := range []string{"2026-11-30", "2026-01-14", "2026-12-07", "2026-01 to 2026-03"} {
		if !strings.Contains(n, w) {
			t.Errorf("NOTICE lacks %s", w)
		}
	}
}

func TestFoldMemoir(t *testing.T) {
	g := &gRec{genres: []string{"Memoir", "History", "Biography"}, gscores: []float64{0.9, 0.5, 0.4}}
	if !foldMemoir(g) || len(g.genres) != 2 || g.genres[1] != "Biography" || g.gscores[1] != 0.9 {
		t.Fatalf("%v %v", g.genres, g.gscores)
	}
	g = &gRec{genres: []string{"Memoir"}, gscores: []float64{0.3}}
	if !foldMemoir(g) || g.genres[0] != "Biography" {
		t.Fatal(g.genres)
	}
	if foldMemoir(&gRec{genres: []string{"History"}}) {
		t.Fatal("folded a work without Memoir")
	}
}

func TestBestISBNPrefersDisplayLanguage(t *testing.T) {
	g := &gRec{switched: true, switchLang: "fr", isbns: []*isbnRow{
		{isbn: 1, ed: 1, lang: 1, logs: 9}, {isbn: 2, ed: 2, lang: 2, logs: 3}}}
	finishISBNs(g)
	if g.bestISBN != 2 {
		t.Fatalf("best %d, want the French edition", g.bestISBN)
	}
	g = &gRec{isbns: []*isbnRow{{isbn: 1, ed: 1, lang: 1, logs: 9}, {isbn: 2, ed: 2, lang: 2, logs: 3}}}
	finishISBNs(g)
	if g.bestISBN != 1 {
		t.Fatalf("best %d, want the most-logged edition", g.bestISBN)
	}
}

func TestSlashMark(t *testing.T) {
	for in, want := range map[string]string{
		"Les Misérables [1/3]": "Les Misérables",
		"Dune. 2/3":            "Dune",
		"Fahrenheit 451":       "Fahrenheit 451",
	} {
		if got := strings.TrimSpace(slashMarkRe.ReplaceAllString(in, "")); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
	_ = display.Fold
}

// TestGoldenOnBuild evaluates the golden rows on a finished build: OLBUILD_SCRATCH = the scratch
// folder holding master.db, OLBUILD_TIER = the 256 MB tier file.
func TestGoldenOnBuild(t *testing.T) {
	sc, tier := os.Getenv("OLBUILD_SCRATCH"), os.Getenv("OLBUILD_TIER")
	if sc == "" || tier == "" {
		t.Skip("set OLBUILD_SCRATCH and OLBUILD_TIER to run the golden rows on a build")
	}
	cs, err := ReadGolden(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	rules, _ := ParseRules(DefaultRules)
	res, gate, track, err := RunGolden(cs, rules, filepath.Join(sc, "master.db"), tier)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("by track (evaluated, rate failures, core failures): %v", track)
	for _, r := range res {
		if r.Outcome == "FAIL" && r.Case.Gate == "core" {
			t.Logf("core fail %s %s %s: got %s", r.Case.ID, r.Case.Expect, r.Case.Value, r.Got)
		}
	}
	if len(gate) > 0 {
		t.Errorf("golden gate: %v", gate)
	}
}

func TestNFC(t *testing.T) {
	if got := nfc("Fro\u0308hliche Wissenschaft"); got != "Fröhliche Wissenschaft" {
		t.Fatalf("%q", got)
	}
	if got := nfc("Vie\u0323\u0302t"); got != "Việt" {
		t.Fatalf("%q", got)
	}
	if nfc("plain") != "plain" {
		t.Fatal("plain")
	}
}
