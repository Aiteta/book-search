package guides

import "testing"

// TestComponentsAltKeys (fix round 3): a listed title can name a work through its other titles
// ("Nineteen Eighty-Four" is the work shown as "1984").
func TestComponentsAltKeys(t *testing.T) {
	mk := func(id int, title string, keys ...string) *Member {
		return &Member{ID: id, Main: mainKey(title), Text: pad(title), First: 1, Title: title, AuthorIDs: []int64{1}, Keys: keys}
	}
	by := map[int64][]*Member{1: {mk(6, "1984", mainKey("Nineteen Eighty-Four")), mk(10, "Animal Farm")}}
	w := &Work{ID: 805, Title: "Animal Farm / Nineteen Eighty-Four", AuthorIDs: []int64{1}}
	comps, list := Components(w, "", by)
	if !list || len(comps) != 2 {
		t.Fatalf("Animal Farm / Nineteen Eighty-Four: list %v, %d comps", list, len(comps))
	}
	by = map[int64][]*Member{1: {mk(6, "1984"), mk(10, "Animal Farm")}}
	if _, list := Components(w, "", by); list {
		t.Fatalf("without the alt key it should not be a list")
	}
}
