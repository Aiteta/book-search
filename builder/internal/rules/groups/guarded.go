package groups

// Round 5, switch drops_guarded (owner, 2026-12-22 and coordinator, 2026-12-23): the dropped groups must
// really go. refine.go without the condition plainRe, plus what is in this file:
//
//   - guardedMore: clear members of a group that the group's patterns do not name (a travel guide whose only
//     sign is its publisher, "Revised Penal Code", "MacArthur Study Bible");
//   - guardedKeep: neighbours that the wider version took by mistake (atlases for the home, music methods,
//     directories people read, workbooks on mental health);
//   - oneTitle: names that are a sign by themselves, whatever the other edition titles say ("Laws, etc.").
//
// Nothing here is read while drops_guarded is off.

import (
	"regexp"
	"strings"
)

// oneTitle: no need for half of the edition titles to match.
var oneTitle = re(`laws etc|^code |astm|ordnance survey|^blank |^michelin (?:the )?red`)

// ---------- travel guides ----------

// houses that publish little else than guides and maps; and houses that also publish books to read.
var guideOnly = regexp.MustCompile(`(?i)^\s*(?:michelin\b|dk travel|dk eyewitness travel|marco polo travel|zagat|compass maps|insideout guides?)`)
var guideHouse = regexp.MustCompile(`(?i)^\s*(?:michelin\b|dk travel|dk eyewitness travel|marco polo travel|zagat|compass maps|insideout guides?|lonely planet|rough guides|fodor'?s|let'?s go pub|bradt|avalon travel|moon travel|moon handbooks|rick steves|blue guides?\b|cadogan guides?|time out guides|insight guides|apa pub|apa digital|footprint (?:handbooks?|travel)|frommer'?s|berlitz travel|baedeker|guides? du routard|petit fut)`)
var guideForm = re(`^ (?:pocket (?:map and guide )?|experience |discover |explore |best (?:of|day walks|day hikes|road trips|trips) |top 10 )|(?:national parks|condensed|city guide|travel guide|pocket guide)(?: \d+)? $`)
var michelinNot = re(` (?:michelin man|bibendum|stars?|starred|chefs?|tyres?|tires?|history|histoire|cookbook|recettes|recipes|family|famille|cartoon|affiches|posters?) `)
var langOnly = re(`^ (?:` + moreLangs + `|` + frLangs + `) $`)

func travelHouse(r *Rec, v *View) string {
	if fold(r.Authors) == " harvard student agencies " && strings.HasPrefix(v.T, " let s go ") {
		return "author:harvard student agencies"
	}
	m := all(guideHouse, v.Pubs, false)
	if m == "" || brandReadRe.MatchString(v.T) || michelinNot.MatchString(v.T) || langOnly.MatchString(v.Main) || strings.Contains(v.T, " phrase") {
		return ""
	}
	travel, other := false, false
	for _, g := range r.Genres {
		if g == "Travel Guides" {
			travel = true
		} else if !travelGenreRe.MatchString(g) {
			other = true
		}
	}
	a := fold(r.Authors)
	own := strings.Contains(a, " lonely planet ") || strings.Contains(a, " fodor s ") || strings.Contains(a, " rough guides ") || strings.Contains(a, " let s go ")
	switch {
	case travel, !other && all(guideOnly, v.Pubs, false) != "", !other && own && guideForm.MatchString(v.Main):
		return "house:" + m
	}
	return ""
}

// ---------- the other groups ----------

// moreTitle: patterns added to a group, each tried inside one piece of the title.
var moreTitle = map[string]*regexp.Regexp{
	"travelguide": re(` (?:unofficial guide to (?:walt disney|disney|las vegas|universal|cruises|new york|london|hawaii|paris|san francisco|chicago|new orleans|washington)|(?:hawaii|maui|kauai|oahu|big island) revealed|wallpaper city guides?|michelin (?:must sees?|in your pocket|neos|(?:the )?(?:red|green))|national travel guidebook and handbook) |^ michelin (?:(?:19|20)\d\d |(?:[a-z0-9]+ ){1,5}green guide )`),
	"map":         re(`^ michelin (?:[a-z0-9]+ ){1,8}atlas `),
	"law": re(`^ (?:the )?(?:(?:revised|annotated|new) )*(?:penal|civil|criminal|labou?r|family|revenue) code(?: (?:of|annotated|with|\d+) .*| )$|` +
		`^ (?:the )?(?:revised|general|public|compiled|consolidated|session|local) (?:laws|statutes|ordinances) (?:of|passed) |^ (?:the )?laws of the (?:united states|state of|commonwealth of|province of) | federal aviation regulations `),
	"music":    re(`^ blank (?:guitar |bass |ukulele |banjo |mandolin )?(?:tabs?|tablatures?|music sheets?) `),
	"calendar": re(` 20\d\d (?:[a-z0-9]+ ){1,5}calendar `),
	// a commentary of the "Daily Study Bible" series or a "Self-study Bible course" is not caught (moreNot)
	// phrase books go with the language courses, dictionary at the back or not (NEXT.md, 2026-12-23)
	"language": re(` phrase ?books? (?:and )?dictionary `),
	"bible":    re(` (?:kjv|niv|esv|nkjv|nlt|nasb|nrsv|rsv|csb|hcsb|nab|king james version|new international version) (?:[a-z0-9]+ ){0,4}study bible | scofield(?:rg|tm)? study bible | leathersoft |^ (?:[a-z0-9]+ ){1,5}study bible $`),
}
var moreNot = map[string]*regexp.Regexp{
	"bible":    re(` (?:daily|self|first|satan s|outline and|outline) study bible `),
	"language": re(` (?:body language|shakespeare) `),
	"calendar": re(` (?:mayan?|aztec|and the|in the|of the|on the) `),
	"law":      re(` (?:nature|physics|thought|god|love|life|war|success) `),
}

var mapHouse = regexp.MustCompile(`(?i)^\s*(?:rand mc ?nally|michelin\b|hallwag|ordnance survey|freytag|k[uü]mmerly|falk|american map|universal map|gousha|national geographic maps|langenscheidt|geographia|a-z|geographers)`)
var mapEnd = re(` (?:map|(?:road|street|state|city|\d) maps)(?: (?:no )?\d+)? $`)

// moreInPiece: the added pattern inside one piece of the title.
func moreInPiece(g *Group, r *Rec, v *View) string {
	p, n := moreTitle[g.Name], moreNot[g.Name]
	if p == nil || n != nil && n.MatchString(v.T) {
		return ""
	}
	for _, s := range segments(r) {
		if m := find(p, s); m != "" {
			return m
		}
	}
	return ""
}

// guardedMore: the reason why a work belongs to the group although none of the group's own signs is there.
func guardedMore(g *Group, r *Rec, v *View) string {
	if m := moreInPiece(g, r, v); m != "" {
		return "title:" + m
	}
	switch g.Name {
	case "travelguide":
		return travelHouse(r, v)
	case "map":
		if m := all(mapHouse, v.Pubs, false); m != "" && mapEnd.MatchString(v.Main) {
			return "house:" + m
		}
	case "language":
		// "Thai" of Lonely Planet is a phrase book
		if langOnly.MatchString(v.Main) && all(regexp.MustCompile(`(?i)^\s*(?:lonely planet|berlitz)`), v.Pubs, false) != "" {
			return "house:phrase book"
		}
	}
	return ""
}

var readerDirectory = re(`^(?:directory of|year ?book|yearbook|gazetteer of|who s who|whos who|annuaire|register of|` + yr + ` (?:yearbook|year book))`)
var homeAtlas = re(` atlas `)
var roadAtlas = re(` (?:road|roads|street|streetfinder|citystreetfinder|motoring|motorway|routiers?|routes|tourist|touring|michelin|a z) `)
var musicLearn = re(` (?:how to|instruction|instructor|exploring|reference guide|guitarists|guitar heroes|hanon|dexterity|chord wheel|chord deck|tutor|theory|jazz piano book|stringbuilder|history|story|aerobics|berklee|exercises|workout|play (?:guitar|piano|flute) today) `)
var musicLearn2 = re(` (?:reading|made easy|beginning|beginner s?|kit) `)
var musicPieces = re(` (?:songs?|songbook|solos?|pieces|selections|favorites|classics|hits|play along|vocal|works|oeuvres|accompaniments?|sonatas?|anthology) `)
var musicCorp = regexp.MustCompile(`(?i)leonard corp|alfred pub|music sales|publishing|press|corporation|company`)
var ownWorkbook = re(` (?:mental health|mutism|autis\w+|unmasking|shadow work|trauma|anxiety|depression|adhd|grief|codependent|recovery|healing|self care|therapy|art of coaching|draw|manga|witch|grimoire|adventurers|worldbuilder s|trading|metal hurlant|species|data model) `)
var refLanguage = re(` (?:collocations|kanji|hangul|shorthand|arabic script|conversation grammar|readers?) `)
var notepad = re(` (?:notepad|diar(?:y|ies)|datebook|planner|agenda|calendar|` + yr2 + `) `)

var grammarMain = re(` (?:grammars?|grammaires?) `)
var grammarSub = re(` (?:a|an|une|[a-z]+ive|essential|reference|complete) (?:grammar|grammaire) `)

// grammarTitle: grammars stay (NEXT.md, 2026-12-23): "Berlitz French Grammar Handbook", and "Elementary Arabic",
// whose editions are called "Elementary Arabic: a grammar". A course that promises some grammar is none.
func grammarTitle(r *Rec, v *View) bool {
	if grammarMain.MatchString(v.Main) {
		return true
	}
	n := 0
	for _, t := range r.EdTitles {
		if grammarSub.MatchString(fold(t)) {
			n++
		}
	}
	return n > 0 && 2*n >= len(r.EdTitles)
}

// guardedKeep: neighbours that stay, for what only the wider version would drop.
func guardedKeep(g *Group, kind, m string, r *Rec, v *View) bool {
	switch g.Name {
	case "calendar":
		return kind == "fmt" && (dictTitle.MatchString(v.T) || keepRe["calendar"].MatchString(v.T) && !strings.Contains(v.T, " calendar ") ||
			strings.Count(r.Title, ";") > 1 || m == "diary" && !notepad.MatchString(v.T))
	case "catalogue":
		// lists of books and library catalogues that people read (Blake's "A descriptive catalogue", a Sears reprint)
		return !plainRe["catalogue"].MatchString(m)
	case "map":
		return homeAtlas.MatchString(v.T) && !roadAtlas.MatchString(v.T)
	case "govdoc":
		return kind == "title" && readerDirectory.MatchString(m) && all(g.Pub, v.Pubs, false) == "" && !strings.Contains(v.T, " european convention ")
	case "music":
		if musicPlain.MatchString(m) || strings.Contains(m, "selections") {
			return false
		}
		pieces := musicPieces.MatchString(v.T)
		return musicLearn.MatchString(v.T) || !pieces && (musicLearn2.MatchString(v.T) ||
			// "Joy of guitar" by an author, not a collection made by the publisher
			strings.HasPrefix(kind, "weak") && strings.HasPrefix(m, "guitar/") && r.Authors != "" && !musicCorp.MatchString(r.Authors))
	case "school":
		return ownWorkbook.MatchString(v.T) && !plainRe["school"].MatchString(m) && !strings.Contains(v.T, " student ")
	case "academic":
		return dictTitle.MatchString(v.T)
	case "language":
		if grammarTitle(r, v) || moreNot["language"].MatchString(v.T) { // "Cat body language phrasebook", "The Shakespeare phrase book"
			return true
		}
		return refLanguage.MatchString(v.T) && !strings.Contains(m, "phrase") || kind == "title" && !startsPiece(m, r)
	case "travelguide":
		return strings.Contains(m, "rough guide") && re(` (?:iphone|ipad|android|the lost symbol|da vinci code|cloud computing|pcs|macs|mindfulness) `).MatchString(v.T)
	}
	return false
}

// ---------- microforms ----------

// microRead: titles of a story, a life, a journey or somebody's works. A scan with such a title is a book.
var microRead = re(`^ (?:the |an? |l |le |la |les |un |une )?(?:(?:short|true|complete|general|natural|new|nouvelle) )?(?:histoires?|history|life|lives|vie|vies|biograph(?:y|ie)|voyages?|travels|journal|journey|poetical|poems|works|oeuvres|tales?|contes?|legendes?|legends?|adventures?|aventures?|memoirs|souvenirs|letters|comedy|comedie|tragedy|tragedie|confessions) | (?:comedy|comedie|tragedy|tragedie|farce|ballad opera|opera|romance|poeme|poem) | 1[5-8]\d\d 1[6-9]\d\d $`)

func microGuarded(r *Rec, v *View) bool {
	if microPlain.MatchString(v.Main) {
		return true
	}
	return !anyGenre(microReadGenre, r) && !dictTitle.MatchString(v.T) && !microRead.MatchString(v.Main) && !microRead.MatchString(v.T)
}

// ---------- publishers ----------

// tradePubs: "Leonard Corporation, Hal" arrives as two publishers, "Leonard Corporation" and "Hal".
func tradePubs(ps []string) []string {
	for _, p := range ps {
		if strings.TrimSpace(p) == "Leonard Corporation" {
			var out []string
			for _, q := range ps {
				switch strings.TrimSpace(q) {
				case "Hal":
				case "Leonard Corporation":
					out = append(out, "Hal Leonard Corporation")
				default:
					out = append(out, q)
				}
			}
			return out
		}
	}
	return ps
}

// ---------- records known only from the French national library ----------

var bnfGuide = re(`^ (?:le |les |la )?(?:(?:petit )?guides? du routard|routard|lonely planet|guides? (?:verts?|bleus?|voir|evasion|michelin|gallimard|baedeker|mondeos|nelles)|petit fute|rough guide|fodor s|michelin (?:guide|green)|cartoville|guide de conversation du routard) `)
var bnfRated = re(` guide michelin restaurants `)
var bnfNot = re(` (?:systeme solaire|galactique|imaginaire|cuisine|recettes|humour|parodie|aventures|roman|vins?|champignons|oiseaux|chat|chien|parents|jeune|jeunesse) `)

// bnfNoCourse: those records have no genre, publisher or heading to tell a course from a book about a language
// ("L'arabe pour tous: pourquoi ma langue est taboue en France", "Vous parlez grec et latin sans le savoir").
var bnfNoCourse = re(` (?:sans le savoir|pourquoi|taboue?|peur|echecs|do you speak|poules|litterature|dialogues et recits) `)

// bnfHouse: publishers of guide series in those records ("Nouvelles éditions de l'Université" is the Petit Futé).
var bnfHouse = re(`^ (?:lonely planet|(?:ed(?:itions)? )?(?:pneu )?michelin|manufacture francaise des pneu|(?:les )?nouv(?:elles)? ed(?:itions)? de l universite|(?:ed(?:itions)? )?(?:dominique )?auzias|petit fute|gallimard loisirs|hachette tourisme|(?:ed(?:itions)? )?marcus $|nelles|jpm ?guides)`)

// bnfPlaceNot: a title of those houses that is more than the name of a place: books to dream over, tales, atlases.
var bnfPlaceNot = re(` (?:ou partir|autour|aventures?|recits?|roman|merveilleux|carnets?|insolites?|voyages?|voyageurs?|voyager|monde|reves?|extraordinaires?|histoire|histoires?|legendes?|plus be(?:lles|aux)|passion|vie|vivre|moi|mon|ma|mes|je|j ai|nous|notre|nos|secrets?|secrete|dictionnaire|portraits?|photograph[a-z]*|lettres?|memoires?|atlas|livre|art|cuisine|enfants?|familles?|kids|love|culture|patrimoine|remarquables?|lieux|cartes?|traversee|vigies?|chroniques?|odyssee|nuits?|routes?|road ?trips?|peintres|ecrivains|artistes|templiers|facons|decale|preferees) `)
var bnfSubNot = re(` (?:1[0-9]\d\d|annees|siecles?|naissance|proces|colloque|souvenirs) `)

// bnfSeries: the record is a travel guide by its class and its publishers. Without an author, "Mexique" also
// gathers the yearly guides of plain "Hachette" (Routard, Guides bleus): then a quarter of guide houses is enough.
func bnfSeries(r *Rec, v *View) string {
	n, hachette := 0, 0
	for _, p := range r.BnFPubs {
		switch f := fold(p); {
		case bnfHouse.MatchString(f):
			n++
		case f == " hachette ":
			hachette++
		}
	}
	michelin := strings.HasPrefix(fold(r.Authors), " manufacture francaise des pneu")
	t := strings.ReplaceAll(v.T, " guide de voyage ", " ")
	if n == 0 || r.BnFClass != "910" && !(michelin && r.BnFClass == "900") || bnfPlaceNot.MatchString(t) || michelinNot.MatchString(t) || bnfSubNot.MatchString(v.Rest) {
		return ""
	}
	// the shown book is another one that shares the name of the place ("Perpignan: déclassement et droitisation")
	if r.Sub != "" && r.BnFTop != "" && !strings.HasPrefix(r.BnFTop, "91") && !strings.HasPrefix(r.BnFTop, "90") {
		return ""
	}
	if 2*n >= len(r.BnFPubs) || r.Authors == "" && 4*n >= len(r.BnFPubs) && 2*(n+hachette) >= len(r.BnFPubs) {
		return "guide series"
	}
	return ""
}

var lonelyRe = re(`^ lonely planet`)

// ClassifyGuides: a clear travel guide or language course among those records, or "". The other groups were
// never tested on them. Only with drops_guarded.
func ClassifyGuides(r *Rec) (string, string) {
	v := view(r)
	if !Guarded || v.Fic || novelRe.MatchString(v.T) || fanNot.MatchString(v.T) || cookCraft(r, v) {
		return "", ""
	}
	if m := find(bnfGuide, v.Main); m != "" && !bnfNot.MatchString(v.T) {
		return "travelguide", "main:" + m
	}
	if m := find(bnfRated, v.T); m != "" {
		return "travelguide", "title:" + m
	}
	if strings.HasPrefix(fold(r.Authors), " gault and millau ") && strings.HasPrefix(v.Main, " guide ") {
		return "travelguide", "author:gault et millau"
	}
	if m := bnfSeries(r, v); m != "" {
		return "travelguide", "house:" + m
	}
	// phrase books go with the language courses (NEXT.md, 2026-12-23)
	if r.BnFClass == "400" && (strings.Contains(v.T, " guide de conversation ") || langOnly.MatchString(v.Main) && len(r.BnFPubs) > 0 && lonelyRe.MatchString(fold(r.BnFPubs[0]))) {
		return "language", "house:phrase book"
	}
	if m := CourseReason(r); m != "" && !bnfNoCourse.MatchString(v.T) {
		return "language", m
	}
	return "", ""
}
