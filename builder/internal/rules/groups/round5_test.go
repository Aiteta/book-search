package groups

import "testing"

// Round 5: the drop rules drops_narrow, textbook_two and exam_wide.

func TestNarrow(t *testing.T) {
	defer func() { Narrow = false }()
	type c struct {
		r            Rec
		asis, narrow string
	}
	g := func(x ...string) []string { return x }
	cases := []c{
		// plain cases: dropped in both versions
		{Rec{Title: "Solutions manual to accompany Air Pollution Control"}, "school", "school"},
		{Rec{Title: "Fodor's Prague"}, "travelguide", "travelguide"},
		{Rec{Title: "Conference Proceedings of the 2023 3rd International Joint Conference on Energy"}, "academic", "academic"},
		{Rec{Title: "Toyota Celica owners workshop manual"}, "manual", "manual"},
		{Rec{Title: "Italian phrase book"}, "language", "language"},
		{Rec{Title: "Teatime Wall Calendar 2023"}, "calendar", "calendar"},
		// the owner's cautious defaults: dictionaries, grammars, almanacs, price guides, music methods stay
		{Rec{Title: "The Merriam-Webster Dictionary"}, "language", ""},
		{Rec{Title: "Basic English Grammar"}, "language", ""},
		{Rec{Title: "The World Almanac for Kids"}, "calendar", ""},
		{Rec{Title: "Miller's Antiques Price Guide"}, "catalogue", ""},
		{Rec{Title: "A Modern Method for Guitar - Volume 1"}, "music", ""},
		// a brand that also makes books to read
		{Rec{Title: "Lonely Planet Epic Bike Rides of Australia and New Zealand"}, "travelguide", ""},
		// a plain Lonely Planet guide is dropped by its brand only: narrow keeps it
		{Rec{Title: "Lonely Planet Sweden"}, "travelguide", ""},
		// self-help workbooks are not school books
		{Rec{Title: "Unmasking Workbook for Autistic Adults", Genres: g("Self-Help")}, "school", ""},
		{Rec{Title: "The runners' repair manual"}, "manual", ""},
		// one odd edition does not decide for the book
		{Rec{Title: "African Ceremonies 2001 calendar", EdTitles: g("African Ceremonies", "African ceremonies: abridged", "African Ceremonies 2001 calendar", "African ceremonies (Abrams)")}, "calendar", ""},
		// a list at the back of a book
		{Rec{Title: "The private diary of Dr. John Dee, and the catalogue of his library of manuscripts"}, "catalogue", ""},
		// words joined across punctuation
		{Rec{Title: "Learning to teach English", Sub: "Grammar and all that"}, "language", ""},
	}
	for _, x := range cases {
		x.r.Fiction = -1
		for m, want := range map[bool]string{false: x.asis, true: x.narrow} {
			Narrow = m
			got, why := Classify(&x.r)
			if got != want {
				t.Errorf("narrow %v %q: got %q (%s), want %q", m, x.r.Title, got, why, want)
			}
		}
	}
	// microform scans: narrow asks for the words of a pamphlet
	voyage := Rec{Title: "La mer glacée du pôle", Year: 1880, NEd: 1, NMf: 1, NFmt: 1, Fiction: -1, Genres: g("Adventure & Exploration")}
	speech := Rec{Title: "Discours sur le budget", Year: 1876, NEd: 1, NMf: 1, NFmt: 1, Fiction: -1, Genres: g("Politics")}
	for m, want := range map[bool][2]string{false: {"microform", "microform"}, true: {"", "microform"}} {
		Narrow = m
		a, _ := Classify(&voyage)
		b, _ := Classify(&speech)
		if a != want[0] || b != want[1] {
			t.Errorf("narrow %v microform: got %q %q, want %v", m, a, b, want)
		}
	}
}

func TestTextbooks(t *testing.T) {
	defer func() { Textbooks = false }()
	Textbooks = true
	house := []string{"McGraw-Hill", "Irwin"}
	subj := []string{"Accounting -- Textbooks"}
	type c struct {
		r    Rec
		drop bool
	}
	for _, x := range []c{
		{Rec{Title: "Textbook of Pathology", NEd: 1}, true},
		{Rec{Title: "The de-textbook", NEd: 1, Genres: []string{"Humor (Nonfiction)"}}, false},
		{Rec{Title: "Heat transfer", Year: 1968, NEd: 17, Pubs: house, EdNums: 8, Companions: 2}, true},
		{Rec{Title: "Geomorphology", Year: 1978, NEd: 8, Pubs: house, Companions: 1}, false},                                                  // one sign
		{Rec{Title: "Abnormal Psychology", Year: 1974, NEd: 75, Pubs: []string{"Wiley", "J. Wiley & Sons"}, EdNums: 9, Companions: 3}, false}, // no textbook house
		// popular books: one sign or none, or a general publisher
		{Rec{Title: "Hidden Figures", Year: 2016, NEd: 30, Pubs: []string{"William Morrow", "HarperCollins"}, Companions: 3}, false},
		{Rec{Title: "How to Cook Everything", Year: 1998, NEd: 20, Pubs: []string{"Macmillan", "Wiley"}, EdNums: 2, Genres: []string{"Cookbooks"}}, false},
		{Rec{Title: "I Know Why the Caged Bird Sings", Year: 1969, NEd: 80, Pubs: []string{"Bantam", "Random House", "Virago"}, Companions: 9, Subjects: subj}, false},
		{Rec{Title: "The Elements of Style", Year: 1918, NEd: 400, Pubs: []string{"Longman", "Penguin", "Independently Published", "Tribeca"}, EdNums: 4, Companions: 2}, false},
		{Rec{Title: "Anatomy of Melancholy", Year: 1621, NEd: 90, Pubs: house, EdNums: 6, Companions: 1}, false},
		{Rec{Title: "Positioning", Year: 1980, NEd: 23, Pubs: house, EdNums: 2}, false},
		{Rec{Title: "Law dictionary", Year: 1933, NEd: 23, Pubs: house, EdNums: 6}, false},
	} {
		x.r.Fiction = -1
		if why := TextbookReason(&x.r); (why != "") != x.drop {
			t.Errorf("%q: got %q, want dropped %v", x.r.Title, why, x.drop)
		}
	}
}

func TestExams(t *testing.T) {
	defer func() { ExamWide = false }()
	ExamWide = true
	for title, drop := range map[string]bool{
		"Oswaal CBSE Question Bank Class 10 Science": true, "JEE Main Chapterwise Physics": true, "Exam Ref AZ-900 Microsoft Azure Fundamentals": true,
		"AWS Certified Security Study Guide": true, "MCQs in anatomy": true, "Cambridge IGCSE Biology": true, "ACCA Performance Management": true,
		"The Empathy Exams": false, "The Final Exam (School of Fear #3)": false, "Insight Guides Costa Rica": false, "The art of cross-examination": false,
		"Barbarians at the Gate": false, "Multiple Choice Chess": false, "How to pass exams": false, "Le concours de pâtisserie": false,
		// "revise": the revision series and exam courses, not French "révisé"
		"Pearson REVISE Edexcel GCSE History": true, "Oxford Revise AQA Biology": true, "Revise for AS Psychology": true, "Revise A Level Chemistry": true,
		"Nouveau dictionnaire biblique. Révisé et augmenté": false, "Le code du travail révisé": false, "Revise us again": false,
	} {
		if why := ExamReason(&Rec{Title: title, Fiction: -1}); (why != "") != drop {
			t.Errorf("%q: got %q, want dropped %v", title, why, drop)
		}
	}
}

// An instrument method is not a school book, a school's music book is.
func TestMusicMethodIsNoSchoolBook(t *testing.T) {
	defer func() { Narrow = false }()
	Narrow = true
	for title, want := range map[string]string{
		"Mel Bay Modern Guitar Method Grade 1":             "",
		"Modern Guitar Method: Grade 3":                    "",
		"Piano lessons, grade 2":                           "",
		"Silver Burdett Music, Teacher's Edition, Grade 3": "school",
		"Spectrum Math Workbook, Grade 4":                  "school",
	} {
		if got, why := Classify(&Rec{Title: title, Fiction: -1}); got != want {
			t.Errorf("%q: got %q (%s), want %q", title, got, why, want)
		}
	}
}

// Records known only from the French national library: the approved groups only.
func TestClassifyApproved(t *testing.T) {
	defer func() { Narrow = false }()
	Narrow = true
	for title, want := range map[string][2]string{
		"Le guide de voyage du système solaire": {"travelguide", ""},
		"Cahier de coloriage":                   {"colouring", "colouring"},
	} {
		r := &Rec{Title: title, Fiction: -1}
		a, _ := Classify(r)
		b, _ := ClassifyApproved(r)
		if a != want[0] || b != want[1] {
			t.Errorf("%q: got %q and %q, want %v", title, a, b, want)
		}
	}
}

func TestCompanionOf(t *testing.T) {
	for in, want := range map[string]string{
		"Student solutions manual to accompany Calculus, 5th edition": "calculus",
		"Study guide for Economics":                                   "economics",
		"Organic chemistry study guide":                               "organic chemistry",
		"The study of guides":                                         "",
	} {
		got := ""
		if k := CompanionOf(in, ""); len(k) > 0 {
			got = k[0]
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// TestWideExam: the drops of exam_wide are told apart from round 4's (they have no drift band yet).
func TestWideExam(t *testing.T) {
	for why, want := range map[string]bool{"exam:neet": true, "school exam:gcse": true, "exam press:arihant": true, "title:sat": false, "": false} {
		if WideExam(why) != want {
			t.Errorf("%q: want %v", why, want)
		}
	}
}

// TestTextbookFixed: the repairs of textbook_two, each next to a textbook that must still go.
func TestTextbookFixed(t *testing.T) {
	defer func() { Textbooks, TextbookFixed = false, false }()
	house := []string{"Addison-Wesley", "Pearson"}
	osp := []string{"Computer programming", "Open Syllabus Project"}
	for _, x := range []struct {
		r          Rec
		old, fixed bool // dropped
	}{
		// "open syllabus project" stays a sign (blind test keep-or-drop); Stroustrup is kept by hand
		{Rec{Title: "The C++ programming language", Year: 1985, NEd: 18, Pubs: house, EdNums: 3, Subjects: osp}, true, true},
		{Rec{Title: "Chemistry", Year: 1977, NEd: 60, Pubs: house, EdNums: 9, Companions: 5, Subjects: osp}, true, true},
		{Rec{Title: "Accounting", Year: 1977, NEd: 60, Pubs: house, EdNums: 9, Subjects: append([]string{"Accounting -- Textbooks"}, osp...)}, true, true},
		// Free Press of Glencoe is not Glencoe
		{Rec{Title: "Diffusion of innovations", Year: 1962, NEd: 7, Pubs: []string{"Free Press of Glencoe", "Free Press"}, EdNums: 3, Companions: 1}, true, false},
		{Rec{Title: "Physics", Year: 1995, NEd: 7, Pubs: []string{"Glencoe/McGraw-Hill", "Glencoe"}, EdNums: 3, Companions: 1}, true, true},
		// Lehrbuch only in the original title
		{Rec{Title: "Lehrbuch der Dogmengeschichte", Shown: "History of Dogma ", Year: 1886, NEd: 40}, true, false},
		{Rec{Title: "Lehrbuch der Psychiatrie", Shown: "Lehrbuch der Psychiatrie ", Year: 1879, NEd: 4}, true, true},
		// books about textbooks
		{Rec{Title: "Teaching what really happened", Sub: "how to avoid the tyranny of textbooks and get students excited about doing history", NEd: 2}, true, false},
		{Rec{Title: "Nature of Science in General Chemistry Textbooks", NEd: 2}, true, false},
		{Rec{Title: "Sherlock Holmes And Dr. Watson", Sub: "A Textbook Of Friendship", NEd: 2}, true, false},
		{Rec{Title: "Textbook of Pathology", NEd: 1}, true, true},
		{Rec{Title: "[Pakistan Studies textbooks from Pakistan]", NEd: 1}, true, true},
		// reference manuals
		{Rec{Title: "The Gregg Reference Manual", Year: 1951, NEd: 24, Pubs: house, EdNums: 9, Companions: 2}, true, false},
		// personal finance in second place does not save a textbook
		{Rec{Title: "The Economics of Money, Banking, and Financial Markets", Year: 1986, NEd: 68, Pubs: house, EdNums: 9, Companions: 5, Genres: []string{"Economics", "Personal Finance"}}, true, true},
	} {
		x.r.Fiction = -1
		for _, fixed := range []bool{false, true} {
			Textbooks, TextbookFixed = true, fixed
			want := x.old
			if fixed {
				want = x.fixed
			}
			if why := TextbookReason(&x.r); (why != "") != want {
				t.Errorf("%q (fixed %v): got %q, want dropped %v", x.r.Title, fixed, why, want)
			}
		}
		Textbooks = false
		if why := TextbookReason(&x.r); why != "" {
			t.Errorf("%q: %q with textbook_two off", x.r.Title, why)
		}
	}
}
