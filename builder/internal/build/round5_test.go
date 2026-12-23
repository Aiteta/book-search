package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRound5Defaults: the winners are on by default; "round4" is the default before them.
func TestRound5Defaults(t *testing.T) {
	now, err := ParseRules("default")
	if err != nil {
		t.Fatal(err)
	}
	old, err := ParseRules("round4")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"drops_guarded", "textbook_guarded", "textbook_rest", "exam_wide", "copies_title", "keep_list", "hand_years", "graphic_form", "microform",
		"title_merge2", "stories_wide_fixed", "year_dates2", "year_second", "textbook_fixed", "isbn_release", "comic_subject", "school_edition", "drop_list", "outline_press", "lang_b", "study_b", "exempt_list"} {
		if !now[r] {
			t.Errorf("%s is off by default", r)
		}
		if old[r] {
			t.Errorf("%s is on in round4", r)
		}
	}
	for _, r := range strings.Split(Round4Rules, ",") {
		if r != "approved" && (!now[r] || !old[r]) {
			t.Errorf("%s: default %v, round4 %v", r, now[r], old[r])
		}
	}
	for _, r := range []string{"drops_narrow", "title_merge", "title_keep", "stories_wide", "year_dates", "year_recount", "year_round", "textbook_two", "textbook_wide"} {
		if now[r] {
			t.Errorf("%s is on by default", r)
		}
	}
	if off, err := ParseRules("default,-textbook_guarded,-textbook_rest,textbook_two"); err != nil || off["textbook_guarded"] || off["textbook_rest"] || !off["textbook_two"] || !off["textbook_fixed"] {
		t.Errorf("the older textbook rule can be put back: %v %v", off, err)
	}
	if off, err := ParseRules("default,-textbook_guarded"); err != nil || off["textbook_guarded"] || !off["exam_wide"] {
		t.Errorf("-textbook_guarded: %v %v", off, err)
	}
}

// TestSignsMissing: the textbook rule without its file is an error that says how to make it.
func TestSignsMissing(t *testing.T) {
	t.Setenv("OLB_SIGNS", filepath.Join(t.TempDir(), "none.db"))
	c := &Config{Date: "2026-11-30", Rules: map[string]bool{"textbook_guarded": true}}
	defer setDropRules(&Config{Rules: map[string]bool{}})
	if _, err := setDropRules(c); err == nil || !strings.Contains(err.Error(), "textsigns -editions") || !strings.Contains(err.Error(), "-textbook_guarded") {
		t.Errorf("missing file: %v", err)
	}
	os.WriteFile(os.Getenv("OLB_SIGNS"), []byte("not a database"), 0o644)
	if _, err := setDropRules(c); err == nil {
		t.Error("a broken file should be refused")
	}
	if s, err := setDropRules(&Config{Rules: map[string]bool{}}); s != nil || err != nil {
		t.Errorf("rule off: %v %v", s, err)
	}
}

// TestOverrideRules: the rows below "#switch" count only with their rule; each round-5 row has a source.
func TestOverrideRules(t *testing.T) {
	ov, err := parseWorkOverrides(workOverridesTSV)
	if err != nil {
		t.Fatal(err)
	}
	old, _ := ParseRules("round4")
	now, _ := ParseRules("default")
	n4, n5 := overridesOn(&Config{Rules: old}, ov), overridesOn(&Config{Rules: now}, ov)
	keep, year, hand, guarded, exempt := 0, 0, 0, 0, 0
	for _, o := range n5 {
		switch {
		case o.kind == "keep":
			keep++
		case o.sw == "hand_years" && o.kind == "year":
			year++
		case o.sw == "textbook_fixed" && o.kind == "not_textbook", o.sw == "drop_list" && o.kind == "drop":
			hand++
		case o.sw == "textbook_guarded" && o.kind == "not_textbook":
			guarded++
		case o.sw == "exempt_list" && (o.kind == "exempt" || o.kind == "isbn"):
			exempt++
		case o.sw != "":
			t.Errorf("unexpected row %v", o)
		}
	}
	for _, o := range n4 {
		if o.kind == "keep" || o.sw != "" {
			t.Errorf("round4 has the row %v", o)
		}
	}
	// the rows of textbook_guarded count only with that rule; the course books of programming are kept
	// only by the older rule
	older := 0
	for _, o := range ov {
		if o.sw == "textbook_two+textbook_fixed" {
			older++
		}
	}
	for _, v := range []struct {
		rules            string
		narrow, guard, c bool
	}{{"default", true, true, false}, {"default,-textbook_guarded,textbook_wide", true, false, false}, {"default,-textbook_guarded,textbook_two", true, false, true}} {
		on, err := ParseRules(v.rules)
		if err != nil {
			t.Fatal(err)
		}
		h := readHandLists(overridesOn(&Config{Rules: on}, ov)).notTextbook
		if h["OL266290W"] != v.narrow || h["OL4774036W"] != v.guard || h["OL2722401W"] != v.guard || h["OL53184W"] != v.c || h["OL15828509W"] != v.c || h["OL1836494W"] != v.c {
			t.Errorf("%s: %v", v.rules, h)
		}
	}
	if keep == 0 || year != 59 || hand != 12 || guarded != 29 || exempt != 23 || older != 3 || len(n5) != len(n4)+keep+year+hand+guarded+exempt || len(n5)+older != len(ov) {
		t.Errorf("%d rows, %d in round4, %d in default: %d keep, %d year", len(ov), len(n4), len(n5), keep, year)
	}
	for _, l := range strings.Split(workOverridesTSV[strings.Index(workOverridesTSV, "#switch"):], "\n") {
		if l != "" && l[0] != '#' && !strings.Contains(l, "source: ") {
			t.Errorf("no source: %q", l)
		}
	}
	for _, bad := range []string{"keep\tOL1W\t\twhy; source: x", "keep\tOL1W\tName", "keep\tOL1W\tName\tno reason given",
		"keep\tark:/12148/x\tName\twhy; source: x", "#switch other\nyear\tOL1W\t1900",
		"drop\tOL1W\tcopycat\tno source given", "drop\tOL1W\tguide\twhy; source: x", "not_textbook\tOL1W\tName"} {
		if _, err := parseWorkOverrides(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

// foundation: a trilogy volume ranked above its third part, its three parts and a boxed set.
func foundation() (*candData, []*gRec) {
	d := &candData{authors: map[uint32]*authorRec{1: {name: "Isaac Asimov"}}}
	add := func(work uint32, title string, readers int, eds ...*edRec) *gRec {
		w := &wRec{work: work, title: title, logs: readers, eds: eds, authors: []uint32{1}}
		d.ws = append(d.ws, w)
		i := int32(len(d.ws) - 1)
		return &gRec{canon: i, members: []int32{i}, ol: work, title: title, dTitle: title, authors: []uint32{1}, listed: []uint32{1},
			readersMax: readers, edCount: len(eds), fiction: "fiction", year: 1951, isbnSet: map[int64]*isbnRow{}, dispLang: 1}
	}
	id := uint32(0)
	ed := func(title, sub string, isbn ...int64) *edRec {
		id++
		return &edRec{id: id, lang: 1, title: title, sub: sub, isbns: isbn, pages: 200}
	}
	all := []*gRec{
		add(1, "Foundation", 900, ed("Foundation", "", 101), ed("Foundation", "", 102)),
		add(2, "Foundation and Empire", 500, ed("Foundation and Empire", "", 201)),
		add(46390, "The Foundation Trilogy (Foundation / Foundation and Empire / Second Foundation)", 400,
			ed("The Foundation Trilogy", "", 401), ed("The Foundation Trilogy", "", 101), // 101 is Foundation's
			ed("Second Foundation", "", 402),                                   // a part filed under the volume
			ed("Foundation", "Foundation and empire ; Second foundation", 403), // the volume under its first part's name
			ed("The Foundation Trilogy", "", 404)),                             // also on the boxed set
		add(3, "Second Foundation", 300, ed("Second Foundation", "", 301)),
		add(4, "Foundation / Foundation and Empire / Second Foundation", 100, ed("Foundation 3-Book Boxed Set", "", 404, 405)),
	}
	return d, all
}

func isbnsOf(g *gRec) map[int64]bool {
	m := map[int64]bool{}
	for _, r := range g.isbns {
		m[r.isbn] = true
	}
	return m
}

// TestKeep: a listed volume stays, with its own name and ISBNs and none of its parts'.
func TestKeep(t *testing.T) {
	rules, _ := ParseRules("default")
	c := &Config{RefCut: 100, Rules: rules}
	run := func(rows map[uint32]string) []*gRec {
		d, all := foundation()
		markKept(d, all, rows)
		for _, g := range all {
			showKept(g)
		}
		claimed := map[int64]*gRec{}
		for _, own := range []bool{false, true} {
			for _, g := range all {
				if (g.ownName != "") == own {
					claimISBNs(d, g, claimed)
				}
			}
		}
		omnibusPass(c, d, all)
		reclaimKept(d, all, claimed)
		return all
	}
	base := run(nil)
	if base[2].drop != "omnibus" || base[4].drop != "omnibus" {
		t.Fatalf("without the row: %q %q", base[2].drop, base[4].drop)
	}
	all := run(map[uint32]string{46390: "The Foundation Trilogy"})
	v := all[2]
	if v.drop != "" || v.dTitle != "The Foundation Trilogy" || all[4].drop != "omnibus" {
		t.Fatalf("volume: drop %q title %q; boxed set %q", v.drop, v.dTitle, all[4].drop)
	}
	for i, want := range map[int][]int64{0: {101, 102}, 1: {201}, 2: {401, 403, 404}, 3: {301, 402}} {
		got := isbnsOf(all[i])
		if len(got) != len(want) {
			t.Errorf("%q has %v, want %v", all[i].dTitle, got, want)
		}
		for _, x := range want {
			if !got[x] {
				t.Errorf("%q lacks %d (%v)", all[i].dTitle, x, got)
			}
		}
	}
}

// TestKeptApart: a kept volume merges with no part, whatever titles they share.
func TestKeptApart(t *testing.T) {
	rules, _ := ParseRules("default")
	c := &Config{RefCut: 100, Rules: rules}
	run := func(own string) (first, vol, dup *gRec, left int) {
		d := &candData{authors: map[uint32]*authorRec{1: {name: "Edith Wharton"}}}
		mk := func(work uint32, title string, readers int) *gRec {
			d.ws = append(d.ws, &wRec{work: work, title: title})
			i := int32(len(d.ws) - 1)
			return &gRec{canon: i, members: []int32{i}, ol: work, title: title, dTitle: title, authors: []uint32{1}, listed: []uint32{1},
				readersMax: readers, edCount: 1, year: 1924, isbnSet: map[int64]*isbnRow{}, dispLang: 1}
		}
		first, vol, dup = mk(1, "The Old Maid", 9000), mk(2, "Old New York", 40), mk(3, "Old New York", 2)
		first.titleFR, first.titleEN = "Old New York", "Old New York" // the volume's name on a part
		vol.ownName = own
		final := []*gRec{first, vol, dup}
		final, _, _ = sameBookPass(c, d, final)
		final, _, _ = altSameBook(c, d, final)
		final, _, _ = tomeRecords(d, final)
		final, _, _ = transTitleMerge(d, final)
		final, _, _, _ = lateOmnibus(d, final)
		return first, vol, dup, len(final)
	}
	if _, vol, _, _ := run(""); vol.mergedTo == nil {
		t.Error("without the row the volume should merge into the part (else this test shows nothing)")
	}
	first, vol, _, _ := run("Old New York")
	if vol.drop != "" || first.drop != "" {
		t.Errorf("volume %q (%s), part %q (%s)", vol.drop, vol.dropReason, first.drop, first.dropReason)
	}
}

// TestGraphicForm: Sapiens is not a comic; a graphic memoir, a manga, a small record and a series record keep the mark.
func TestGraphicForm(t *testing.T) {
	d := &candData{}
	mk := func(fic string, genres []string, eds, comic, subs int) *gRec {
		w := &wRec{}
		for i := 0; i < eds; i++ {
			e := &edRec{title: "Sapiens"}
			if i < subs {
				e.sub = strings.Repeat("x", i+1)
			}
			if i < comic {
				e.fmtRaw = "Graphic novel"
			}
			w.eds = append(w.eds, e)
		}
		d.ws = append(d.ws, w)
		return &gRec{members: []int32{int32(len(d.ws) - 1)}, form: "graphic", fiction: fic, genres: genres}
	}
	all := []*gRec{
		mk("nonfiction", []string{"History"}, 63, 1, 13), // Sapiens
		mk("nonfiction", []string{"Graphic Memoir"}, 40, 0, 0),
		mk("nonfiction", []string{"History"}, 40, 5, 0),
		mk("nonfiction", []string{"History"}, 9, 0, 0),
		mk("fiction", []string{"Fantasy"}, 36, 0, 0),
		mk("nonfiction", []string{"Leadership & Management"}, 134, 1, 116), // Careers in Focus
	}
	if n, _ := clearGraphicForm(d, all, true); n != 1 || all[0].form != "" {
		t.Errorf("cleared %d, first %q", n, all[0].form)
	}
}

// TestTextbooksLeaveLate: a marked textbook still takes its study aids and bundles out, frees a short
// book with its title, and leaves with its other records.
func TestTextbooksLeaveLate(t *testing.T) {
	rules, _ := ParseRules("default")
	c := &Config{RefCut: 100, Rules: rules}
	d := &candData{authors: map[uint32]*authorRec{1: {name: "Patricia Potter"}, 2: {name: "Geralyn Ochs"}, 3: {name: "Paul Wilkinson"}}}
	mk := func(a uint32, title string, readers, pages int, genre string) *gRec {
		d.ws = append(d.ws, &wRec{work: uint32(len(d.ws) + 1), title: title})
		i := int32(len(d.ws) - 1)
		return &gRec{canon: i, members: []int32{i}, ol: uint32(i + 1), authors: []uint32{a}, listed: []uint32{a}, dTitle: title, title: title,
			readersMax: readers, year: 2000, pages: pages, fiction: "nonfiction", genres: []string{genre}, genreSrc: 1, isbnSet: map[int64]*isbnRow{}, dispLang: 1}
	}
	book := mk(1, "Fundamentals of nursing", 900, 1400, "Medicine")
	book.textbook = "house+editions+companion"
	aid := mk(2, "Study guide for Fundamentals of nursing", 5, 323, "Medicine")
	short := mk(3, "Fundamentals of nursing", 5, 120, "Medicine")
	other := mk(1, "Fundamentals of nursing", 2, 1400, "Medicine")
	all := []*gRec{book, aid, short, other}
	copycatPass(c, d, all)
	if aid.drop != "copycat" || short.drop != "" {
		t.Errorf("study aid %q, short book %q", aid.drop, short.drop)
	}
	final, _, _ := sameBookPass(c, d, []*gRec{book, short, other})
	final, gone, st := takeTextbooks(c, final)
	if len(final) != 1 || final[0] != short || len(gone) != 1 || book.drop != "textbook" || st["records merged into them"] != 1 {
		t.Errorf("%d left, %d gone, %v", len(final), len(gone), st)
	}
	short.drop, book.drop, book.textbook = "", "", ""
	copycatPass(c, d, all)
	if short.drop != "copycat" {
		t.Error("beside a book that stays the short one is a copy")
	}
}

// TestMarkKept: the listed record need not be the group's main one, but the group must carry the name.
func TestMarkKept(t *testing.T) {
	d := &candData{ws: []*wRec{{work: 1, title: "Bulfinch's Mythology, illustrated"}, {work: 2, title: "Bulfinch's Mythology"}, {work: 3, title: "The Age of Fable"}}}
	rows := map[uint32]string{2: "Bulfinch's Mythology"}
	a, b := &gRec{canon: 0, ol: 1, members: []int32{0, 1}}, &gRec{canon: 2, ol: 3, members: []int32{2, 1}}
	if n := markKept(d, []*gRec{a, b}, rows); n != 1 || a.ownName == "" || b.ownName != "" {
		t.Errorf("%d marked, %q %q", n, a.ownName, b.ownName)
	}
}

// TestTextbookSwitches: one textbook rule at a time.
func TestTextbookSwitches(t *testing.T) {
	for _, bad := range []string{"default,textbook_wide", "default,textbook_two", "default,-textbook_guarded,textbook_wide,textbook_two"} {
		if _, err := ParseRules(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	for r, want := range map[string]bool{"default": true, "default,-textbook_guarded": false, "default,-textbook_guarded,textbook_wide": true, "default,-textbook_guarded,-textbook_rest,textbook_two": true} {
		on, err := ParseRules(r)
		if err != nil {
			t.Fatal(err)
		}
		if got := (&Config{Rules: on}).textbooks(); got != want {
			t.Errorf("%s: %v", r, got)
		}
		if got := requiresOn(on, "textbook_two(round5)"); got != want {
			t.Errorf("golden cases with %s: %v", r, got)
		}
	}
}

func TestRestKey(t *testing.T) {
	for in, want := range map[string]string{
		"Loose-Leaf Version for Psychology":                                               "psychology",
		"Principles of Economics, 7th Edition":                                            "principles of economics",
		"Biology with MasteringBiology Access Card":                                       "biology",
		"MyLab Statistics with Pearson eText -- Access Card -- for Elementary Statistics": "elementary statistics",
		"Calculus, Binder Ready Version":                                                  "calculus",
		"Organizational Behavior, Global Edition":                                         "organizational behavior",
		"Mastering the Art of French Cooking":                                             "mastering the art of french cooking",
		"La carte et le territoire":                                                       "carte et le territoire",
	} {
		if got := restKey(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// TestRestTextbooks: the small records of a textbook leave with it; a novel, another author's book, a
// better-ranked book and a listed book stay.
func TestRestTextbooks(t *testing.T) {
	d := &candData{}
	mk := func(id, author uint32, pos int, title string) *gRec {
		g := repGroup(d, id, title, author)
		g.pos, g.dTitle, g.fiction = pos, title, "nonfiction"
		return g
	}
	book := mk(1, 1, 100, "Principles of Economics")
	older := mk(2, 1, 900, "Principles of Economics, 3rd Edition")
	other := mk(3, 2, 901, "Principles of Economics")
	famous := mk(4, 1, 50, "Principles of Economics")
	novel := mk(5, 1, 902, "Principles of Economics")
	novel.fiction = "fiction"
	listed := mk(6, 1, 903, "Principles of Economics")
	d.hand.notTextbook = map[string]bool{"OL6W": true}
	kept, rest, st, _ := restTextbooks(&Config{RefCut: 10}, d, []*gRec{book}, []*gRec{famous, older, other, novel, listed})
	if len(rest) != 1 || rest[0] != older || older.drop != "textbook" || len(kept) != 4 || st["records of a textbook"] != 1 {
		t.Errorf("rest %d, kept %d, %v", len(rest), len(kept), st)
	}
}

// TestTextbookISBNs: a bare record gives an ISBN of a textbook to another author's book; the ISBN goes.
func TestTextbookISBNs(t *testing.T) {
	d := &candData{}
	full := &edRec{id: 1, title: "Fundamentals of Queueing Theory", pub: "Wiley", year: 2013, isbns: []int64{11, 12, 13}}
	book := repGroup(d, 1, "Fundamentals of queueing theory", 1, full)
	novel := repGroup(d, 2, "The message in the hollow oak", 2, &edRec{id: 2, title: "The Message in the Hollow Oak", isbns: []int64{11}},
		&edRec{id: 3, title: "The Message in the Hollow Oak", pub: "Grosset", year: 1935, isbns: []int64{12, 14}})
	own := repGroup(d, 3, "Queueing essays", 1, &edRec{id: 4, title: "Queueing essays", isbns: []int64{13}})
	for _, g := range []*gRec{novel, own} {
		for _, e := range d.ws[g.members[0]].eds {
			for _, i := range e.isbns {
				r := &isbnRow{isbn: i, ed: e.id}
				g.isbns, g.isbnSet[i] = append(g.isbns, r), r
			}
		}
	}
	n, _ := textbookISBNs(d, []*gRec{book}, []*gRec{novel, own})
	if n != 1 || len(novel.isbns) != 2 || novel.isbnSet[11] != nil || len(own.isbns) != 1 {
		t.Errorf("%d taken, %d left, %d with a shared author", n, len(novel.isbns), len(own.isbns))
	}
}

func TestSeriesMain(t *testing.T) {
	for in, want := range map[string]string{"Prentice Hall Literature -- Gold": "prentice hall literature", "Prentice Hall: Literature": "", "Biology: the core": "", "Sapiens": ""} {
		if got := seriesMain(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
