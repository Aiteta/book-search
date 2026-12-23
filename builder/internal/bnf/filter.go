package bnf

import (
	"strings"
	"unicode"
)

// ReadingClasses are the BNF classification (686) codes of books people read for pleasure or
// general interest. Taken from research/web/11-scripts/retro_subset.py. Law (340), public
// administration (350), engineering, industry, textbooks-heavy classes and "AE" are left out.
var ReadingClasses = set("800 801 802 803 804 805 809 920 910 900 930 940 944 " +
	"100 130 150 200 220 290 300 320 330 360 370 390 400 500 520 570 580 590 610 640 " +
	"700 720 730 740 750 760 770 780 790 791 792 793 796")

// ClassLabels is the BnF "Cadre de classement – Livres" (2008), plus the codes seen in the files
// that the 2008 list lacks.
var ClassLabels = map[string]string{
	"000": "Généralités", "004": "Informatique", "010": "Bibliographie", "020": "Sciences de l'information",
	"030": "Encyclopédies générales", "060": "Organisations à vocation savante", "070": "Presse et édition",
	"090": "Bibliophilie", "100": "Philosophie", "130": "Esotérisme", "150": "Psychologie, psychanalyse",
	"200": "Religion", "220": "Bible, judaïsme, christianisme", "290": "Islam, religions orientales, autres",
	"300": "Sciences sociales", "320": "Sciences politiques", "330": "Economie", "340": "Droit",
	"350": "Administration publique", "355": "Art et science militaires", "360": "Problèmes et services sociaux",
	"370": "Education et enseignement", "380": "Commerce, communication, transports",
	"390": "Ethnologie, folklore", "400": "Langues et linguistique", "500": "Sciences (généralités)",
	"510": "Mathématiques", "520": "Astronomie", "530": "Physique", "540": "Chimie", "550": "Sciences de la Terre",
	"560": "Paléontologie", "570": "Sciences de la vie", "580": "Botanique", "590": "Zoologie",
	"600": "Sciences appliquées", "610": "Sciences médicales", "620": "Sciences de l'ingénieur",
	"630": "Agriculture, élevage", "640": "Economie domestique, hôtellerie", "650": "Gestion d'entreprise",
	"660": "Génie chimique", "670": "Industries", "680": "Métiers divers", "690": "Bâtiment",
	"700": "Arts", "710": "Urbanisme", "720": "Architecture", "730": "Arts plastiques", "740": "Dessin, arts décoratifs",
	"750": "Peinture", "760": "Arts graphiques", "770": "Photographie", "780": "Musique", "790": "Spectacles et loisirs",
	"791": "Audiovisuel", "792": "Représentations scéniques", "793": "Jeux", "796": "Sports",
	"800": "Histoire et critique littéraires", "801": "Poésie", "802": "Théâtre", "803": "Romans et fiction",
	"804": "Essais littéraires", "805": "Bandes dessinées", "809": "Littérature pour la jeunesse",
	"900": "Histoire et géographie", "910": "Géographie, tourisme, voyages", "920": "Biographies et généalogie",
	"930": "Préhistoire et histoire ancienne", "940": "Histoire (sauf la France)", "944": "Histoire de la France",
	"AE": "(not in the 2008 list; very likely auto-édition)",
}

// SelfPublishing lists imprints of self-publishing, print-on-demand and pay-to-publish services,
// compared after Key() normalisation against the publisher (214/210 $c). The evidence for each
// is in builder/internal/bnf/REPORT.md (share of their records that the BnF itself classes "AE").
var SelfPublishing = []string{
	"bod books on demand", "books on demand", "librinova", "edilivre", "le lys bleu",
	"publishroom", "independently published", "amazon", "kdp", "createspace",
	"les editions du net", "societe des ecrivains", "thebookedition", "atramenta",
	"publibook", "editions baudelaire", "sydney laurent", "verone editions",
	"vfb editions", "coolibri", "le manuscrit", "nombre7", "spinelle",
	// Added from the 2025-26 data: 70-100% of their records are classed AE by the BnF.
	"editions du pantheon", "dashbook", "editions amalthee", "jets d encre", "les 3 colonnes",
	"editions persee", "editions maia", "les presses du midi",
}

// IsSelfPublished reports whether publisher matches the self-publishing list.
func IsSelfPublished(publisher string) bool {
	k := Key(publisher)
	if k == "" {
		return false
	}
	for _, s := range SelfPublishing {
		if k == s || strings.HasPrefix(k, s+" ") || strings.HasSuffix(k, " "+s) || strings.Contains(k, " "+s+" ") {
			return true
		}
	}
	return false
}

// NormClass maps the older BnF classification codes onto the 2008 "Cadre de classement".
// Records catalogued before about 2001 use two-digit codes (83 novels, 81 poetry, 61 medicine …)
// and, about 1985-2006, 820-824 for literature. The mapping was inferred from samples of titles
// (see REPORT.md) and is not from a BnF reference: treat it as approximate.
func NormClass(c string) string {
	switch c {
	case "":
		return ""
	case "820", "82", "830":
		return "800" // literature, form not given
	case "821", "81":
		return "801"
	case "822":
		return "802"
	case "823", "83", "840":
		return "803"
	case "824", "84":
		return "804"
	case "80":
		return "400" // language textbooks and linguistics
	case "1", "10":
		return "100"
	case "2", "20":
		return "200"
	case "90", "93":
		return "900"
	}
	if len(c) == 2 && c[0] >= '1' && c[0] <= '9' && c[1] >= '0' && c[1] <= '9' {
		return c + "0" // 61 -> 610, 79 -> 790, 92 -> 920 …
	}
	return c
}

// IsReading reports a reading class, after NormClass.
func IsReading(class string) bool { return ReadingClasses[NormClass(class)] }

// DropReason returns why a French monograph is left out ("" = keep).
func DropReason(e *Edition) string {
	switch {
	case e.Class == "AE":
		return "class_AE"
	case IsSelfPublished(e.Publisher):
		return "self_publishing"
	}
	return ""
}

// Key lower-cases, strips accents and punctuation: "Éditions Baudelaire" -> "editions baudelaire".
func Key(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		if f, ok := fold[r]; ok {
			r = f
		}
		switch {
		case r == 'œ':
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteString("oe")
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		default:
			space = true
		}
	}
	return b.String()
}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, f := range strings.Fields(s) {
		m[f] = true
	}
	return m
}

// fold maps accented Latin letters to their base letter (enough for French, the standard library
// has no Unicode normaliser).
var fold = func() map[rune]rune {
	m := map[rune]rune{}
	for base, list := range map[rune]string{
		'a': "àáâãäåāăą", 'c': "çćĉċč", 'e': "èéêëēĕėęě", 'i': "ìíîïĩīĭįı", 'n': "ñńņň",
		'o': "òóôõöøōŏő", 'u': "ùúûüũūŭůűų", 'y': "ýÿŷ", 'z': "źżž", 's': "śŝşš", 'g': "ĝğġģ",
		'l': "ĺļľłŀ", 'r': "ŕŗř", 't': "ţťŧ", 'd': "ďđ",
	} {
		for _, r := range list {
			m[r] = base
		}
	}
	return m
}()
