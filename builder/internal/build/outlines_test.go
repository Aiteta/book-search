package build

import (
	"reflect"
	"testing"
)

func pubRec(pubs ...string) *wRec {
	w := &wRec{}
	for _, p := range pubs {
		w.eds = append(w.eds, &edRec{title: "Molecular Biology of the Cell", pub: p})
	}
	return w
}

func TestOutlineOnly(t *testing.T) {
	for _, c := range []struct {
		w    *wRec
		want bool
	}{
		{pubRec("AIPI"), true},
		{pubRec("Academic Internet Publishers"), true},
		{pubRec("Academic Internet Publishers Incorporated"), true},
		{pubRec("Cram101 Incorporated", "Cram101."), true},
		{pubRec("Cram101 textbook reviews"), true},
		{pubRec("AIPI", "Doubleday"), false}, // The Presentation of Self in Everyday Life holds one
		{pubRec("AIPI", ""), false},
		{pubRec("Academic Press"), false},
		{pubRec("American Institute of Physics"), false},
		{pubRec(), false},
	} {
		if got := outlineOnly(c.w); got != c.want {
			t.Errorf("%v: %v", c.w.eds, got)
		}
	}
}

// TestSplitOutlines: outlines leave their groups; a group led by one gets its first real record.
func TestSplitOutlines(t *testing.T) {
	a, b := pubRec("AIPI"), pubRec("Garland")
	ws := []*wRec{b, a, b, a, b, b, a, a, a}
	canon := []int32{0, 0, 0, 3, 3, 3, 6, 6, 8}
	if n := splitOutlines(ws, canon); n != 4 {
		t.Errorf("%d taken out", n)
	}
	if want := []int32{0, 1, 0, 3, 4, 4, 6, 7, 8}; !reflect.DeepEqual(canon, want) {
		t.Errorf("%v, want %v", canon, want)
	}
}

// TestOutlineDrop: an outline is a guide with the switch, and stays without it.
func TestOutlineDrop(t *testing.T) {
	d := &candData{ws: []*wRec{pubRec("AIPI")}}
	g := &gRec{members: []int32{0}}
	decideDrop(&Config{Rules: map[string]bool{"outline_press": true}}, d, g, nil)
	if g.drop != "guide" || g.dropReason != "outline press" {
		t.Errorf("%q %q", g.drop, g.dropReason)
	}
	g = &gRec{members: []int32{0}}
	decideDrop(&Config{Rules: map[string]bool{}}, d, g, nil)
	if g.drop != "" {
		t.Errorf("without the switch: %q", g.drop)
	}
}
