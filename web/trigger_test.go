package web

import (
	"testing"

	"github.com/Aiteta/book-search/search"
)

// work builds a local result row with the match flags Decide reads.
func work(starts, exact bool, typos int, rank int64) search.Work {
	return search.Work{Rank: rank, Key: "/works/OL1W", Match: search.Match{Starts: starts, Exact: exact, Typos: typos}}
}

func result(stage string, ws ...search.Work) *search.Result {
	return &search.Result{Stage: stage, Works: ws, Candidates: len(ws)}
}

// isbn10With978 returns ten digits that start with 978 and pass the ISBN-10
// check (the first ten digits of an ISBN-13 being typed can look like this).
func isbn10With978(t *testing.T) string {
	for _, p := range []string{"978207036", "978030701", "978014032", "978184737"} {
		sum := 0
		for i := 0; i < 9; i++ {
			sum += int(p[i]-'0') * (10 - i)
		}
		c := (11 - sum%11) % 11
		if c < 10 {
			s := p + string(rune('0'+c))
			if _, ok := search.NormalizeISBN(s); ok {
				return s
			}
		}
	}
	t.Fatal("no 978 ISBN-10 found")
	return ""
}

func TestDecide(t *testing.T) {
	good := result("exact", work(true, true, 0, 10), work(false, false, 0, 20), work(true, false, 0, 30))
	noTitle := result("exact", work(false, false, 0, 10), work(false, false, 0, 20), work(false, false, 0, 30), work(true, false, 0, 40))
	cut := &search.Result{Stage: "exact", Works: []search.Work{work(false, false, 0, 1), work(false, false, 0, 2)}, Candidates: 120}
	isbnHit := &search.Result{Stage: "isbn", Works: []search.Work{work(false, false, 0, 1)}}
	cases := []struct {
		name    string
		q       string
		r       *search.Result
		limit   int
		cfg     TriggerConfig
		suggest bool
		reason  string
		after   int
	}{
		{"isbn in the file", "978-0-571-36487-9", isbnHit, 10, TriggerConfig{}, false, ReasonISBNHit, 0},
		{"isbn-13 miss goes at once", "9782330206796", result("none"), 10, TriggerConfig{}, true, ReasonISBNMiss, 0},
		{"isbn-10 miss goes at once", "2-07-036002-4", result("none"), 10, TriggerConfig{}, true, ReasonISBNMiss, 0},
		{"digits being typed", "978233020", result("none"), 10, TriggerConfig{}, false, ReasonISBNPartial, 700},
		{"twelve digits", "978233020679", result("none"), 10, TriggerConfig{}, false, ReasonISBNPartial, 700},
		{"bad check digit", "9782330206795", result("none"), 10, TriggerConfig{}, false, ReasonISBNPartial, 700},
		{"four-digit title is text", "1984", good, 10, TriggerConfig{}, false, ReasonOK, 700},
		{"too short", "dun", result("none"), 10, TriggerConfig{}, false, ReasonTooShort, 700},
		{"too short counts letters only", "l'é", result("none"), 10, TriggerConfig{}, false, ReasonTooShort, 700},
		{"no results", "the land and its people sedaris", result("none"), 10, TriggerConfig{}, true, ReasonNoResults, 700},
		{"partial", "teh metamorphosis kafka", &search.Result{Stage: "partial", Partial: true, Works: good.Works, Candidates: 3}, 10, TriggerConfig{}, true, ReasonPartial, 700},
		{"typo on the best result", "klara and teh sun", result("typo", work(true, true, 1, 5), work(true, false, 0, 9), work(true, false, 0, 11)), 10, TriggerConfig{}, true, ReasonTypo, 700},
		{"typo stage but exact best", "klara and the sun", result("typo", work(true, true, 0, 5), work(true, false, 1, 9), work(true, false, 1, 11)), 10, TriggerConfig{}, false, ReasonOK, 700},
		{"typo signal off", "klara and teh sun", result("typo", work(true, true, 1, 5), work(true, false, 0, 9), work(true, false, 0, 11)), 10, TriggerConfig{NoTypo: true}, false, ReasonOK, 700},
		{"no title match in top 3", "alexander richardson", noTitle, 10, TriggerConfig{}, true, ReasonNoTitle, 700},
		{"no-title signal off", "alexander richardson", noTitle, 10, TriggerConfig{TitleTop: -1}, false, ReasonOK, 700},
		{"a title match with a typo does not count", "strangers burden", result("exact", work(false, false, 0, 9), work(true, false, 2, 8), work(false, false, 0, 7)), 10, TriggerConfig{}, true, ReasonNoTitle, 700},
		{"few results with the title: ok", "convenience store woman murata", result("exact", work(true, true, 0, 3)), 10, TriggerConfig{}, false, ReasonOK, 700},
		{"few results without the title", "james everett", result("exact", work(false, false, 0, 3)), 10, TriggerConfig{}, true, ReasonFewResults, 700},
		{"few results, owner's draft", "convenience store woman murata", result("exact", work(true, true, 0, 3)), 10, TriggerConfig{FewAlways: true}, true, ReasonFewResults, 700},
		{"list cut by the limit is not few", "harry potter", cut, 2, TriggerConfig{TitleTop: -1}, false, ReasonOK, 700},
		{"good local results", "klara and the sun", good, 10, TriggerConfig{}, false, ReasonOK, 700},
		{"obscure top 3", "partita", result("exact", work(true, true, 0, 300000), work(true, false, 0, 400000), work(true, false, 0, 500000)), 10, TriggerConfig{ObscureRank: 200000}, true, ReasonObscure, 700},
		{"one popular in top 3", "partita", result("exact", work(true, true, 0, 300000), work(true, false, 0, 4000), work(true, false, 0, 500000)), 10, TriggerConfig{ObscureRank: 200000}, false, ReasonOK, 700},
		{"pause setting", "the land and its people sedaris", result("none"), 10, TriggerConfig{PauseMS: 900}, true, ReasonNoResults, 900},
		{"min chars setting", "dune", result("none"), 10, TriggerConfig{MinChars: 5}, false, ReasonTooShort, 700},
	}
	for _, c := range cases {
		h := Decide(c.q, c.r, c.limit, c.cfg)
		if h.Suggest != c.suggest || h.Reason != c.reason || h.AfterMS != c.after {
			t.Errorf("%s: Decide(%q) = %+v, want suggest %v reason %s after %d", c.name, c.q, h, c.suggest, c.reason, c.after)
		}
	}
	// Ten digits that start like an ISBN-13 wait for the pause.
	if h := Decide(isbn10With978(t), result("none"), 10, TriggerConfig{}); !h.Suggest || h.Reason != ReasonISBNMiss || h.AfterMS != 700 {
		t.Errorf("978 ISBN-10: %+v", h)
	}
	if h := Offline(); h.Suggest || h.Reason != ReasonOffline {
		t.Errorf("offline: %+v", h)
	}
	// Nil result (client-side use without a local file): text goes online.
	if h := Decide("the land and its people", nil, 0, TriggerConfig{}); !h.Suggest || h.Reason != ReasonNoResults {
		t.Errorf("nil result: %+v", h)
	}
}

func TestQueryChars(t *testing.T) {
	for q, want := range map[string]int{"": 0, "l'été": 4, "  dune ": 4, "1Q84": 4, "catch-22": 7, "Œ ü": 2} {
		if got := QueryChars(q); got != want {
			t.Errorf("QueryChars(%q) = %d, want %d", q, got, want)
		}
	}
	for q, want := range map[string]bool{"978-2-07-036002-4": true, "2070360024": true, "97820": false, "1984": false, "dune 1965": false} {
		if got := LooksLikeISBN(q); got != want {
			t.Errorf("LooksLikeISBN(%q) = %v", q, got)
		}
	}
}

// The member typed the whole title, then the author: a title match even when
// the search did not flag it (the author's name inside an alternative title).
func TestTitleThenAuthor(t *testing.T) {
	w := search.Work{Rank: 900, Title: "The fire next time", Match: search.Match{}}
	r := &search.Result{Stage: "exact", Works: []search.Work{w}, Candidates: 1}
	if h := Decide("The Fire Next Time Baldwin", r, 10, TriggerConfig{}); h.Suggest {
		t.Errorf("title + author: %+v", h)
	}
	alt := search.Work{Rank: 900, Title: "キッチン", Match: search.Match{MatchedTitle: "Kitchen"}}
	if h := Decide("kitchen yoshimoto", &search.Result{Stage: "exact", Works: []search.Work{alt}, Candidates: 1}, 10, TriggerConfig{}); h.Suggest {
		t.Errorf("matched edition title: %+v", h)
	}
	// A two-letter one-word title does not count ("It").
	it := search.Work{Rank: 5, Title: "It", Match: search.Match{}}
	if h := Decide("it ends with us hoover", &search.Result{Stage: "exact", Works: []search.Work{it}, Candidates: 1}, 10, TriggerConfig{}); !h.Suggest {
		t.Errorf("short title: %+v", h)
	}
}

// The member typed an author's name and sees that author's books
// (VERIFY.md, problem 1): few_results and no_title stay quiet.
func TestAuthorException(t *testing.T) {
	w := func(title, author string, aw, typos int) search.Work {
		return search.Work{Rank: 100, Title: title, Authors: []string{author}, Match: search.Match{Words: 2, AuthorWords: aw, Typos: typos}}
	}
	r := &search.Result{Stage: "exact", Works: []search.Work{w("It Ends With Us", "Colleen Hoover", 2, 0), w("Verity", "Colleen Hoover", 2, 0)}, Candidates: 2}
	if h := Decide("colleen hoover", r, 10, TriggerConfig{}); h.Suggest {
		t.Errorf("author name: %+v", h)
	}
	if h := Decide("colleen hoover", r, 10, TriggerConfig{NoAuthor: true}); !h.Suggest || h.Reason != ReasonFewResults {
		t.Errorf("author exception off: %+v", h)
	}
	// One word of the query is not in the authors (a title word the file
	// lacks): the exception does not apply.
	r1 := &search.Result{Stage: "exact", Works: []search.Work{w("It Ends With Us", "Colleen Hoover", 1, 0)}, Candidates: 1}
	if h := Decide("hoover verity2", r1, 10, TriggerConfig{}); !h.Suggest {
		t.Errorf("partial author match: %+v", h)
	}
	// A corrected author name does not count.
	r2 := &search.Result{Stage: "typo", Works: []search.Work{w("It Ends With Us", "Colleen Hoover", 2, 1)}, Candidates: 1}
	if h := Decide("colleen hover", r2, 10, TriggerConfig{}); !h.Suggest {
		t.Errorf("typo in author: %+v", h)
	}
	// Stage C (a word dropped) never counts.
	r3 := &search.Result{Stage: "partial", Partial: true, Works: []search.Work{w("It Ends With Us", "Colleen Hoover", 2, 0)}, Candidates: 1}
	if h := Decide("colleen hoover zzzz", r3, 10, TriggerConfig{}); !h.Suggest {
		t.Errorf("partial: %+v", h)
	}
}

// One slip in a title the file has (VERIFY.md, problem 2): quiet when the
// first result's title starts with the typed words; not when the slip turns
// a whole typed title into another book or is in the author's name.
func TestTypoTitle(t *testing.T) {
	hobbit := search.Work{Rank: 50, Title: "The Hobbit", Authors: []string{"J.R.R. Tolkien"}, Match: search.Match{Words: 2, TitleWords: 2, Typos: 1, Exact: true, Starts: true}}
	r := &search.Result{Stage: "typo", Works: []search.Work{hobbit}, Candidates: 40}
	if h := Decide("the hobit", r, 10, TriggerConfig{}); h.Suggest {
		t.Errorf("the hobit: %+v", h)
	}
	if h := Decide("the hobit", r, 10, TriggerConfig{NoTypoTitle: true}); !h.Suggest {
		t.Errorf("rule off: %+v", h)
	}
	// "held michaels" -> Help Me Remember (Corinne Michaels): the typed title
	// is whole but matches only the start of a longer title.
	help := search.Work{Rank: 5000, Title: "Help Me Remember", Authors: []string{"Corinne Michaels"}, Match: search.Match{Words: 2, TitleWords: 1, AuthorWords: 1, Typos: 1, Starts: true}}
	if h := Decide("held michaels", &search.Result{Stage: "typo", Works: []search.Work{help}, Candidates: 1}, 10, TriggerConfig{}); !h.Suggest {
		t.Errorf("held michaels: %+v", h)
	}
	// The correction is in the author's name.
	atm := search.Work{Rank: 9000, Title: "The atmosphere", Authors: []string{"Redina Herman"}, Match: search.Match{Words: 2, TitleWords: 1, AuthorWords: 1, Typos: 1, Exact: true, Starts: true}}
	if h := Decide("atmosphere reid", &search.Result{Stage: "typo", Works: []search.Work{atm}, Candidates: 1}, 10, TriggerConfig{}); !h.Suggest {
		t.Errorf("atmosphere reid: %+v", h)
	}
	// Whole title with the slip, then the author spelled right: quiet.
	hp := search.Work{Rank: 3, Title: "Harry Potter and the Philosopher's Stone", Authors: []string{"J. K. Rowling"}, Match: search.Match{Words: 10, TitleWords: 9, AuthorWords: 1, Typos: 1, Exact: true, Starts: true}}
	if h := Decide("harry poter and the philosopher's stone rowling", &search.Result{Stage: "typo", Works: []search.Work{hp}, Candidates: 3}, 10, TriggerConfig{}); h.Suggest {
		t.Errorf("whole title + author: %+v", h)
	}
	// Two slips: the rule needs exactly one.
	two := hobbit
	two.Match.Typos = 2
	if h := Decide("the hobt", &search.Result{Stage: "typo", Works: []search.Work{two}, Candidates: 40}, 10, TriggerConfig{}); !h.Suggest {
		t.Errorf("two typos: %+v", h)
	}
}

// Surname first, then the start of a title (VERIFY.md, problem 1, author-first
// typing): quiet when the first typed word is the surname of a top-3
// result's author and every word matched; not when it is a first name.
func TestAuthorFirst(t *testing.T) {
	w := func(title, author string) search.Work {
		return search.Work{Rank: 100, Title: title, Authors: []string{author}, Match: search.Match{Words: 2, TitleWords: 1, AuthorWords: 1}}
	}
	r := &search.Result{Stage: "exact", Works: []search.Work{w("The Hobbit", "J.R.R. Tolkien"), w("The Silmarillion", "J.R.R. Tolkien")}, Candidates: 40}
	if h := Decide("tolkien the", r, 10, TriggerConfig{}); h.Suggest {
		t.Errorf("tolkien the: %+v", h)
	}
	if h := Decide("tolkien the", r, 10, TriggerConfig{NoAuthorFirst: true}); !h.Suggest {
		t.Errorf("author-first off: %+v", h)
	}
	a := &search.Result{Stage: "exact", Works: []search.Work{w("General English and French dictionary", "Alexander Spiers")}, Candidates: 5}
	if h := Decide("alexander richardson", a, 10, TriggerConfig{}); !h.Suggest {
		t.Errorf("first name: %+v", h)
	}
}
