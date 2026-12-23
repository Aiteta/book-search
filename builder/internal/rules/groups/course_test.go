package groups

import "testing"

// Real titles, all from the dev half.
func TestCourse(t *testing.T) {
	lw := []string{"Language & Words"}
	defer func(o string) { Course = o }(Course)
	for _, c := range []struct {
		r    Rec
		drop bool // by lang_b
	}{
		{Rec{Title: "German for dummies", Series: []string{"--For dummies"}, Genres: lw}, true},
		{Rec{Title: "Complete Spanish", Pubs: []string{"Living Language"}, Genres: lw}, true},
		{Rec{Title: "Spanish step-by-step", Genres: lw}, true},
		{Rec{Title: "Colloquial Slovak", Genres: lw}, true},
		{Rec{Title: "Swedish In Three Months", Genres: lw}, true},
		{Rec{Title: "Beginner's Russian", EdTitles: []string{"Beginner's Russian (Teach Yourself Languages)"}, Genres: lw}, true},
		{Rec{Title: "Czech", Series: []string{"Teach Yourself series"}, Genres: lw}, true},
		// stay: reference books, books on a language or on teaching it, readers, everything else
		{Rec{Title: "Korean", Series: []string{"Teach yourself"}, EdTitles: []string{"Korean", "Korean: a Comprehensive Grammar"}, Genres: lw}, false},
		{Rec{Title: "Finnish", Series: []string{"Routledge essential grammars"}, Genres: lw}, false},
		{Rec{Title: "Basic English Grammar For Dummies - UK", Genres: lw}, false},
		{Rec{Title: "501 Spanish Verbs", Sub: "Fully Conjugated in All the Tenses in a New, Easy-to-Learn Format", Genres: lw}, false},
		{Rec{Title: "Teach Yourself Hindi Dictionary", Genres: lw}, false},
		{Rec{Title: "Let's Learn Spanish Picture Dictionary", Genres: lw}, false},
		{Rec{Title: "First 100 phrases--French", Genres: lw}, false},
		{Rec{Title: "The CELTA course", Sub: "certificate in English language teaching to adults : trainee book", Genres: lw}, false},
		{Rec{Title: "An introduction to English runes", Genres: lw}, false},
		{Rec{Title: "Learn German Through Fairy Tales Beauty & the Beast Level 3", Genres: []string{"Fairy Tales", "Language & Words"}}, false},
		{Rec{Title: "Textes en Francais Facile - Level 1", Authors: "Victor Hugo"}, false}, // an easy "Les Misérables"
		{Rec{Title: "Lonely Planet Fast Talk Icelandic"}, false},                           // a phrase book
		{Rec{Title: "Learn German! Lerne Englisch! HEIDI", Authors: "Johanna Spyri"}, false},
		{Rec{Title: "Learning Chinese from Lao Tzu : Tao Te Ching", Authors: "Laozi & James Legge"}, false},
		{Rec{Title: "The French", Genres: []string{"History"}}, false},
		{Rec{Title: "Basic English", Series: []string{"Psyche miniatures. General series."}, Genres: lw}, false},
	} {
		c.r.Fiction = 0
		if c.r.EdTitles == nil {
			c.r.EdTitles = []string{c.r.Title}
		}
		Course = "b"
		if got := CourseReason(&c.r); (got != "") != c.drop {
			t.Errorf("lang_b %q: %q, want drop %v", c.r.Title, got, c.drop)
		}
		Course = ""
		if got := CourseReason(&c.r); got != "" {
			t.Errorf("off, but %q: %q", c.r.Title, got)
		}
	}
	Course = "a"
	if CourseReason(&Rec{Title: "German for dummies", EdTitles: []string{"German for dummies"}, Genres: lw}) == "" {
		t.Error("lang_a keeps German for dummies")
	}
	if CourseReason(&Rec{Title: "German for dummies", EdTitles: []string{"German for dummies"}, Genres: lw, Readers: 5000, Pubs: []string{"Wiley"}}) != "" {
		t.Error("lang_a drops a work with many readers")
	}
}
