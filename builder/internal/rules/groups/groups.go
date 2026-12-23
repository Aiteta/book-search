package groups

import (
	"regexp"
	"strings"
)

// A Group is one kind of non-reading book. A work belongs to it when (first hit wins):
//
//	title  Title matches the folded "title subtitle"                              (strong)
//	main   Main matches the folded main title (text before ":", ";", " / ", "(") (strong)
//	fmt    every edition that has a physical_format matches FmtAll, and at least
//	       3/4 of the editions have one                                           (strong)
//	pub    every distinct publisher matches PubAll                               (strong)
//	weak   Weak matches the title AND (Subj matches a subject heading
//	       OR every publisher matches Pub)                                       (weak)
//
// Guards (a guarded work is kept):
//
//	novelRe in the title ("a novel", "roman", "stories", ...)          every group
//	Not matches the folded title                                       per group
//	fiction (genre scorer flag 1, or a fiction form)                   FicGuard groups; weak matches always
//	Readers >= KeepReaders and at least one non-self-publishing publisher   when KeepReaders > 0
//
// Report groups are measured only; they are not part of the proposed drop.
//
// Tier says who decided the rule (BRIEF.md after round 3 and the round-4 approval):
//
//	approved  the owner asked to drop it (colouring/activity, puzzle, exam prep; junk)
//	measure   the owner asked only to measure it (textbooks, theses, catalogues, calendars,
//	          sheet music, atlases): an owner decision
//	new       never named by the owner (language, govdoc, travel guides, Bible printings, repair
//	          manuals, law, microform): an owner decision
//
// Every rule can be switched on or off on its own (Enabled / -rules); a switched-off rule is
// skipped and the work can still fall to a later rule.
type Group struct {
	Name        string
	Tier        string
	Report      bool
	FanGuard    bool // the shared fan-book guard (fanNot) also applies
	Title       *regexp.Regexp
	Main        *regexp.Regexp
	SubStart    *regexp.Regexp // matched on the rest of the title after the main-title cut, plus the subtitle (strong)
	FmtAll      *regexp.Regexp
	PubAll      *regexp.Regexp
	Weak        *regexp.Regexp
	Subj        *regexp.Regexp
	Pub         *regexp.Regexp
	FicGuard    bool
	KeepReaders int
	Not         *regexp.Regexp
}

const yr = `(?:1[89]|20)\d\d`
const yr2 = `20\d\d`

var novelRe = w("a novel", "novel", "roman", "romans", "a mystery", "mystery", "mysteries", "murder", "murders",
	"thriller", "a romance", "a love story", "stories", "short stories", "nouvelles", "poems", "poemes", "poesies", "a memoir",
	"memoir", "memoirs", "memoires d", "a graphic novel")

// owner decision: cookbooks and craft books stay. A title with one of these words (or the genres
// Cookbooks / Crafts & Hobbies) keeps the work in every group except colouring, puzzle, catalogue
// and junk (a "quilt designs coloring book" is still a colouring book).
var cookCraftRe = w(`cookbooks?`, `cook book`, `recipes`, `recettes`, `cooking`, `cuisine`, `kitchen`, `baking`, `woodworking`,
	`do it yourself`, `diy`, `quilting`, `quilts?`, `knitting`, `knit`, `crochet`, `sewing`, `embroidery`, `needlepoint`,
	`cross stitch`, `papercraft`, `origami`, `crafts?`, `beading`, `jewelry making`, `scrapbooking`, `paper piecing`, `woodcarving`)

// groups the cookbook / craft guards do not apply to (price guides are tagged "Crafts & Hobbies")
var cookCraftGroups = map[string]bool{"colouring": true, "puzzle": true, "catalogue": true}

// cookCraft: a cookbook or craft title, or the genre scorer put the work in Cookbooks or Crafts & Hobbies
func cookCraft(r *Rec, v *View) bool {
	if cookCraftRe.MatchString(v.T) {
		return true
	}
	for _, g := range r.Genres {
		if g == "Cookbooks" || g == "Crafts & Hobbies" {
			return true
		}
	}
	return false
}

var fictionForms = map[string]bool{"novel": true, "short-stories": true, "drama": true, "poetry": true,
	"graphic": true, "picture-book": true}

// self-published / print-on-demand platforms (the round-3 indieRe, extended)
var indieRe = re(`(?i)independently published|independently pub|createspace|create space|lulu|blurb|amazon digital|amazon kdp|\bkdp\b|kindle direct|independant|auto-?[ée]dition|autoedition|books on demand|\bbod\b|indy ?pub|publishdrive|draft2digital|ingramspark|bookbaby|xlibris|authorhouse|iuniverse|trafford|outskirts press|xulon`)

const selfHelp = `(?:self help|self esteem|anxiety|depression|adhd|autism|anger|stress|worry|panic|ocd|ptsd|trauma|grief|healing|recovery|addiction|codependency|shame|boundaries|emotions|emotional|mindfulness|inner child|cbt|dbt|act|insomnia|couples|relationship|marriage|parenting|attachment|self compassion|body image|eating disorders?|bipolar|borderline|perfectionism|procrastination|cognitive behaviou?ral(?: therapy)?|cognitive therapy|neuro linguistic(?: programming)?|nlp|positive psychology|self confidence|confidence workbook|building confidence|happiness|wellbeing|well being|self care|resilience)`

// French school subjects and school-book words: the class tokens CP-CM2 count only next to one of
// these ("Maths CM2", "Cahier d'exercices CE1"), not in "La maitresse des CM2 a disparu".
const frSchoolWord = `maths|mathematiques|math|francais|cahier|cahiers|manuel|manuels|fichier|fichiers|lecture|grammaire|conjugaison|orthographe|calcul|anglais|histoire geographie|geographie|sciences|exercices|vocabulaire|ecriture|problemes|methode|cycle \d|programme|programmes|evaluation|evaluations|etude de la langue|livre de l eleve|guide pedagogique|guide du maitre|entrainement|revisions?|vacances|dictee|histoire`

// fanNot: fan and franchise companion books ("Star Wars Galactic Phrase Book", "LEGO Star Wars
// Visual Dictionary", "Millennium Falcon Owner's Workshop Manual"). Applies to the reference-type
// groups (FanGuard); colouring, puzzle, exam prep, school, calendar, music and catalogue still drop
// a "Star Wars Colouring Book" or a "Harry Potter Calendar 2024".
var fanNot = w(`star wars`, `star trek`, `galactic`, `doctor who`, `tolkien`, `middle earth`, `hogwarts`, `harry potter`, `lego`,
	`minecraft`, `marvel`, `dc comics`, `pokemon`, `game of thrones`, `discworld`, `klingon`, `elvish`, `dothraki`, `jedi`, `sith`)

// Off switches rules off by name (group names, "microform", "junk"). Empty = all on.
var Off = map[string]bool{}

// Enabled reports whether a rule is switched on.
func Enabled(name string) bool { return !Off[name] }

// tierOf gives the tier of the rules that are not in Groups.
var tierOf = map[string]string{"microform": "new", "junk": "approved"}

// Tier returns the tier of a rule by name.
func Tier(name string) string {
	for _, g := range Groups {
		if g.Name == name {
			return g.Tier
		}
	}
	return tierOf[name]
}

// language names (folded)
const langs = `french|spanish|german|italian|portuguese|russian|chinese|mandarin|japanese|korean|arabic|hebrew|greek|latin|dutch|swedish|norwegian|danish|polish|turkish|hindi|english|irish|welsh|urdu|swahili|thai|vietnamese|indonesian|czech|hungarian|finnish|romanian|persian|cantonese|sanskrit|tagalog|bengali|punjabi|gaelic|yiddish|ukrainian|croatian|serbian|bulgarian|icelandic|catalan|basque|esperanto|sign language|american sign language|asl`

// learnLang: "Learn French", "Colloquial Arabic", "Barron's Learn Spanish" at the start of the main title
// (not "If an Egyptian Cannot Speak English", not "Struggle for National Survival: Chinese Eugenics").
const learnWord = `learn|learning|speak|speaking|beginner s|beginners|beginning|elementary|intermediate|colloquial|essential|instant|easy|quick and easy|living language|conversational|everyday|survival|spoken|get talking|start speaking|read and speak|fluent in`
const learnPfx = `the|a|complete|idiot s|guide|to|everything|kids|teach|yourself|listen|look|and|n|fun|play|bbc|let s|lets|nhk s|cassell s|get|started|in|barron s|berlitz|collins|dk|hugo|how|basic|advanced|first|lessons|my|i m|just|laugh|teach me|breaking|out|of|me|explore|zoni|english system|handbook|more|conversations|workbook|\d+|` + learnWord
const learnTail = `in|\d+|days|weeks|minutes|months|for|beginners|dummies|travellers|travelers|kids|children|everyone|adults|business|workbook|made|easy|simple|the|way|course|complete|a|an|with|teach|yourself|step|by|grammar|dictionary|phrasebook|phrase|book|books|level|at|glance|beginning|intermediate|advanced|vocabulary|verbs|now|today|hurry|fast|quickly|plus|and|audio|cd|cds|guide|conversation|conversations|basic|i|ii|iii|iv|part|volume|vol|edition|manual|only|series|language|kanji|characters|calligraphy|pronunciation|on|your|own|like|american|native|speaker|words|phrases|idioms|program|programme|method|cassette|cassettes|pack|kit|set|reader|readers|lesson|lessons|exercises|practice|primer|system|writing|reading|listening|speaking|script|alphabet|picture|everyday|survival|essential|foreign|foreigners|students|fluently|together|travel|quick|premium|deutsch|fun|fast|interactive|online|accent|without|adult|as|phase|of|egypt|brazil|the gulf|levant|morocco|iraq|syria|` + langs
const learnLang = `^ (?:(?:` + learnPfx + `) )*(?:` + learnWord + `) (?:` + langs + `|esl|esol) (?:(?:` + learnTail + `) )*$`

// brandDict: a brand dictionary whose main title is a language dictionary. Only edition words and
// language words may stand between the brand and "dictionary"; after it only "of <the English
// language / idioms / ...>" and edition words, up to the end of the main title.
const dictMod = `the|new|world|concise|compact|pocket|paperback|mini|gem|school|student|student s|students|college|collegiate|second|third|seventh|eighth|ninth|tenth|eleventh|international|unabridged|desk|office|home|primary|elementary|intermediate|advanced|learner s|learners|essential|basic|illustrated|shorter|complete|english|american|australian|canadian|british|modern|current|universal|encyclopedic|large|print|super|senior|maxi|poche|first|children s|childrens|junior|kids|easy|learning|cobuild|robert|hachette|bilingual|notebook|vest|handy|ultimate|active|study|contemporary|reference|power|spelling|rhyming|sign|language|grammar|vocabulary|thesaurus|and|plus|dictionary|everyday|family|standard|starter|beginner s|young|little|my|\d+|` + langs
const dictCore = `dictionary|dictionaries|thesaurus|wordbook|word book|grammar|verbs|verb tables|phrasebook|phrase book|phrase finder|conversation|idioms|vocabulary|vocabulary builder|usage|spelling`
const dictOf = `(?:of|for) (?:the )?(?:(?:current |modern |contemporary |american |british |australian |canadian |current idiomatic |idiomatic )?english(?: (?:language|usage|grammar|idioms|etymology|words and phrases|words|spelling|synonyms|pronunciation))?|(?:english |phrasal |current )?(?:idioms|phrasal verbs|etymology|word origins|slang|synonyms|synonyms and antonyms|antonyms|new words|difficult words|abbreviations|spelling|pronunciation|usage|rhymes)|(?:` + langs + `)(?: and (?:` + langs + `))?)`
const dictTail = `and|with|cd|rom|pb|hb|flexicover|plus|thesaurus|dictionary|edition|ed|new|revised|updated|second|third|fourth|fifth|sixth|seventh|eighth|ninth|tenth|vol|volume|usage|punctuation|grammar|in dictionary form|on historical principles|for students|for learners|for kids|for children|for schools?|lasd|\d+|\d+(?:st|nd|rd|th)|` + langs
const brandDict = `^ (?:[a-z0-9]+ ){0,4}?(?:oxford|collins|harper collins|harpercollins|merriam webster(?: s)?|webster s|websters|random house webster s|longman|cambridge|macmillan|chambers|harrap s|american heritage|funk and wagnalls|langenscheidt(?: s)?|cassell s|scholastic) (?:(?:` + dictMod + `) )*(?:` + dictCore + `) (?:` + dictOf + ` )?(?:(?:` + dictTail + `) )*$`

var Groups = []*Group{
	{
		// owner decision: DROP colouring and activity books
		Name: "colouring", Tier: "approved",
		Title: w(`colou?ring (?:book|books|pages|pad|fun|activity|activities|collection|kit|set|journal)`,
			`colou?r by (?:number|numbers|numero|letter|sticker)`, `colou?ring for (?:adults|kids|grown ups|girls|boys|toddlers|children|everyone|seniors)`,
			`adults? colou?ring`, `colou?ring and (?:activity|activities|drawing|doodling|puzzle|puzzles|sticker)`, `(?:anti stress|stress relief|relaxation|mindfulness|mindful|art therapy) colou?ring`,
			`livres? de coloriages?`, `cahiers? de coloriages?`, `albums? de coloriages?`, `coloriages?`, `a colorier`, `colorier`, `je colorie`,
			`activity (?:book|books|pad|pack|kit|workbook|annual)`, `activities for (?:kids|toddlers|preschoolers|children)`,
			`sticker (?:book|books|activity|activities|fun|album|dolly|dollies|collection|storybook|scenes|art|by number|puzzle)`, `stickers? (?:et|and) (?:activites|activities|jeux)`,
			`livres? d autocollants`, `autocollants`, `gommettes`, `cahiers? d activites`, `livres? d activites`, `jeux et activites`, `activites et jeux`,
			`dot to dot`, `dot2dot`, `connect the dots`, `join the dots`, `point a point`, `mazes? (?:book|books|for kids|puzzles?|activity)`,
			`(?:kids|children s|amazing|fun|easy) mazes`, `labyrinthes? (?:pour enfants|a colorier)`, `tracing (?:book|workbook|letters|numbers|practice|lines|shapes)`,
			`handwriting (?:practice|workbook|book for kids)`, `cursive (?:handwriting|writing practice|practice|workbook)`, `scissor skills`, `cut and (?:paste|glue)`,
			`spot the difference`, `paint by (?:numbers?|stickers?)`, `press out (?:and|book)`, `doodle (?:book|pad)`, `ecriture cursive`),
		Weak:     w(`colou?ring`, `colou?r`, `coloriage`, `activity`, `activities`, `activites`, `stickers?`, `designs`, `mandalas?`),
		Subj:     w(`coloring books`, `colouring books`, `livres a colorier`, `livres de coloriage`, `coloriage`, `activity books`, `sticker books`),
		FicGuard: true,
		Not:      re(` colou?ring (?:of|the|in) (?:the|race|american|black) `),
	},
	{
		Name: "puzzle", Tier: "approved",
		Title: w(`sudokus?`, `samurai sudoku`, `killer sudoku`, `word ?search(?:es)?`, `word ?finds?`, `word seek`, `word scrambles?`,
			`crossword puzzles?`, `crosswords`, `crossword (?:book|collection|omnibus|dictionary|solver|puzzle book|lovers?)`,
			`cryptic crosswords?`, `mots fleches`, `mots meles`, `mots croises`, `mots codes`, `fleches geants`, `kakuro`,
			`nonograms?`, `picross`, `hanjie`, `cryptograms`, `cryptogram puzzles?`, `cryptoquotes?`, `logic grid`, `puzzle (?:book|books|pad|collection|compendium)`,
			`puzzles? for (?:adults|kids|seniors|children|teens|grown ups|smart kids|clever kids|toddlers|dementia)`,
			`large print (?:puzzles|word search|crosswords|sudoku|word find)`, `brain games`, `jumbo (?:puzzle|puzzles|word)`,
			`variety puzzles`, `jeux de logique`, `(?:\d+ )?(?:easy|medium|hard|fiendish|tough|difficult|extreme) (?:sudoku|puzzles|crosswords)`,
			`jumble (?:books?|crosswords|puzzles)`, `codeword puzzles`, `arroword`, `arrowords`, `logic puzzles? (?:for|book)`, `puzzle activity`),
		Weak:     w(`puzzles?`, `brain teasers?`, `brainteasers`, `casse tetes?`, `quiz`, `quizzes`, `trivia`),
		Pub:      re(`(?i)puzzle|penny press|dell magazines|kappa|lovatts|puzzlewright|publications international|arcturus|carlton|independently|createspace`),
		FicGuard: true,
		Not:      w(`clue`, `cipher`, `detective`, `sherlock`, `quilts?`, `the puzzle lady`, `for babies`, `toddlers`, `giant raft`, `jules verne`),
	},
	{
		Name: "examprep", Tier: "approved",
		Title: w(`toefl`, `toeic`, `ielts`, `gmat`, `lsat`, `mcat`, `clep`, `asvab`, `nclex(?: rn| pn)?`, `praxis (?:ii|core|i|plt|subject|exam|test|study)`,
			`psat(?: nmsqt)?`, `ssat`, `isee (?:test|tests|prep|practice|exam|lower|middle|upper|level|study|review|success|secrets|math|verbal|reading|vocabulary|quantitative|for dummies|and ssat)`, `ssat and isee`, `ssat isee`, `(?:lower|middle|upper) level isee`, `shsat`, `hspt`, `hesi`, `usmle`, `comlex`, `cissp`, `comptia`, `ccna`, `ccnp`, `capm`,
			`pmp (?:exam|certification|prep)`, `delf (?:a1|a2|b1|b2|junior|scolaire|prim)`, `dalf (?:c1|c2)`, `tcf`, `tage mage`, `score iae message`,
			`sat (?:prep|test|tests|subject|math|reading|writing|practice|premium|vocabulary|vocab|exam|study|success|essay|critical reading|i|ii|ultimate|power|grammar|reasoning|verbal|word|words)`,
			`(?:digital|new|official|the official|kaplan|kaplan s|barron s|princeton review|mcgraw hill s|up your|ultimate guide to|prep for the|for the|on the|ace the|conquering the|outsmarting the|preparation for the|cracking the|college board) (?:digital )?sat`,
			`act (?:prep|test|exam|math|english|science|reading|practice|premium|study guide|for dummies|elite|aspire|writing)`,
			`(?:the official|official|kaplan|barron s|princeton review|cracking the|mcgraw hill s|real) act`,
			`ap (?:biology|chemistry|physics|calculus|statistics|psychology|u s history|us history|united states history|world history|european history|english language|english literature|spanish|french|german|latin|government|u s government|us government|macroeconomics|microeconomics|economics|environmental science|human geography|art history|computer science|music theory|seminar)`,
			`5 steps to a 5`, `ged (?:test|prep|exam|study|math|science|social studies|reasoning|success)`, `(?:the|for the|pass the|new) ged`,
			`gre (?:prep|test|exam|verbal|math|vocabulary|general|subject|premier|practice|psychology|biology|chemistry|physics|literature|analytical|quantitative|word|words)`,
			`(?:the|cracking the|kaplan|barron s|official guide to the|manhattan|princeton review) gre`,
			`cpa (?:exam|review|test|examination|wiley)`, `cfa (?:level|exam|program)`, `series (?:6|7|63|65|66) exam`,
			`test prep`, `exam prep`, `test preparation`, `exam preparation`, `practice tests?`, `practice exams?`, `practice (?:test|exam) questions`,
			`exam review`, `exam secrets`, `test secrets`, `exam cram`, `flashcard study system`, `study guide for the`,
			`(?:pass|passing|ace|acing|crack|conquer) (?:the|your) (?:[a-z0-9]+ )?(?:exam|test|examination|boards)`,
			`civil service (?:exam|test|examination|examinations)`, `police (?:officer|sergeant) (?:exam|test)`, `firefighter (?:exam|test)`,
			`postal (?:exam|worker exam)`, `(?:nursing|board|certification|licensing|entrance|qualifying|placement) (?:exam|examination|review)`,
			`bar (?:exam|review)`, `driver s (?:license|licence) (?:test|exam|manual|handbook)`, `driving theory test`, `theory test`,
			`annales (?:du bac|du brevet|bac|brevet|corrigees|concours|`+yr+`)`, `annabac`, `abc du bac`, `objectif bac`, `prepabac`, `prepa bac`,
			`(?:au|le|ton|votre|mon|pour le|special) bac`, `bac (?:s|es|l|pro|stmg|sti2d|st2s|stl|std2a|stav|sti|`+yr+`|francais|philo|maths|math|histoire|svt|physique|anglais|techno|general|technologique|professionnel|blanc)`,
			`brevet (?:des colleges|`+yr+`|blanc|maths|francais|histoire)`, `(?:le|au|du|pour le|reussir le) brevet`,
			`reussir (?:le|son|l|au|ses|les|mon|sa|votre|vos) (?:bac|brevet|concours|examen|examens|oral|ecrit|epreuve|epreuves|entretien|dalf|delf|tcf|tef|toeic|toefl|ielts|capes|crpe|qcm|tests)`,
			`concours (?:administratifs?|externe|externes|interne|internes|d entree|infirmiers?|aide soignant|d aide soignant|de la fonction publique|categorie [abc]|crpe|capes|agregation|paces|ecn|ifsi|gardien|de gardien|police|de police|gendarme|de gendarmerie|attache|redacteur|adjoint|de professeur|professeur des ecoles|orthophoniste|kine|sage femme|commun|ens|ecricome|passerelle|tage|sesame|acces|de l internat|des ira|ira|de la magistrature|enm|de cadre|de secretaire|d auxiliaire|du capes|de l agregation|blanc)`,
			`(?:preparation|prepa|preparer|preparez) (?:au|aux|le|les) (?:concours|examens|bac|brevet|toeic|toefl|ielts|delf|dalf)`,
			`sujets? (?:et|and) corriges`, `sujets corriges`, `annales corrigees`, `epreuves? (?:corrigees|ecrites|orales) (?:du|de|des)`,
			`qcm`, `tests? psychotechniques`, `code de la route`, `examen du code`, `permis de conduire`, `capes (?:externe|interne|de|d)`, `crpe`, `agregation (?:externe|interne|de lettres|de philosophie|d histoire)`,
			`fiches? (?:bac|brevet)`, `revisions? (?:bac|brevet|du bac|du brevet)`, `cahier de revisions?`, `entrainement (?:au|aux) (?:bac|brevet|concours|examens|toeic|delf)`),
		Weak: w(`exam`, `exams`, `test`, `tests`, `prep`, `examen`, `examens`, `concours`, `epreuves?`, `certification`, `revision`, `revisions`),
		Subj: w(`examinations study guides`, `examinations questions etc`, `study guides`, `test taking skills`, `examens questions etc`, `examens et concours`,
			`baccalaureat`, `brevet des colleges`, `college entrance achievement tests`, `graduate record examination`, `law school admission test`,
			`test of english as a foreign language`, `civil service examinations`),
		FicGuard: true,
		Not:      w(`how to pass exams`, `how to study`, `study skills`, `physical examination`, `rue du bac`, `mon premier code`, `the test of`, `turing test`, `acid test`, `stress test`),
	},
	{
		// school and course material: workbooks, teacher/student editions, solution manuals, grade-level books,
		// French school books (cahiers d'exercices, manuels, class levels)
		Name: "school", Tier: "measure",
		// a short main title that ends in a French class level ("Histoire, CM2", "Tout le CE1", "Bon CM2!"); not
		// "Sami rentre au CE1" (three words before the level)
		Main: re(`^ (?:[a-z0-9]+ ){0,2}(?:cp|ce1|ce2|cm1|cm2) $`),
		Title: w(`(?:student|student s|students|pupil s|pupils|practice|homework|grammar|phonics|spelling|vocabulary|math|maths|reading|writing|science|english|french|spanish|esl|language|activity|exercise|exercises|student activity|lab|laboratory|reading and study) workbooks?`,
			`workbook (?:for|to accompany|level|grade|answer|answers|\d)`, `(?:grade|level|book|unit) \d+ workbook`,
			`student edition`, `student s edition`, `students edition`, `student book`, `student s book`, `students book`, `pupil s book`, `pupils book`,
			`teacher s (?:edition|guide|manual|book|resource|resources|resource book|annotated edition|wraparound edition|key|notes|planning|pack)`,
			`teachers (?:edition|guide|manual|book|resource)`, `teacher (?:edition|guide|resource)`, `annotated teacher s edition`,
			`instructor s (?:manual|guide|resource|edition|solutions|resource manual)`, `instructors manual`, `solutions? manual`, `student solutions`,
			`student study guide`, `study guide (?:to accompany|for use with|and solutions|and workbook)`, `to accompany`, `for use with`,
			`lab manual`, `laboratory manual`, `laboratory (?:exercises|experiments|guide|investigations)`, `test bank`, `practice book`,
			`(?:english|maths?|mathematics|french|spanish|german|grammar|school|spelling|handwriting|writing|vocabulary|practice|arithmetic|composition|science|algebra|geometry) exercises? books?`, `homework (?:book|helpers?|practice)`, `skills practice`, `answer key`,
			`grade (?:\d{1,2}|k|pre k)`, `\d{1,2}(?:st|nd|rd|th) grade (?:math|reading|workbook|science|vocabulary|spelling|writing|skills|activities|common core|grammar|phonics|sight words|test|level)`, `kindergarten (?:workbook|math|reading)`,
			`phonics (?:book|readers?|program)`, `spelling practice`, `math practice`, `coursebook`, `course book`, `class book`,
			`resource book`, `assessment (?:book|guide|resources)`,
			`cahiers? d exercices`, `cahiers? de l eleve`, `cahiers? d entrainement`, `cahiers? de vacances`, `cahiers? de (?:francais|maths|mathematiques|ecriture|lecture|grammaire|conjugaison|orthographe|calcul|geometrie|sciences|anglais|histoire)`,
			`livres? de l eleve`, `livres? du professeur`, `livres? du maitre`, `guides? (?:pedagogique|pedagogiques|du maitre|de l enseignant|du professeur)`,
			`fichiers? (?:de l eleve|d exercices|eleve|de lecture|de mathematiques|photocopiables?|ressources)`, `manuels? (?:de l eleve|scolaires?|numerique)`,
			`methode de lecture`, `methode syllabique`, `(?:`+frSchoolWord+`) (?:[a-z0-9]+ ){0,3}(?:cp|ce1|ce2|cm1|cm2)`, `(?:ce1|ce2|cm1|cm2) (?:[a-z0-9]+ ){0,3}(?:`+frSchoolWord+`)`, `(?:cp|ce1|ce2|cm1|cm2) (?:ce1|ce2|cm1|cm2|6e|6eme)`, `primaire (?:cp|ce1|ce2|cm1|cm2)`, `cp (?:ce1|cycle|lecture|maths|francais|cahier|manuel|fichier|methode)`,
			`(?:cahier|manuel|livre|fichier|maths|francais|anglais|histoire|geographie|histoire geographie|svt|physique|physique chimie|technologie|espagnol|allemand|latin|sciences) (?:6e|5e|4e|3e|2de|1re|tle|6eme|5eme|4eme|3eme|cp|seconde|terminale)`,
			`(?:6e|5e|4e|3e|2de|1re|tle) (?:cycle|programme|livre|manuel|cahier)`,
			`(?:sixieme|cinquieme|quatrieme|troisieme|seconde|terminale) (?:s|es|l|stmg|sti2d|bac pro|cap|enseignement|specialite|generale)`,
			`(?:classe|classes) de (?:sixieme|cinquieme|quatrieme|troisieme|seconde|premiere|terminale|6e|5e|4e|3e|2de|1re)`,
			`nouveau programme`, `nouveaux programmes`, `programme `+yr, `bac pro`, `(?:mpsi|pcsi|bcpst|hypokhagne|khagne)`, `classes? prepas?`, `prepa (?:mp|pc|psi|ecs|ece|ec)`,
			`exercices (?:corriges|resolus|et problemes|et corriges)`, `travaux diriges`, `cours et exercices`, `fiches? de cours`, `tout en fiches`,
			`mini manuel`, `maxi fiches`, `l essentiel du cours`, `licence (?:1|2|3|l1|l2|l3)`, `(?:l1|l2|l3) (?:droit|eco|economie|gestion|psycho|sciences)`),
		FicGuard: true,
		Not:      w(selfHelp, `middle english vocabulary`, `workbook for (?:the )?(?:soul|heart|life|healing)`, `differentiating instruction`, `visible learning`, `who never gave up`, `how to teach`, `teaching (?:reading|writing|math|students)`),
	},
	{
		// measured only: university / professional textbooks ("Textbook of medical physiology")
		Name: "unitext", Tier: "measure",
		Report:   true,
		Title:    w(`textbook`, `textbooks`, `text book`, `a text and atlas`, `a text and reference`),
		FmtAll:   w(`textbook binding`),
		FicGuard: true,
		Not:      w(selfHelp),
	},
	{
		Name: "academic", Tier: "measure", FanGuard: true,
		Title: w(`(?:ph d|phd|doctoral|master s|masters|msc|m sc|m a|honors|honours|senior|bachelor s|undergraduate) (?:thesis|dissertation)`, `thesis (?:submitted|presented|ph d|m a|m s)`,
			`theses (?:de|pour)`, `these (?:de doctorat|pour le doctorat|pour l obtention|presentee|soutenue|d etat|d exercice|de 3e cycle|de troisieme cycle|de medecine|de pharmacie)`,
			`dissertation (?:submitted|presented|abstracts)`, `inaugural dissertation (?:zur|presented|submitted)`, `dissertation zur`, `doctoral dissertation`,
			`memoire (?:de|pour le|pour l obtention du) (?:maitrise|master|dea|dess|licence|fin d etudes|diplome|recherche)`,
			`seminar paper`, `seminararbeit`, `bachelorarbeit`, `masterarbeit`, `diplomarbeit`, `hausarbeit`, `studienarbeit`, `projektarbeit`,
			`conference proceedings`, `conference papers`, `papers (?:presented|read|delivered) (?:at|to|before) the`,
			`actes (?:du|des|de la|de l) (?:colloque|congres|journees?|seminaire|table ronde|rencontres?|symposium|conference|atelier)`,
			`colloque (?:international|national|de cerisy|organise|tenu)`, `congres (?:international|national|annuel) (?:de|des|du)`,
			`journees? d etudes?`, `table ronde (?:organisee|internationale)`, `lecture notes in`, `communications presentees`, `travaux du (?:colloque|seminaire)`),
		Main:     re(` (?:international|national|annual|biennial|regional|joint|european|asian|ieee|acm|world) (?:conference|symposium|workshop|congress|colloquium) (?:on|of|in|for) | \d+(?:st|nd|rd|th) (?:international|annual|european|ieee|acm|national|world) (?:conference|symposium|workshop|congress|meeting) |^ (?:proceedings|proceedings of (?:the )?(?:(?:\d+(?:st|nd|rd|th)?|first|second|third|fourth|fifth|sixth|seventh|eighth|ninth|tenth|annual|international|national|ieee|acm|world|european|asian|american|joint|biennial) (?:[a-z0-9]+ ){0,4}(?:conference|symposium|congress|workshop|meeting|colloquium|seminar|convention)|[a-z]+ (?:conference|symposium|congress|workshop|meeting|colloquium|seminar)))`),
		SubStart: re(`^ (?:the )?(?:selected )?(?:proceedings|papers presented at|papers from) (?:of )?(?:the )?(?:[a-z0-9]+ ){0,6}(?:conference|symposium|workshop|congress|colloquium|meeting|seminar|convention) `),
		FmtAll:   w(`thesis`, `theses`, `dissertation`, `these`, `these de doctorat`, `thesis ph d`, `thesis m a`, `thesis m s`, `thesis phd`),
		PubAll:   re(`(?i)grin verlag|grin publishing|^\s*grin\s*$|lap lambert|lambert academic|vdm verlag|verlag dr\.? m[uü]ller|[ée]ditions universitaires europ[ée]ennes|presses acad[ée]miques francophones|university microfilms|proquest|dissertation\.com|atelier national de reproduction des th[eè]ses`),
		FicGuard: true,
		Not:      w(`95 theses`, `ninety five theses`, `how to write`, `writing your`, `writing a`, `writing the`, `guide to writing`, `l art de la these`, `rediger`, `dianetics`, `kant s inaugural`),
	},
	{
		Name: "catalogue", Tier: "measure",
		Title: w(`exhibition catalogu?e`, `catalogu?e d exposition`, `catalogue de l exposition`, `catalogues? raisonnes?`, `catalogu?e raisonne`,
			`(?:a|an|the|descriptive|illustrated|annotated|general|complete|short|union|subject|author|classified|preliminary|revised|alphabetical|systematic|critical|analytical|summary|official|short title) catalogu?e of`,
			`catalogu?es? of (?:the|an|a|books|manuscripts|printed|paintings|drawings|prints|coins|medals|engravings|pictures|western|oriental|greek|latin|arabic|persian|hebrew|sanskrit|chinese|japanese|early|incunabula|music|maps|stamps|plants|birds)`,
			`catalogue (?:general|illustre|descriptif|methodique|sommaire|analytique|chronologique|systematique|officiel|collectif)`,
			`catalogue des (?:livres|manuscrits|imprimes|tableaux|dessins|estampes|objets|monnaies|medailles|cartes|incunables|periodiques|collections|antiquites|archives|actes|ouvrages|publications|theses|timbres)`,
			`inventaire (?:general|sommaire|analytique|topographique|des archives|des manuscrits|du fonds|des fonds|des registres|des titres|des minutes|des collections|des tableaux|des dessins|des objets|des monuments|des megalithes|apres deces)`, `repertoire (?:bibliographique|des archives|numerique|methodique|alphabetique)`,
			`auction (?:catalogu?e|sale|records)`, `sale catalogu?e`, `vente aux encheres`, `vente publique`, `price guide`, `price list`,
			`(?:antiques?|collectibles?|collectables?|coins?|stamps?|records?|toys?|comics?|cards?|bottles?) (?:price guide|price list|catalog|catalogue|checklist|values)`,
			`standard catalog of`, `checklist of`, `check list of`, `handlist of`, `hand list of`, `bibliography of`, `a bibliography`, `bibliographie (?:de|des|du|d|generale|critique|selective|analytique|annotee|raisonnee|internationale|nationale)`,
			`(?:annotated|selective|select|critical|descriptive|analytical|comprehensive|preliminary|working) bibliography`,
			`guide to the (?:collections|records|manuscripts|archives|papers|holdings|microfilm)`, `finding aid`, `calendar of (?:the )?(?:state papers|letters|documents|manuscripts|records|charters|patent rolls|close rolls|fine rolls|inquisitions|wills)`,
			`union list of`, `list of (?:books|manuscripts|printed books|publications)`, `index to (?:the )?(?:manuscripts|periodicals|records|papers)`,
			`kovels`, `kovel s`, `scott (?:standard postage|specialized)`, `stanley gibbons`, `yvert et tellier`, `argus (?:des|de la)`),
		Weak:        w(`catalogu?e`, `catalog`, `catalogues`, `catalogs`, `exposition (?:organisee|presentee|tenue|realisee|du|au|a la|de la|musee|galerie|centre|grand palais|\d)`, `exhibition (?:held|organized|organised|at|of the|\d)`),
		Subj:        w(`exhibitions`, `catalogs`, `catalogues`, `catalogues raisonnes`, `catalogue raisonne`, `expositions`, `catalogues d exposition`, `union lists`, `auction catalogs`),
		FicGuard:    true,
		KeepReaders: 30,
		Not:         w(`the secrets of`, `exhibition design`, `museum exhibition`, `whole earth`, `whole future`, `the kids`, `facilities`, `et son exposition`, `l exposition (?:de l|des) art`, `catalogue of (?:errors|ships|the ships|women|curiosities|wonders)`),
	},
	{
		Name: "calendar", Tier: "measure",
		Title: w(`(?:wall|desk|day to day|page a day|daily|engagement|weekly|mini|square|poster|advent|lunar|birthday|tear off|boxed|pocket|academic|school|family|fridge|16 month|17 month|18 month|12 month|365 days?|planner|art|photo) calendars?`,
			`calendars? `+yr, yr+` (?:wall |desk |mini |square |daily |weekly |monthly |engagement |day to day |page a day |deluxe |)calendars?`,
			`calendrier (?:`+yr+`|perpetuel|de l avent|lunaire|mural|des postes|des jardiniers|du jardinier|bio)`, yr+` calendrier`,
			`agendas? (?:`+yr2+`|scolaire|scolaires|perpetuel|de poche|semainier|journalier|annuel|2 ans|de bureau|civil)`, yr2+` agendas?`,
			`semainier`, `almanacs? `+yr, yr+` almanacs?`, `almanach (?:`+yr+`|vermot|du facteur|des postes|hachette|du pelerin|du marin breton|du peuple|des familles|du chasseur|perpetuel)`,
			yr+` almanach`, `world almanac and book of facts`, `world almanac (?:`+yr+`|for kids)`, `farmer s almanac`, `farmers almanac`, `whitaker s almanack`, `information please almanac`,
			`diary `+yr2, yr2+` diary`, `(?:pocket|desk|page a day|week to view|day to page|five year|5 year|one line a day|engagement) diar(?:y|ies)`,
			yr2+` (?:planner|planners|organizer)`, `(?:planner|organizer) `+yr2, yr2+` `+yr2+` (?:planner|diary|agenda|calendar|calendrier|academic)`,
			`horoscope `+yr2, yr2+` horoscope`, `astrological calendar`, `moon calendar`, `tide tables?`, `ephemerides`, `ephemeris (?:`+yr+`|for|of the planets|\d)`, `(?:american|astronomical|world|raphael s|rosicrucian|new american|swiss|astrolabe world|german) ephemeris`, `annuaire des marees`, `calendrier lunaire`, `jardiner avec la lune `+yr2),
		FmtAll:   w(`calendar`, `wall calendar`, `desk calendar`, `calendrier`, `diary`, `agenda`, `planner`, `datebook`, `calendar diary`),
		FicGuard: true,
		Not:      w(`calendar girl`, `calendar girls`, `agenda 2030`, `agenda 21`, `war ii almanac`, `war almanac`, `cookbook`, `recipes`, `cooking`, `advice`, `handbook`, `gardener s`, `a perpetual calendar for the`),
	},
	{
		Name: "music", Tier: "measure",
		Title: w(`sheet music (?:for|book|collection|notebook|staff|songbook)`, `(?:blank|piano|guitar|violin|flute|easy|christmas) sheet music`,
			`partitions? (?:pour|de piano|piano|chant|guitare|flute|violon|orchestre|musicales?|de musique|et tablatures|chant piano|pianistique)`,
			`(?:piano|vocal|full|study|miniature|orchestral|choral|conductor s|chorus|pocket) score`, `easy piano`, `big note`, `piano solos?`, `piano vocal(?: guitar| selections)?`,
			`piano voice guitar`, `pvg`, `piano duets?`, `piano four hands`, `piano method`, `piano course`, `piano library`, `piano adventures`,
			`(?:adult|first|beginning|beginner s|easy|simple|intermediate|advanced|classical|jazz|pop|christmas|hymns for) piano (?:book|songbook|solos|pieces|songs|collection|method|course|favorites|classics|hits|repertoire)`,
			`for (?:solo )?(?:piano|guitar|violin|cello|viola|flute|clarinet|oboe|bassoon|saxophone|alto sax|tenor sax|trumpet|trombone|french horn|tuba|organ|harp|ukulele|recorder|accordion|harmonica|banjo|mandolin|string quartet|string orchestra|satb|ssa|ttbb|sab|mixed chorus|mixed voices|voice and piano|solo voice|concert band|jazz band|keyboard|harpsichord|piano and orchestra|two pianos)(?: solo| duet| and piano| \d)?`,
			`pour (?:piano|guitare|violon|violoncelle|flute|clarinette|hautbois|basson|saxophone|trompette|trombone|orgue|harpe|chant et piano|voix et piano|choeur|orchestre|quatuor a cordes|deux pianos|piano a quatre mains)`,
			`guitar (?:tab|tabs|tablature|chord songbook|chord book|songbook|method|recorded versions|play along|signature licks|chords|scales|grimoire|anthology)`,
			`(?:bass|drum|drums|ukulele|banjo|mandolin|harmonica|violin|flute|clarinet|saxophone|trumpet) (?:method|play along|songbook|tab|tablature|chord book|book \d)`,
			`tablatures?`, `[a-z0-9]+ songbooks?`, `song book`, `chord songbook`, `fake book`, `real book (?:vol|volume|\d|c|b flat|e flat|bass)`, `play ?along (?:book|cd|audio|series|with|collection|volume|vol)`, `(?:instrumental|guitar|piano|bass|drum|drums|violin|flute|clarinet|saxophone|sax|trumpet|trombone|ukulele|vocal|jazz) play ?along`, `vocal selections`, `vocal score`, `sing with the choir`,
			`suzuki (?:violin|piano|cello|guitar|flute|viola|bass|recorder) school`, `essential elements (?:for (?:band|strings|guitar|choir|jazz|bassoon|flute|clarinet|trumpet|trombone|percussion|oboe|horn|tuba|violin|viola|cello|bass|saxophone|alto sax)|`+yr+`|2000|band|strings)`, `accent on achievement`,
			`standard of excellence`, `alfred s (?:basic|premier|essentials|easy|adult|teach yourself|kid s|max)`, `bastien (?:piano|new traditions)`, `john thompson s`,
			`hal leonard (?:guitar|piano|student|bass|drum|ukulele|flute|recorder|violin|vocal|easy|pocket|harmonica|banjo|mandolin)`,
			`methode (?:de|pour) (?:piano|guitare|violon|flute|solfege|batterie|saxophone|clarinette|trompette|accordeon)`, `methode rose`, `solfege`, `formation musicale`, `cahier de musique`, `papier a musique`,
			`manuscript paper`, `staff paper`, `music manuscript`, `blank sheet music`,
			`etudes? op`, `\d+ (?:etudes|studies) (?:for|pour|op)`, `sonatas? (?:(?:for|pour) (?:piano|violin|cello|viola|flute|clarinet|oboe|bassoon|saxophone|trumpet|trombone|horn|organ|harp|guitar|harpsichord|keyboard|recorder|two pianos|piano and violin|violin and piano|cello and piano|flute and piano|solo|violon|violoncelle|flute|clavecin)|no|in|op)`, `sonatinas?`, `sonatines?`, `op \d+`, `opus \d+ (?:no|nr|in|for|pour|en)`, `bwv \d+`, `hob [a-z]+`,
			`symphon(?:y|ie|ies) (?:no|nr|n) \d+`, `concertos? (?:no|in|for|pour|en|grosso)`, `(?:string )?quartets? (?:no|in|op)`, `nocturnes? (?:op|no)`,
			`preludes? and fugues?`, `well tempered clavier`, `urtext`, `complete (?:piano|organ|violin|cello|keyboard) works`, `oeuvres? (?:pour|completes pour) (?:piano|orgue|violon)`,
			`selected (?:piano|organ) works`, `chord (?:dictionary|encyclopedia)`, `scales and (?:arpeggios|chords)`, `scales chords and arpeggios`),
		FmtAll:   w(`sheet music`, `score`, `scores`, `musical score`, `music score`, `printed music`, `partition`, `partitions`, `notated music`, `partitur`, `sheetmusic`, `vocal score`, `miniature score`, `study score`),
		Weak:     w(`piano`, `guitar`, `violin`, `flute`, `songs`, `chansons`, `melodies`, `hymns`, `carols`, `songbook`, `hits`, `favorites`, `solos`, `duets`, `pieces`, `standards`, `easy`),
		Subj:     w(`scores`, `vocal scores with piano`, `vocal scores`, `parts instrumental`, `fake books`, `partitions`, `piano music arranged`),
		Pub:      re(`(?i)hal leonard|alfred (?:music|publishing|pub)|schott|b[aä]renreiter|henle|schirmer|carl fischer|boosey|faber music|music sales|wise publications|cherry lane|mel bay|durand|lemoine|leduc|edition peters|c\.? ?f\.? peters|breitkopf|ricordi|kalmus|universal edition|chester music|warner bros\.? publications|belwin|kjos|willis music|fjh music|hinshaw|billaudot|salabert|heugel|choudens|combre|jobert|rideau rouge|amsco|bosworth|novello|stainer|music minus one|musikverlag|doblinger|zen-?on|frederick harris|integrity music|word music|lillenas|brentwood|shawnee press`),
		FicGuard: true,
		Not:      re(` (?:the piano (?:teacher|lesson|lessons|tuner|shop|player|man)|sexual|intimacy|marriage|the piano works of|the songs of|les \d+ (?:concertos|sonates|symphonies|quatuors)|making|makers|maker s|morphologie|analyse|analysis|history of|histoire|the unknown) `),
	},
	{
		// atlases, road / street / city maps, sheet maps
		Name: "map", Tier: "measure", FanGuard: true,
		Title: w(`road atlas`, `street atlas`, `motoring atlas`, `atlas of the world`, `atlas du monde`, `world atlas`, `atlas (?:routier|mondial|geographique|universel|general|de france|de poche|des routes|scolaire|de la france|de l europe|des villes|national)`,
			`(?:national geographic|times|oxford|collins|philip s|rand mcnally|hammond|michelin|aa|reader s digest|dk|eyewitness|bartholomew|goode s) (?:world |road |street |)atlas`, `(?:universal|concise|student s|school|pocket|desk|comprehensive|family|children s|kids|first) (?:world |road |street )atlas`, `(?:dk |)first atlas`,
			`street maps?`, `city maps?`, `folded maps?`, `(?:tourist|street|city|wall|ordnance survey|landranger|explorer|topographic|hiking|trail|walking|cycling|touring|motoring|regional|zoom|national|local) maps?`,
			`carte (?:routiere|touristique|ign|michelin|geologique|topographique|regionale|departementale|locale|zoom|nationale|de randonnee|top 25|plein air)`,
			`plan (?:de ville|guide|de paris|de lyon|de marseille|de bordeaux|de toulouse|de nice|de lille|de nantes|de strasbourg|monumental)`,
			`streetfinder`, `street finder`, `a z (?:london|street|map|road|atlas|master|premier|visitors|great britain|birmingham|manchester|glasgow|edinburgh)`, `geographers a z`,
			`ordnance survey`, `landranger`, `explorer map`, `michelin (?:map|maps|road|atlas|tourist|regional|local|zoom|national|city plans?)`),
		FmtAll:   w(`map`, `maps`, `atlas`, `folded map`, `sheet map`, `sheet maps`, `carte`, `cartes`, `road map`, `cartographic`, `cartographic material`, `folded sheet map`, `map folded`),
		FicGuard: true,
		Not:      w(`cloud atlas`, `atlas shrugged`, `atlas six`, `atlas of the heart`, `atlas obscura`, `world atlas of (?:wine|coffee|whisky|beer|gin|street art|food)`, `colou?r atlas`, `historical atlas`, `state of the world`, `atlas of (?:world )?history`, `treasure map`, `the map of`, `a map of`, `world atlas of`, `atlas of the bible`, `atlas mondial des`, `atlas du monde [a-z]+`, `atlas de poche (?:de|d)`, `atlas de la france`, `using topographic`, `atlas of (?:[a-z]+ ){0,2}history`, `minecraft`, `travel atlas`, `radiographic`),
	},
	{
		// guidebook series
		Name: "travelguide", Tier: "new", FanGuard: true,
		Title: w(`michelin (?:green guide|guide|red guide)`, `guide michelin`, `guides? verts? michelin`, `guide vert`, `guide bleu`, `guides bleus`, `guide du routard`, `le routard`, `routard`, `petit fute`,
			`lonely planet`, `rough guides?`, `the rough guide to`, `fodor s`, `frommer s`, `let s go `+yr, `rick steves`, `eyewitness travel`, `dk eyewitness top 10`, `insight guides?`, `insight pocket guides?`,
			`berlitz (?:pocket guide|travel guide|guide)`, `baedeker s`, `baedeker (?:guide|guides|handbook|travel|allianz|reisefuhrer)`, `moon handbooks?`, `moon (?:[a-z]+ ){1,3}(?:travel guide|handbook)`,
			`national geographic traveler`, `time out (?:london|paris|new york|guide|guides)`, `cadogan guides?`, `blue guide`, `footprint (?:handbook|guide|travel guide)`,
			`bradt (?:travel )?guide`, `top 10 travel guide`, `guide touristique`,
			`guides? (?:evasion|hachette|gallimard|bleu|vert|marcus|nagel|joanne|neos|voir) `, `hotel guide`, `restaurant guide`, `camping guide`, `guide des (?:hotels|restaurants|campings)`,
			`gault (?:et|and) millau`, `zagat`),
		Main:     re(`(?:travel guide|travel guides|travel guidebook|guide de voyage)\b`),
		FicGuard: true,
		Not:      w(`rough guide to (?:girl stuff|jazz|classical|rock|heavy metal|opera|reggae|blues|soul|hip hop|world music|cult|the internet|film|movies|shakespeare|the universe|climate|evolution|genes|the brain|book clubs|sci fi|unexplained|conspiracy|conspiracies|economics|the beatles|elvis|bob dylan|pink floyd|the rolling stones|james bond|the lord of the rings|westerns|horror|comedy|chick flicks|gangster|poker|chess|psychology|happiness|weather|the future|crime fiction|children s books|food|cookery|country music|punk|soundtracks|true crime|videogames|video games|ipods|ebay|blogging|digital photography)`, `star wars`, `galactic`, `a travel guide to`, `a travers les ages`, `civilisations`, `antiques`, `antiquite`, `moyen age`, `middle ages`, `history`, `histoire`, `historical`, `time travel`, `time traveller s guide`, `time traveler s guide`, `travel guide to the (?:middle ages|past|future)`, `dave barry s`, `lover s baedeker`, `humor`, `humour`),
	},
	{
		Name: "govdoc", Tier: "new", FanGuard: true,
		Title: w(`hearings? before (?:the|a)`, `hearing before`, `report of the (?:committee|commission|secretary|commissioner|commissioners|board|select committee|royal commission|task force|special committee|joint committee|subcommittee|comptroller|superintendent|registrar|inspector|council|bureau|department|minister|governor)`,
			`reports? to (?:the )?congress`, `report to the (?:legislature|minister|governor|secretary|parliament|general assembly|congress)`, `annual reports?`, `biennial reports?`,
			`(?:first|second|third|fourth|fifth|\d+(?:st|nd|rd|th)) (?:annual|biennial) report`, `subcommittee on`,
			`committee on (?:the )?(?:judiciary|armed services|foreign|ways and means|appropriations|energy|commerce|government|banking|agriculture|education|labor|veterans|interior|science|public works|finance|governmental|homeland|oversight|small business|rules|post office|merchant marine|interstate)`,
			`united states congress`, `congressional record`, `senate (?:document|report|hearing|hearings|bill)`, `house (?:document|report) no`,
			`federal register`, `code of federal regulations`, `statutes at large`, `public law \d+`,
			`rapport (?:annuel|au president|au premier ministre|d information|de la commission|du senat|de l assemblee|au parlement|au ministre|public|sur l etat|d activite|general)`,
			`assemblee nationale (?:constituante |legislative )?(?:compte rendu|comptes rendus|debats|proces verbaux|proces verbal|documents|impressions|annexes?|seances?|session|\d+(?:e|eme)? legislature)`, `(?:compte rendu|comptes rendus|proces verbaux|debats|impressions|documents) (?:[a-z0-9]+ ){0,3}assemblee nationale`, `journal officiel`, `bulletin officiel`, `projet de loi`, `proposition de loi`, `documents parlementaires`, `debats parlementaires`,
			`parliamentary papers`, `command paper`, `sessional papers`, `a bill to`, `an act to`,
			`statistical (?:abstract|yearbook|year book|bulletin|summary|report|handbook|digest|review|profile|tables|annual|pocket book|pocketbook)`,
			`annuaire statistique`, `tableaux de l economie`, `census of (?:population|agriculture|manufactures|housing|the|religious|business|governments)`, yr+` census`, `census `+yr,
			`recensement (?:general|de la population|agricole)`, `vital statistics`, `survey of current business`, `economic report of the president`,
			`budget of the united states`, `agricultural statistics`, `minerals yearbook`, `year ?book (?:of the|`+yr+`)`, `yearbook `+yr, yr+` (?:yearbook|year book)`,
			`directory of`, `trade directory`, `telephone directory`, `city directory`, `business directory`, `who s who among`, `who s who `+yr, `who s who (?:in|of) (?:america|american|the world|the east|the west|the midwest|the south|the southwest|british|great britain|france|canada|australia|science|finance|industry|business|engineering|education|medicine|law|government|politics|commerce|the [a-z]+ industry)`, `whos who`,
			`annuaire (?:des|du|de la|de l|general|officiel|national|international|`+yr+`)`, `membership (?:directory|list|roster)`, `register of (?:the|officers|members)`, `official register`,
			`yellow pages`, `gazetteer of`, `buyers? guide `+yr, `social register`, `kelly s directory`, `post office directory`),
		Main:        re(`^ (?:the )?laws etc `),
		Weak:        w(`report`, `reports`, `rapport`, `hearing`, `hearings`, `statistics`, `statistiques`, `census`, `yearbook`, `annual`, `annuaire`, `directory`, `register`, `bulletin`, `survey`, `regulations`, `guidelines`, `program`, `policy`, `evaluation`, `assessment`, `study`, `data`, `act`, `acts`),
		Pub:         re(`(?i)g\.? ?p\.? ?o\b|government printing office|govt\.? print|supt\.? of docs|superintendent of documents|u\.? ?s\.? dept|u\.? ?s\.? department|h\.? ?m\.? ?s\.? ?o|stationery off|documentation fran|journaux officiels|insee|statistics canada|statistique canada|queen'?s printer|king'?s printer|government printer|national technical information|\bntis\b|\boecd\b|\bocde\b|world bank|united nations|nations unies|european commission|communaut[ée]s europ|official publications|eurostat|international monetary fund|food and agriculture organization|world health organization|congressional research`),
		FicGuard:    true,
		KeepReaders: 20,
		Not:         w(`9 11 commission`, `regicide`, `directory of france`, `the mueller report`, `warren commission`, `starr report`, `pentagon papers`, `ebert s`, `reading an annual report`, `how to read`, `who s who in (?:tolkien|middle earth|shakespeare|the bible|dickens|the new testament|the old testament|the bible)`),
	},
	{
		Name: "language", Tier: "new", FanGuard: true,
		Title: w(`phrase ?books?`, `phrasebooks?`, `phrase and (?:dictionary|word book)`, `guides? de conversation`,
			`teach yourself (?:french|spanish|german|italian|portuguese|russian|chinese|mandarin|japanese|korean|arabic|hebrew|greek|latin|dutch|swedish|norwegian|danish|polish|turkish|hindi|english|irish|welsh|urdu|swahili|thai|vietnamese|indonesian|czech|hungarian|finnish|romanian|persian|cantonese)`,
			`(?:french|spanish|german|italian|portuguese|russian|chinese|mandarin|japanese|korean|arabic|hebrew|greek|latin|dutch|swedish|polish|turkish|hindi|english|esl) (?:for beginners|for dummies|in \d+ days|in \d+ minutes|made easy|made simple|grammar|verbs|vocabulary|conversation|phrasebook|phrase book|workbook|course|in a month|step by step|demystified|grammar in use|vocabulary in use|idioms|for travellers|for travelers|for kids|for children|sentence builder|flash ?cards|picture dictionary|visual dictionary|bilingual dictionary|dictionary|english dictionary|french dictionary|in three months|in 3 months|without a teacher|for business|for the traveller|word book|verb tables|exercises|reader for beginners)`,
			`\d+ (?:french|spanish|german|italian|english|russian|latin|portuguese|japanese|chinese|arabic) verbs`, `assimil`, `(?:anglais|anglals|allemand|espagnol|italien|arabe|chinois|russe|japonais|portugais|neerlandais|grec|grec moderne|hebreu|coreen|polonais|turc|suedois|danois|norvegien|francais|hindi|kurde|indonesien|indonesian|serbo croate|esperanto|latin|breton|basque|catalan|occitan|corse|alsacien|tcheque|hongrois|finnois|roumain|bulgare|croate|persan|vietnamien|thai|swahili|wolof|creole|yiddish|armenien|georgien|ukrainien|americain|anglais americain) sans peine`,
			`l (?:anglais|allemand|espagnol|italien|arabe|chinois|russe|japonais|portugais|neerlandais|grec|hebreu|coreen|polonais|turc|suedois|danois|norvegien|francais) (?:sans peine|pour les nuls|en \d+|facile|de base|correct|des affaires|pour debutants|pour tous|au quotidien|tout de suite|en voyage|pratique|commercial|niveau)`,
			`bescherelle`, `dictionnaire (?:francais|anglais|allemand|espagnol|italien|bilingue|des synonymes|des verbes|de poche|hachette|larousse|junior|scolaire|visuel|orthographique|du francais|de la langue francaise|des difficultes|de l anglais|des rimes|analogique|robert)`,
			`(?:french|english|spanish|german|italian|portuguese|russian|chinese|japanese|arabic|latin|greek|dutch|polish|sanskrit|hebrew) (?:english|french|spanish|german|italian|portuguese|russian|chinese|japanese|arabic|latin|greek|dutch|polish) (?:english |french |spanish |german |italian )?(?:dictionary|dictionaries|lexicon)`,
			`le petit robert`, `le petit larousse`, `petit larousse illustre`, `larousse (?:de poche|compact|illustre|maxi poche|poche|junior|college|lycee|des noms|des verbes|bilingue|anglais|espagnol|allemand|italien|chambers)`,
			`le robert (?:et collins|micro|junior|de poche|illustre|college|plus|mobile|methodique|des synonymes|pour tous|brio)`, `robert (?:et|and) collins`, `harrap s (?:shorter|concise|new|french|english|german|spanish|standard|mini|pocket|compact|unabridged)`,
			`oxford picture dictionary`, `word by word picture dictionary`, `oxford hachette`,
			`cambridge (?:advanced learner s|international dictionary|english pronouncing|learner s dictionary)`, `longman (?:dictionary|active study|language activator|exams dictionary)`,
			`macmillan (?:english dictionary|essential dictionary)`,
			`roget s (?:thesaurus|international|ii|21st|college|pocket)`, `(?:grammar|vocabulary|pronunciation|idioms|phrasal verbs|collocations) in use`, `english (?:grammar|vocabulary|idioms|usage|file|result|unlimited|in mind)`,
			`grammaire (?:francaise|anglaise|allemande|espagnole|italienne|progressive|pratique|du francais|de l anglais|de l allemand|de l espagnol|explicative|essentielle|en dialogues|expliquee|du collegien)`,
			`conjugaison`, `conjugation`, `verbes (?:anglais|francais|irreguliers|allemands|espagnols)`, `pimsleur`, `rosetta stone (?:language|languages|level|levels|homeschool|version|totale|personal edition|course|learning|v\d|`+langs+`)`, `michel thomas`, `berlitz (?:phrase|basic|language|self teacher|french|spanish|german|italian|english|pocket dictionary|dictionary|travel)`,
			`living language (?:`+langs+`|complete|conversational|dictionary|course|ultimate|essential|all access|spoken|skill builder|in flight|fast and easy|basic)`, `new headway`, `headway (?:elementary|intermediate|upper|pre|advanced|beginner|academic)`, `face2face`, `english file`, `market leader`, `top notch \d`, `new english file`,
			`le nouveau taxi`, `alter ego \d`, `latitudes \d`, `echo (?:a1|a2|b1|b2)`, `saison \d (?:a1|a2|b1|b2|methode|cahier|livre|guide)`, `defi \d`, `edito (?:a1|a2|b1|b2)`, `cosmopolite \d`, `inspire \d`, `tendances (?:a1|a2|b1|b2)`, `version originale \d`, `nouveau rond point`,
			`methode de francais`, `francais langue etrangere`, `fle (?:a1|a2|b1|b2)`, `(?:a1|a2|b1|b2|c1) (?:a1|a2|b1|b2|c1|c2) (?:methode|cahier|livre)`,
			`mon premier dictionnaire`, `first (?:\d+ )?words in (?:french|spanish|german|italian|english|chinese|japanese|russian|arabic)`,
			// picture / visual dictionaries only with a language word (not Star Wars, LEGO, architecture, anatomy)
			`(?:`+langs+`|bilingual|multilingual|\d+ language|five language) (?:[a-z]+ ){0,3}(?:picture|visual) (?:bilingual )?dictionar(?:y|ies)`,
			`(?:picture|visual) (?:bilingual )?dictionar(?:y|ies) (?:[a-z]+ ){0,3}(?:`+langs+`)`, `(?:visual|picture) bilingual dictionar(?:y|ies)`),
		// brand dictionaries (Oxford, Collins, Webster, Longman, ...) only when the main title is a language
		// dictionary: not "The Oxford Dictionary of Saints", quotations, encyclopedias or "... computer dictionary";
		// "learn / speak / survival <language>" only at the start of the main title
		Main:        re(brandDict + `|` + learnLang),
		Weak:        w(`dictionary`, `dictionnaire`, `lexique`, `glossary`, `vocabulaire`, `vocabulary`, `grammar`, `grammaire`, `verbs`, `verbes`, `idioms`, `phrases`, `course`, `cours`, `methode`, `method`),
		Subj:        w(`conversation and phrase books`, `guides de conversation`, `textbooks for foreign speakers`, `english language textbooks for foreign speakers`, `manuels pour allophones`, `francais langue etrangere`),
		FicGuard:    true,
		KeepReaders: 50,
		Not:         w(`the devil s dictionary`, `dictionary of the khazars`, `dictionary of maqiao`, `dictionary of body language`, `the professor and the madman`, `the meaning of everything`, `dictionnaire amoureux`, `dictionnaire des idees recues`, `dictionnaire philosophique`, `medicine`, `cooking`, `cuisine`, `the dictionary people`, `created the`, `the making of`, `the story of`, `the history of`, `surgeon of crowthorne`, `caught in the web of words`, `ring of words`, `and the oxford english dictionary`, `broken english`, `modern english usage`, `fowler s`, `middle english vocabulary`),
	},
	{
		Name: "bible", Tier: "new", FanGuard: true,
		Title: w(`holy bible`, `sainte bible`, `la bible (?:de jerusalem|segond|du semeur|tob|annotee|d etude|en francais courant|parole de vie|osty|crampon|darby|ostervald|chouraqui|bayard)`,
			`(?:kjv|niv|esv|nkjv|nlt|nasb|nrsv|rsv|csb|hcsb|asv|nab|nabre|nirv|ceb|gnt|tlb|nlv|nrsvue|amp|msg|bsb|lsb) (?:bible|bibles|study bible|reference|thinline|compact|giant print|large print|pew|gift|new testament|journaling|personal size|holy bible|value|premium|single column|reader s|super giant|text edition|life application|deluxe|leathersoft|leathertouch|imitation leather|bonded leather|genuine leather|ultrathin|ultra thin|hand size|pocket|slimline|outreach|everyday|student|teen|kids|children s|women s|men s|wide margin|note taking|apologetics|devotional bible|chronological|daily|illustrated|red letter|center column|minister s|pulpit|cross reference|quickview|vest pocket|seek and find|adventure)`,
			`(?:king james|new international|english standard|new living|new king james|new revised standard|new american standard|christian standard|holman christian standard|american standard|douay rheims|common english|good news|contemporary english|revised english|new jerusalem|legacy standard|berean standard|world english|amplified) (?:version|translation|bible)(?: [a-z]+)? (?:bible|edition|thinline|leather|compact|large print|giant print|reference|black|brown|burgundy)`,
			`bible (?:kjv|niv|esv|nkjv|nlt|nasb|nrsv|rsv|csb|hcsb|asv|nab|nirv|ceb|gnt|tlb|segond|semeur|tob|darby)`, `(?:thinline|leathersoft|leathertouch|bonded leather|genuine leather|imitation leather|ultrathin|giant print|red letter|zippered) (?:bible|edition|black|brown|burgundy|pink|blue|navy|teal|purple|gray|grey|tan)`,
			`reference bible`, `pew bible`, `gift bible`, `journaling bible`, `thinline bible`, `large print bible`, `giant print bible`, `compact bible`, `pocket bible`, `text bible`,
			`new testament (?:and psalms|with psalms|psalms and proverbs|kjv|niv|esv|nkjv|nlt|nasb|rsv|nrsv|csb|pocket|large print)`),
		Main:     re(`^ (?:the |a |my |le |la |mon )?(?:new |sunday |daily |roman |catholic |english |sarum |st joseph |saint joseph |methodist |baptist |lutheran |episcopal |presbyterian |church |children s |weekday |)(?:hymnals?|hymnary|hymns ancient and modern|missal|missals|missel|missels|liturgy of the hours|liturgie des heures|lectionary|lectionnaire)\b`),
		FicGuard: true,
		Not:      w(`commentary`, `commentaire`, `history of`, `making of`, `wisdom in`, `guide to`, `stories`, `story`, `storybook`, `handbook`, `dictionary`, `encyclopedia`, `atlas`, `for dummies`, `poisonwood`, `neon bible`, `satanic bible`, `devotional bible for dads`, `god s secretaries`, `common place book`, `grimoire`, `in east and west`, `for (?:toddlers|little ones|kids|children)`),
	},
	{
		Name: "manual", Tier: "new", FanGuard: true,
		Title: w(`(?:repair|service|shop|workshop|owners workshop) manual`, `repair and tune up guide`, `haynes (?:repair|service|owners|manual|explains|techbook)`,
			`chilton s (?:repair|auto|import|truck|motor|total car care|general motors|ford|chevrolet|toyota|honda|nissan|dodge|jeep|guide)`, `chilton (?:total car care|repair)`, `clymer (?:manual|repair|[a-z]+ (?:service|repair))`,
			`seloc`, `revue technique (?:automobile|moto|diesel|carrosserie)`, `annual book of astm`, `astm standards`, `standard specification for`),
		Weak:     w(`ford`, `chevrolet`, `chevy`, `toyota`, `honda`, `volkswagen`, `vw`, `nissan`, `dodge`, `jeep`, `gmc`, `chrysler`, `mazda`, `subaru`, `bmw`, `mercedes`, `renault`, `peugeot`, `citroen`, `yamaha`, `kawasaki`, `suzuki`, `harley davidson`, `outboards?`, `pick ups?`, `trucks?`, `motorcycles?`, `techbook`),
		Pub:      re(`(?i)haynes|chilton|clymer|seloc|w\.? ?g\.? nichols|techniques pour l'automobile`),
		FicGuard: true,
		Not:      w(`period`, `relationship`, `life`, `heart`, `soul`, `marriage`, `body`, `brain`, `baby`, `dad`, `mum`, `mom`, `millennium falcon`, `death star`, `enterprise`, `star wars`, `star trek`, `tardis`, `thunderbirds`, `apollo`, `the zen of`),
	},
	{
		Name: "law", Tier: "new", FanGuard: true,
		Title: w(`codes? dalloz`, `uniform commercial code`, `united states code`, `federal rules of (?:evidence|civil procedure|criminal procedure|appellate procedure)`,
			`selected statutes`, `statutory supplement`, `cases and materials (?:on|in)`, `cases and problems`, `cases materials and problems`, `cases and text`,
			`emanuel (?:law outlines|crunchtime)`, `gilbert law summaries`, `examples (?:and|&) explanations`, `restatement (?:second|third|of the law)`, `black letter (?:outlines|series)`, `casenote legal briefs`,
			`hornbook (?:series|on)`, `recueil (?:des|de) (?:lois|decisions|arrets)`, `memento (?:pratique|francis lefebvre|fiscal|social|lefebvre|comptable|des societes)`, `dictionnaire permanent`),
		Main:     re(`^ (?:le |nouveau )?code (?:civil|penal|du travail|de commerce|de procedure (?:civile|penale)|general des impots|de la consommation|administratif|de l environnement|de la sante publique|de la securite sociale|de l urbanisme|des assurances|des marches publics|monetaire et financier|rural|electoral|des societes|de la propriete intellectuelle|de la construction|des collectivites territoriales|de justice administrative|de l education|de la famille|des douanes|du sport|minier|forestier|de la defense|des transports|de l energie)\b`),
		Weak:     w(`in a nutshell`),
		Pub:      re(`(?i)\bwest\b|thomson west|west academic|west group|foundation press`),
		FicGuard: true,
		Not:      w(`en argot`, `rules of evidence administered`),
	},
}

// microform-only: every member edition is a microform scan (CIHM / early-print microfiche);
// old (1..1949), fewer than 3 readers, not fiction.
func microformOnly(r *Rec, v *View) bool {
	return r.NEd > 0 && r.NMf == r.NEd && r.Readers < 3 && r.Year > 0 && r.Year < 1950 && !v.Fic && r.Fiction != 1
}

// ---------- classification ----------

// AllNot is a measuring switch only: apply every group's Not list to every group (the verifier's
// literal suggestion). Not part of the proposal; see REPORT.md, verifier follow-up P2.
var AllNot bool

func anyNot(t string) bool {
	for _, g := range Groups {
		if g.Not != nil && g.Not.MatchString(t) {
			return true
		}
	}
	return false
}

var travelGenreRe = re(`(?i)travel|history|geograph|language|nature|outdoors`)

// nonTravelGenres: the work has genres and none of them is a travel, place or language genre.
func nonTravelGenres(gs []string) bool {
	if len(gs) == 0 {
		return false
	}
	for _, g := range gs {
		if travelGenreRe.MatchString(g) {
			return false
		}
	}
	return true
}

var songbookRe = re(`songbooks?|song book|songs`)
var childSubj = w(`juvenile`, `juvenile literature`, `children s songs`, `children s poetry`, `nursery rhymes`, `picture books`,
	`picture books for children`, `children s stories`, `stories in rhyme`, `fiction`)

type View struct {
	T, Main, Rest, S, P string   // Rest: the title after the main-title cut, plus the subtitle
	Fmts, Pubs          []string // folded
	Fic                 bool
	Indie               bool // every publisher is a self-publishing platform
	Trade               bool // at least one publisher is not a self-publishing platform
}

func subjFold(xs []string) string {
	// "Examinations -- Study guides" -> " | examinations | study guides | examinations study guides | "
	var parts []string
	for _, x := range xs {
		if strings.Contains(x, "--") {
			for _, p := range strings.Split(x, "--") {
				parts = append(parts, strings.TrimSpace(fold(p)))
			}
		}
		parts = append(parts, strings.TrimSpace(fold(x)))
	}
	if len(parts) == 0 {
		return " "
	}
	return " | " + strings.Join(parts, " | ") + " | "
}

var corpSuffix = re(`^ (?:inc|incorporated|llc|l l c|ltd|limited|corp|corporation|co|company|plc|sa|s a|sas|sarl|gmbh|ag|pty|pty ltd|pvt|pvt ltd|private limited|lp|llp|editeur|editeurs|publisher|publishers|[a-z]{1,2}) $`)

var cutMain = re(`\s*(:|;|\s/\s|\(|\[|\s[-–—]\s)`)

func view(r *Rec) *View {
	v := &View{T: fold(r.Title + " " + r.Sub), S: subjFold(r.Subjects)}
	main, rest := r.Title, ""
	if loc := cutMain.FindStringIndex(main); loc != nil && loc[0] > 0 {
		main, rest = main[:loc[0]], main[loc[0]:]
	}
	v.Rest = fold(rest + " " + r.Sub)
	v.Main = fold(main)
	var ps []string
	for _, p := range r.Pubs {
		// publishers are joined with "," upstream, so "Lulu Press, Inc." arrives as "Lulu Press" + " Inc."
		if strings.TrimSpace(p) == "" || corpSuffix.MatchString(fold(p)) {
			continue
		}
		ps = append(ps, p)
		if indieRe.MatchString(p) {
			continue
		}
		v.Trade = true
	}
	if Guarded {
		ps = tradePubs(ps)
	}
	v.Pubs = ps
	v.Indie = len(ps) > 0 && !v.Trade
	v.P = " " + strings.Join(ps, " | ") + " "
	for _, f := range r.Fmts {
		f = strings.TrimSpace(fold(f))
		if f != "" {
			v.Fmts = append(v.Fmts, f)
		}
	}
	v.Fic = r.Fiction == 1 || fictionForms[r.Form]
	return v
}

func find(g *regexp.Regexp, s string) string {
	if g == nil {
		return ""
	}
	return strings.TrimSpace(g.FindString(s))
}

// all returns the last match when every item matches g (and there is at least one item)
func all(g *regexp.Regexp, items []string, padded bool) string {
	if g == nil || len(items) == 0 {
		return ""
	}
	m := ""
	for _, it := range items {
		s := it
		if padded {
			s = " " + it + " "
		}
		x := g.FindString(s)
		if x == "" {
			return ""
		}
		m = strings.TrimSpace(x)
	}
	return m
}

// Classify returns (group, reason) or ("", ""). Report-only groups are returned too; callers decide.
func Classify(r *Rec) (string, string) {
	return classifyView(r, view(r), false)
}

// ClassifyApproved is Classify with the groups of the tier "approved" only (records known only from
// the French national library: the other groups were never tested on them, and made mistakes there).
func ClassifyApproved(r *Rec) (string, string) {
	return classifyView(r, view(r), true)
}

// groupReason says why the group g drops the work, or "". guarded: without the condition plainRe (course.go).
func groupReason(g *Group, r *Rec, v *View, guarded bool) string {
	if g.Not != nil && g.Not.MatchString(v.T) {
		return ""
	}
	if g.FanGuard && fanNot.MatchString(v.T) {
		return ""
	}
	if AllNot && anyNot(v.T) {
		return ""
	}
	reason, strong := "", true
	if m := findTitle(g, r, v); m != "" {
		reason = "title:" + m
	} else if m := find(g.Main, v.Main); m != "" {
		reason = "main:" + m
	} else if m := find(g.SubStart, v.Rest); m != "" {
		reason = "sub:" + m
	} else if m := all(g.FmtAll, v.Fmts, true); m != "" && r.NFmt*4 >= r.NEd*3 {
		reason = "fmt:" + m
	} else if m := all(g.PubAll, v.Pubs, false); m != "" {
		reason = "pub:" + m
	} else if m := find(g.Weak, v.T); m != "" {
		strong = false
		if s := find(g.Subj, v.S); s != "" {
			reason = "weak+subj:" + m + "/" + s
		} else if p := all(g.Pub, v.Pubs, false); p != "" {
			reason = "weak+pub:" + m + "/" + p
		}
	}
	if reason == "" && guarded {
		reason = guardedMore(g, r, v)
	}
	if reason == "" {
		return ""
	}
	if v.Fic && (g.FicGuard || !strong) {
		return ""
	}
	if g.KeepReaders > 0 && r.Readers >= g.KeepReaders && v.Trade {
		return ""
	}
	if !cookCraftGroups[g.Name] && cookCraft(r, v) {
		return ""
	}
	// Rough Guides also cover music, film, computing, self-help: a Rough Guide counts only when
	// the genre scorer found no genre or a travel/place/language genre
	if g.Name == "travelguide" && strings.Contains(reason, "rough guide") && nonTravelGenres(r.Genres) {
		return ""
	}
	// children's songbooks (Cat in the Hat Song Book, The Gruffalo Song) are picture books
	if g.Name == "music" && songbookRe.MatchString(reason) && childSubj.MatchString(v.S) {
		return ""
	}
	if !refineOK(g, reason, r, v, guarded) {
		return ""
	}
	return reason
}

func classifyView(r *Rec, v *View, approvedOnly bool) (string, string) {
	if novelRe.MatchString(v.T) {
		return "", ""
	}
	// a report-only (measured) group never stops the scan: it is returned only when no proposed rule drops the work
	rep, repReason := "", ""
	for _, g := range Groups {
		if !Enabled(g.Name) || approvedOnly && g.Tier != "approved" {
			continue
		}
		if Guarded && g.Tier != "approved" && (r.NoGroup || r.NoCourse && g.Name == "language") {
			continue // listed by hand (exempt)
		}
		reason := groupReason(g, r, v, Guarded)
		if reason == "" {
			continue
		}
		if g.Report {
			if rep == "" {
				rep, repReason = g.Name, reason
			}
			continue
		}
		return g.Name, reason
	}
	if !approvedOnly && !(Guarded && r.NoGroup) && Enabled("microform") && microformOnly(r, v) && !cookCraft(r, v) && microOK(r, v) {
		return "microform", "fmt:microform only"
	}
	return rep, repReason
}
