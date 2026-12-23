package search

// Fix round 2 (round-4 review, iteration 2): the main work must not hide
// behind a less popular duplicate while its title is typed, and "&" titles
// stay on top while "and" is typed. Real-file tests use the 256 MB file
// (index256) and skip without it.

import (
	"context"
	"testing"
)

func hasKey(keys []string, k string) bool {
	for _, x := range keys {
		if x == k {
			return true
		}
	}
	return false
}

// The main work is the row shown (its own key, year, pages), first, while
// its title is typed: no reader edition, graphic novel or adaptation stands
// in for it (the duplicate goes to `also`).
func TestMainWorkNotHidden(t *testing.T) {
	ix := index256(t)
	const pp, tkam = "/works/OL66554W", "/works/OL3140822W"
	for _, c := range []struct{ q, key, dup string }{
		{"pride and pre", pp, "/works/OL14948838W"}, // was: 2000 reader edition, 4th
		{"pride and prej", pp, "/works/OL14948838W"},
		{"pride and preju", pp, "/works/OL14948838W"},
		{"to kill a m", tkam, "/works/OL20168372W"}, // was: 2018 graphic novel
		{"to kill a mo", tkam, "/works/OL20168372W"},
	} {
		w, _ := firstKey(t, ix, c.q)
		if w.Key != c.key {
			t.Errorf("%q: first %s %q (rank %d, %d), want %s", c.q, w.Key, w.Title, w.Rank, w.Year, c.key)
			continue
		}
		if !w.Match.Exact {
			t.Errorf("%q: main work not an exact title match", c.q)
		}
		if !hasKey(w.Also, c.dup) && !mergedInto(ix, c.dup, w.Rank) {
			t.Errorf("%q: duplicate %s not in also %v", c.q, c.dup, w.Also)
		}
	}
	// The other named works: shown under their own key in the top 3.
	for _, c := range []struct{ q, key string }{
		{"the scarlet l", ""}, {"gulliver's t", ""},
		{"guards! g", ""}, {"northern l", ""}, {"paradise l", ""}, {"twelfth n", ""},
	} {
		r, err := ix.Search(context.Background(), c.q, Options{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		for i, w := range r.Works {
			if i >= 3 {
				break
			}
			for _, a := range w.Also {
				var id int64
				if ix.db.QueryRow("SELECT id FROM work WHERE ol = ?", olNum(a)).Scan(&id) == nil && id < w.Rank {
					t.Errorf("%q: row %d %s %q (rank %d) hides more popular %s (rank %d)", c.q, i+1, w.Key, w.Title, w.Rank, a, id)
				}
			}
		}
	}
	// A duplicate that matches more typed words keeps its own row.
	if w, _ := firstKey(t, ix, "to kill a mockingbird graphic"); w.Key != "/works/OL20168372W" {
		t.Errorf("graphic novel typed: first %s %q", w.Key, w.Title)
	}
}

// mergedInto: the file merged the duplicate into this work (work_alias):
// the builder of 2026-12-20 21:33 merged the 2000 reader edition of Pride
// and Prejudice into the novel (fix round 3).
func mergedInto(ix *Index, key string, id int64) bool {
	var w int64
	return ix.db.QueryRow("SELECT work FROM work_alias WHERE ol = ?", olNum(key)).Scan(&w) == nil && w == id
}

func olNum(key string) string {
	const p, s = "/works/OL", "W"
	if len(key) > len(p)+len(s) {
		return key[len(p) : len(key)-len(s)]
	}
	return ""
}

// group() shows the most popular member that matches as well, with the
// group's best score, at the group's position.
func TestGroupShowsMostPopular(t *testing.T) {
	ix := &Index{feat: Features{Groups: true}}
	mk := func(id, grp int64, key string, score float64, words, typos int) *Work {
		return &Work{id: id, grp: grp, Key: key, Title: "T", Score: score, Rank: id, Match: Match{Words: words, Typos: typos}}
	}
	reader := mk(258242, 7, "/works/reader", 1050, 3, 0)
	other := mk(900, 8, "/works/other", 1040, 3, 0)
	main := mk(2, 7, "/works/main", 1025, 3, 0)
	worse := mk(1, 7, "/works/typo", 950, 3, 1) // more popular but one more typo: stays in also
	out := ix.group([]*Work{reader, other, main, worse}, Options{})
	if len(out) != 2 || out[0] != main || out[1] != other {
		t.Fatalf("rows: %v", keysOf(out))
	}
	if main.Score != 1050 {
		t.Errorf("representative score %v, want the group's best 1050", main.Score)
	}
	if want := []string{"/works/reader", "/works/typo"}; len(main.Also) != 2 || main.Also[0] != want[0] || main.Also[1] != want[1] {
		t.Errorf("also %v, want %v", main.Also, want)
	}
	if reader.Also != nil {
		t.Errorf("old head keeps also %v", reader.Also)
	}
	// A more popular member matching fewer words does not take the row.
	a := mk(500, 9, "/works/graphic", 1060, 5, 0)
	b := mk(24, 9, "/works/book", 900, 4, 0)
	out = ix.group([]*Work{a, b}, Options{})
	if len(out) != 1 || out[0] != a || !hasKey(a.Also, "/works/book") {
		t.Errorf("fewer words: rows %v also %v", keysOf(out), a.Also)
	}
}

func keysOf(ws []*Work) []string {
	var k []string
	for _, w := range ws {
		k = append(k, w.Key)
	}
	return k
}

// "&" titles stay in the top 3 at every keystroke once found ("angels an",
// "angels and", "angels and d", "noughts and crosses b").
func TestAmpersandWhileTyping(t *testing.T) {
	ix := index256(t)
	for _, c := range []struct{ q, key, from string }{
		{"angels and demons brown", "/works/OL76833W", "ang"},
		{"noughts and crosses blackman", "/works/OL4126109W", "noughts"},
		{"the city and the city mieville", "/works/OL19341943W", "the city and the c"},
		{"jack and jill patterson", "/works/OL167185W", "jack and j"},
		{"cat and mouse patterson", "/works/OL167169W", "cat and m"},
		{"rosencrantz and guildenstern are dead", "/works/OL804979W", "rosencrantz"},
	} {
		rs := []rune(c.q)
		for i := len([]rune(c.from)); i <= len(rs); i++ {
			q := string(rs[:i])
			r, err := ix.Search(context.Background(), q, Options{Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			pos := 0
			for j, w := range r.Works {
				if w.Key == c.key {
					pos = j + 1
					break
				}
			}
			if pos == 0 || pos > 3 {
				t.Errorf("%q: %s at position %d (0 = not in top 10)", q, c.key, pos)
			}
		}
	}
}

func TestIsAndWord(t *testing.T) {
	for _, c := range []struct {
		t       string
		partial bool
		want    bool
	}{
		{"and", false, true}, {"et", false, true}, {"and", true, true},
		{"an", true, true}, {"an", false, false}, {"a", true, false}, {"anne", true, false},
	} {
		if got := isAndWord(c.t, c.partial); got != c.want {
			t.Errorf("isAndWord(%q, %v) = %v", c.t, c.partial, got)
		}
	}
}
