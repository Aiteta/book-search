package groups

// Round 5: textbooks whose title does not say so (rule textbook_two), and exam and school-exam books
// the round-4 exam rule misses (rule exam_wide). They won the blind tests drops-2 and drops-3.

import (
	"regexp"
	"strings"
)

// Textbooks is the switch textbook_two. A work is a textbook when its title says so, or when at least
// half of its publishers are textbook houses and two of three signs hold: another record is a solutions manual, study guide, test bank or lab manual for this title;
// three or more differently numbered editions; a subject heading says textbook, problems and
// exercises, or study and teaching.
var Textbooks = false

// TextbookFixed is the switch textbook_fixed: repairs of textbook_two, found when its drops were read
// (research/round5/integrated/CHECK-records.md). Off, the rule is the one that won the blind test.
//
//   - "Free Press of Glencoe" (sociology and history to read) is not the school publisher Glencoe;
//   - "Lehrbuch" counts only in the title that is shown: Harnack's History of Dogma was dropped because
//     its record is called "Lehrbuch der Dogmengeschichte";
//   - a title in which textbooks are what the book is about ("how to avoid the tyranny of textbooks",
//     "Nature of Science in General Chemistry Textbooks") does not call the book one;
//   - a reference manual stays, like the other reference books (refTitle).
//
// Self-help and personal finance protect a book only as its first genre, as before. In any place they
// would bring back 33 works, nearly all of them textbooks (Mishkin, Brigham); three books for private
// readers are listed by hand (kind "not_textbook" in build/data/work_overrides.tsv).
// The tag "open syllabus project" stays a sign: without it 30 works came back; 29 of them were wrong in the blind test
// keep-or-drop (research/round5/integrated2/TEXTBOOK-RESULT.md); four programming and
// sociology books it dropped wrongly are in the same list by hand.
var TextbookFixed = false

// TextbookWide is the reach of the switches textbook_wide and textbook_guarded, which stand in place of
// textbook_two since the owner's decision that all textbooks go (2026-12-23). It is the widest rule of the first blind
// test: with a textbook house for half of the publishers one sign is enough, and with two signs a
// publisher of both textbooks and books for general readers (academicHouse) counts like a textbook house.
var TextbookWide = false

// TextbookGuarded is the switch textbook_guarded: TextbookWide, but books that are no textbooks stay (guard.go).
var TextbookGuarded = false

// ExamWide is the switch exam_wide: exam names and question banks, UK school-exam courses, exam-press
// publishers and aptitude tests.
var ExamWide = false

var textbookRe = w(`textbooks?`, `text books?`, `lehrbuch`)
var notTextbookRe = w(`anti textbook`, `textbook case`, `not a textbook`, `beyond the textbook`, `behind the textbook`, `textbooks in`, `textbook wars`, `textbook controversy`, `(?:history|american|school|censored|politics of|in) textbooks`)

var textbookHouse = re(`(?i)mc ?graw|pearson|prentice|cengage|wadsworth|brooks ?/? ?cole|houghton mifflin (?:college|harcourt school)|addison|worth pub|w\.? ?h\.? freeman|sinauer|irwin|\bthomson|south-western|allyn|jones (?:and|&) bartlett|saunders|mosby|lippincott|glencoe|holt,? rinehart|holt mcdougal|mcdougal|scott,? foresman|jaypee|s\.? ?chand|chand \(|cbs pub|new age int|dhanpat|dryden|\bwest pub|merrill|delmar|\bpws|kendall|benjamin.?cummings|\bcummings|wm\.? c\.? brown|william c\.? brown|harcourt college|harcourt brace college|d\.? ?c\.? heath|bedford|\bginn\b|silver burdett|savvas|goodheart|elsevier|churchill livingstone|f\.? ?a\.? davis|sage pub|longman|khanna|laxmi|course technology|mayfield|duxbury|harpercollins college|prindle|bharati bhawan|ncert|arihant|foundation press|wolters`)

// academicHouse: publishers of both textbooks and books for general readers.
var academicHouse = re(`(?i)wiley|norton|university press|univ\.? pr|clarendon|macmillan|palgrave|routledge|taylor (?:&|and) francis|springer|academic press|butterworth|heinemann|houghton|harcourt|holt|harper ?(?:&|and) ?row|harpercollins college|crc press|morgan kaufmann|human kinetics|van nostrand|blackwell|chapman|edward arnold|hodder|random house school|plenum|sage|open university|little,? brown (?:&|and) co`)

// textbooksAbout: the words of textbookRe, but as the thing the book speaks of.
var textbooksAbout = w(`(?:of|in|from|for|about|and) (?:[a-z0-9]+ ){0,3}textbooks`, `textbook of friendship`)

var freePressGlencoe = re(`(?i)free press of glencoe`)
var refManual = w(`reference manual`)

// refTitle: reference books and grammars stay (the owner's cautious default).
var refTitle = w(`dictionary`, `encyclopa?edia`, `thesaurus`, `almanac`, `desk reference`, `grammars?`)

var textSubject = re(` textbooks? | textbooks for | problems exercises| problems and exercises | study and teaching (?:higher|elementary|secondary)| manuels? d enseignement | lehrbuch | juvenile textbooks | outlines syllabi | open syllabus project |examinations questions`)

// readerGenre: a first genre that says the book is read for itself.
var readerGenre = re(`(?i)^(?:self-help|cookbooks|crafts|biography|memoir|letters|poetry|plays|shakespeare|classics|essays|spiritual|relationships|personal finance|humou?r|picture books|true crime|games|sports|gardening|travel|journalism|mythology|animals|travel writing|christianity|religion|buddhism|philosophy$)`)

// TextbookReason returns why the work is a textbook, or "".
func TextbookReason(r *Rec) string {
	why, guard := TextbookWhy(r)
	if guard != "" {
		return ""
	}
	return why
}

// TextbookWhy returns the reason and, with TextbookGuarded, the protection that keeps the work all the same.
func TextbookWhy(r *Rec) (why, guard string) {
	v := view(r)
	if !Textbooks || v.Fic || novelRe.MatchString(v.T) || notTextbookRe.MatchString(v.T) || cookCraft(r, v) {
		return "", ""
	}
	for _, g := range r.Genres {
		if strings.HasPrefix(g, "Humor") || strings.HasSuffix(g, "Fiction") {
			return "", "" // "The de-textbook", "Textbook Defense"
		}
	}
	about := TextbookFixed && textbooksAbout.MatchString(v.T)
	for _, s := range segments(r) {
		m := find(textbookRe, s)
		if m == "" || about || TextbookFixed && m == "lehrbuch" && !strings.Contains(fold(r.Shown), " lehrbuch ") {
			continue
		}
		if TextbookGuarded && textbookMention.MatchString(v.T) {
			return "word:" + m, "textbook as a subject"
		}
		return "word:" + m, ""
	}
	if TextbookFixed && refManual.MatchString(v.T) {
		return "", ""
	}
	if r.Year != 0 && r.Year < 1900 || refTitle.MatchString(v.T) || r.NEd == 0 || len(r.Genres) > 0 && readerGenre.MatchString(r.Genres[0]) {
		return "", ""
	}
	var signs []string
	if r.Companions > 0 {
		signs = append(signs, "companion")
	}
	if r.EdNums >= 3 {
		signs = append(signs, "editions")
	}
	if textSubject.MatchString(v.S) {
		signs = append(signs, "subject")
	}
	if len(signs) == 0 || len(signs) < 2 && !TextbookWide {
		return "", ""
	}
	n, a := 0, 0
	for _, p := range v.Pubs {
		if textbookHouse.MatchString(p) && !(TextbookFixed && freePressGlencoe.MatchString(p)) && (!TextbookGuarded || houseName(p, v.Pubs)) {
			n++
		} else if academicHouse.MatchString(p) {
			a++
		}
	}
	switch {
	case n > 0 && 2*n >= len(v.Pubs):
		why = "house+" + strings.Join(signs, "+")
	case TextbookWide && len(signs) >= 2 && 2*(n+a) >= len(v.Pubs):
		why = "academic+" + strings.Join(signs, "+")
	}
	if why != "" && TextbookGuarded {
		guard = guarded(r, v, signs)
	}
	return why, guard
}

// TextbookPub: the publisher is a textbook house, or prints textbooks beside other books.
func TextbookPub(p string) bool {
	return !notHouse.MatchString(p) && (textbookHouse.MatchString(p) || academicHouse.MatchString(p))
}

// ---------- companions ----------

const compWord = `(?:solutions? manual|manual of solutions|(?:complete |student s? ?|instructor s? ?)solutions?(?: manual| guide)?|instructor s? ?(?:resource )?(?:manual|guide)|instructors manual|test bank|test item file|lab(?:oratory)? manual|student workbook|workbook|study guide(?: and (?:student )?solutions(?: manual)?| and workbook)?|student study guide|cram101 textbook (?:outlines|reviews)|outlines and highlights|cram101)`

var compPre = regexp.MustCompile(` ` + compWord + `(?: [a-z0-9]+){0,3}? (?:to accompany|for use with|for) (.+) $`)
var compSuf = regexp.MustCompile(`^ (.{4,}?) ` + compWord + ` `)
var compEd = regexp.MustCompile(` (?:\d+(?:st|nd|rd|th)?|first|second|third|fourth|fifth|sixth|seventh|eighth|ninth|tenth) (?:ed|edition)\b.*$`)

// BookKey is the title a companion is matched on.
func BookKey(s string) string {
	k := strings.TrimSpace(fold(s))
	for _, a := range []string{"the ", "a ", "an "} {
		k = strings.TrimPrefix(k, a)
	}
	return k
}

// CompanionOf returns the keys of the books this edition title is a companion to
// ("Student solutions manual to accompany Calculus" -> "calculus").
func CompanionOf(title, sub string) []string {
	var out []string
	add := func(s string) {
		s = compEd.ReplaceAllString(" "+s, "")
		if s = BookKey(s); len(s) > 4 {
			for _, o := range out {
				if o == s {
					return
				}
			}
			out = append(out, s)
		}
	}
	for _, t := range []string{title, title + " " + sub} {
		f := fold(t)
		if m := compPre.FindStringSubmatch(f); m != nil {
			add(m[1])
		}
		if m := compSuf.FindStringSubmatch(f); m != nil {
			add(m[1])
		}
	}
	return out
}

// ---------- exams ----------

// examNames: exams by name, question banks, past papers, certification guides.
var examNames = w(`(?:iit )?jee(?: main| mains| advanced)?`, `iit (?:foundation|jam|mathematics|physics|chemistry)`, `neet(?: ug| pg| aiims)?`, `aiims`, `upsc`, `ssc (?:cgl|chsl|je|gd|mts|cpo|constable|reasoning|english|maths|chapterwise|delhi)`, `ibps`, `ugc net`, `csir net`, `ctet`, `rrb`, `mht cet`,
	`cbse`, `icse`, `clat`, `gate 20\d\d`, `question banks?`, `mcqs?`, `mcq s`, `multiple choice questions`, `(?:solved|previous years?|sample|sample question|mock) (?:question )?papers?`, `practice (?:sets?|questions?|papers?)`,
	`chapterwise`, `topicwise`, `competitive (?:examinations?|exams?)`, `entrance (?:examinations?|exams?|tests?)`, `licens(?:e|ing) exams?`, `exam (?:ref|guide|pass|practice|tactics|study|sample|preparatory|rapid|pre)`, `oral exam guide`, `for (?:the )?[a-z0-9 ]{2,40} exams?`,
	`certified (?:[a-z0-9]+ ){1,6}(?:study guide|exam guide|review|official)`, `certification (?:kit|guide|study|review|manual)`, `(?:cisa|cism|cissp|ceh|crisc|naplex|ncmhce|mpje|bcop|scjp|ocp|oca|mcse|mcsa|mcts|rhce|lpic|ccsp|servsafe|ftce|nystce|texes|crma|dsat|celpip|pte academic|jlpt)`, `(?:sie|rica) (?:exam|practice|prep|study|test)`, `questions? answers? and explanations`,
	`concours (?:20\d\d|communs)`, `(?:aux|des) concours`, `(?:externe|interne) et (?:3e|troisieme) (?:concours|voie)`)

// schoolExams: school-exam courses, professional exams, aptitude tests. "revise" only as the name of a
// revision series or before an exam: alone it also matches French "révisé" (Nouveau dictionnaire
// biblique. Révisé et augmenté).
var schoolExams = w(`i?gcse`, `international gcse`, `(?:as and|as|as a|aqa|edexcel|ocr|cambridge|the) a levels?`, `a level (?:biology|chemistry|physics|maths?|mathematics|business|law|psychology|economics|history|geography|computer|sociology|spanish|french|year)`, `o levels?`, `csec`, `cape examinations`, `olympiads?`, `revision (?:pack|guide|notes|kit|workbook)`, `(?:oxford|pearson|cgp) revise`, `revise (?:for )?(?:aqa|edexcel|ocr|btec|wjec|gcse|igcse|as|a level)`, `for the ap course`, `ap course`,
	`(?:acca|cima|aat)`, `(?:quantitative|mechanical|general) aptitude`, `aptitude tests?`, `approach to (?:logical )?reasoning`, `(?:verbal|non verbal) reasoning`, `common entrance`, `objective (?:arithmetic|general english|electrical|mathematics|physics|chemistry|biology|horticulture)`)
var examHouse = re(`(?i)arihant|oswaal|\boswal\b|\bdisha|\bmtg\b|kiran (?:institute|prakashan)|educart|mometrix|trivium test|physics wallah|test prep|adda247|metis eduventures|examreview|kaplan test|exam cram|high-yield med|trueman`)
var notExam = w(`empathy exams?`, `final exam`, `cross examination`, `physical examination`, `neurological examination`, `how to pass exams`, `chess`, `a level playing field`, `next level`, `level \d`, `olympiads? (?:of|in ancient)`)

// ExamReason returns why the work is an exam book the round-4 rule missed, or "".
func ExamReason(r *Rec) string {
	v := view(r)
	if !ExamWide || v.Fic || novelRe.MatchString(v.T) || notExam.MatchString(v.T) {
		return ""
	}
	for _, s := range segments(r) {
		if m := find(examNames, s); m != "" {
			return "exam:" + m
		}
		if m := find(schoolExams, s); m != "" {
			return "school exam:" + m
		}
	}
	if m := all(examHouse, v.Pubs, false); m != "" {
		return "exam press:" + m
	}
	return ""
}

// WideExam: the reason of an examprep drop that only the rule exam_wide makes.
func WideExam(reason string) bool {
	return strings.HasPrefix(reason, "exam:") || strings.HasPrefix(reason, "school exam:") || strings.HasPrefix(reason, "exam press:")
}
