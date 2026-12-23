package build

import (
	"testing"

	"github.com/Aiteta/book-search/builder/internal/rules/display"
)

// TestWorkOverrides: the shipped table parses; bad lines are refused.
func TestWorkOverrides(t *testing.T) {
	ov, err := parseWorkOverrides(workOverridesTSV)
	if err != nil || len(ov) < 20 {
		t.Fatalf("work_overrides.tsv: %d rows, %v", len(ov), err)
	}
	for _, bad := range []string{"same\tOL1W\tOL1W", "year\tOL1W\tsoon", "drop\tOL1W\tOL2W", "same\t1\tOL2W",
		"same\tOL1W\tOL2W\ntranslation\tOL1W\tOL3W"} {
		if _, err := parseWorkOverrides(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

// TestApplyOverrides: merges by OL key, alias key and ark; sets a year; unknown keys are skipped.
func TestApplyOverrides(t *testing.T) {
	d := &candData{ws: []*wRec{{work: 1}, {work: 2}, {work: 3}}, authors: map[uint32]*authorRec{}}
	mk := func(i int, title string, lang int) *gRec {
		return &gRec{canon: int32(i), members: []int32{int32(i)}, ol: d.ws[i].work, dTitle: title, dispLang: lang, isbnSet: map[int64]*isbnRow{}}
	}
	a, b, c := mk(0, "The Summer I Turned Pretty", 1), mk(1, "Sphere", 1), mk(2, "L'été où je suis devenue jolie", 2)
	b.year = 1980
	b.aliasKeys = []uint32{9}
	e := &gRec{canon: -1, bnfOnly: true, ark: "ark:/12148/x", dTitle: "Silence radio", dispLang: 2, isbnSet: map[int64]*isbnRow{}}
	got, st, _ := applyOverrides(d, []*gRec{a, b, c, e}, []workOverride{
		{kind: "translation", key: "OL3W", value: "OL1W"}, {kind: "translation", key: "ark:/12148/x", value: "OL3W"},
		{kind: "year", key: "OL9W", value: "1987"}, {kind: "year", key: "OL77W", value: "1900"}})
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("kept %d works (%v)", len(got), st)
	}
	if a.titleFR != "L'été où je suis devenue jolie" || b.year != 1987 || st["merged"] != 2 || st["key not in the file"] != 1 {
		t.Errorf("title_fr %q, year %d, %v", a.titleFR, b.year, st)
	}
}

func TestSeriesNumSub(t *testing.T) {
	for _, c := range []struct {
		title, sub string
		want       bool
	}{
		{"City of Ashes", "The Mortal Instruments Book 2", true},
		{"City of Glass", "The Mortal Instruments Book Three", true},
		{"Fourth Wing", "T.1,5 Chapitres bonus", true},
		{"Les fleurs du mal", "1857-1868", true},
		{"Les fleurs du mal", "1857, 1861, 1866 ; suivi de Mon coeur mis à nu", true},
		{"Demon Slayer", "Volume 3", false},
		{"Demon Slayer", "Kimetsu no yaiba, Vol. 3", false},
		{"Demon Slayer, Vol. 3", "", false},
		{"Dog Man", "Fetch-22", false},
		{"American Gods", "Volume 2: My Ainsel", false},
		{"Vampire Kisses", "Vampire Kisses Book 2", false},
		{"Les Misérables", "", false},
	} {
		if got := seriesNumSub(&gRec{dTitle: c.title, dSub: c.sub}); got != c.want {
			t.Errorf("%q | %q: got %v", c.title, c.sub, got)
		}
	}
}

// TestSetGrp: editions of one book share a group, the named books and volumes of a series do not.
func TestSetGrp(t *testing.T) {
	d := &candData{authors: map[uint32]*authorRec{1: {name: "An Author"}}}
	grp := func(ts ...[2]string) []int {
		var gs []*gRec
		for _, x := range ts {
			gs = append(gs, &gRec{authors: []uint32{1}, dTitle: x[0], dSub: x[1]})
		}
		setGrp(d, gs)
		var out []int
		for _, g := range gs {
			out = append(out, g.grp)
		}
		return out
	}
	for _, c := range []struct {
		in   [][2]string
		want []int
	}{
		{[][2]string{{"Fahrenheit 451", ""}, {"Fahrenheit 451", "The Authorized Adaptation"}, {"Fahrenheit 451", "with notes by X"}, {"Fahrenheit 451", "le livre du film"}}, []int{0, 1, 1, 1}},
		{[][2]string{{"Sapiens", "A Brief History of Humankind"}, {"Sapiens", ""}, {"Sapiens", "História Breve da Humanidade"}, {"Sapiens", "The Birth"}, {"Sapiens", "The Pillars"}}, []int{0, 1, 1, 0, 0}},
		{[][2]string{{"Dog Man", ""}, {"Dog Man", "Fetch-22"}, {"Dog Man", "A Tale of Two Kitties"}, {"Dog Man", "Lord of the Fleas"}}, []int{0, 0, 0, 0}},
		{[][2]string{{"Demon Slayer", "Vol. 1"}, {"Demon Slayer", "Vol. 2"}}, []int{0, 0}},
		{[][2]string{{"City of Ashes", ""}, {"City of Ashes", "The Mortal Instruments Book 2"}}, []int{0, 1}},
	} {
		got := grp(c.in...)
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%v: grp %v, want %v", c.in, got, c.want)
				break
			}
		}
	}
}

func TestGuideSeriesAndSurname(t *testing.T) {
	if !guideSeriesRe.MatchString("modern critical interpretations lord of the flies") || guideSeriesRe.MatchString("lord of the flies") {
		t.Error("guideSeriesRe")
	}
	if !sameSurname("dostoyevsky", "dostoevsky") || sameSurname("harris", "harrison") || sameSurname("camus", "caius") {
		t.Error("sameSurname")
	}
}

func TestIsListTitle(t *testing.T) {
	for s, want := range map[string]bool{"Frankenstein; or, The Modern Prometheus": false, "Emma; Persuasion": true,
		"Animal Farm / 1984": true, "Emma & Persuasion": true, "Persuasion": false} {
		if isListTitle(s) != want {
			t.Errorf("isListTitle(%q) = %v", s, !want)
		}
	}
}

// TestTransTitleMerge: a Spanish original and its English record are one book, shown in English; a
// series name on a volume never merges.
func TestTransTitleMerge(t *testing.T) {
	ed := func(n int, title string, lang uint8) (out []*edRec) {
		for i := 0; i < n; i++ {
			out = append(out, &edRec{title: title, lang: lang})
		}
		return
	}
	d := &candData{authors: map[uint32]*authorRec{}, ws: []*wRec{
		{work: 1, eds: append(append(ed(3, "Crónica de una muerte anunciada", 0), ed(2, "Crónica de una muerte anunciada", 5)...),
			append(ed(1, "Crónica de una muerte anunciada", 1), ed(12, "Chronicle of a Death Foretold", 1)...)...)},
		{work: 2, eds: ed(4, "Chronicle of a Death Foretold", 1)},
		{work: 3, eds: append(ed(9, "Dog Days", 1), ed(9, "Diary of a Wimpy Kid", 1)...)},
		{work: 4, eds: ed(9, "Diary of a Wimpy Kid", 1)},
	}}
	mk := func(i int, title, en string) *gRec {
		return &gRec{canon: int32(i), members: []int32{int32(i)}, ol: d.ws[i].work, dTitle: title, titleEN: en, dispLang: 1,
			bnfAuthor: "x", isbnSet: map[int64]*isbnRow{}}
	}
	a, b := mk(0, "Crónica de una muerte anunciada", "Chronicle of a Death Foretold"), mk(1, "Chronicle of a Death Foretold", "")
	w, e := mk(2, "Dog Days", "Diary of a Wimpy Kid"), mk(3, "Diary of a Wimpy Kid", "")
	for _, g := range []*gRec{a, b, w, e} {
		g.authors = []uint32{7}
	}
	d.authors[7] = &authorRec{name: "One Author"}
	got, st, _ := transTitleMerge(d, []*gRec{a, w, b, e})
	if len(got) != 3 || b.mergedTo != a || w.drop != "" || e.drop != "" {
		t.Fatalf("kept %d (%v)", len(got), st)
	}
	if a.dTitle != "Chronicle of a Death Foretold" || a.titleEN != "" || len(a.alts) == 0 {
		t.Errorf("shown as %q, title_en %q, alts %v", a.dTitle, a.titleEN, a.alts)
	}
}

func TestSchoolEd(t *testing.T) {
	for in, want := range map[string]string{"Animal Farm with Connections": "Animal Farm", "Animal Farm and Related Readings": "Animal Farm",
		"Hamlet: With Related Readings": "Hamlet", "Family Connections": "", "Animal Farm": ""} {
		got := ""
		if m := schoolEdRe.FindStringSubmatch(in); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// TestGuideOnTranslatedTitle: guides on L'étranger under its English title are found although a
// thriller by another author owns the title "The Stranger"; the thriller itself stays.
func TestGuideOnTranslatedTitle(t *testing.T) {
	d := &candData{authors: map[uint32]*authorRec{1: {name: "Albert Camus"}, 2: {name: "Harlan Coben"}, 3: {name: "Harold Bloom"}, 4: {name: "Patrick McCarthy"}}}
	mk := func(a uint32, title, en string, readers, year int, src int) *gRec {
		return &gRec{authors: []uint32{a}, listed: []uint32{a}, dTitle: title, title: title, titleEN: en, readersMax: readers, year: year,
			fiction: "fiction", genres: []string{"Politics"}, genreSrc: src}
	}
	all := []*gRec{mk(1, "L’étranger", "The Stranger", 5000, 1942, 1), mk(2, "The Stranger", "", 300, 2015, 1),
		mk(4, "Albert Camus, The stranger", "", 5, 1988, 3), mk(3, "Albert Camus's The Stranger", "", 2, 2000, 2)}
	d.authors[5], d.authors[6] = &authorRec{name: "George Orwell"}, &authorRec{name: "Ernest Hemingway"}
	nef := mk(5, "1984", "", 5000, 1949, 1)
	nef.alts = []display.Alt{{Title: "Nineteen Eighty-Four", Lang: 1}}
	all = append(all, nef, mk(6, "The Old Man and the Sea", "", 4000, 1952, 1),
		mk(3, "George Orwell's Nineteen Eighty-Four", "", 2, 1996, 1), mk(4, "Hemingway The Old Man and the Sea", "", 1, 1944, 3),
		mk(4, "Nineteen Eighty-Four Notes", "", 1, 1999, 3))
	copycatPass(&Config{RefCut: 100}, d, all)
	for i, want := range []string{"", "", "copycat", "copycat", "", "", "copycat", "copycat", ""} {
		if all[i].drop != want {
			t.Errorf("%q: drop %q, want %q", all[i].dTitle, all[i].drop, want)
		}
	}
}

// TestTransTitleYear: a merged pair takes the earlier year, but not a century typed for "unknown".
func TestTransTitleYear(t *testing.T) {
	for lo, want := range map[int]int{1800: 1845, 1840: 1840, 1900: 1845, 0: 1845} {
		d := &candData{authors: map[uint32]*authorRec{7: {name: "Alexandre Dumas"}}, ws: []*wRec{{work: 1}, {work: 2}}}
		mk := func(i int, title, en string, lang, year int) *gRec {
			return &gRec{canon: int32(i), members: []int32{int32(i)}, ol: d.ws[i].work, dTitle: title, titleEN: en, dispLang: lang,
				authors: []uint32{7}, year: year, edCount: 5, isbnSet: map[int64]*isbnRow{}}
		}
		a := mk(0, "Le Comte de Monte-Cristo", "The Count of Monte Cristo", 2, 1845)
		b := mk(1, "The Count of Monte Cristo", "", 1, lo)
		transTitleMerge(d, []*gRec{a, b})
		if b.mergedTo != a || a.year != want {
			t.Errorf("record of %d: merged %v, year %d, want %d", lo, b.mergedTo == a, a.year, want)
		}
	}
}

// TestTitleOverride: a listed title replaces a set's title, and the second record merges into it.
func TestTitleOverride(t *testing.T) {
	d := &candData{authors: map[uint32]*authorRec{1: {name: "Sophie Kinsella"}}, ws: []*wRec{{work: 1}, {work: 2}}}
	mk := func(i int, title string) *gRec {
		return &gRec{canon: int32(i), members: []int32{int32(i)}, ol: d.ws[i].work, dTitle: title, authors: []uint32{1}, isbnSet: map[int64]*isbnRow{}}
	}
	a, b := mk(0, "One, Two, and Three (Books 1, 2, & 3)"), mk(1, "One")
	ov, err := parseWorkOverrides("title\tOL1W\tOne\tx\nsame\tOL2W\tOL1W\tx\n")
	if err != nil {
		t.Fatal(err)
	}
	_, st, _ := applyOverrides(d, []*gRec{a, b}, ov)
	if a.dTitle != "One" || b.mergedTo != a || len(a.alts) != 0 || st["title set"] != 1 {
		t.Errorf("title %q, merged %v, alts %v, %v", a.dTitle, b.mergedTo == a, a.alts, st)
	}
	if _, err := parseWorkOverrides("title\tOL1W\t \tx\n"); err == nil {
		t.Error("empty title accepted")
	}
}
