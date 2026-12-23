package groups

// The protections of the switch textbook_guarded: books that textbook_wide takes for textbooks and that
// are none. Every rule here was found by reading the dev half of the drops of textbook_wide
// (research/round5/all-textbooks). No protection keeps a book whose title says textbook, except where
// the title speaks of textbooks (textbookMention).

// notHouse: names in which a textbook house is only seen. "Cengage Gale" and "Gale, Cengage Learning" print
// library and large-print editions of trade books (Coppins, Romney); Kirwin is not Irwin; the Saunders Book
// Company sells picture books to school libraries.
var notHouse = re(`(?i)cengage gale|gale,? cengage|thomson gale|gale group|thorndike|large print|kirwin|saunders book`)

// clarke, irwin: a general publisher of Toronto. Publisher names are cut at commas, so its second half stands alone.
var clarke = re(`(?i)^\s*clarke\s*$`)
var irwin = re(`(?i)^\s*irwin(?: (?:and|&) co\.?.*| company.*)?\s*$`)

// oldTrade: Lippincott before it printed only medicine, and Longmans, Green: general publishers.
var oldTrade = re(`(?i)^\s*(?:j\. ?b\. ?)?lippincott(?: co(?:mpany|\.)?)?\s*$|^\s*longmans\b`)
var tradeGenre = re(`(?i)^(?:art & art|children's|nature writing|politics|travel|crafts|architecture)`)

// textbookMention: the word textbook in the title is not what the book is.
var textbookMention = w(`(?:writing|making the most of|using|choosing|beyond|without) (?:a |an |the |your )?textbooks?`, `this is not an? (?:[a-z]+ ){1,3}textbook`, `textbook for pen (?:and )?brush lettering`, `textbook of aramaic documents`, `code system concept textbook`)

// tradePub: general trade publishers and paperback lines. One of them among the publishers says that
// the book was also sold as a book to read. Not in the list, because they printed course books too:
// Random House, Knopf, Simon & Schuster, Dover, Bloomsbury.
var tradePub = re(`(?i)\bpenguin(?: books| press| group| publishing)?\b|\bpelican\b|\bvintage\b|\bbantam|\btouchstone\b|\bfree press\b|\bperennial\b|\banchor (?:books|press)|^\s*pan(?: books| macmillan)?\s*$|\bplume\b|new american library|\bsignet\b|\bmentor\b|\bscribner'?s?\b|\bballantine|\bfontana\b|\bpicador\b|\bhachette|\bgrand central|warner books|\bpocket books|farrar|\bbasic books|\bbeacon press|\bdoubleday|\briverhead|\ballen (?:&|and) unwin|\bhill (?:&|and) wang|\bthree rivers|\bberkley (?:books|pub)|\bbusiness one|\bdow jones|\bharper ?business`)
var noTrade = re(`(?i)pearson|academics|free press of glencoe|college|\(t\)`)

// guidePub: publishers and imprints of practical and professional guides.
var guidePub = re(`(?i)\bosborne|\btab books|\btab electronics|\btab\b|\bvgm career|\bque\b|\bque publishing|^\s*sams\b|\bpeachpit|\bnew riders|\bcisco press|\bmicrosoft press|\badobe press|\bibm press|\bft press|\bnewnes\b|\baudel\b|addison[- ]wesley (?:professional|developers)|\bcontemporary books|\bapress|o'reilly|\binternational marine|\bcareer press|\bprobus`)

// ptr: Prentice Hall PTR printed the books for the profession, but on other subjects than computing its
// name stands on course books too.
var ptr = re(`(?i)prentice[- ]hall (?:ptr|professional)`)
var ptrTitle = w(`programming`, `software`, `networks?`, `unix`, `linux`)

// referenceTitle: handbooks for the trade, the clinic and the desk, atlases, code books.
var referenceTitle = w(`handbooks?`, `graphic standards`, `complete reference`, `(?:programmer s|test|ready|quick|clinical|pocket) reference`, `beginner s guide`, `practitioner s guide`, `manual of (?:[a-z]+ ){0,3}(?:medicine|therapeutics|nursing practice|nursing diagnosis|diagnostic tests|laboratory diagnostic tests)`, `atlas`, `guidelines`, `guidebook`, `your own`, `teach yourself (?:electricity|counselling)`, `anybody s guide`, `outcomes classification`, `interventions classification`, `stereotaxic`, `practical electrical wiring`, `book of yields`, `for seniors`, `ecgs? made easy`, `for smarties`, `job searching`)

// courseTitle: words that make a handbook or a guide a course book after all: the writing handbooks of
// the colleges, laboratory and course handbooks, workbooks, review and study books.
var courseTitle = w(`(?:college|english|writer s|writers|writing|student|student s|students|compact|brief|pocket style|harbrace|bedford|blair|longman|little brown|holt|st martin s|random house|prentice hall|simon and schuster|simon schuster|dk|scribner|macmillan|hodges|new century|century|penguin|everyday|researcher s|research|laboratory|field|course|speaker s|insurance|composition|grammar|teacher s|teachers) handbook`, `handbook (?:for|of) (?:college |student |student s )?(?:writers|writing|english|composition|grammar|usage|students|teachers)`, `handbook for writers`, `workbook`, `exercises`, `problems`, `study guide`, `review`, `introduction`, `introductory`, `principles`, `fundamentals`, `essentials`, `foundations`, `readings`, `custom`, `writing skills`, `handbook of the law`, `minitab`, `assessment handbook`)

// languageTitle: course books of programming languages go by the decision of the owner, from
// whatever imprint (The C++ Programming Language, C++ Primer, Thinking in Java).
var languageTitle = w(`programming language`, `java`, `pascal`, `cobol`, `fortran`, `python`, `c`, `visual basic`, `programming in`, `introduction to`, `data structures`, `algorithms`)

var popularSubject = re(` popular works | ouvrages de vulgarisation | self help techniques | large type books | new york times bestseller | amateurs manuals `)

// deskTitle: reference works that stay even when a workbook or a study guide goes with them.
var deskTitle = w(`graphic standards`, `guidebook`, `book of yields`, `(?:complete|programmer s) reference`, `practitioner s (?:guide|handbook)`)

// libraryPub: picture and fact books for school libraries, with the heading "Textbooks for foreign
// speakers" on the ones about languages.
var libraryPub = re(`(?i)heinemann library|heinemann educational books - library|raintree`)

// monographPub, textMonographPub, readGenre: a study of history, politics or literature that a university
// press or Routledge shares with Longman, with one sign only, is a scholarly work a course assigns (Joll,
// The Origins of the First World War).
var monographPub = re(`(?i)routledge|taylor (?:&|and) francis|university press`)
var textMonographPub = re(`(?i)longman|pearson education|elsevier`)
var readGenre = re(`(?i)^(?:history|modern history|world war|european history|ancient history|politics|feminism|literary criticism|language)`)

// proceedings: papers of a congress, with nothing but one weak sign.
var proceedings = re(` congresses `)

// taughtSubject: the subjects that call the book itself a textbook. "open syllabus project" does not
// (a course assigns it), nor "study and teaching" (what the book speaks of).
var taughtSubject = re(` textbooks? | textbooks for | problems exercises| problems and exercises | manuels? d enseignement | lehrbuch | juvenile textbooks |examinations questions`)

// guarded returns why a book that textbook_wide drops is no textbook, or "".
func guarded(r *Rec, v *View, signs []string) string {
	comp, eds := r.Companions, r.EdNums >= 3
	taught := taughtSubject.MatchString(v.S)
	trade, guide, lib, mono, both, old, house := 0, 0, 0, 0, 0, 0, 0
	for _, p := range v.Pubs {
		if textbookHouse.MatchString(p) {
			house++
		}
		if oldTrade.MatchString(p) {
			old++
		}
		if tradePub.MatchString(p) && !noTrade.MatchString(p) {
			trade++
		}
		if guidePub.MatchString(p) || ptr.MatchString(p) && ptrTitle.MatchString(v.T) {
			guide++
		}
		if libraryPub.MatchString(p) {
			lib++
		}
		if monographPub.MatchString(p) {
			mono++
		}
		if monographPub.MatchString(p) || textMonographPub.MatchString(p) {
			both++
		}
	}
	language := languageTitle.MatchString(v.T)
	course := courseTitle.MatchString(v.T)
	switch {
	case popularSubject.MatchString(v.S) && comp == 0:
		return "popular"
	case trade > 0 && !(comp > 0 && eds) && !course && len(signs) < 3:
		return "trade publisher"
	case referenceTitle.MatchString(v.T) && comp == 0 && !course:
		return "reference title"
	case guide > 0 && 4*guide >= len(v.Pubs) && len(signs) == 1 && comp < 2 && !language && !course && !taught:
		return "guide publisher"
	case deskTitle.MatchString(v.T) && !course && !language:
		return "reference title"
	case len(signs) == 1 && !taught && old > 0 && old >= house && r.Year < 1980 && len(r.Genres) > 0 && tradeGenre.MatchString(r.Genres[0]):
		return "old trade publisher"
	case len(signs) == 1 && !eds && proceedings.MatchString(v.S):
		return "proceedings"
	case lib > 0 && lib == len(v.Pubs):
		return "library publisher"
	case len(signs) == 1 && !eds && both == len(v.Pubs) && 2*mono >= len(v.Pubs) && len(r.Genres) > 0 && readGenre.MatchString(r.Genres[0]) && !course:
		return "scholarly"
	}
	return ""
}

// houseName: the publisher p is a textbook house for textbook_guarded too.
func houseName(p string, pubs []string) bool {
	if notHouse.MatchString(p) {
		return false
	}
	if irwin.MatchString(p) {
		for _, q := range pubs {
			if clarke.MatchString(q) {
				return false
			}
		}
	}
	return true
}
