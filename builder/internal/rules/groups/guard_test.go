package groups

import "testing"

// TestTextbookWideGuarded: what textbook_wide drops beyond textbook_two, and what textbook_guarded lets stay.
func TestTextbookWideGuarded(t *testing.T) {
	defer func() { Textbooks, TextbookFixed, TextbookWide, TextbookGuarded = false, false, false, false }()
	house := []string{"McGraw-Hill", "Pearson"}
	for _, x := range []struct {
		r                  Rec
		two, wide, guarded bool // dropped
	}{
		{Rec{Title: "Calculus", Year: 1987, NEd: 60, Pubs: house, EdNums: 9, Companions: 5}, true, true, true},
		{Rec{Title: "The C Programming Language", Year: 1978, NEd: 40, Pubs: []string{"Prentice Hall", "Prentice-Hall"}, Companions: 1}, false, true, true},
		{Rec{Title: "Statistics for People Who (Think They) Hate Statistics", Year: 2000, NEd: 27, Pubs: []string{"SAGE Publications", "Sage"}, EdNums: 6, Subjects: []string{"Statistics", "open_syllabus_project"}}, true, true, true},
		// two signs, publishers of both textbooks and other books
		{Rec{Title: "Biostatistics", Year: 1974, NEd: 15, Pubs: []string{"Wiley", "John Wiley & Sons"}, EdNums: 9, Companions: 2}, false, true, true},
		{Rec{Title: "A History of Rome", Year: 1974, NEd: 15, Pubs: []string{"Wiley", "Routledge"}, EdNums: 3}, false, false, false},
		// general readers
		{Rec{Title: "Mathematics for the Million", Year: 1936, NEd: 49, Pubs: []string{"W. W. Norton", "Allen & Unwin"}, EdNums: 4, Subjects: []string{"Mathematics", "Popular works", "Problems, exercises"}}, false, true, false},
		{Rec{Title: "Born to win", Year: 1971, NEd: 17, Pubs: []string{"Addison-Wesley", "Addison-Wesley Pub. Co.", "Signet"}, Companions: 1}, false, true, false},
		{Rec{Title: "Romney", Year: 2023, NEd: 4, Pubs: []string{"Scribner", "Cengage Gale"}, Companions: 1}, false, true, false},
		// reference books and guides
		{Rec{Title: "American electricians' handbook", Year: 1913, NEd: 12, Pubs: house, EdNums: 9}, false, true, false},
		{Rec{Title: "Grant's atlas of anatomy", Year: 1943, NEd: 17, Pubs: []string{"Lippincott Williams & Wilkins"}, EdNums: 9}, false, true, false},
		{Rec{Title: "The Bedford Handbook for Writers", Year: 1983, NEd: 25, Pubs: []string{"Bedford/St. Martin's"}, EdNums: 9}, false, true, true},
		{Rec{Title: "Refactoring", Year: 1999, NEd: 9, Pubs: []string{"Addison-Wesley Professional", "Pearson Education"}, Companions: 1}, false, true, false},
		{Rec{Title: "The Go Programming Language", Year: 2015, NEd: 7, Pubs: []string{"Addison-Wesley Professional", "Pearson"}, Subjects: []string{"Go", "open_syllabus_project"}}, false, true, true},
		// names that only look like a textbook house, and general publishers of the past
		{Rec{Title: "The girls", Year: 1972, NEd: 3, Pubs: []string{"Clarke", " Irwin", "Clarke", " Irwin and Co."}, Companions: 1}, false, true, false},
		{Rec{Title: "Managerial economics", Year: 1972, NEd: 3, Pubs: []string{"R. D. Irwin", "Irwin"}, Companions: 1}, false, true, true},
		{Rec{Title: "Fair play", Year: 1939, NEd: 3, Pubs: []string{"J.B. Lippincott Co.", "Frederick A. Stokes"}, Companions: 1, Genres: []string{"Politics"}}, false, true, false},
		// a scholarly work
		{Rec{Title: "The Origins of the First World War", Year: 1984, NEd: 26, Pubs: []string{"Routledge", "Longman"}, Genres: []string{"History"}, Subjects: []string{"World War, 1914-1918", "Textbooks"}}, false, true, false},
		// the word textbook in the title
		{Rec{Title: "Writing a textbook", Year: 1997, NEd: 2, Pubs: []string{"How to Books"}}, true, true, false},
		{Rec{Title: "Textbook of dendrology", Year: 1937, NEd: 9, Pubs: []string{"McGraw-Hill"}}, true, true, true},
	} {
		x.r.Fiction = -1
		Textbooks, TextbookFixed = true, true
		for i, want := range []bool{x.two, x.wide, x.guarded} {
			TextbookWide, TextbookGuarded = i > 0, i == 2
			if why := TextbookReason(&x.r); (why != "") != want {
				t.Errorf("%q (version %d): got %q, want dropped %v", x.r.Title, i, why, want)
			}
		}
	}
}
