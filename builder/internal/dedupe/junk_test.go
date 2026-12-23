package dedupe

import "testing"

func TestJunk(t *testing.T) {
	if Junk("Composition Notebook", "wide ruled 120 pages", 2019, 0, nil) == "" {
		t.Error("composition notebook not flagged")
	}
	if Junk("The Diary of a Young Girl", "", 1947, 0, nil) != "" {
		t.Error("real diary flagged")
	}
	if Junk("Journal", "lined notebook for women", 2020, 0, nil) == "" {
		t.Error("weak+sign not flagged")
	}
	if Junk("Composition Notebook", "", 2019, 10, nil) != "" {
		t.Error("readers should spare it")
	}
}

func TestGroupSmall(t *testing.T) {
	ws := []Work{
		{Title: "Frankenstein", Authors: []uint32{1}},
		{Title: "Frankenstein; or, The Modern Prometheus", Authors: []uint32{1}},
		{Title: "Frankenstein", Sub: "a study guide", Authors: []uint32{2, 1}},
		{Title: "Dune", Authors: []uint32{3}},
	}
	names := map[uint32][]string{1: {"Mary Shelley"}, 2: {"SparkNotes"}, 3: {"Frank Herbert"}}
	r := Group(ws, names)
	if r.Canon[1] != 0 || r.Canon[2] == 0 || r.Canon[3] != 3 {
		t.Errorf("canon %v", r.Canon)
	}
}
