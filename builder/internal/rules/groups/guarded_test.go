package groups

import "testing"

// Switch drops_guarded: members of the dropped groups that go, and the neighbours that stay.
func TestGuarded(t *testing.T) {
	defer func() { Guarded = false }()
	Guarded = true
	g := func(x ...string) []string { return x }
	guide := g("Travel Guides")
	for _, x := range []struct {
		r    Rec
		want string
	}{
		// travel guides
		{Rec{Title: "Lonely Planet Greece", Pubs: g("Lonely Planet")}, "travelguide"},
		{Rec{Title: "The rough guide to China", Pubs: g("Rough Guides")}, "travelguide"},
		{Rec{Title: "Pocket Budapest", Pubs: g("Lonely Planet"), Authors: "Lonely Planet"}, "travelguide"},
		{Rec{Title: "Greece", Pubs: g("Lonely Planet"), Genres: guide}, "travelguide"},
		{Rec{Title: "Let's Go Europe", Authors: "Harvard Student Agencies"}, "travelguide"},
		{Rec{Title: "Wallpaper City Guide: Lisbon", Pubs: g("Phaidon")}, "travelguide"},
		{Rec{Title: "Kauai Revealed", Pubs: g("Wizard Publications")}, "travelguide"},
		{Rec{Title: "The rough guide to jazz", Pubs: g("Rough Guides"), Genres: g("Music")}, ""},
		{Rec{Title: "The Rough Guide to The Lost Symbol", Pubs: g("Rough Guides")}, ""},
		{Rec{Title: "Let's go home, little bear", Authors: "Martin Waddell", Fiction: 1, Form: "picture"}, ""},
		{Rec{Title: "Let's go for a drive!", Authors: "Mo Willems", Fiction: 1}, ""},
		{Rec{Title: "A Year in Provence", Authors: "Peter Mayle", Genres: g("Travel Writing")}, ""},
		{Rec{Title: "Lonely Planet Epic Bike Rides of the World", Pubs: g("Lonely Planet"), Genres: guide}, ""},
		{Rec{Title: "By the Seat of My Pants", Sub: "Humorous Tales of Travel and Misadventure", Pubs: g("Lonely Planet"), Genres: g("Travel Writing", "Humor")}, ""},
		{Rec{Title: "The Hitchhiker's Guide to the Galaxy", Authors: "Douglas Adams", Fiction: 1, Form: "novel"}, ""},
		{Rec{Title: "Michelin Red Guide", EdTitles: g("Main cities, Europe", "Ireland", "Great Britain", "Michelin Red Guide"), Pubs: g("Michelin")}, "travelguide"},
		{Rec{Title: "2007 Country Profile and Guide to Hong Kong - National Travel Guidebook and Handbook", Pubs: g("Progressive Management")}, "travelguide"},
		{Rec{Title: "Michelin 2005 Paris", Pubs: g("Michelin Travel Publications"), Genres: g("Food Writing")}, "travelguide"},
		{Rec{Title: "Michelin 2004 France Atlas", Pubs: g("Michelin Travel Publications"), Genres: g("Travel Writing"), Form: "reference"}, "map"},
		{Rec{Title: "Michelin Berlin Mini-Spiral Atlas No. 2033", Pubs: g("Michelin Travel Publications")}, "map"},
		{Rec{Title: "Micheline", Fiction: 1}, ""},
		{Rec{Title: "The Michelin Man", Pubs: g("Michelin"), Genres: guide}, ""},
		// law
		{Rec{Title: "Laws, etc", EdTitles: g("Laws, etc", "Session laws", "The acts")}, "govdoc"},
		{Rec{Title: "Code civil"}, "law"},
		{Rec{Title: "The Civil Code of the Philippines"}, "law"},
		{Rec{Title: "Federal aviation regulations"}, "law"},
		{Rec{Title: "The Rule of Law", Authors: "Tom Bingham"}, ""},
		{Rec{Title: "The 48 Laws of Power", Authors: "Robert Greene"}, ""},
		{Rec{Title: "The General Laws of Nature"}, ""},
		{Rec{Title: "The Code Book", Authors: "Simon Singh"}, ""},
		{Rec{Title: "Code Name Verity", Fiction: 1}, ""},
		// manuals
		{Rec{Title: "The Hermle service manual"}, "manual"},
		{Rec{Title: "Digital watch repair manual"}, "manual"},
		{Rec{Title: "The runners' repair manual"}, ""},
		{Rec{Title: "A repair manual for the heart", Form: "poetry"}, ""},
		{Rec{Title: "The User's Guide to the Human Mind", Genres: g("Self-Help")}, ""},
		// calendars
		{Rec{Title: "Stephen King 2020 Engagement Calendar"}, "calendar"},
		{Rec{Title: "2012 and the Mayan calendar"}, ""},
		{Rec{Title: "The World Almanac for Kids"}, ""},
		{Rec{Title: "Calendar Girl", Fiction: 1}, ""},
		// music
		{Rec{Title: "Blank Guitar Tabs"}, "music"},
		{Rec{Title: "Songs of the '70s", Pubs: g("Leonard Corporation", "Hal"), Authors: "Hal Leonard Corp."}, "music"},
		{Rec{Title: "Songbook", Authors: "Nick Hornby", Pubs: g("McSweeney's"), Genres: g("Essays", "Music")}, ""},
		{Rec{Title: "A Modern Method for Guitar - Volume 1"}, ""},
		{Rec{Title: "Berklee jazz piano", Sub: "theory and exercises", Pubs: g("Hal Leonard Corporation")}, ""},
		// maps
		{Rec{Title: "Oregon road map", Pubs: g("Rand McNally")}, "map"},
		{Rec{Title: "Rand McNally road atlas", Pubs: g("Rand McNally")}, "map"},
		{Rec{Title: "National Geographic Atlas of the World", Fmts: g("Map"), NEd: 1, NFmt: 1}, ""},
		{Rec{Title: "The Marauder's Map", Fiction: 1}, ""},
		// Bibles
		{Rec{Title: "NIV Life Application Study Bible"}, "bible"},
		{Rec{Title: "The Scofield Study Bible"}, "bible"},
		{Rec{Title: "The Holy Bible"}, "bible"}, // the one record that stays is listed by hand (OL17732W)
		{Rec{Title: "The Jewish study Bible", EdTitles: g("The Jewish Study Bible: featuring the Tanakh translation")}, "bible"},
		{Rec{Title: "The Letters to the Corinthians", Sub: "The New Daily Study Bible", EdTitles: g("The Letters to the Corinthians: The New Daily Study Bible")}, ""},
		{Rec{Title: "Self-study Bible course"}, ""},
		{Rec{Title: "Commentaries on the laws of England"}, ""},
		{Rec{Title: "Period Repair Manual"}, ""},
		{Rec{Title: "The Poetry Home Repair Manual"}, ""},
		{Rec{Title: "How to Read the Bible for All Its Worth"}, ""},
		{Rec{Title: "The Poisonwood Bible", Fiction: 1}, ""},
		// print on demand
		{Rec{Title: "Soil quality in northern plains", Pubs: g("LAP LAMBERT Academic Publishing")}, "academic"},
		// school books
		{Rec{Title: "Calculus Workbook For Dummies"}, "school"},
		{Rec{Title: "Unmasking Workbook for Autistic Adults", Genres: g("Self-Help")}, ""},
		// dictionaries, grammars, price guides
		{Rec{Title: "The Merriam-Webster Dictionary"}, ""},
		{Rec{Title: "Basic English Grammar"}, ""},
		{Rec{Title: "Berlitz French Grammar Handbook", EdTitles: g("Berlitz French Grammar Handbook")}, ""},
		{Rec{Title: "Elementary Arabic", EdTitles: g("Elementary Arabic: a grammar"), Genres: g("Language & Words")}, ""},
		{Rec{Title: "Italian phrase book"}, "language"},
		{Rec{Title: "Japanese phrasebook & dictionary", Pubs: g("Lonely Planet")}, "language"},
		{Rec{Title: "Cat body language phrasebook"}, ""},
		{Rec{Title: "The Shakespeare phrase book"}, ""},
		{Rec{Title: "Collins Italian dictionary"}, ""},
		{Rec{Title: "Miller's Antiques Price Guide"}, ""},
	} {
		if x.r.Fiction == 0 {
			x.r.Fiction = -1
		}
		if got, why := Classify(&x.r); got != x.want {
			t.Errorf("%q: got %q (%s), want %q", x.r.Title, got, why, x.want)
		}
		x.r.NoGroup = true
		if got, why := Classify(&x.r); got != "" {
			t.Errorf("%q is listed by hand, yet %q (%s)", x.r.Title, got, why)
		}
	}
}

func TestGuardedMicroform(t *testing.T) {
	defer func() { Guarded = false }()
	Guarded = true
	for title, want := range map[string]string{
		"Adresse aux électeurs municipaux":        "microform",
		"Discours sur le budget":                  "microform",
		"The life of Sir Robert Walpole":          "",
		"Oeuvres de Molière":                      "",
		"A dictionary of the English language":    "",
		"Sir John A. Macdonald, 1815-1891":        "",
		"Report on the canals of the Dominion":    "microform",
		"The country wife, a comedy in five acts": "",
	} {
		r := &Rec{Title: title, Year: 1876, NEd: 1, NMf: 1, NFmt: 1, Fiction: -1}
		if got, why := Classify(r); got != want {
			t.Errorf("%q: got %q (%s), want %q", title, got, why, want)
		}
	}
	r := &Rec{Title: "La mer glacée du pôle", Year: 1880, NEd: 1, NMf: 1, NFmt: 1, Fiction: -1, Genres: []string{"Adventure & Exploration"}}
	if got, _ := Classify(r); got != "" {
		t.Errorf("a book to read: %q", got)
	}
}

// Records known only from the French national library: clear travel guides and language courses, nothing more.
func TestClassifyGuides(t *testing.T) {
	defer func(o string) { Guarded, Course = false, o }(Course)
	Course = "b"
	many := func(n int, p string, q ...string) []string {
		for ; n > 0; n-- {
			q = append(q, p)
		}
		return q
	}
	for _, x := range []struct {
		r    Rec
		want string
	}{
		{Rec{Title: "Mexique", BnFClass: "910", BnFPubs: many(7, "Hachette", "Lonely planet", "les Nouvelles éditions de l'Université")}, ""},
		{Rec{Title: "Mexique", BnFClass: "910", BnFPubs: many(4, "Hachette", "Lonely planet", "les Nouvelles éditions de l'Université")}, "travelguide"},
		{Rec{Title: "Venise", Authors: "Manufacture française des pneumatiques Michelin", BnFClass: "910", BnFPubs: many(2, "Michelin")}, "travelguide"},
		{Rec{Title: "Laos", Sub: "guide de voyage", Authors: "Joe Cummings", BnFClass: "910", BnFPubs: many(1, "Lonely planet")}, "travelguide"},
		{Rec{Title: "Thaï", Authors: "Bruce Evans", BnFClass: "400", BnFPubs: many(1, "Lonely planet")}, "language"},
		{Rec{Title: "Perpignan", Sub: "déclassement et droitisation", BnFClass: "910", BnFTop: "320", BnFPubs: []string{"Trabucaire", "Nouvelles éd. de l'Université", "Nouvelles éd. de l'Université"}}, ""},
		{Rec{Title: "Perpignan", BnFClass: "910", BnFTop: "910", BnFPubs: many(1, "Nouvelles éd. de l'Université")}, "travelguide"},
		// books to read of the same houses, and a place in a book of another kind
		{Rec{Title: "Les vigies du Nil", Authors: "Olivier Bonnel", BnFClass: "910", BnFPubs: many(1, "Lonely planet")}, ""},
		{Rec{Title: "1000 idées de voyage", BnFClass: "910", BnFPubs: many(5, "Lonely planet")}, ""},
		{Rec{Title: "Venise", Authors: "Jean Lorrain", BnFClass: "803", BnFPubs: many(1, "Gallimard loisirs")}, ""},
		{Rec{Title: "Alger", Sub: "le 26 mars 1962", BnFClass: "910", BnFPubs: []string{"Hachette", "Lonely planet"}}, ""},
		{Rec{Title: "Le monde sur mes épaules", BnFClass: "801", BnFPubs: many(1, "Marcus Ahmed Nasser")}, ""},
	} {
		x.r.Fiction = -1
		Guarded = true
		if got, why := ClassifyGuides(&x.r); got != x.want {
			t.Errorf("%q: got %q (%s), want %q", x.r.Title, got, why, x.want)
		}
		Guarded = false
		if got, _ := ClassifyGuides(&x.r); got != "" {
			t.Errorf("%q: %q with the switch off", x.r.Title, got)
		}
	}
	for _, x := range []struct{ title, sub, author, want string }{
		{"Le guide du routard Bretagne", "", "", "travelguide"},
		{"Lonely planet Japon", "", "", "travelguide"},
		{"Guide Bretagne", "111 villes, 77 hôtels", "Gault & Millau", "travelguide"},
		{"France 2024", "guide Michelin restaurants & hébergements", "", "travelguide"},
		{"Le guide de voyage du système solaire", "", "", ""},
		{"Guide touristique de la Rome antique", "", "", ""},
		{"Les aventures d'Askeladd", "", "", ""},
		{"Paris à travers les âges", "", "", ""},
		{"L'arabe pour tous", "pourquoi ma langue est taboue en France", "", ""},
		{"Vous parlez grec & latin sans le savoir", "", "", ""},
		{"Code civil", "", "", ""},
	} {
		r := &Rec{Title: x.title, Sub: x.sub, Authors: x.author, Fiction: -1}
		Guarded = true
		if got, why := ClassifyGuides(r); got != x.want {
			t.Errorf("%q: got %q (%s), want %q", x.title, got, why, x.want)
		}
		Guarded = false
		if got, _ := ClassifyGuides(r); got != "" {
			t.Errorf("%q: %q with the switch off", x.title, got)
		}
	}
}

func TestTextbookPubNotHouse(t *testing.T) {
	for p, want := range map[string]bool{"Cengage Learning": true, "Cengage Gale": false, "McGraw-Hill": true} {
		if TextbookPub(p) != want {
			t.Errorf("%s: want %v", p, want)
		}
	}
}
