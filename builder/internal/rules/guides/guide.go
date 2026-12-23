package guides

// Study guides and book summaries (spec: research/droprules/guides-omnibus/REPORT.md §3).
//
// A guide is a book *about another book*: CliffsNotes, SparkNotes, "Summary of …", reader's
// companions, French "fiche de lecture" / "profil d'une œuvre" / "résumé". School editions of the
// text itself (Classiques Larousse, Folioplus, Bibliolycée, Penguin Classics with notes) are the
// book and must stay: they carry the original author and no guide brand.
//
// All regexes run on pad()ed text: fold()ed (lower-case, accents folded, punctuation -> space,
// "&" -> "and"), single-spaced and padded with one space each side. So "Cliff's Notes" is
// " cliff s notes " and "Profil d'une œuvre" is " profil d une oeuvre ".

import (
	"regexp"
	"strings"
)

// G1: brands and phrases that only ever name a guide or a summary. Always a guide.
var guideStrongRe = regexp.MustCompile(`\b(sparknotes|spark notes|cliffsnotes|cliffs notes|cliff s notes|cliff notes|cliffs complete|cliffs study solver|york notes|coles notes|monarch notes|monarch critiques|barron s book notes|barrons book notes|bloom s notes|bloom s guides|bloom s modern critical|bloom s major|bloom s how to write|modern critical interpretations|modern critical views|twentieth century interpretations|critical insights|new casebooks|maxnotes|max notes|bookrags|gradesaver|classicnotes|shmoop|supersummary|super summary|litcharts|lit charts|course hero|novel units|novel unit|literature unit|literature units|novel study|novel studies|instaread|macat analysis|bright summaries|brightsummaries|lepetitlitteraire|le petit litteraire|reading group guide|reading group companion|discussion guide|book club guide|book club kit|readers guide|reader s guide|readers companion|reader s companion|study companion|critical companion|literature guide|literature guides|lit guide|study guide|study guides|studyguide|summary and analysis|summary analysis|summary and review|summary review|book summary|book summaries|summary of the book|summary of the novel|summary of the play|fiche de lecture|fiches de lecture|profil d une oeuvre|profil litterature|resume et analyse|resume analyse|analyse et resume|analyse de l oeuvre|analyse d une oeuvre|analyse d oeuvre|etude de l oeuvre|etude d une oeuvre|etude d oeuvre|lecture analytique|lectures analytiques|explication de texte|explications de texte|commentaire compose|commentaires composes|questionnaire de lecture|bac de francais|bac francais|parcours de lecture|oeuvre au programme|oeuvres au programme|fiches bac|fiche bac|fiches brevet|profil bac|prepabac|prepa bac|abc du bac|objectif bac|bac francais 20\d\d|resume de l oeuvre|resume du livre|resume du roman|key takeaways|summary of the key ideas|pivotal guide)\b`)

// G1 exceptions: "self-teaching guide" (a language course), "young reader's companion" (a topic
// book for children).
var guideStrongNotRe = regexp.MustCompile(`\b(self teaching guide|young reader s (guide|companion)|young readers (guide|companion)|big fat notebook|everything you need to ace|(with|and|plus|includes|including) (an |the )?(integrated |accompanying |complete )?study guide|(with|plus|includes|including) (an |the )?[a-z]+ study guide)\b`)

// "study guide" for an exam or a certification is also exam prep: still dropped here, tagged
// "|exam" so the exam-prep rule can count the overlap.
var examRe = regexp.MustCompile(`\b(exam|exams|examination|examinations|test|tests|testing|certification|certifications|certified|certificate|comptia|cisco|ccna|ccnp|aws|azure|oracle|java|microsoft|sat|psat|act|gre|gmat|lsat|mcat|nclex|praxis|ged|hiset|toefl|ielts|toeic|cpa|cfa|cma|pmp|capm|cissp|cism|cisa|ceh|itil|linux|asvab|teas|hesi|cna|emt|nremt|usmle|comlex|board|boards|licensing|license|licensure|prep|clep|dsst|series \d+|real estate|insurance|cdl|citizenship|civil service|postal|regents|nha|lcsw|aphr|phr|shrm|nicet|excpt|osat|ftce|cbest|cset|gace|texes|mttc|oae|nystce|ceoe|wvest|parapro|phlebotomy|pharmacy technician|nursing|cpc|paralegal|notary|police|firefighter|dmv|permit|usmle|review for|isaca|cism|crisc|cgeit|audit fundamentals|bitesize|revision|gcse|a level|ks2|ks3|eleven plus|11 plus)\b`)

// G2: words that make a guide only when the rest of the title is another, more popular book.
// Summary words: the rest must be the book (and maybe its author).
var guideSumRe = regexp.MustCompile(`\b(summary|summaries|summarized|summarised|summary of|key takeaways|takeaways|resume|resumes|workbook for|workbook on)\b`)

// Topic words: as above, and the title must also name the book's author ("A Guide to Tolkien's
// The Hobbit", "Le Rouge et le Noir de Stendhal : analyse"), or the book is a top-20k work with a
// title of two words or more ("Things Fall Apart, notes", "The Return of the King: Visual
// Companion").
var guideTopicRe = regexp.MustCompile(`\b(lesson plans|workbook|analysis|analyses|analyzing|notes|guide|companion|critical study|critical essays|critical analysis|teacher s guide|teachers guide|teacher guide|student s companion|students companion|student companion|analyse|etude|etudes|comprendre|questionnaire|guide de lecture)\b`)

// G3: a guide brand as an author name ("SparkNotes & Aldous Huxley", "Irb Media").
var guideNameRe = regexp.MustCompile(`\b(sparknotes|spark notes|spark publishing|cliffsnotes|cliffs notes|cliff s notes|cliff notes|coles notes|coles publishing|york notes|monarch notes|barron s book notes|bookrags|gradesaver|shmoop|supersummary|instaread|irb media|bookhabits|book habits|readtrepreneur|quickread|summary station|elite summaries|smart reads|book tigers|worth books|start publishing notes|novel units|lepetitlitteraire|le petit litteraire|macat)\b`)

// school editions of the text itself: G2 and G4 never fire on them (G1/G3 brands still do).
var schoolRe = regexp.MustCompile(`\b(classiques larousse|petits classiques|folioplus|folio plus|bibliolycee|biblio lycee|bibliocollege|biblio college|classiques hatier|classiques bordas|classiques hachette|classiques and cie|classiques et cie|carres classiques|etonnants classiques|classiques garnier|texte integral|texte et dossier|avec dossier|dossier pedagogique|penguin classics|oxford world s classics|norton critical edition|signet classic|signet classics|wordsworth classics|bantam classic|modern library|everyman s library|vintage classics|longman literature|longman fiction|cambridge school|new cambridge shakespeare|arden shakespeare|folger shakespeare|no fear shakespeare)\b`)

// G4 evidence for a work that only shares its title with a more popular book by other authors
// ("The brothers Karamazov" by Gary Carey, a Cliff's Notes): a literary-guide publisher on every
// edition, or a study-guide subject.
var guidePubRe = regexp.MustCompile(`\b(cliffs notes|cliff s notes|cliffsnotes|cliffs|spark publishing|sparknotes|coles|york notes|monarch|twayne|salem press|research and education association|garlic press|novel units|prestwick|bookrags|gradesaver|shmoop|supersummary|instaread|lepetitlitteraire|le petit litteraire)\b`)

// Chelsea House counts only for Harold Bloom's guides (it also publishes children's nonfiction).
var bloomPubRe = regexp.MustCompile(`\bchelsea house\b`)
var guideSubjRe = regexp.MustCompile(`^(study guides|literature outlines syllabi etc|outlines syllabi etc|outlines syllabi)$`)

// literary forms a guide is written about.
var litForm = map[string]bool{"novel": true, "poetry": true, "drama": true, "short-stories": true, "essays": true, "letters": true}

// Work is what the drop rules read: the canonical work of a dedupe group, after the junk rule.
type Work struct {
	ID         int // rank in the candidate list (1 = most popular)
	Title, Sub string
	Authors    []string // display names, first author first
	AuthorIDs  []int64  // resolved author ids, first author first
	Year       int
	Readers    int            // reading-log + already-read count
	Editions   int            // edition count
	Fiction    int            // 1 fiction, 0 nonfiction, -1 unknown
	Form       string         // novel, poetry, drama, short-stories, … ("" unknown)
	Publishers []string       // edition publishers (distinct, up to 50)
	EdTitles   []string       // English/French edition "title: subtitle" (distinct, up to 50)
	EdKeys     map[string]int // English/French editions per MainKey(edition title)
	EdN        int            // English/French editions
	Subjects   []string       // the group's study-guide subjects, folded (others are not needed)
}

// Ref is a more popular work that a guide title points at.
type Ref struct {
	ID        int
	Main      string   // MainKey of its title
	Words     int      // words in Main
	AuthorIDs []int64  // its authors
	Surnames  []string // folded surnames of its authors
	NameWords []string // every folded word of its authors' names
	Lit       bool     // fiction or a literary form
	SubWords  []string // folded words of its subtitle (a guide often repeats it)
	NameKeys  []string // nameKeys of its authors ("clear j")
}

// RefIndex finds works by MainKey (built over the candidate list, most popular first).
type RefIndex struct {
	byMain map[string][]*Ref
	maxLen int // longest key in words
	// first authors of every candidate work with a given MainKey (up to 3): a nonfiction title
	// that three or more authors use is a topic ("Interior Design"), not a book to summarise
	keyAuthors map[string][]int64
}

// RefMaxRank: only works ranked this high or better are books that guides are written about.
const RefMaxRank = 200000

func NewRefIndex() *RefIndex {
	return &RefIndex{byMain: map[string][]*Ref{}, keyAuthors: map[string][]int64{}}
}

// Add registers a work (call in rank order). Generic titles ("poems", "works") and one-word
// titles shorter than 4 letters ("it", "us") are never used as references.
// Add registers every candidate work, in rank order.
func (x *RefIndex) Add(w *Work) {
	k := mainKey(w.Title)
	if k == "" || generic[k] {
		return
	}
	var first int64 = -1
	if len(w.AuthorIDs) > 0 {
		first = w.AuthorIDs[0]
	}
	if ka := x.keyAuthors[k]; len(ka) < 3 && !shares(ka, []int64{first}) {
		x.keyAuthors[k] = append(ka, first)
	}
	if w.ID > RefMaxRank {
		return
	}
	n := len(strings.Fields(k))
	if n == 1 && len(k) < 4 {
		return
	}
	r := &Ref{ID: w.ID, Main: k, Words: n, AuthorIDs: w.AuthorIDs, Lit: w.Fiction == 1 || litForm[w.Form],
		SubWords: strings.Fields(fold(w.Sub))}
	for _, a := range w.Authors {
		r.NameKeys = append(r.NameKeys, nameKeys(a)...)
		if ks := nameKeys(a); len(ks) > 0 {
			r.Surnames = append(r.Surnames, strings.Fields(ks[0])[0])
		}
		r.NameWords = append(r.NameWords, strings.Fields(fold(a))...)
	}
	if len(x.byMain[k]) < 8 {
		x.byMain[k] = append(x.byMain[k], r)
	}
	if n > x.maxLen {
		x.maxLen = n
	}
}

// find returns the more popular works (rank < id) whose MainKey is a word sequence inside one
// of the pieces of seg left between guide words. A one-word key also needs one of its authors'
// surnames in seg.
func (x *RefIndex) find(seg string, id int) []*Ref {
	var out []*Ref
	seen := map[int]bool{}
	masked := guideSumRe.ReplaceAllString(guideTopicRe.ReplaceAllString(seg, " | "), " | ")
	for _, piece := range strings.Split(masked, "|") {
		f := strings.Fields(piece)
		for i := range f {
			for n := 1; n <= x.maxLen && i+n <= len(f); n++ {
				for _, r := range x.byMain[strings.Join(f[i:i+n], " ")] {
					if r.ID >= id || seen[r.ID] {
						continue
					}
					if n == 1 && (!anyWord(seg, r.Surnames) || anyWord(r.Main, r.Surnames) || countWords(seg, r.NameWords) < 2 && !strings.Contains(seg, " by ")) {
						continue // a one-word title needs its author's full name: "Forex analysis
						// and trading" is not about "Trading" by Anthony Forex
					}
					seen[r.ID] = true
					out = append(out, r)
				}
			}
		}
	}
	return out
}

func anyWord(s string, ws []string) bool {
	s = " " + s + " "
	for _, w := range ws {
		if len(w) >= 2 && strings.Contains(s, " "+w+" ") {
			return true
		}
	}
	return false
}

func shares(a, b []int64) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

func pad(s string) string { return " " + strings.Join(strings.Fields(fold(s)), " ") + " " }

// Guide returns why w is a study guide or summary ("" = not one). x indexes the candidate list.
// A work whose title says "guide" but whose editions are mostly the book itself is the book with
// a wrong title (G1/G2 only; G3/G4 read authors and publishers, not titles).
func Guide(w *Work, x *RefIndex) string {
	r := guide(w, x)
	// a guide brand in the canonical title itself ("CliffsNotes Hurston's Their eyes were watching
	// God") or a guide-brand publisher: the plain-titled editions are the guide's own editions
	brand := guideNameRe.MatchString(pad(w.Title)) || anyPub(w.Publishers, guideBrandPubRe) != ""
	if (strings.HasPrefix(r, "g1:") || strings.HasPrefix(r, "g2:")) && !brand && GuideMistitled(w) {
		return ""
	}
	return r
}

// GuideMistitled: two or more distinct English/French edition titles and at least a third of them
// carry no guide word ("Understanding the Purpose and Power of Woman" holds the book and its
// study guide; the work took the guide's subtitle).
func GuideMistitled(w *Work) bool {
	n, g := 0, 0
	for _, e := range w.EdTitles {
		n++
		pe := pad(e)
		if guideStrongRe.MatchString(pe) || guideSumRe.MatchString(pe) || guideTopicRe.MatchString(pe) || guideNameRe.MatchString(pe) {
			g++
		}
	}
	return n >= 2 && 3*(n-g) >= n
}

// a reader's guide/companion to a field ("The Reader's Companion to U.S. Women's History",
// "Reader's Guide to Women's Studies") is a reference book, not a guide to one book.
var readerRe = regexp.MustCompile(`reader`)
var fieldRe = regexp.MustCompile(`\b(history|histories|studies|literature|literatures|science|sciences|philosophy|religion|religions|music|art|arts|military|economics|politics|culture|writers|poetry|fiction|books|reading|world|american|english|british|french|japanese|chinese)\b`)

// examMarkRe: an exam or certification name on the raw title: an upper-case acronym ("NMLS",
// "AFOQT", "MOCA-PBR") or a year range ("2024-2025").
var examMarkRe = regexp.MustCompile(`\b[A-Z][A-Z0-9+]{2,6}\b|\b(19|20)\d\d\s*(-|–|/|and|&)\s*(19|20)?\d\d\b|\bSecrets\b`)
var examMarkNotRe = regexp.MustCompile(`\b(THE|AND|FOR|OF|STUDY|GUIDE|GUIDES|SUMMARY|BOOK|NOTES|BIBLE|NIV|KJV|ESV|NKJV|NLT)\b`)

// ExamStudyGuide: a "study guide" for an exam or certification ("CompTIA Security+ Study Guide",
// "NMLS Study Guide 2024 And 2025") is a test-prep book of its own, not a guide to another book.
// This rule keeps it (test prep is outside the owner's list).
func ExamStudyGuide(w *Work) bool {
	s := pad(w.Title + " " + w.Sub)
	if !strings.Contains(s, " study guide") && !strings.Contains(s, " studyguide ") {
		return false
	}
	if examRe.MatchString(s) {
		return true
	}
	raw := examMarkNotRe.ReplaceAllString(w.Title+" "+w.Sub, " ")
	return examMarkRe.MatchString(raw)
}

func guide(w *Work, x *RefIndex) string {
	s := pad(w.Title + " " + w.Sub)
	// G1
	if m := guideStrongRe.FindString(s); m != "" && !guideStrongNotRe.MatchString(s) && !ExamStudyGuide(w) &&
		!(readerRe.MatchString(m) && fieldRe.MatchString(s)) {
		return "g1:" + strings.TrimSpace(m)
	}
	// G3: the first author is a guide brand ("SparkNotes & Aldous Huxley"); a brand listed after
	// the real author ("Octavia E. Butler & SparkNotes") is a stray edition merged into the book
	if len(w.Authors) > 0 {
		if m := guideNameRe.FindString(pad(w.Authors[0])); m != "" && !examRe.MatchString(s) {
			return "g3:" + strings.TrimSpace(m) // (SparkNotes "SAT Math" is test prep: kept)
		}
	}
	// G5: the title starts with a summary word ("Summary of …", "Résumé - …", "Workbook for …"),
	// a modern summary or knock-off workbook. Not CV books, not old reports, not textbook workbooks.
	if m := g5Re.FindStringSubmatch(pad(w.Title)); m != nil && (w.Year == 0 || w.Year >= 2010) && !cvRe.MatchString(s) &&
		!(strings.HasPrefix(m[1], "workbook") && (anyPub(w.Publishers, academicPubRe) != "" || !workbookRawRe.MatchString(w.Title))) &&
		!(m[1] == "companion workbook" && anyPub(w.Publishers, academicPubRe) != "") {
		return "g5:" + m[1]
	}
	// G3b: a summary-mill author ("Rapid Reads", "Good Summaries", "BookNation") on a title with a
	// summary word
	if len(w.Authors) > 0 && (w.Year == 0 || w.Year >= 2010) && millAuthorRe.MatchString(pad(w.Authors[0])) &&
		millWordRe.MatchString(s) && !cvRe.MatchString(s) {
		return "g3b:" + strings.TrimSpace(millAuthorRe.FindString(pad(w.Authors[0])))
	}
	if schoolRe.MatchString(s) {
		return ""
	}
	// G2: the title (or the subtitle) is a guide word + a more popular book (+ its author)
	for _, seg := range []string{pad(w.Title), s} {
		sum := guideSumRe.FindString(seg)
		topic := guideTopicRe.FindString(seg)
		if sum == "" && topic == "" {
			continue
		}
		for _, r := range x.find(seg, w.ID) {
			if covered(seg, r) < 0.75 {
				continue
			}
			// matched only with the subtitle: the title itself must be about the book too ("Histoire
			// et dialectique de la violence: an analysis of Sartre's Critique …" is Aron's own book)
			if seg == s && w.Sub != "" && !hasGuideWord(pad(w.Title)) && coveredStrict(pad(w.Title), r) < 0.5 {
				continue
			}
			// the book's author named in the guide title; a surname that is also a word of the
			// book's title does not count ("Forex analysis and trading" vs "Forex Trading" by … Forex)
			named := anyWord(seg, outside(r.Surnames, r.Main))
			distinct := len(x.keyAuthors[r.Main]) < 3
			if sum != "" {
				if !r.Lit && !distinct && !named {
					continue // a topic ("Interior Design"), not a book to summarise, unless the
					// book's author is named ("Summary of Atomic Habits by James Clear")
				}
			} else if !named && !(r.Lit && r.ID <= 20000 && r.Words >= 2 && distinct && topicPlaced(seg)) {
				continue // topic word, author not named, not a famous title right after it
			}
			word := strings.TrimSpace(sum + " " + topic)
			if !shares(w.AuthorIDs, r.AuthorIDs) && !sharesName(w.Authors, r.NameKeys) {
				return "g2:" + word + "|ref=" + itoa(r.ID)
			}
			// the guide also lists the book's author ("A concise summary of Charles Duhigg's The
			// power of habit" by Charles Duhigg): only when the title names that author
			if named && !onlyName(r) && guideBefore(seg, sum, topic, r.Main) {
				return "g2:" + word + "|ref=" + itoa(r.ID) + "|same-author"
			}
		}
	}
	// G4: same main title as a more popular literary work by other authors + guide evidence
	rs := x.byMain[mainKey(w.Title)]
	if len(rs) == 0 {
		return ""
	}
	ev := ""
	if m := anyPub(w.Publishers, guideBrandPubRe); m != "" {
		ev = "pub:" + m
	} else if allPubs(w.Publishers, guidePubRe) {
		ev = "pub:" + strings.TrimSpace(guidePubRe.FindString(pad(strings.Join(w.Publishers, " ; "))))
	} else if allPubs(w.Publishers, bloomPubRe) && strings.Contains(pad(strings.Join(w.Authors, " ; ")), " harold bloom ") {
		ev = "pub:chelsea house+bloom"
	} else {
		// subjects alone: only for titles of two words or more ("Evidence", a law outline, is not
		// a guide to the novel "Evidence")
		for _, sj := range w.Subjects {
			if guideSubjRe.MatchString(sj) && strings.Contains(mainKey(w.Title), " ") {
				ev = "subj:" + sj
				break
			}
		}
	}
	if ev == "" {
		return ""
	}
	// a subject review book for an exam ("Anatomy: review for USMLE, step 1") is test prep
	for _, e := range w.EdTitles {
		if examRe.MatchString(pad(e)) {
			return ""
		}
	}
	for _, r := range rs {
		if r.ID < w.ID && r.Lit && !shares(w.AuthorIDs, r.AuthorIDs) {
			return "g4:" + ev + "|ref=" + itoa(r.ID)
		}
	}
	return ""
}

// allPubs: every non-empty publisher matches re (a guide series, not one stray edition).
func allPubs(ps []string, re *regexp.Regexp) bool {
	n := 0
	for _, p := range ps {
		f := pad(p)
		if strings.TrimSpace(f) == "" {
			continue
		}
		if !re.MatchString(f) {
			return false
		}
		n++
	}
	return n > 0
}

// fillerWords never count against coverage: function words and guide filler.
var fillerWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`the a an of on to for by and in s from with about its his her their
		de du des la le les l d et un une par sur au aux en
		book books novel novels roman livre play key complete detailed quick concise brief
		unofficial unauthorized edition chapter chapters review lessons insights minute minutes
		hour short fast easy official action main ideas`) {
		fillerWords[w] = true
	}
}

// covered: share of the content words of seg (guide words, filler and numbers left out) that
// belong to the referenced title or its authors' names. A guide title is little more than
// "<guide words> <title> by <author>".
func covered(seg string, r *Ref) float64 {
	own := map[string]bool{}
	for _, w := range strings.Fields(r.Main) {
		own[w] = true
	}
	for _, w := range r.NameWords {
		own[w] = true
	}
	for _, w := range r.SubWords {
		own[w] = true
	}
	n, c := 0, 0
	for _, w := range strings.Fields(guideSumRe.ReplaceAllString(guideTopicRe.ReplaceAllString(seg, " "), " ")) {
		if own[w] {
			n++
			c++
		} else if !fillerWords[w] && !isNum(w) {
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return float64(c) / float64(n)
}

// IsGuideSubject reports whether a folded subject is a study-guide subject (G4 evidence).
func IsGuideSubject(f string) bool { return guideSubjRe.MatchString(f) }

// Pad exposes pad (folded, single-spaced, padded with spaces).
func Pad(s string) string { return pad(s) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// topicNext: the words that may follow a topic word in a guide title ("notes on", "guide to").
var topicNext = map[string]map[string]bool{}

func init() {
	for w, nx := range map[string]string{
		"notes": "on to for sur", "guide": "to for de du des pour", "companion": "to for",
		"analysis": "of", "analyses": "of de", "commentary": "on to", "commentaries": "on",
		"critique": "of de", "etude": "sur de", "etudes": "sur de", "explication": "de of",
		"questionnaire": "sur de", "workbook": "for on to", "study": "of", "essays": "on",
	} {
		topicNext[w] = map[string]bool{}
		for _, x := range strings.Fields(nx) {
			topicNext[w][x] = true
		}
	}
}

// topicPlaced: a topic word stands where a guide puts it: last ("Things Fall Apart, notes"),
// followed by its guide preposition ("Guide to The Hunger Games"), or first and followed by the
// book ("Notes Things Fall Apart", not "Notes of a Native Son").
func topicPlaced(seg string) bool {
	f := strings.Fields(seg)
	for i, w := range f {
		if !guideTopicRe.MatchString(" " + w + " ") {
			continue
		}
		if i == len(f)-1 || topicNext[w][f[i+1]] {
			return true
		}
		if i == 0 {
			switch f[i+1] {
			case "of", "a", "an", "the", "de", "du", "d", "des", "un", "une", "from", "in":
			default:
				return true
			}
		}
	}
	return false
}

// onlyName: the referenced title is just its author's name ("William Eggleston", "Freud"):
// "William Eggleston's Guide" is his own book, not a guide to another.
func onlyName(r *Ref) bool {
	nw := map[string]bool{}
	for _, w := range r.NameWords {
		nw[w] = true
	}
	for _, w := range strings.Fields(r.Main) {
		if !nw[w] && !fillerWords[w] {
			return false
		}
	}
	return true
}

// guideBefore: the guide word comes before the book's title ("Workbook for Wheelock's Latin"), not
// after it ("Amy Vanderbilt's new complete book of etiquette: the guide to gracious living").
func guideBefore(seg, sum, topic, main string) bool {
	j := strings.Index(seg, " "+main+" ")
	for _, word := range []string{sum, topic} {
		if i := strings.Index(seg, " "+strings.TrimSpace(word)+" "); word != "" && i >= 0 && j >= 0 && i < j {
			return true
		}
	}
	return false
}

// outside: the words of ws that are not words of title.
func outside(ws []string, title string) []string {
	t := " " + title + " "
	var out []string
	for _, w := range ws {
		if !strings.Contains(t, " "+w+" ") {
			out = append(out, w)
		}
	}
	return out
}

// countWords: how many of ws occur as words of s.
func countWords(s string, ws []string) int {
	s = " " + s + " "
	n := 0
	for _, w := range ws {
		if len(w) >= 2 && strings.Contains(s, " "+w+" ") {
			n++
		}
	}
	return n
}

// G5: summary words that start a title.
var g5Re = regexp.MustCompile(`^ (summary and analysis|summary analysis|summary and study guide|a concise summary|concise summary|companion workbook|summary|summaries|a summary|the summary|book summary|resume et analyse|resume|resumen|workbook for|workbook on|workbook)\b`)

// CV and job-hunting books ("Resumes for Dummies", "Resume and LinkedIn Strategies") and dated
// summaries of laws or reports are not book summaries.
var cvRe = regexp.MustCompile(`\b(resumes|resume writing|cv|cvs|cover letter|cover letters|linkedin|job|jobs|career|careers|ats|interview|interviews|hired|employment|law|laws|act|acts|report|reports|proceedings|commission|statistics|grammar|cours)\b`)

// textbook publishers: a "Workbook for <textbook>" is course material, left to the textbook rule.
var academicPubRe = regexp.MustCompile(`\b(elsevier|mosby|saunders|cengage|pearson|mcgraw|wiley|hartman|jones and bartlett|jones bartlett|lippincott|wolters|f a davis|davis company|oxford university|cambridge university|norton|routledge|sage|delmar|prentice|houghton|harcourt|holt|wadsworth|thomson|bedford|macmillan|springer|taylor|goodheart|kendall|brooks cole|addison|w h freeman|freeman)\b`)

// summary-mill author names.
var millAuthorRe = regexp.MustCompile(`\b(summary|summaries|summarized|reads|read|notes|insights|flip|editorial|publishing|press|presss|books|media|companions|guides|readers|digest|learning|knowledge)\b`)

// publishers that only publish guides: one edition is evidence enough.
var guideBrandPubRe = regexp.MustCompile(`\b(cliffs notes|cliff s notes|cliffsnotes|spark publishing|sparknotes|coles notes|york notes|monarch notes|barron s book notes|bookrags|gradesaver|shmoop|supersummary|instaread|lepetitlitteraire|le petit litteraire)\b`)

// anyPub returns the first match of re in any publisher ("" if none).
func anyPub(ps []string, re *regexp.Regexp) string {
	for _, p := range ps {
		if m := re.FindString(pad(p)); m != "" {
			return strings.TrimSpace(m)
		}
	}
	return ""
}

// sharesName: one of the authors has one of the name keys ("Warren G. Bennis" and "Warren Bennis").
func sharesName(authors []string, keys []string) bool {
	for _, a := range authors {
		for _, k := range nameKeys(a) {
			for _, x := range keys {
				if k == x {
					return true
				}
			}
		}
	}
	return false
}

// summary words for G3b (not "workbook" or "study guide": mills of those are exam prep).
var millWordRe = regexp.MustCompile(`\b(summary|summaries|summarized|summarised|resume|key takeaways)\b`)

// workbookRawRe: "Workbook for …", "Workbook on …", "Workbook : …" (not "Workbook English for Kids").
var workbookRawRe = regexp.MustCompile(`(?i)^\s*workbook\s*(:|-|–|for\b|on\b|$)`)

func hasGuideWord(t string) bool {
	return guideSumRe.MatchString(t) || guideTopicRe.MatchString(t) || guideStrongRe.MatchString(t)
}

// coveredStrict: like covered, but function words never count as covered.
func coveredStrict(seg string, r *Ref) float64 {
	n, c := 0, 0
	own := map[string]bool{}
	for _, w := range strings.Fields(r.Main) {
		own[w] = true
	}
	for _, w := range r.NameWords {
		own[w] = true
	}
	for _, w := range strings.Fields(seg) {
		if fillerWords[w] || isNum(w) {
			continue
		}
		n++
		if own[w] {
			c++
		}
	}
	if n == 0 {
		return 0
	}
	return float64(c) / float64(n)
}
