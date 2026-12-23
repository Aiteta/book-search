package groups

// Junk4: the round-3 junk rule (blank books, planners, log books) revised for round 4.
// Changes from Junk3 (builder/internal/dedupe/junk.go):
//   - the readers >= 5 guard is replaced by: keep when the work is fiction, or when it has a
//     trade (not self-published) publisher AND readers >= 2. Self-published blank books get
//     inflated reading-log counts (an "Atomic Habits Journal" has 387), so readers alone spare junk;
//   - colouring / activity words moved to the "colouring" group (dropped without a readers guard);
//   - weak words narrowed (no "diary", "keepsake", "memo": they hit self-published novels);
//     "address book" needs a second signal;
//   - novelRe from the group rules also applies ("... : a novel").

import "strings"

var junkStrong4 = re(` (?:composition book|composition notebook|log book|logbook|log books|password book|password keeper|password log|guest book|guestbook|dot grid|dotted grid|graph paper|grid paper|squared paper|wide ruled|college ruled|lined pages|lined paper|lined journal|blank pages|blank book|blank journal|blank lined|undated planner|weekly planner|daily planner|monthly planner|academic planner|teacher planner|budget planner|meal planner|planner and organizer|journal and planner|gratitude journal|prayer journal|bullet journal|dream journal|food journal|fitness journal|workout log|reading log|reading journal|blood sugar log|blood pressure log|mileage log|tracker journal|habit tracker|mood tracker|expense tracker|livre de compte|livre de comptes|carnet de commandes|carnet de compte|carnet de comptes|carnet de notes|cahier de compte|cahier de comptes|cahier de recettes a remplir|carnet de recettes a remplir|carnet a remplir|cahier a remplir|carnet de suivi|cahier de suivi|carnet ligne|cahier ligne|cahier de texte|registre de|planner 20\d\d|20\d\d planner|20\d\d 20\d\d planner|password organizer|journal de gratitude|carnet de gratitude|journal de trading|trading journal|diet journal|blank comic|comic book notebook|notebook journal|journal notebook|notebook for (?:kids|girls|boys|women|men|school|teachers)|(?:\d+ )?pages? (?:lined|blank|dot) ) `)

// the whole title is just a blank-book word ("My Diary", "Notebook", "Mon carnet")
var junkWhole4 = re(`^ (?:my |mon |ma |the |a |le |un |une )?(?:diary|journal|notebook|notes|carnet|cahier|planner|agenda|organizer|sketchbook|log|logbook|address book|journal intime)(?: \d+)? $`)

// strong only when no trade publisher: a trade "Mon carnet de recettes" is a cookbook, "An Armenian Sketchbook"
// is Grossman, "... and the Wedding Planner" is a Harlequin novel
var junkIndie4 = re(` (?:carnet de recettes|cahier de recettes|carnet mes recettes|sketchbook|sketch book|wedding planner) `)

var junkWeak4 = re(` (?:notebook|notebooks|journal|planner|agenda|carnet|cahier|calendar|calendrier|organizer|organiser|tracker|log|record book|address book) `)

var notJunk4 = re(` (?:roman|novel|a novel|memoir|memoirs|stories|nouvelles|poems|poemes|journal d|journal of|diary of|proceedings|conference|anne frank|method|the art of|history of|a history|letters|exercices|mode d emploi|comic memoir|graphic memoir|bd|guide to|how to|for beginners) `)

// only cancels weak matches: French diary novels ("Le journal de Lucie"), essays ("a notebook on"), recipe booklets
var notJunkWeak4 = re(` (?:le journal|journal de|journal intime d|le carnet|un carnet|notebook on|a notebook of|recettes|gourmand) `)

// fiction subject headings (not "nonfiction"): spare the work
var ficSubj = re(` (?:fiction|[a-z]+ fiction|romance|romans|roman|novela|love stories|bande dessinee|comic books strips etc|graphic novels) `)

func Junk4(r *Rec) (string, string) {
	if r.Year > 0 && r.Year < 2010 {
		return "", ""
	}
	v := view(r)
	s := v.T
	reason := ""
	if m := junkWhole4.FindString(s); m != "" && !v.Trade {
		reason = "strong-indie:" + strings.TrimSpace(m)
	} else if m := junkIndie4.FindString(s); m != "" && !v.Trade {
		reason = "strong-indie:" + strings.TrimSpace(m)
	} else if m := junkStrong4.FindString(s); m != "" {
		reason = "strong:" + strings.TrimSpace(m)
	} else if m := junkWeak4.FindString(s); m != "" {
		if v.Indie {
			reason = "weak+indie:" + strings.TrimSpace(m)
		} else if sg := junkSign3.FindString(s); sg != "" {
			reason = "weak+sign:" + strings.TrimSpace(m) + "/" + strings.TrimSpace(sg)
		}
	}
	if reason == "" || notJunk4.MatchString(s) || novelRe.MatchString(s) ||
		(!strings.HasPrefix(reason, "strong") && notJunkWeak4.MatchString(s)) {
		return "", ""
	}
	if v.Fic || ficSubj.MatchString(subjFold(r.Subjects)) || (v.Trade && r.Readers >= 2) {
		return "", ""
	}
	return "junk", reason
}

// junkSign3: the round-3 "sign" words (sizes, gift words), copied from
// research/droprules/groups/junk3.go (= builder/internal/dedupe/junk.go junkSign).
var junkSign3 = re(`\b(\d+ pages|\d+ pages?|6 ?x ?9|8 ?5 ?x ?11|5 ?x ?8|7 ?x ?10|a4|a5|format a\d|\d+ x \d+ ?(in|inches|cm)?|for (women|men|girls|boys|kids|teens|moms|dads|mom|dad|nurses|teachers|coworkers|friends|birthday|christmas|anniversary)|gift (for|idea)|cadeau|anniversaire|noel|cute|funny|personalized|personnalise)\b`)
