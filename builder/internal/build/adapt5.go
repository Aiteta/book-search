package build

// Round 5, second test of "titles". Switch title_merge2: title_merge, but a small record stays a record
// of its own when a third or more of its editions say in title, subtitle or credit line that they are an
// adaptation, a retelling, a comic, a stage version, an abridgment or a children's version.

import (
	"regexp"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
)

// mergeTitles: one of the two merge switches is on.
func (c *Config) mergeTitles() bool { return c.on("title_merge") || c.on("title_merge2") }

var (
	// Words that look like an adaptation and are not: the full text, the English text of a manga,
	// questions "adapted to the use of schools".
	notAdaptRe = regexp.MustCompile(`\bun ?abridged\b|\b(english|french|american) (language )?adaptation\b|\badaptation (francaise|anglaise|americaine)\b|\badapted to\b`)

	// An adaptation, retelling, abridgment (graded readers too: the builder's own list of adaptations names them) or film version.
	adaptWordRe = regexp.MustCompile(`\badapt(ed|ation|ations|e|ee|es|ees|er|eur|ateur)\b|\bretold\b|\bre told\b|\bretell(s|ing|ings)?\b|\braconte(e|s|es)? (par|aux)\b` +
		`|\babridg(ed|ement|ements|ment|ments)\b|\babrege(e|s|es)?\b|\bcondensed\b|\bsimplified\b` +
		`|\bpenguin readers?\b|\boxford bookworms\b|\bcambridge english readers\b|\bmacmillan readers\b|\bgraded readers?\b|\beasy readers?\b|\bheadwords\b` +
		`|\bscreenplay\b|\bshooting script\b|\bnoveli[sz]ation\b` +
		`|\bbased (up)?on (the|a|an) (\w+ )?(novels?|books?|story|stories|tales?|play)\b|\bd apres (le|la|l|les|un|une) (roman|livre|oeuvre|contes?|nouvelles?|recit|piece|histoire)\b`)
	comicWordRe = regexp.MustCompile(`\bgraphic (novels?|adaptation|version|edition|classics?|revolve|library)\b|\broman graphique\b|\bmangas?\b|\bbandes? dessinees?\b` +
		`|\bcomics? (books?|strips?|edition|version|adaptation)\b|\b(classics?|marvel|dc) comics\b`)
	stageWordRe = regexp.MustCompile(`\b(a|the) play\b|\bplays for (children|kids|young)\b|\bin (one|two|three|four|five|six|seven|\d) (acts?|scenes)\b|\ben (un|deux|trois|quatre|cinq|six|sept|\d) (actes?|tableaux)\b` +
		`|\bplay ?scripts?\b|\bdramascript\b|\b(stage|acting) (version|adaptation|edition)\b|\bfor the stage\b|\bdramati[sz](ed|ation)\b|\bpiece de theatre\b|\blibretto\b|\bthe musical\b`)
	childWordRe = regexp.MustCompile(`\bfor (the )?(young|younger|little) (readers?|people|folks?|children|ones|boys|girls)\b|\bfor (children|kids)\b|\bpour (les |la )?(jeunes|jeunesse|enfants|petits)\b|\b(young readers?|young reader s|young people s|children s|childrens|kids|junior) (edition|version)\b` +
		`|\b(edition|version) jeunesse\b|\b(picture|board|colou?ring) book\b`)
)

// adaptedEd: the edition says that it is not the book g itself but an adaptation of it. A kind of book
// that g is itself says nothing (a play "in five acts" beside the play), nor do words of g's own title.
func adaptedEd(g *gRec, e *edRec) bool {
	own := " " + dedupe.Fold(g.dTitle+" "+g.dSub) + " "
	says := func(re *regexp.Regexp, text string) bool {
		for _, m := range re.FindAllString(text, -1) {
			if !strings.Contains(own, " "+m+" ") {
				return true
			}
		}
		return false
	}
	texts := []string{e.prefix + " " + e.title + " " + e.sub, e.bs}
	for _, c := range strings.Split(e.contrib, "\x1f") { // the credit list: only the roles, not the names
		role, _, _ := strings.Cut(c, "\x1e")
		texts = append(texts, role)
	}
	for _, t := range texts {
		t = notAdaptRe.ReplaceAllString(dedupe.Fold(t), " ")
		if t == "" {
			continue
		}
		if says(adaptWordRe, t) || says(comicWordRe, t) || g.form != "drama" && says(stageWordRe, t) || g.audience != "children" && says(childWordRe, t) {
			return true
		}
	}
	return false
}

// adaptation: how many of o's editions say that they are an adaptation of g, and how many there are.
func adaptation(d *candData, g, o *gRec) (said, all int) {
	for _, m := range o.members {
		for _, e := range d.ws[m].eds {
			all++
			if adaptedEd(g, e) {
				said++
			}
		}
	}
	return said, all
}

// staysAdapted (title_merge2): a third or more of o's editions say so.
func staysAdapted(c *Config, d *candData, g, o *gRec) bool {
	if !c.on("title_merge2") {
		return false
	}
	if handApart(d, g, o) {
		return true
	}
	said, all := adaptation(d, g, o)
	return said > 0 && 3*said >= all
}
