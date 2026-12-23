package study

import (
	"regexp"
	"strings"
)

// ---------- the works a study book can be about ----------

// work is a novel, play, poem or named collection of the file.
type work struct {
	pos   int
	ids   []uint32
	last  []string        // surnames
	any   map[string]bool // every word of the authors' names
	title string
	words int
	weak  bool // its own genre is criticism or schooling: it counts only when its author is named beside it
	proof bool // a novel, play or poem beyond doubt: no work of philosophy, religion or history
}

// Index finds works by title.
type Index struct {
	by  map[string][]*work
	max map[string]int  // first word of a title -> words of the longest title that starts so
	who map[string]bool // names of authors: "Charles Dickens" is no work, whatever is titled so
	pen map[uint32]bool // authors of literary works that are read
}

var literary = map[string]bool{"novel": true, "poetry": true, "drama": true, "short-stories": true}
var literaryGenre = regexp.MustCompile(`^(?:Plays|Shakespeare|Poetry|Epic Poetry|Classics)$`)

// collected: a title that names a body of work or a kind of writing, not one work.
var collected = re(`works?`, `poems`, `poesies`, `plays`, `stories`, `novels`, `essays`, `letters`, `tragedies`, `comedies`, `histories`, `collected`, `complete`,
	`selected`, `selections`, `sonnets`, `odes`, `fables`, `contes`, `fairy tales`, `tales of`, `short novels`, `oeuvres?`, `theatre`, `romans`, `nouvelles`, `poetry`, `fiction`, `drama`, `poetical`, `trilogy`, `tetralogy`, `anthology`, `reader`, `omnibus`, `biography`, `autobiography`)

// several: the record of a series or of more than one work ("Harry Potter (series) 1-7", "Novels (Agnes Grey / Jane Eyre / ...)").
var several = regexp.MustCompile(`(?i)\bseries\b|\d\s*[-–]\s*\d|\bbox|\bset\b|trilogy|collection|screenplay|/.*/`)

var weakGenre = regexp.MustCompile(`^(?:Literary Criticism|Education|Books & Writing|Language & Words|Children's Nonfiction)$`)
var otherGenre = regexp.MustCompile(`^(?:Philosophy|Politics|Religion|Christianity|Judaism|Islam|Buddhism.*|Spirituality|Ethics|Economics|Sociology|Psychology|Music|Film & TV|Ancient History|.*History|.*Biography|Essays|Science|Mathematics)$`)

// NewIndex holds the literary works among rs, which come in score order.
func NewIndex(rs []*Rec) *Index {
	x := &Index{by: map[string][]*work{}, max: map[string]int{}, who: map[string]bool{}, pen: map[uint32]bool{}}
	for _, r := range rs {
		if r == nil {
			continue
		}
		for i, a := range r.Authors {
			if n := nameWords(a); len(n) > 0 && i < 3 {
				x.who[strings.Join(n, " ")] = true
				if r.Pos <= 50000 {
					x.who[n[len(n)-1]] = true
				}
			}
		}
	}
	for _, r := range rs {
		if r == nil || len(r.Authors) == 0 || !(r.Fiction == 1 || literary[r.Form] || anyMatch(literaryGenre, r.Genres)) || r.Form == "graphic" || several.MatchString(r.Title) {
			continue
		}
		w := &work{pos: r.Pos, ids: r.IDs, title: r.Title, any: map[string]bool{}, words: len(key(words(r.Title)))}
		w.weak = len(r.Genres) > 0 && weakGenre.MatchString(r.Genres[0])
		w.proof = len(r.Genres) == 0 || !otherGenre.MatchString(r.Genres[0])
		if !w.weak && w.proof && r.Pos <= 100000 && r.Fiction == 1 && len(r.IDs) > 0 {
			x.pen[r.IDs[0]] = true
		}
		for i, a := range r.Authors {
			if n := nameWords(a); len(n) > 0 && i < 3 {
				w.last = append(w.last, n[len(n)-1])
				w.proof = w.proof && !thinker[n[len(n)-1]]
				for _, y := range n {
					w.any[y] = true
				}
			}
		}
		seen := map[string]bool{}
		for i, t := range append([]string{r.Title, r.OwnTitle}, r.Names...) {
			m, _ := cut(t)
			for _, v := range []string{t, m} {
				k := key(words(v))
				s := strings.Join(k, " ")
				if len(s) < 4 && !digits.MatchString(s) || kinds[s] || seen[s] || article[s] || collected.MatchString(" "+s+" ") || x.who[s] && !(r.Pos <= 20000 && len(k) == 1 && !x.famous(s)) || w.isName(k) {
					continue
				}
				seen[s] = true
				if l := x.by[s]; len(l) < 12 || i == 0 && len(l) < 40 {
					x.by[s] = append(l, w)
				}
				x.max[k[0]] = max(x.max[k[0]], min(len(k), 14))
			}
		}
	}
	return x
}

// kinds: "Shakespeare's Romances", "The tales of Henry James".
var kinds = map[string]bool{"romances": true, "tales": true, "problem plays": true, "short stories": true, "short fiction": true, "roman plays": true, "sketches": true, "verse": true, "satires": true, "epigrams": true, "elegies": true, "dialogues": true}

// thinker: philosophers and scientists; their books are no novels, whatever genre they carry here.
var thinker = map[string]bool{"plato": true, "aristotle": true, "cicero": true, "nietzsche": true, "machiavelli": true, "darwin": true, "freud": true, "marx": true, "kant": true, "hume": true, "locke": true, "hobbes": true, "hegel": true, "kierkegaard": true,
	"heidegger": true, "wittgenstein": true, "descartes": true, "spinoza": true, "pascal": true, "augustine": true, "aquinas": true, "euclid": true, "newton": true, "herodotus": true, "thucydides": true, "eisenstein": true}

var digits = regexp.MustCompile(`^\d{3,4}$`)

// famous: surnames that are the title of a book on the person more often than of a novel.
func (x *Index) famous(s string) bool { return surnameTitle[s] }

var surnameTitle = map[string]bool{"shakespeare": true, "milton": true, "homer": true, "virgil": true, "dante": true, "chaucer": true, "keats": true, "byron": true, "dickens": true, "goethe": true,
	"racine": true, "moliere": true, "corneille": true, "hugo": true, "balzac": true, "proust": true, "zola": true, "camus": true, "sartre": true, "stendhal": true, "flaubert": true, "baudelaire": true, "rimbaud": true, "colette": true}

// isName: the title is only its author's name ("Homer").
func (w *work) isName(k []string) bool {
	for _, y := range k {
		if !w.any[y] {
			return false
		}
	}
	return true
}

var notName = map[string]bool{"jr": true, "sr": true, "ii": true, "iii": true, "iv": true, "sir": true, "saint": true, "st": true, "reader": true, "digest": true}

func nameWords(a string) []string {
	if i := strings.IndexAny(a, "(["); i > 0 {
		a = a[:i]
	}
	var out []string
	for _, w := range words(a) {
		if !notName[w] {
			out = append(out, w)
		}
	}
	return out
}

// classical names in the form English and French titles use
var alias = map[string]string{"virgil": "vergilius", "vergil": "vergilius", "virgile": "vergilius", "ovid": "ovidius", "ovide": "ovidius", "homere": "homer", "sophocle": "sophocles",
	"euripide": "euripides", "eschyle": "aeschylus", "aristophane": "aristophanes", "plaute": "plautus", "terence": "terentius", "lucretius": "lucretius", "horace": "horatius",
	"dostoevsky": "dostoyevsky", "dostoevski": "dostoyevsky", "tolstoi": "tolstoy", "tchekhov": "chekhov", "gogol": "gogol"}

func sameName(a, b string) bool {
	if a == b || alias[a] == b && b != "" || alias[b] == a && a != "" {
		return true
	}
	return len(a) >= 7 && len(b) >= 7 && a[0] == b[0] && near(a, b)
}

// near: at most one letter differs (one changed, added or missing).
func near(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return i == len(a) || a[i+1:] == b[i+1:]
	}
	return a[i:] == b[i+1:]
}

// named: n names the author of w: a surname, or the one name a classical or medieval author goes by.
func (w *work) named(n string) bool {
	for _, l := range w.last {
		if sameName(n, l) {
			return true
		}
	}
	if len(n) < 4 {
		return false
	}
	for a := range w.any {
		if len(a) >= 5 && (n == a && oneName[a] || alias[n] == a) {
			return true
		}
	}
	return false
}

var oneName = map[string]bool{"dante": true, "homer": true, "virgil": true, "ovid": true, "petrarch": true, "boccaccio": true, "chretien": true, "marie": true, "vergilius": true, "ovidius": true, "michelangelo": true}

// by: one of the authors, given as ids and surnames, wrote w.
func (w *work) by(ids []uint32, last []string) bool {
	for _, a := range ids {
		for _, b := range w.ids {
			if a == b {
				return true
			}
		}
	}
	for _, l := range last {
		if w.named(l) {
			return true
		}
	}
	return false
}

// ---------- signs ----------

func anyMatch(g *regexp.Regexp, xs []string) bool {
	for _, x := range xs {
		if g.MatchString(x) {
			return true
		}
	}
	return false
}

func anyPad(g *regexp.Regexp, xs []string) string {
	for _, x := range xs {
		if m := g.FindString(pad(x)); m != "" {
			return strings.TrimSpace(m)
		}
	}
	return ""
}

// oneWorkSeries: series in which every volume is about one work.
var oneWorkSeries = re(`bloom s guides`, `bloom s notes`, `blooms (?:guides|notes)`, `(?:bloom s )?modern critical interpretations`, `(?:twayne s )?masterwork studies`, `foliotheque`,
	`twentieth century interpretations`, `(?:20th|twentieth) century interpretations`, `new essays on (?:the )?american (?:novel|novels)`, `landmarks of world literature`, `profil d une oeuvre`, `connaissance d une oeuvre`,
	`approaches to teaching (?:world literature|masterpieces of world literature)`, `understanding great literature`, `penguin critical studies`, `critical studies of key texts`,
	`cliffs ?notes`, `sparknotes`, `spark notes`, `york notes`, `monarch notes`, `barron s book notes`, `maxnotes`, `brodie s notes`, `coles notes`, `macmillan master guides`, `penguin (?:master ?studies|passnotes)`,
	`oxford guides to chaucer`, `student companion to classic (?:novels|writers)`, `continuum contemporaries`, `continuum reader s guides`, `icon reader s guides`, `icon critical guides`, `readers guides to essential criticism`, `reader s guides to essential criticism`,
	`text and performance`, `shakespeare in performance`, `bloom s shakespeare through the ages`, `shakespeare through the ages`, `unwin critical library`, `la bibliotheque gallimard`, `balises`, `oeuvre au clair`, `l oeuvre au clair`, `lectoguide`, `reperes hachette`, `parcours de lecture`, `etudes litteraires`, `lire aujourd hui`)

// manyWorkSeries: study series that also hold volumes on an author; the title must name one work.
var manyWorkSeries = re(`casebooks?(?: series)?`, `case ?book series`, `new casebooks`, `critical essays on (?:american|british|world) literature`, `(?:greenhaven press )?literary companion(?: series| to [a-z ]+)?`, `literature in context`,
	`(?:the greenwood press )?literature in context(?: series)?`, `social issues in literature`, `critical insights`, `cambridge companions to literature`, `profil litterature`, `profil bac`, `profil`, `resonances`, `unichamp`, `textes et critiques`, `reperes`, `major literary characters`, `critical studies`, `studies in english literature`, `routledge guides to literature`, `bloom s reviews`, `bloom s major [a-z ]+`)

// textSeries: volumes that hold the work itself with material on it: editions of the work.
var textSeries = re(`(?:heath s )?english classics`, `norton critical editions?`, `case studies in contemporary criticism`, `viking critical library`, `new riverside editions`, `riverside editions`, `bedford cultural editions?`, `bedford series in history and culture`, `broadview (?:editions|literary texts)`, `longman cultural editions?`, `crofts classics`, `arden shakespeare`,
	`(?:new )?folger(?: library)? shakespeare`, `penguin classics`, `oxford world s classics`, `classiques (?:larousse|garnier|hatier|bordas|hachette|de poche)`, `nouveaux classiques larousse`, `petits classiques(?: larousse)?`, `folio ?plus(?: classiques)?`, `bibliolycee`, `bibliocollege`, `etonnants classiques`, `carres classiques`, `classiques et cie`, `loeb classical library`, `folio classique`)

// criticism in the subject headings
var critSubject = regexp.MustCompile(`(?:criticism and interpretation|history and criticism|criticism interpretation|critique et interpretation|histoire et critique|study guides|outlines syllabi|examinations questions|criticism textual|in literature|characters)`)

// adapted: the book is another version of the work, or a book of fiction made from it.
var adapted = re(`retold`, `retelling`, `retell(?:s|ings?)?`, `adapted`, `adaptation`, `adapte(?:e|es|s)?`, `based on`, `d apres`, `inspired by`, `dramati[sz]ed`, `dramati[sz]ation`, `stage (?:version|play)`, `a play`, `screenplay`, `scenario`, `libretto`, `opera`, `ballet`, `musical`, `film`, `movie`, `motion picture`, `the graphic novel`, `graphic novel`, `graphic`,
	`manga`, `comics?`, `bande dessinee`, `illustrated classics?`, `cookbook`, `recipes`, `colou?ring`, `abridged`, `simplified`, `translated`, `translation`, `a new verse translation`, `traduit(?:e|es|s)?`, `traduction`, `rendered into`, `version`, `a novel`, `a novella`, `roman`, `parody`, `a mystery`, `mystery`, `sequel`, `zombies`, `activity (?:guide|book)`, `remixed`, `reimagined`, `rewritten`, `exhibition`, `museum`, `concordance`, `dictionary`, `dictionnaire`, `encyclopedia`, `audiobook`, `radio`, `complete text`, `unabridged`, `annotated`, `texte integral`, `for (?:kids|children|babies)`, `little golden book`, `board book`, `pop up`, `diary`, `journal`, `calendar`)
var adaptedCredit = re(`retold`, `adapted`, `adaptation`, `adapte(?:e|es)?`, `translated`, `translation`, `traduit(?:e|es)?`, `traduction`, `rendered`, `libretto`, `screenplay`, `d apres`, `dramati[sz]ed`)
var adaptedSubject = regexp.MustCompile(`(?:^| )(?:adaptations|parodies imitations|translations into|specimens|juvenile fiction|comic books|graphic novels|operas|librettos|cooking|cookery|toy and movable)(?: |$)`)
var storyGenre = regexp.MustCompile(`^(?:Graphic Novels|Manga|Picture Books|Cookbooks|Crafts.*|Humou?r.*|Short Story Collections|Food Writing|Film & TV|Music|Theatre & Performance)$|Fiction$|Comics`)

// study words in a title
var studyWord = re(`critical`, `criticism`, `critiques?`, `essays?`, `casebook`, `case study`, `study`, `studies`, `guide`, `companion`, `interpretations?`, `reinterpretation`, `analysis`, `commentary`, `commentaires?`, `notes`, `readings`, `reading`, `sources?`, `contexts?`, `approaches`, `perspectives`,
	`lectures?`, `etudes?`, `analyses?`, `dossier`, `explication`, `structure`, `themes?`, `symbolism`, `the critics`, `reception`, `an introduction`, `a handbook`, `reference guide`, `sourcebook`, `teaching`, `understanding`, `genese`, `profil`, `parcours`, `resume`, `personnages`)

// lead: what stands before the author's name or the title in the title of a study book.
var leadPlain = regexp.MustCompile(`^(?:(?:twentieth century |20th century |modern |new |recent |selected )?(?:critical )?(?:essays|interpretations|readings|studies|views|perspectives|approaches|notes|lectures) (?:on|of|to|in)|(?:a |an |the )?(?:student s |students |reader s |readers |critical |literary |cambridge |oxford |teacher s |york |brodie s |bloom s )*(?:guide|companion|commentary|casebook|introduction|notes|handbook) (?:to|on)|(?:a )?(?:critical )?(?:study|analysis|commentary|interpretation|critique) (?:of|on)|approaches to teaching|understanding|modern critical interpretations|twentieth century interpretations of|critical insights|cliffs ?notes(?: on)?|sparknotes|monarch notes(?: on)?|penguin critical studies|etudes? (?:sur|de)|lectures? de|analyse de|commentaire de|lire|pour lire|explication de|comprendre|profil d une oeuvre|premieres lecons sur|lecons sur|genese de|autour de)(?: the| a| an| le| la| les| l)?$`)
var leadWide = regexp.MustCompile(`^(?:.{0,60} (?:on|of|to|in|sur|de|d|dans)|reading|rereading|re reading|interpreting|exploring|inside|teaching|relire|a preface to|the world of|the structure of|the genesis of)(?: the| a| an| le| la| les| l)?$`)

// more than one work: "Shakespeare's Hamlet and Macbeth", "and other plays"
var manyTail = regexp.MustCompile(`^(?:and|et|plus|or) |\b(?:novels|plays|poems|stories|trilogy|works|other|oeuvres|romans|reader)\b`)

// manyLead: "The soul in the poems of Tennyson", "The first six books of Virgil's Aeneid".
var manyLead = regexp.MustCompile(`\b(?:and|novels|plays|poems|stories|works|books|the making of|the art of|the world of|landscapes)\b`)

// tailWide (study_b): words that may follow the title when no study word does: "Nineteen eighty-four: past, present", "Dr
// Jekyll and Mr Hyde after one hundred years"; not "Henry James's American girl".
var tailWide = regexp.MustCompile(`^(?:in|as|after|from|since|for|its|a|an|the|one|\d+|et|ou|dans|de|du|un|une|le|la|les) ?`)

// personTitle: titles that are also the name of a legend or a character known from many books.
var personTitle = map[string]bool{"sherlock holmes": true, "arsene lupin": true, "miss marple": true, "hercule poirot": true, "don juan": true, "king arthur": true, "robin hood": true, "elizabeth i": true, "famous five": true, "james bond": true, "tarzan": true, "merlin": true, "jesus": true, "job": true, "moses": true}

// hit is one place where a title names a work.
type hit struct {
	w      *work
	author bool   // the author's name stands with it
	lead   string // words before the author and the title
	tail   string // words after them, in the main title
	form   string // possessive, of-author, comma, bare
	n      int    // words of the title found
	key    string // the title found
}

// hits looks for works more popular than r and by somebody else in the main title.
func (x *Index) hits(r *Rec, main string) []hit {
	f := words(main)
	var out []hit
	var last []string // surnames of r's authors
	for _, a := range r.Authors {
		if n := nameWords(a); len(n) > 0 {
			last = append(last, n[len(n)-1])
		}
	}
	for a := range f {
		for n := min(x.max[f[a]], len(f)-a); n >= 1; n-- {
			ws := x.by[strings.Join(f[a:a+n], " ")]
			if len(ws) == 0 {
				continue
			}
			if ws[0].by(r.IDs, last) {
				break // r's author wrote the book known by this title: r is an edition of it, or a book of its own
			}
			for _, w := range ws {
				if w.pos >= r.Pos || w.by(r.IDs, last) {
					continue
				}
				h := hit{w: w, form: "bare", n: n, key: strings.Join(f[a:a+n], " ")}
				b := a
				if b > 0 && article[f[b-1]] {
					b--
				}
				h.tail = strings.Join(f[a+n:], " ")
				h.lead = strings.Join(f[:b], " ")
				switch {
				case b >= 2 && f[b-1] == "s" && (w.named(f[b-2]) || len(f[b-2]) >= 5 && w.any[f[b-2]]): // "Cervantes's Don Quixote"
					h.author, h.form, h.lead = true, "possessive", strings.Join(w.unname(f[:b-1]), " ")
				case b >= 1 && w.named(f[b-1]): // "Toni Morrison, Beloved"
					h.author, h.form, h.lead = true, "comma", strings.Join(w.unname(f[:b]), " ")
				default:
					e := a + n
					q := e
					if q < len(f) && (f[q] == "d" || f[q] == "de" || f[q] == "by" || f[q] == "of" || f[q] == "du" || f[q] == "in") {
						q++
					}
					for i := q; i < len(f) && i < q+4; i++ {
						if w.named(f[i]) {
							h.author, h.tail = true, strings.Join(f[i+1:], " ")
							h.form = "comma"
							if q > e {
								h.form = "of-author"
							}
							break
						}
						if !w.any[f[i]] && len(f[i]) > 1 {
							break
						}
					}
				}
				out = append(out, h)
			}
			break // not the shorter titles inside this one
		}
	}
	// the longest title wins, then one with its author's name
	best := 0
	for _, h := range out {
		best = max(best, h.n)
	}
	keep := out[:0]
	for _, h := range out {
		if h.n == best || h.author {
			keep = append(keep, h)
		}
	}
	return keep
}

// unname takes the author's name off the end: "essays on george orwell" -> "essays on".
func (w *work) unname(f []string) []string {
	for len(f) > 0 {
		l := f[len(f)-1]
		if w.any[l] || w.named(l) || len(l) == 1 && l != "a" && l != "l" && l != "d" || alias[l] != "" {
			f = f[:len(f)-1]
			continue
		}
		break
	}
	return f
}

// maker: people and presses whose books on one work are study books.
var maker = re(`harold bloom`, `chelsea house`, `greenhaven(?: press)?`, `cliffs notes`, `coles`, `monarch press`, `spark publishing`, `sparknotes`, `infobase(?: publishing)?`, `twayne(?: publishers)?`, `g k hall`, `modern language association(?: of america)?`, `salem press`, `lerner publishing`, `lucent books`)

// Signs of criticism that do not depend on how the title is built.
type signs struct {
	genre   bool   // tagged Literary Criticism
	heading bool   // a subject heading of criticism
	about   bool   // a subject heading names the author of the work
	titled  bool   // a subject heading names the work
	word    string // a study word in the title or subtitle
	series  string // a study series that also has volumes on an author
	maker   string // a person or press that makes such books
}

func (s signs) n() int {
	n := 0
	for _, b := range []bool{s.genre, s.heading, s.about || s.titled, s.word != "", s.series != "", s.maker != ""} {
		if b {
			n++
		}
	}
	return n
}

// firm: a sign that no edition of the work itself has.
func (s signs) firm() bool {
	return s.heading || s.series != "" || s.maker != "" || s.word != "" && firmWord.MatchString(" "+s.word+" ")
}

var firmWord = re(`casebook`)

func (s signs) String() string {
	var out []string
	for _, x := range []struct {
		on bool
		n  string
	}{{s.genre, "genre"}, {s.heading, "heading"}, {s.about, "author as subject"}, {s.titled, "work as subject"}, {s.word != "", "word " + s.word}, {s.series != "", "series " + s.series}, {s.maker != "", s.maker}} {
		if x.on {
			out = append(out, x.n)
		}
	}
	return strings.Join(out, ", ")
}

func (r *Rec) signs(w *work, title string) signs {
	s := signs{word: strings.TrimSpace(firmWord.FindString(title)), series: anyPad(manyWorkSeries, r.Series), maker: anyPad(maker, append(append([]string{}, r.Authors...), r.Pubs...))}
	if s.word == "" {
		s.word = strings.TrimSpace(studyWord.FindString(title))
	}
	if s.series == "" {
		s.series = strings.TrimSpace(manyTitle.FindString(title))
	}
	for _, g := range r.Genres {
		s.genre = s.genre || g == "Literary Criticism"
	}
	tk := strings.Join(key(words(w.title)), " ")
	if w.words == 1 && len(tk) < 7 || plainWord.MatchString(tk) {
		tk = ""
	}
	for _, h := range r.Subjects {
		f := pad(h)
		s.heading = s.heading || critSubject.MatchString(f)
		s.titled = s.titled || tk != "" && strings.Contains(f, " "+tk+" ")
		if s.about {
			continue
		}
		n, last := 0, false
		for _, x := range strings.Fields(f) {
			if w.any[x] {
				n++
			}
			last = last || w.named(x)
		}
		s.about = last && (n >= 2 || len(w.any) == 1)
	}
	return s
}

// plainWord: titles that are also a common heading.
var plainWord = regexp.MustCompile(`^(?:literature|criticism|comedy|tragedy|mythology|children|friendship|marriage|childhood|england|america|americans?|history|science|religion|education|christmas|vampires|monsters|detectives|solitude|survival|slavery|dystopias|robinsonades)$`)

// manyTitle: such a series in the title itself. "Profil" and "casebook" alone are words like others.
var manyTitle = re(`new casebooks`, `critical insights`, `literature in context`, `social issues in literature`, `profil litterature`, `profil bac`, `bloom s reviews`, `bloom s major (?:poets|novelists|dramatists|short story writers)`)

// lifeGenre: books on a life or on letters; only a series can make one of them a study book of one work.
var lifeGenre = regexp.MustCompile(`Biography$|^(?:Letters & Diaries|Memoir)$`)

// openGenre: genres that do not say the book is something to read for itself.
var openGenre = regexp.MustCompile(`^(?:Literary Criticism|Education|Children's Nonfiction|Books & Writing|Shakespeare|Language & Words)$`)

// Reason says why r is a study book of one work, or "". wide is the switch study_b, else study_a.
//
// Both want a novel, play or poem by somebody else, more popular than r, named in r's main title, and
// nothing that says r is a version of it (a translation, a retelling, a stage or film version) or
// fiction made from it.
//
//	study_a  a series that only has books on one work; or the author's name and the work's title ("Cormac
//	         McCarthy's The road", "L'étranger d'Albert Camus"), alone or behind a phrase such as "Critical
//	         essays on", with two signs of criticism, one of them firm. Guides to a work of another kind
//	         (Plato's Republic, a memoir) stay.
//	study_b  also with words of its own around the title, or the title without the author's name, and with
//	         fewer signs; guides of such a series to any famous book, and volumes of it whose work is not found.
//
// Without such a series, a book by an author who writes novels or poems that are read stays in both
// versions (Nabokov on Don Quixote, C. S. Lewis on Paradise Lost).
func (x *Index) Reason(r *Rec, wide bool) string {
	if r.Form == "graphic" || len(r.Authors) == 0 && !wide {
		return ""
	}
	main, rest := cut(r.Title)
	if rest == "" {
		rest = r.Sub
	}
	if n := nameWords(main); len(n) > 1 && len(n) < 5 && x.who[strings.Join(n, " ")] && rest != "" { // "Henry Fielding: Tom Jones"
		m, _ := cut(rest)
		main += ", " + m
	}
	title := pad(r.Title + " " + r.Sub)
	inTitle := strings.TrimSpace(oneWorkSeries.FindString(title))
	series := inTitle
	if series == "" { // the record's own title may say more than the shown one
		series = strings.TrimSpace(oneWorkSeries.FindString(pad(r.OwnTitle + " " + r.OwnSub)))
	}
	if series == "" {
		series = anyPad(oneWorkSeries, r.Series)
	}
	if inTitle == "" && anyPad(textSeries, r.Series) != "" {
		return ""
	}
	writer := len(r.IDs) > 0 && x.pen[r.IDs[0]] && anyPad(maker, r.Authors) == ""
	version := adapted.MatchString(title) || anyPad(adaptedCredit, r.Credits) != ""
	for _, s := range r.Subjects {
		version = version || adaptedSubject.MatchString(pad(s))
	}
	life, plainRead, stories := false, r.Fiction != 1, false
	for _, g := range r.Genres {
		version = version || storyGenre.MatchString(g) && r.Fiction != 1 && r.GenreOwn
		stories = stories || storyGenre.MatchString(g)
		life = life || lifeGenre.MatchString(g)
		plainRead = plainRead && openGenre.MatchString(g)
	}
	artBook := len(r.Genres) > 0 && artGenre.MatchString(r.Genres[0])
	for _, h := range x.hits(r, main) {
		s := r.signs(h.w, title)
		if manyTail.MatchString(h.tail) || manyLead.MatchString(h.lead) || h.w.weak && !h.author && series == "" {
			continue
		}
		plain := h.lead == "" || leadPlain.MatchString(h.lead)
		whole := h.tail == "" || h.tail == "s"
		study := whole || studyWord.MatchString(" "+h.tail+" ")
		about := h.w.title
		if series != "" && plain && (wide || h.w.proof) && !(stories && inTitle == "" && (s.maker == "" || r.GenreOwn && r.Fiction == 1) && !s.genre && !s.heading && !s.about) && (study || h.author) && !(version && inTitle == "" && s.maker == "") &&
			(h.author || inTitle != "" || s.genre || s.heading || s.about || s.maker != "" || r.Fiction != 1) {
			return "series " + series + ": " + about
		}
		if version || life || artBook || !h.w.proof {
			continue
		}
		fic := r.Fiction == 1
		if h.author {
			if !writer && plain && study && s.n() >= 2 && s.firm() && (!fic || s.series != "" || s.maker != "" || s.heading && s.about) {
				return h.form + " (" + s.String() + "): " + about
			}
			if wide && !writer && (plain || leadWide.MatchString(h.lead)) && (study || tailWide.MatchString(h.tail)) && (!fic || s.n() >= 2 && s.firm()) &&
				(s.firm() && plainRead || s.genre || s.word != "" && (h.n > 1 || h.form != "comma") || s.about && plainRead || s.firm() && s.about) {
				return "wide " + h.form + " (" + s.String() + "): " + about
			}
			continue
		}
		if !writer && plain && whole && s.about && s.n() >= 3 && !fic && (h.lead != "" && s.firm() || s.series != "" || s.maker != "") {
			return "title (" + s.String() + "): " + about
		}
		if !writer && whole && !fic && !personTitle[h.key] && h.n > 1 && companion.MatchString(" "+s.series+" ") && h.lead != "" && plain {
			return "title (" + s.String() + "): " + about
		}
		if !wide || writer || fic || !s.about || !s.firm() || personTitle[h.key] || namesAuthor(h.key) {
			continue
		}
		if whole && (plain || leadWide.MatchString(h.lead)) || h.lead == "" && s.n() >= 3 && (study || tailWide.MatchString(h.tail)) {
			return "wide title (" + s.String() + "): " + about
		}
	}
	if wide && series != "" && strictSeries.MatchString(" "+series+" ") && !writer && !version && !life && len(r.Authors) > 0 {
		m := fold(main)
		if !x.who[m] && strings.Contains(m, " ") && !collected.MatchString(" "+m+" ") && !bible.MatchString(" "+m+" ") && !anyMatch(scripture, r.Genres) {
			return "wide series " + series + ", work not found"
		}
	}
	return ""
}

// companion: "Readings on Jane Eyre", in a series that has volumes on one work and volumes on one author.
var companion = re(`greenhaven press literary companion[a-z ]*`)

var artGenre = regexp.MustCompile(`^(?:Art & Art History|Photography|Architecture & Design|Travel.*|Fashion & Beauty|Games & Puzzles)$`)
var bible = re(`bible`, `gospels?`, `revelation`, `genesis`, `exodus`, `psalms`, `book of job`)
var scripture = regexp.MustCompile(`^(?:Christianity|Religion|Judaism|Islam)$`)

// namesAuthor: the title itself speaks of a writer ("Shakespeare's women").
func namesAuthor(k string) bool {
	for _, w := range strings.Fields(k) {
		if surnameTitle[w] {
			return true
		}
	}
	return false
}

// strictSeries: enough by itself in study_b.
var strictSeries = re(`bloom s (?:guides|notes)`, `(?:bloom s )?modern critical interpretations`, `(?:twayne s )?masterwork studies`, `foliotheque`, `(?:20th|twentieth) century interpretations`, `profil d une oeuvre`)

// Names is a quick test before the full view of a work is made: its main title names a work of the index.
func (x *Index) Names(r *Rec) bool {
	main, _ := cut(r.Title)
	return len(x.hits(r, main)) > 0
}
