package firstyear

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
)

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// TestGolden runs every case of golden_years.tsv (written by scripts/golden.py from the Python spec).
func TestGolden(t *testing.T) {
	f, err := os.Open("testdata/golden_years.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	var cols []string
	n := 0
	for sc.Scan() {
		p := strings.Split(sc.Text(), "\t")
		if cols == nil {
			cols = p
			continue
		}
		r := map[string]string{}
		for i, c := range cols {
			r[c] = p[i]
		}
		in := Input{}
		if r["born_min"] != "" {
			in.Born, in.HasBorn = atoi(r["born_min"]), true
		}
		if r["died_first"] != "" {
			in.Died, in.HasDied = atoi(r["died_first"]), true
		}
		for _, y := range strings.Fields(r["bnf"]) {
			in.BnF = append(in.BnF, atoi(y))
		}
		for _, tok := range strings.Fields(r["eds"]) {
			tok, cnt, _ := strings.Cut(tok, "*")
			ys, fl, _ := strings.Cut(tok, ":")
			k := 1
			if cnt != "" {
				k = atoi(cnt)
			}
			e := Edition{Year: atoi(ys), Source: strings.Contains(fl, "S"), Scan: strings.Contains(fl, "N"), ISBN: strings.Contains(fl, "I"),
				Anachronic: strings.Contains(fl, "A"), TitleMatch: strings.Contains(fl, "T")}
			for i := 0; i < k; i++ {
				in.Editions = append(in.Editions, e)
			}
		}
		y, kind := Year(in, 2026)
		got := ""
		if kind != KindNone {
			got = strconv.Itoa(y)
		}
		if got != r["expected_year"] || string(kind) != r["expected_kind"] {
			t.Errorf("%s %s: got %s %s, want %s %s", r["case"], r["title"], got, kind, r["expected_year"], r["expected_kind"])
		}
		n++
	}
	if n < 350 {
		t.Fatalf("only %d cases", n)
	}
	t.Logf("%d golden cases", n)
}

func TestParseLifeYear(t *testing.T) {
	for s, want := range map[string]int{"ca 428 a.C.": -428, "484": 484, "c. 604 BC": -604, "43 BCE": -43, "17 CE": 17,
		"4/26/121": 121, "427 v. Chr.": -427, "1828": 1828, "av. J.-C. 380": -380, "12 May 1934": 1934} {
		if y, ok := ParseLifeYear(s); !ok || y != want {
			t.Errorf("%q: got %d %v, want %d", s, y, ok, want)
		}
	}
	for _, s := range []string{"", "8th B.C.", "ca. 27", "fl. 1st century", "19th century", "XVIe siècle 1550"} {
		if y, ok := ParseLifeYear(s); ok {
			t.Errorf("%q: got %d, want none", s, y)
		}
	}
}

func TestLifeYear(t *testing.T) {
	cases := []struct {
		wy, wp int
		has    bool
		ol     string
		staged int
		want   int
		ok     bool
	}{
		{-427, 11, true, "", 0, -427, true}, // Plato born, day precision
		{300, 7, true, "201", 0, 201, true}, // Galen died: century precision, OL string wins
		{-800, 7, true, "", 0, -750, true},  // Homer: century middle
		{0, 0, false, "ca 428 a.C.", 0, -428, true},
		{0, 0, false, "", 1950, 1950, true},
		{0, 0, false, "unknown", 1950, 0, false},
	}
	for _, c := range cases {
		if y, ok := LifeYear(c.wy, c.wp, c.has, c.ol, c.staged); y != c.want || ok != c.ok {
			t.Errorf("%+v: got %d %v", c, y, ok)
		}
	}
}

func TestAnachronic(t *testing.T) {
	if !Anachronic(1950, []string{"9780141182636"}) || !Anachronic(2018, []string{"9798887330891"}) ||
		Anachronic(2019, []string{"9798887330891"}) || Anachronic(1950, nil) || Anachronic(1990, []string{"9780141182636"}) {
		t.Error("anachronic")
	}
}

func TestTitleMatch(t *testing.T) {
	if !TitleMatch("magic", "magic a treatise on") || TitleMatch("magic", "magical") || TitleMatch("", "") {
		t.Error("title match")
	}
}

func TestTitleMatchFold(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"magic", "magic a treatise", true}, {"box car children", "boxcar children", true},
		{"much adoe about nothing", "much ado about nothing", false}, {"cat", "category", false}, {"", "x", false}} {
		if got := TitleMatch(c.a, c.b); got != c.want {
			t.Errorf("TitleMatch(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestCenturyMid(t *testing.T) {
	for y, want := range map[int]int{300: 250, -800: -750, 50: 50, 100: 50, -50: -50, 1201: 1250} {
		if got := CenturyMid(y); got != want {
			t.Errorf("CenturyMid(%d) = %d, want %d", y, got, want)
		}
	}
}

// TestLoneGuardTrueYears (fix round 2): on the golden cases with a true year, the lone-year guard
// matches at least as many true years as the rule without it (measured: 437 -> 444 of 615).
func TestLoneGuardTrueYears(t *testing.T) {
	f, err := os.Open("testdata/golden_years.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	var cols []string
	off, on, n := 0, 0, 0
	defer func() { LoneGuard = true }()
	for sc.Scan() {
		p := strings.Split(sc.Text(), "\t")
		if cols == nil {
			cols = p
			continue
		}
		r := map[string]string{}
		for i, c := range cols {
			r[c] = p[i]
		}
		if r["true_year"] == "" {
			continue
		}
		in := Input{}
		if r["born_min"] != "" {
			in.Born, in.HasBorn = atoi(r["born_min"]), true
		}
		if r["died_first"] != "" {
			in.Died, in.HasDied = atoi(r["died_first"]), true
		}
		for _, y := range strings.Fields(r["bnf"]) {
			in.BnF = append(in.BnF, atoi(y))
		}
		for _, tok := range strings.Fields(r["eds"]) {
			tok, cnt, _ := strings.Cut(tok, "*")
			ys, fl, _ := strings.Cut(tok, ":")
			k := 1
			if cnt != "" {
				k = atoi(cnt)
			}
			e := Edition{Year: atoi(ys), Source: strings.Contains(fl, "S"), Scan: strings.Contains(fl, "N"), ISBN: strings.Contains(fl, "I"),
				Anachronic: strings.Contains(fl, "A"), TitleMatch: strings.Contains(fl, "T")}
			for i := 0; i < k; i++ {
				in.Editions = append(in.Editions, e)
			}
		}
		ty := atoi(r["true_year"])
		LoneGuard = false
		y0, _ := Year(in, 2026)
		LoneGuard = true
		y1, _ := Year(in, 2026)
		n++
		if y0 == ty {
			off++
		}
		if y1 == ty {
			on++
		}
		if y0 != y1 {
			t.Logf("%s %s: without guard %d, with %d, true %d", r["case"], r["title"], y0, y1, ty)
		}
	}
	t.Logf("%d cases with a true year: exact without the guard %d, with it %d", n, off, on)
	if on < off {
		t.Errorf("the guard matches fewer true years (%d < %d)", on, off)
	}
}
