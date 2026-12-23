package dedupe

// Junk rule for low-content books (research/dedupe/REPORT.md §6; regexes copied from
// research/dedupe/junk.go).

import (
	"regexp"
	"strings"
)

var junkStrong = regexp.MustCompile(`\b(composition book|composition notebook|log book|logbook|log books|password book|password keeper|password log|address book|guest book|guestbook|sketchbook|sketch book|dot grid|dotted grid|graph paper|grid paper|squared paper|wide ruled|college ruled|lined pages|lined paper|lined journal|blank pages|blank book|blank journal|blank lined|undated planner|weekly planner|daily planner|monthly planner|academic planner|teacher planner|budget planner|meal planner|wedding planner|planner and organizer|journal and planner|gratitude journal|prayer journal|bullet journal|dream journal|food journal|fitness journal|workout log|reading log|reading journal|blood sugar log|blood pressure log|mileage log|tracker journal|habit tracker|mood tracker|expense tracker|livre de compte|livre de comptes|carnet de commandes|carnet de compte|carnet de comptes|carnet de notes|carnet de bord|cahier de compte|cahier de comptes|cahier de recettes a remplir|carnet de recettes a remplir|carnet a remplir|cahier a remplir|carnet de suivi|cahier de suivi|carnet ligne|cahier ligne|cahier de texte|registre de|planner 20\d\d|20\d\d planner|20\d\d 20\d\d planner|coloring book for adults|colouring book for adults|handwriting practice|tracing book|password organizer)\b`)

var junkWeak = regexp.MustCompile(`\b(notebook|notebooks|journal|diary|planner|agenda|carnet|cahier|calendar|calendrier|organizer|organiser|tracker|log|record book|memo|keepsake|coloring book|colouring book|activity book)\b`)

var junkSign = regexp.MustCompile(`\b(\d+ pages|\d+ pages?|6 ?x ?9|8 ?5 ?x ?11|5 ?x ?8|7 ?x ?10|a4|a5|format a\d|\d+ x \d+ ?(in|inches|cm)?|for (women|men|girls|boys|kids|teens|moms|dads|mom|dad|nurses|teachers|coworkers|friends|birthday|christmas|anniversary)|gift (for|idea)|cadeau|anniversaire|noel|cute|funny|personalized|personnalise)\b`)

var colorRe = regexp.MustCompile(`coloring|colouring|activity|tracing|handwriting`)

// real books that use the words: novels, memoirs, "Journal d'Anne Frank", proceedings
var notJunkRe = regexp.MustCompile(`\b(roman|novel|a novel|memoir|memoirs|stories|nouvelles|poems|poemes|journal d|journal of|diary of|proceedings|conference|anne frank)\b`)

var indieRe = regexp.MustCompile(`(?i)independently published|createspace|create space|lulu|blurb|amazon digital|kdp|independant|auto-?edition|autoedition|books on demand`)

// Junk returns a reason when a work is a blank notebook, planner, log book, colouring or
// activity book, or "" when it is not. y is the first year (0 = unknown), readers the
// reading-log + already-read count, publishers its editions' publishers.
func Junk(title, subtitle string, y, readers int, publishers []string) string {
	if y > 0 && y < 2010 {
		return ""
	}
	if readers >= 5 {
		return ""
	}
	s := " " + strings.Join(strings.Fields(fold(title+" "+subtitle)), " ") + " "
	reason := ""
	if m := junkStrong.FindString(s); m != "" {
		reason = "strong:" + m
	} else if m := junkWeak.FindString(s); m != "" {
		if indieRe.MatchString(strings.Join(publishers, ",")) {
			reason = "weak+indie:" + m
		} else if sg := junkSign.FindString(s); sg != "" {
			reason = "weak+sign:" + m + "/" + sg
		}
	}
	if reason != "" && notJunkRe.MatchString(s) {
		return ""
	}
	return reason
}

var _ = colorRe
