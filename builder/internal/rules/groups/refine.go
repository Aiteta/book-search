package groups

// Round 5 (rules drops_narrow, drops_guarded): a stricter way to use the 13 groups of the tiers "measure" and "new".
// Off, they are the round-4 rule set. On:
//
//   - a pattern must stand inside one piece of the title (no match across a colon, comma or bracket);
//   - at least half of the edition titles must match too;
//   - each group has a short list of what it leaves alone (keepRe, refineOK);
//   - the title itself must say plainly what the thing is (plainRe): a publisher, a physical format or
//     a subject heading never drops a work (drops_narrow only; drops_guarded has guarded.go instead).
//
// Dictionaries, grammars, almanacs, collectors' price guides, exhibition books and music methods stay
// in the file (the owner's cautious defaults). It won the blind test drops-1 of round 5.

import (
	"regexp"
	"strings"
)

// Narrow is the switch drops_narrow, Guarded the switch drops_guarded; at most one of them is on.
var Narrow, Guarded = false, false

func stricter() bool { return Narrow || Guarded }

var segCut = regexp.MustCompile(`[:;,()\[\]!?/]|\.\s|\s[-–—]+\s`)

// segments folds each piece of the title and the subtitle on its own.
func segments(r *Rec) []string {
	var out []string
	for _, s := range []string{r.Title, r.Sub} {
		for _, p := range segCut.Split(s, -1) {
			if f := fold(p); f != " " {
				out = append(out, f)
			}
		}
	}
	return out
}

// findTitle: the group's title pattern, in the whole title (round 4) or inside one piece of it.
func findTitle(g *Group, r *Rec, v *View) string {
	if !stricter() || g.Tier == "approved" {
		return find(g.Title, v.T)
	}
	if g.Title == nil {
		return ""
	}
	for _, s := range segments(r) {
		if m := find(g.Title, s); m != "" {
			return m
		}
	}
	return ""
}

// halfOfEditions: at least half of the distinct edition titles match the group too. A work with no
// edition titles (BnF only) passes.
func halfOfEditions(g *Group, r *Rec) bool {
	n := 0
	for _, t := range r.EdTitles {
		x := &Rec{Title: t}
		v := view(x)
		if find(g.Title, v.T) != "" || find(g.Main, v.Main) != "" || find(g.SubStart, v.Rest) != "" || Guarded && moreInPiece(g, x, v) != "" {
			n++
		}
	}
	return 2*n >= len(r.EdTitles)
}

// keepRe: matched words that are left alone.
var keepRe = map[string]*regexp.Regexp{
	"language":  re(`dictionar|dictionnaire|thesaurus|lexicon|lexique|glossary|gramma|usage|idioms?|etymolog|synonym|spelling|bescherelle|larousse|robert|harrap|conjuga|verbs|verbes|vocabul|rimes|pronunciation`),
	"calendar":  re(`almana|ephemer|horoscope|astrolog|moon|lun|advent`),
	"catalogue": re(`price|kovel|values|raisonn|exhibition|exposition|antiques|collect|stamps?|coins?|scott|gibbons|yvert|argus|standard catalog|checklist`),
	"music":     re(`method|course|cours|lessons?|book \d|essential elements|accent on achievement|standard of excellence|adventures|basic|suzuki|bastien|hal leonard|john thompson|scales|school|solfege|studies|etudes|library`),
}

// Titles of a brand that also publishes books to read (Lonely Planet, Rough Guides, National Geographic).
var brandReadRe = w(`kids`, `children`, `activit(?:y|ies)`, `animals?`, `anthology`, `stories`, `tales`, `writing`, `wisdom`, `epic`, `joy of`, `best in travel`, `best beaches`,
	`ultimate`, `solo`, `experimental`, `death`, `birdwatching`, `cats?`, `dogs?`, `dream trips`, `journeys?`, `weekends`, `every country`, `the world`, `the travel book`, `the cities book`,
	`wellness`, `hacks?`, `photography`, `food`, `drinks?`, `coffee`, `beer`, `wine`, `cookbook`, `yoga`, `volunteer`, `starts here`, `airplanes?`, `planes?`, `monsters?`, `maps book`, `atlas`, `women`, `bikes? rides?`, `lean`, `space`, `universe`, `night sky`)

var kidsRe = w(`kids`, `children s?`, `young`, `my`, `first`, `usborne`, `junior`)

// Self-help, faith and hobby workbooks are not school books.
var notSchoolGenre = re(`(?i)self-help|spiritual|religion|christian|psycholog|mental health|relationship|parenting|personal finance|health|humou?r|crafts|games|magic|trading|gardening|sports|nutrition|fitness`)
var workbookish = re(`workbooks?|resource book|course ?book|class book|activity|teacher s (?:book|guide)|practice book`)

var dictTitle = re(` (?:dictionar(?:y|ies)|dictionnaires?|thesaurus) `)
var catKeepGenre = re(`(?i)\bart\b|photograph|cookbook|adventure|travel|letters`)
var musicTeach = re(` (?:methods?|methode|basics?|scales?|sight reading|improvisation|techniques?|technical|studies|lessons?|learn|playing) `)

// startsPiece: the phrase stands in the first three words of a piece of the title.
func startsPiece(m string, r *Rec) bool {
	for _, s := range segments(r) {
		if i := strings.Index(s, " "+m+" "); i >= 0 {
			b := " " + strings.TrimSpace(s[:i+1]) + " "
			if len(strings.Fields(b)) <= 3 && !strings.Contains(b, " and ") && !strings.Contains(b, " with ") {
				return true
			}
		}
	}
	return false
}

var bibleOther = w(`annotated`, `promises`, `expliquee`, `commentee`, `young explorers`)
var teacherOther = re(`teacher s book of|teaching`)

var musicSign = re(`(?i)hal leonard|alfred|schirmer|boosey|mel bay|music|cherry lane|warner bros|faber|b[aä]renreiter|henle|peters|ricordi|durand|salabert|leduc|billaudot|lemoine|combre|editio|universal ed|dover|omnibus|wise pub|amsco|bosworth|novello|chester`)
var musicPlain = re(`score|sheet music|partition|piano vocal|pvg|fake book|\bop \d|bwv|songbook|song book|tab\b`)

var hobbyYear = w(`sports?`, `wwe`, `f1`, `formula`, `football`, `baseball`, `cricket`, `hockey`, `basketball`, `golf`, `tennis`, `people`, `movies?`, `films?`, `music`, `trivia`, `gemstones?`, `jewel(?:er|ry)s?`, `swedes`, `artists?`, `astrology`, `angels?`, `world of`)

func anyGenre(g *regexp.Regexp, r *Rec) bool {
	for _, x := range r.Genres {
		if g.MatchString(x) {
			return true
		}
	}
	return false
}

// plainRe: the words that say plainly what the thing is.
var plainRe = map[string]*regexp.Regexp{
	"school":      re(`students? (?:s )?(?:edition|book)|pupils? (?:s )?book|teachers? (?:s )?(?:edition|guide|manual|book|resource|annotated|wraparound)|annotated teacher|instructors? (?:s )?|solutions? manual|student (?:solutions|study guide|workbook)|lab(?:oratory)? manual|test bank|answer key|to accompany|for use with|workbook (?:answers?|to accompany|grade|level)|(?:maths?|phonics|spelling|grammar|science|english|homework|handwriting) workbook|coursebook|cahiers? (?:d exercices|de l eleve|de maths|de francais)|livres? (?:de l eleve|du professeur|du maitre)|guides? pedagogique|manuels? (?:de l eleve|scolaire)|exercices (?:corriges|et corriges)|cours et exercices|grade \d`),
	"academic":    re(`thes[ie]s|dissertation|proceedings|conference|symposium|colloque|congress|papers (?:read|presented)|actes d|memoire|seminar`),
	"catalogue":   re(`catalogue? (?:of|des|general|sommaire|descriptif|analytique|methodique)|handlist|hand list|union list|short title|auction|sale catalog|inventaire|finding aid|guide to the|calendar of|bibliograph|repertoire|index to`),
	"calendar":    re(`calendar|calendrier|planner|agenda|diar(?:y|ies)|semainier`),
	"music":       musicPlain,
	"map":         re(`road atlas|street|city (?:map|plans?)|plan de|carte|ordnance|landranger|explorer map|michelin (?:map|local|regional|city)|folded map|trail map|a z `),
	"travelguide": re(`travel guide|guide de voyage|fodor s|frommer s|rick steves|green guide|red guide|eyewitness travel|eyewitness top 10|top 10|guides? vert|guides? bleu|routard|let s go|insight guide|blue guide|michelin|baedeker|petit fute|national geographic traveler|moon handbook`),
	"govdoc":      re(`hearings?|report|rapport|congress|senate|federal reg|federal regulations|statutes|journal officiel|projet de loi|proposition de loi|census|recensement|statistical|budget|debats|proces verbaux|sessional|laws etc|minerals`),
	"language":    re(`phrase ?books?|guide de conversation|sans peine|assimil|teach yourself|colloquial|learn|speak|methode de francais|for beginners|in \d+ (?:days|minutes)|course|made simple|made easy|berlitz|pimsleur|living language|headway|english file`),
	"bible":       re(`.`),
	"manual":      re(`manual|chilton|haynes|seloc|clymer|revue technique|astm`),
	"law":         re(`code|federal rules|statutes|statutory|cases and|casenote|gilbert|emanuel|explanations|memento`),
}

// machineRe: what a repair manual is for, besides the vehicles in the group's list of weak words.
var machineRe = w(`watch(?:es)?`, `clocks?`, `engines?`, `tractors?`, `mowers?`, `locomotives?`, `triumph`, `scooters?`, `tune up`)

// microPlain: official papers, sermons and speeches say so at the start of the title.
var microPlain = re(`^ (?:the |an? |l |le |la |les |un |une )?(?:(?:first|second|third|annual|\w+ieme|very|short|brief|funeral|humble) )?(?:sermons?|discours|speech(?:es)?|address(?:es)?|address to|lettres? (?:pastorales?|circulaires?|encycliques?|a|de)|circulaires?|mandements?|reports?|rapports?|by laws|bylaws|reglements?|reglemens|rules|constitution|actes?|acts?|charte|charter|statuts?|debats|debates|supplique|petition|memorial|memoire|proceedings|proces|minutes|catalogue|prospectus|instructions?|proclamation|ordonnances?|ordinances?|correspondence|returns?|resolutions?|programme|requete|factum|a son eminence|to the|appeal|remarks|observations|lecture|oraison) `)

// refineOK: may the group drop this work for this reason?
func refineOK(g *Group, reason string, r *Rec, v *View, guarded bool) bool {
	if !stricter() || g.Tier == "approved" {
		return true
	}
	kind, m, _ := strings.Cut(reason, ":")
	titled := kind == "title" || kind == "main" || kind == "sub"
	if titled && !(guarded && oneTitle.MatchString(m)) && !halfOfEditions(g, r) {
		return false
	}
	if guarded && guardedKeep(g, kind, m, r, v) {
		return false
	}
	if k := keepRe[g.Name]; k != nil && k.MatchString(m) && !(g.Name == "music" && musicPlain.MatchString(m)) {
		return false
	}
	if g.Name == "language" && dictTitle.MatchString(v.T) && !(guarded && moreTitle["language"].MatchString(v.T)) {
		return false
	}
	if g.Name == "music" && !musicPlain.MatchString(m) && musicTeach.MatchString(v.T) {
		return false
	}
	if g.Name == "catalogue" {
		// an art book, or a book with a list at the back ("The private diary of Dr. John Dee, and the
		// catalogue of his library")
		if anyGenre(catKeepGenre, r) || titled && !startsPiece(m, r) {
			return false
		}
	}
	if p := plainRe[g.Name]; !guarded && (!titled || p == nil || !p.MatchString(m)) {
		return false
	}
	switch g.Name {
	case "travelguide":
		if (strings.Contains(m, "lonely planet") || strings.Contains(m, "rough guide") || strings.Contains(m, "travel guide") || strings.Contains(m, "national geographic")) && brandReadRe.MatchString(v.T) {
			return false
		}
	case "map":
		if kidsRe.MatchString(v.T) || strings.Contains(v.T, " ocean") {
			return false
		}
	case "school":
		if teacherOther.MatchString(v.T) || musicMethod(v) {
			return false
		}
		if titled && workbookish.MatchString(m) && anyGenre(notSchoolGenre, r) {
			return false
		}
	case "music":
		if guarded && strings.HasPrefix(v.T, " blank ") { // empty tablature paper
			break
		}
		if titled && !musicPlain.MatchString(m) && !anyGenre(re(`(?i)music`), r) && !musicSign.MatchString(v.P) {
			return false
		}
	case "manual":
		if guarded && re(`(?:service|shop|workshop) manual`).MatchString(m) || guarded && machineRe.MatchString(v.T) {
			break
		}
		if titled && strings.Contains(m, "manual") && find(g.Weak, v.T) == "" && !g.Pub.MatchString(v.P) && !re(`haynes|chilton|clymer|seloc`).MatchString(v.T) {
			return false
		}
	case "bible":
		if bibleOther.MatchString(v.T) {
			return false
		}
	case "govdoc":
		if hobbyYear.MatchString(v.T) && re(`year ?book|directory|vital|who|census`).MatchString(m) {
			return false
		}
	}
	return true
}

// microReadGenre: genres of books that people read: a microform scan with one of them is a book, not a pamphlet.
var microReadGenre = re(`(?i)travel|adventure|history|biograph|memoir|fiction|novel|romance|mystery|poetry|plays|letters|diar|mythology|folk|essay|humou?r|exploration|nature|animals`)

// microOK: a work known only from microforms goes when its title starts like an official paper (narrow), or
// when it has no genre of a book to read (guarded).
func microOK(r *Rec, v *View) bool {
	switch {
	case Narrow:
		return microPlain.MatchString(v.Main)
	case Guarded:
		return microGuarded(r, v)
	}
	return true
}

// musicMethod: a method or course for an instrument is not a school book, whatever its "grade"
// ("Mel Bay's Modern Guitar Method, Grade 1"). Added when the rules were brought together: the tested
// rule dropped the Mel Bay books. The title must name an instrument and a word for teaching to play;
// "Silver Burdett Music, Teacher's Edition, Grade 3" stays a school book.
func musicMethod(v *View) bool { return instrument.MatchString(v.T) && playWord.MatchString(v.T) }

var instrument = w(`guitar`, `guitare`, `bass`, `banjo`, `mandolin`, `ukulele`, `piano`, `keyboard`, `organ`, `orgue`, `accordion`, `accordeon`, `violin`, `violon`, `fiddle`, `viola`, `alto`, `cello`, `violoncelle`, `double bass`, `harp`, `harpe`,
	`flute`, `recorder`, `flute a bec`, `clarinet`, `clarinette`, `oboe`, `hautbois`, `bassoon`, `saxophone`, `trumpet`, `trompette`, `cornet`, `horn`, `trombone`, `tuba`, `drums?`, `drumset`, `snare`, `percussion`, `batterie`, `harmonica`, `voice`, `singing`, `chant`, `solfege`, `solfeggio`)
var playWord = w(`methods?`, `methode`, `tutor`, `lessons?`, `lecons?`, `technique`, `technic`, `studies`, `etudes`, `scales`, `gammes`, `sight reading`, `sight singing`, `(?:guitar|piano|keyboard|organ|violin|drum) (?:course|book|basics)`)
