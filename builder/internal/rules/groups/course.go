package groups

// Round 5, owner decision of 2026-12-23: beginner language courses go ("German for Dummies"); dictionaries and
// grammars stay. Two versions, at most one of them on:
//
//	a  lang_a: the group "language" as in the version "guarded" of the drops test: it may also drop for words
//	   that plainRe does not list ("for dummies", "step by step"), for a publisher, a format or a heading.
//	   A work with 50 readers or more still stays (KeepReaders).
//	b  lang_b: courseReason: a title that names a language and says course, or names a language and is a
//	   known course series or has a heading for language learners; however many readers it has.
//
// Both only add drops to the narrow version of the group.

import (
	"regexp"
	"strings"
)

// Course is "", "a" or "b".
var Course = ""

const moreLangs = langs + `|farsi|zulu|afrikaans|malay|hawaiian|haitian creole|creole|maori|navajo|cherokee|quechua|nepali|tamil|telugu|marathi|gujarati|sinhala|burmese|khmer|lao|mongolian|tibetan|georgian|armenian|amharic|somali|yoruba|igbo|hausa|xhosa|estonian|latvian|lithuanian|slovak|slovene|slovenian|albanian|macedonian|ancient greek|modern greek|old english|castilian|brazilian portuguese|egyptian arabic|serbo croatian|breton|cornish|luxembourgish`
const frLangs = `anglais|allemand|espagnol|italien|arabe|chinois|russe|japonais|portugais|neerlandais|grec|hebreu|coreen|polonais|turc|suedois|danois|norvegien|francais|hindi|latin|breton|basque|catalan|occitan|corse|tcheque|hongrois|finnois|roumain|bulgare|croate|persan|vietnamien|thai|swahili|wolof|creole|yiddish|armenien|ukrainien|americain`

var langName = re(` (?:` + moreLangs + `|` + frLangs + `) `)

// coursePhrase: the words around the name of a language that only a course has.
var coursePhrase = re(` (?:` +
	`(?:` + moreLangs + `) (?:all in one )?(?:for (?:dummies|(?:absolute |complete |adult )?beginners|travell?ers|busy people|foreigners|foreign students|foreign learners|newcomers|everyone|everybody|today|communication|complete idiots|gringos|reading|children|kids)|made (?:easy|simple)|step by step|the easy way|the fast and fun way|in \d+ (?:days|weeks|minutes|months|lessons)|in (?:ten|twenty|thirty|fifteen|three|a) (?:days|weeks|minutes|months|month|week|lessons)|in your car|on the go|on location|demystified|self taught|without toil|without a teacher|with ease|course|language course|workbook|language workbook|coursebook|a complete course|from zero|from scratch|at a glance)` +
	`|(?:teach yourself|learn|learning|let s learn|let s speak|speak|colloquial|beginning|beginner s|beginners|elementary|conversational|get started in|starting|talk|instant|fluent|introductory|programmatic|survival|talk to me in|how to speak|idiot s guide to(?: learning)?|a (?:short |first |complete |beginning )?course in|first (?:steps in|lessons in|year)|basic course in|foundation course in|practice makes perfect|teach me|easy|a primer of|primer of) (?:(?:the|one day|moroccan|egyptian|brazilian|basic|more|to speak|conversational|essential|beginner|complete|modern|everyday|mandarin|classical|ancient|biblical|new testament|american|british|better|yourself) )*(?:` + moreLangs + `)(?: language)?` +
	`|(?:` + moreLangs + `) language for (?:absolute |complete )?beginners` +
	`|spoken (?:` + strings.Replace(moreLangs, `|english`, ``, 1) + `)|(?:an? )?(?:basic |short |first )?introduction to (?:the )?(?:modern |biblical |classical |ancient |new testament )?(?:` + moreLangs + `)(?: language)? $` +
	`|(?:l |le |la |d )?(?:` + frLangs + `) (?:sans peine|pour les nuls|en \d+ (?:lecons|jours|semaines|minutes|mois)|facile|pour (?:debutants|tous|les debutants)|tout de suite|en voyage)|(?:apprendre|apprenez|j apprends|parler|parlez|initiation (?:a|au)|methode (?:de|d)|cours (?:de|d)|debuter (?:en|l)) (?:(?:l|le|la|a|en) )*(?:` + frLangs + `)) `)

// courseBare: the whole main title is the language, with a word that may also belong to another book.
var courseBare = re(`^ (?:(?:the|a) )?(?:(?:complete|essential|basic|first|modern|everyday|everything|practical|ultimate|intermediate|advanced|living|college|new|reading|contemporary|standard|easy|fundamental|foundation|mastering|using|living language|classical|biblical|new testament|mandarin) )+(?:` + moreLangs + `)(?: (?:language|the basics|basics|i|ii|iii|\d|one|two|book|for americans|today|the easy way|course|complete course))* $`)

// courseOnly: the whole main title is the language; enough in a series that has little else than courses.
var courseOnly = re(`^ (?:(?:colloquial|modern|ancient|new testament|biblical|business|moroccan|egyptian|brazilian|mandarin|beginner s|one day) )*(?:` + moreLangs + `) $`)
var courseStrong = re(`teach yourself|routledge colloquials|assimil|pimsleur|michel thomas|linguaphone|living language|language in \d+ months|hugo s? ?`)

// courseSeries: series and presses of language courses; courseHead: headings for learners.
var courseSeries = re(`teach yourself|colloquial (?:series|language)|routledge colloquials|living language|assimil|pimsleur|michel thomas|berlitz|hugo |made simple books|for dummies|languages for beginners|step by step|practice makes perfect|langenscheidt|linguaphone|barron s|idiot s guide|foreign language|language course|sans peine|rosetta stone|tuttle language|talk to me in korean|longtail books`)
var courseHead = re(` (?:conversation and phrase books|textbooks for foreign speakers|self instruction|programmed instruction|sound recordings for|manuels pour|methodes? autodidacte|autodidacte|beginner|language textbooks|language materials|language and languages study and teaching|apprentissage|readers for new literates) | language textbooks| textbooks for | self instruction`)

// courseNot: books that stay although they name a language: reference books, books about a language or its
// teaching, readers and stories, and titles in which the language is something else.
var courseNot = re(`lectures cle|fast talk|lonely planet|lerne|learning [a-z ]{0,20}from|(?:textes?|lectures?|lire|livres?|histoires?) (?:[a-z]+ )?en (?:francais|anglais|espagnol|allemand|italien)|en francais facile|(?:learn|speak|apprenez) [a-z ]{0,20}(?:with|avec|while|through)|alice| (?:law|runes|grammars?|gram\w*|grammaires?|dictionar\w*|dictionnaires?|thesaurus|lexicon|lexique|glossary|phrase ?books?|phrases?|phrasal|verbs?|verbes?|conjuga\w*|vocabulary|vocabulaire|words?|mots|idioms?|usage|spelling|punctuation|pronunciation|slang|proverbs|synonyms?|etymolog\w*|orthographe|script|alphabet|kanji|hiragana|katakana|characters|calligraphy|handwriting|writing|write|composition|correspondence|letters|essays?` +
	`|stories|story|tales|short stories|nouvelles|histoires|contes|readers?|reader s|novels?|poems?|poetry|poesie|literature|litterature|drama|plays|songs|bible|testament greek reader|prayer ?book|hymns` +
	`|teaching|teachers?|teacher s|how to teach|tesol|tefl|acquisition|learners|second language|linguist\w*|linguistics|history|histoire|culture|people|politics|society|structure of|sociolinguist\w*|bilingual\w*|translation|translated|programming` +
	`|cookbook|cook|cooking|cuisine|recipes|kitchen|food|wine|gardens?|gardening|art|architecture|design|embroidery|knitting|joinery|furniture|guitar|piano|violin|massage|shorthand|swimming|yoga|boxing|drawing|painting|paint|dress|toilet|revolution|war|empire|lessons with|business english|better english|plain english|good english|effective|resume|exam|toefl|ielts|toeic|literacy|speaking world|billiards|checkers|horn|bulldogs?|shepherds?|terriers?|spaniels?|cats?|dogs?|riding|horses?) `)

// CourseReason returns why the version switched on in Course drops the work, or "". The build asks after
// the groups themselves (Classify), so what they drop already is not counted here.
func CourseReason(r *Rec) string {
	if r.NoCourse {
		return ""
	}
	switch Course {
	case "a":
		return guardedLanguage(r)
	case "b":
		return courseReason(r)
	}
	return ""
}

// guardedLanguage: Classify with the group "language" alone, without the condition plainRe.
func guardedLanguage(r *Rec) string {
	v := view(r)
	if novelRe.MatchString(v.T) {
		return ""
	}
	for _, g := range Groups {
		if g.Name == "language" {
			return groupReason(g, r, v, true)
		}
	}
	return ""
}

func courseReason(r *Rec) string {
	v := view(r)
	if v.Fic || novelRe.MatchString(v.T) || fanNot.MatchString(v.T) || cookCraft(r, v) || !langName.MatchString(v.T) || courseNot.MatchString(v.T) {
		return ""
	}
	known := ""
	if m := courseSeries.FindString(v.T + "| " + fold(strings.Join(r.Series, " | ")) + "| " + fold(strings.Join(v.Pubs, " | "))); m != "" {
		known = "series " + strings.TrimSpace(m)
	} else if m := courseHead.FindString(v.S); m != "" {
		known = "heading " + strings.TrimSpace(m)
	}
	strong := strings.TrimSpace(courseStrong.FindString("| " + fold(strings.Join(r.Series, " | ")) + "| " + fold(strings.Join(v.Pubs, " | "))))
	phrase := ""
	for _, s := range segments(r) {
		if m := coursePhrase.FindString(s); m != "" {
			phrase = strings.TrimSpace(m)
			break
		}
	}
	// at least half of the edition titles must name a language and none may be a reference book
	n, book := 0, false
	for _, t := range r.EdTitles {
		if f := fold(t); langName.MatchString(f) && !courseNot.MatchString(f) {
			n++
		} else if strings.Contains(f, " comprehensive grammar ") || strings.Contains(f, " dictionary ") {
			book = true // "Korean" holds editions of "Korean: a comprehensive grammar"
		}
	}
	if 2*n < len(r.EdTitles) {
		return ""
	}
	switch {
	case phrase != "" && (known != "" || anyGenre(courseGenre, r) || len(r.Genres) == 0):
		return "course:" + phrase
	case courseOnly.MatchString(v.Main) && strong != "" && !book:
		return "course:" + strings.TrimSpace(v.Main) + " + series " + strong
	case known != "" && courseBare.MatchString(v.Main):
		return "course:" + strings.TrimSpace(v.Main) + " + " + known
	}
	return ""
}

var courseGenre = regexp.MustCompile(`^(?:Language & Words|Education|Children's Nonfiction)$`)
