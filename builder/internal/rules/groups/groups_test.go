package groups

import "testing"

// Unit cases for the rules, built from records seen in the data (verifier findings P2, P4, P6 and
// earlier false drops). want "" = keep. The full-data golden check is scripts/golden.py.
func TestClassify(t *testing.T) {
	type tc struct {
		want  string
		title string
		sub   string
		mod   func(r *Rec)
	}
	genres := func(g ...string) func(r *Rec) { return func(r *Rec) { r.Genres = g } }
	subj := func(s ...string) func(r *Rec) { return func(r *Rec) { r.Subjects = s } }
	cases := []tc{
		// P2 language: visual dictionaries need a language word
		{"", "Star Wars Visual Dictionary", "", nil},
		{"", "LEGO Star Wars Visual Dictionary", "", nil},
		{"", "Avatar the Way of Water the Visual Dictionary", "", nil},
		{"", "A Visual Dictionary of Architecture", "", nil},
		{"", "Richard Scarry's Picture Dictionary", "", nil},
		{"language", "French English Bilingual Visual Dictionary", "", nil},
		{"language", "Let's learn Italian picture dictionary", "", nil},
		{"language", "Oxford picture dictionary", "", nil},
		// P2 language: brand dictionaries only for language dictionaries
		{"", "The Oxford dictionary of saints", "", nil},
		{"", "The Oxford dictionary of philosophy", "", nil},
		{"", "Oxford dictionary of quotations", "", nil},
		{"", "Merriam-Webster's encyclopedia of literature", "", nil},
		{"", "Merriam-Webster's medical desk dictionary", "", nil},
		{"", "Webster's new world computer dictionary", "", nil},
		{"", "The Oxford Essential Guide to Egyptian Mythology", "", nil},
		{"", "Collins dictionary of sociology", "", nil},
		{"language", "The Merriam-Webster Dictionary", "", nil},
		{"language", "Merriam-Webster's collegiate dictionary", "", nil},
		{"language", "Webster's third new international dictionary of the English language", "", nil},
		{"language", "The concise Oxford dictionary of current English", "", nil},
		{"language", "Oxford Dictionary of English", "", nil},
		{"language", "The Oxford dictionary of idioms", "", nil},
		{"language", "Collins German-English, English-German Dictionary", "", nil},
		{"language", "Cambridge International Dictionary of English Flexicover (Dictionary)", "", nil},
		{"language", "The New Collins dictionary and thesaurus", "", nil},
		{"language", "Collins Gem Dictionary", "", nil},
		// P2 language: learn/speak/survival <language> only at the start of the main title
		{"", "If an Egyptian Cannot Speak English", "", nil},
		{"", "Struggle for national survival", "Chinese eugenics in a transnational context, 1896-1945", nil},
		{"", "On Not Speaking Chinese", "", nil},
		{"", "Speaking Yiddish to Chickens", "", nil},
		{"language", "Colloquial Icelandic", "", nil},
		{"language", "Teach Yourself Beginner's French", "", nil},
		{"language", "The complete idiot's guide to learning Spanish", "", nil},
		{"language", "Learn Bengali in 30 Days (National Integration Language Series)", "", nil},
		{"", "RING OF WORDS: TOLKIEN AND THE OXFORD ENGLISH DICTIONARY", "", nil},
		{"", "Fowler's modern English usage", "", nil},
		// P2 fan books: the fan-book guard applies to the reference-type groups
		{"", "Star Wars - Galactic Phrase Book & Travel Guide", "", nil},
		{"colouring", "Star Wars Colouring Book", "", nil},
		// P4 French class tokens need a school word
		{"", "La maîtresse des CM2 a disparu", "", nil},
		{"", "Sami Rentre Au CE1", "", nil},
		{"school", "Maths CM2", "", nil},
		{"school", "Cahier d'exercices CE1", "", nil},
		{"school", "Mon Livre d'education Sociale Au Primaire CE2", "", nil},
		// P4 isee only with test words
		{"", "L'avie d'Isée", "", nil},
		{"", "La venture d'Isée", "", nil},
		{"examprep", "Middle Level ISEE", "", nil},
		{"examprep", "ISEE Upper Level Practice Tests", "", nil},
		// P4 conference statements in the subtitle of a report (Du Bois, Atlanta University studies)
		{"", "The Negro American family", "report of a social study made principally by the college classes of 1909 and 1910 of Atlanta University; together with the proceedings of the 13th annual Conference for the Study of the Negro Problems", nil},
		{"academic", "Complex Networks and Their Applications XI : Proceedings of the Eleventh International Conference on Complex Networks", "", nil},
		{"academic", "Pluralism and law", "proceedings of the 20th IVR World Congress, Amsterdam", nil},
		{"academic", "Proceedings of the 3rd International Conference on Machine Learning", "", nil},
		// P4 children's songbooks
		{"", "Cat in the Hat Song Book", "", subj("Children's songs", "Juvenile literature")},
		{"", "The Gruffalo Song and Other Songs", "", subj("Scores", "Children's songs")},
		{"music", "The Beatles Complete Songbook", "", nil},
		// P6 Rough Guides outside travel
		{"", "The Rough Guide to cloud computing", "", genres("Technology & Computing")},
		{"", "The rough guide to mindfulness", "", genres("Self-Help")},
		{"travelguide", "The rough guide to China", "", genres("Travel Guides")},
		{"travelguide", "Rough Guide to New Zealand (Travel Guide with Free EBook)", "", nil},
		// P6 self-help workbooks
		{"", "Cognitive behavioural therapy workbook for dummies", "", nil},
		{"", "Neuro-linguistic programming workbook for dummies", "", nil},
		{"school", "Calculus Workbook For Dummies", "", nil},
		{"school", "Fourth Grade Math with Confidence Student Workbook Bundle", "", nil},
		// fresh v8 sample: "assemblee nationale" alone is not a government document
		{"", "Histoires secrètes de l'Assemblée nationale", "coups de sang, intrigues et jeux de pouvoir", nil},
		{"", "Le Nouveau Dom Bougre à l'assemblée nationale ou l'abbé Maury au bordel", "", nil},
		{"govdoc", "Assemblée nationale, compte rendu des débats", "", nil},
		// famous-author scan on the v8 rules
		{"", "Sauveur & fils. Saison 7", "", nil},
		{"", "Buffy contre les vampires, Saison 8, Tome 5, Les prédateurs", "", nil},
		{"language", "Saison. 1. A1+", "", nil},
		{"", "The Rosetta stone", "", nil},
		{"language", "Rosetta Stone French Level 1", "", nil},
		{"", "Le journalisme sans peine", "", nil},
		{"", "Ma cabane sans peine", "", nil},
		{"language", "Le nouvel anglais sans peine", "", nil},
		{"", "Europe without Baedeker", "", nil},
		{"", "The lover's Baedeker and guide to Arcady", "", nil},
		{"travelguide", "Baedeker's Paris", "", nil},
		{"", "Dave Barry's only travel guide you'll ever need", "", nil},
		{"", "Two letters addressed to a member of the present Parliament, on the proposals for peace with the regicide Directory of France", "", nil},
		{"", "A Middle English vocabulary", "Designed for use with Sisam's Fourteenth century verse and prose.", nil},
		{"", "Sonata for my Love", "", nil},
		{"music", "Sonata for Violin and Piano", "", nil},
		{"", "Linda Evans beauty and exercise book", "", nil},
		{"school", "English Grammar Exercise Book", "", nil},
		// earlier fixes still hold
		{"", "Rue du bac", "", nil},
		{"", "Opus 300", "", nil},
		{"", "A Travel Guide to the Middle Ages", "", nil},
	}
	for _, c := range cases {
		r := &Rec{Title: c.title, Sub: c.sub, Fiction: -1}
		if c.mod != nil {
			c.mod(r)
		}
		g, why := Classify(r)
		if g == "unitext" {
			g = ""
		}
		if g != c.want {
			t.Errorf("%q: got %q (%s), want %q", c.title, g, why, c.want)
		}
	}
}

// TestSwitches: a switched-off rule is skipped; the work can fall to a later rule or be kept.
func TestSwitches(t *testing.T) {
	defer func() { Off = map[string]bool{} }()
	r := &Rec{Title: "Teach yourself Irish", Fiction: -1}
	if g, _ := Classify(r); g != "language" {
		t.Fatalf("got %q, want language", g)
	}
	Off["language"] = true
	if g, _ := Classify(r); g != "" {
		t.Fatalf("language off: got %q, want keep", g)
	}
	m := &Rec{Title: "Adresse aux électeurs", Year: 1885, NEd: 1, NMf: 1, NFmt: 1, Fiction: -1}
	if g, _ := Classify(m); g != "microform" {
		t.Fatalf("got %q, want microform", g)
	}
	Off["microform"] = true
	if g, _ := Classify(m); g != "" {
		t.Fatalf("microform off: got %q, want keep", g)
	}
}
