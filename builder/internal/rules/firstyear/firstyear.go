// Package firstyear is the reference implementation of the proposed first-published-year rule
// (research/display/years-ids, spec "F+"). It is written to be copied into the builder
// (internal/build); it uses the standard library only. The golden cases in
// ../../golden_years.tsv are its tests.
package firstyear

import (
	"regexp"
	"strconv"
	"strings"
)

// Constants of the rule.
const (
	AncientBefore = 1450 // a first author who died before printing: the year is that death year
	PrintFrom     = 1450 // earliest edition year accepted
	BornGap       = 10   // no edition before the earliest display author's birth + 10
	OldRecord     = 1970 // a record dated before this without an ISBN is an old catalogue record
	EarlySource   = 1700 // a marc/ia record dated before this is trusted without the title check (old spellings)
	ISBNFrom      = 1966 // an ISBN on an edition dated before this is anachronic
	Window        = 0    // a year y is supported by votes dated y..y+Window (0: the same year; was 1)
	Support       = 2    // editions needed inside the window
)

// SolidSupport (fix round 1): a supported year needs at least one "solid" vote: an edition with an
// ISBN or a library/scan source record, a BnF year, or an old record (before OldRecord, when records
// rarely had ISBNs). Two modern records with neither ISBN nor source (user-typed junk such as the 2001
// "Ohio" and "Frennii Fizbear" records of The Silver Eyes, or the 2012 pair of It Ends With Us) no longer
// make a year supported. When no year has solid support, the rule falls back to plain support, so a work
// known only from weak records keeps its round-4 year. Switch it off to get the frozen spec rule.
var SolidSupport = true

// LoneGuard (fix round 2): a trusted year with no support of its own may come before the earliest
// supported year S by more than LoneGap years only when something backs it: it is a library
// catalogue record (a "marc:" source, not a scan or a trade feed) dated other than the placeholder
// 1900, a BnF year, or another record (any language, trusted or not) dated within LoneNear years of
// it and is itself a catalogue record or has an ISBN that fits its year. Without it one stray record set the year decades early on popular books: Slaughterhouse-Five
// 1956 (an "ia:" scan of a later printing), Atlas Shrugged 1920 ("1920s", publisher "unknown"),
// Wonder 2001 (a trade-feed record). The Lord of the Rings 1954 (Allen & Unwin, a Library of
// Congress record) stays.
var LoneGuard = true

const (
	LoneGap         = 3    // a lone trusted year this close to S needs no backing
	LoneNear        = 2    // another record within this many years backs it
	PlaceholderYear = 1900 // a catalogue year often typed for "unknown"
)

// MaxYear is DumpYear + 1 (clean.Year's upper bound); the builder sets it from the dump date.
var MaxYear = 2027

// Edition is one edition of any member of the group, in ANY language (round 3 staged only eng,
// fre and no-language editions; the rule needs all of them).
type Edition struct {
	Year       int  // clean.Year of publish_date; 0 = undated (ignored)
	Source     bool // source_records has a "marc:" or "ia:" entry (library or scanned record)
	ISBN       bool // has at least one ISBN
	Anachronic bool // Anachronic(Year, isbns)
	Scan       bool // fix round 2: its source records are scans or trade feeds only (no "marc:"); see LoneGuard
	Other      bool // round 5: in a language other than English and French, often the original (Options.Second)
	Undated    bool // round 5: its library record gives no definite year (Options.Dates)
	TitleMatch bool // TitleMatch(dedupe.MainKey(edition title), main key of any member title), or, if the
	// group is not known at staging time, of the edition's own work title (changes 94 of 92,125 top-100k years)
}

// Input is everything the rule needs for one OL work group.
type Input struct {
	Editions []Edition
	BnF      []int // years of matched BnF records whose MainKey equals the group's main key (only 1450..MaxYear count)
	Born     int   // earliest birth year over the display authors (negative = BCE)
	HasBorn  bool
	Died     int // death year of the FIRST display author (negative = BCE)
	HasDied  bool
}

// Kind says where the year came from; the API can expose it.
type Kind string

const (
	KindAncient     Kind = "ancient"     // first author's death year (composition before printing)
	KindEditions    Kind = "editions"    // supported or trusted edition year
	KindUnsupported Kind = "unsupported" // no year has two editions: the earliest edition
	KindFallback    Kind = "fallback"    // no edition inside [born+10, dump year]
	KindNone        Kind = "none"
)

// Options are the round-5 additions, all off in the shipped rule.
type Options struct {
	Dates  bool // editions marked Undated do not count
	Round  bool // round years up to 1900 need support (roundOK)
	Second bool // typed records and scans without an ISBN need a second source (pile)
}

// Constants of the round-5 additions.
const (
	RoundUntil = 1900 // round years up to here are checked (Options.Round)
	RoundNear  = 3    // the next dated edition this close backs a round year
	RoundLib   = 3    // so do this many library or scan records (not for 1800: "18--" is the commonest placeholder)
	PileMin    = 5    // editions of the first edition's year (Options.Second), at least
	PileTimes  = 3    // and this many times the editions of the weak year
)

// Year applies the rule. dumpYear is the dump's year (2026 for the 2026-11-30 dump).
func Year(in Input, dumpYear int) (int, Kind) { return YearOpt(in, dumpYear, Options{}) }

// YearOpt is Year with the round-5 additions.
func YearOpt(in Input, dumpYear int, o Options) (int, Kind) {
	if in.HasDied && in.Died < AncientBefore {
		if in.Died == 0 { // there is no year 0 (and 0 means "no year" to callers): astronomical 0 = 1 BCE
			return -1, KindAncient
		}
		return in.Died, KindAncient
	}
	lo := PrintFrom
	if in.HasBorn && in.Born+BornGap > lo {
		lo = in.Born + BornGap
	}
	type vote struct {
		y       int
		trusted bool
		solid   bool
		catalog bool // a library catalogue record or a BnF year (LoneGuard)
		backer  bool // can back a lone year: catalog, or an ISBN that fits its year
		source  bool // a library or scan record, or a BnF year
		library bool // a library record or a BnF year
		sure    bool // a second source is not needed (Options.Second): library, or a scanned book with an ISBN that fits its year
	}
	var votes []vote
	for _, e := range in.Editions {
		if o.Dates && e.Undated {
			continue
		}
		if e.Year >= lo && e.Year <= dumpYear {
			t := (e.TitleMatch || (e.Source && e.Year < EarlySource)) && !e.Anachronic && (e.Source || (e.Year < OldRecord && !e.ISBN))
			solid := e.Source || e.ISBN && !e.Anachronic || e.Year < OldRecord
			cat := e.Source && !e.Scan && e.Year != PlaceholderYear
			votes = append(votes, vote{e.Year, t, solid, cat, cat || e.ISBN && !e.Anachronic, e.Source, e.Source && !e.Scan,
				e.Other || e.Source && (!e.Scan || e.ISBN && !e.Anachronic)})
		}
	}
	for _, y := range in.BnF {
		if y >= lo && y <= dumpYear {
			votes = append(votes, vote{y, true, true, true, true, true, true, true})
		}
	}
	if len(votes) == 0 && o.Dates { // nothing but undated records: their year is better than none
		o.Dates = false
		return YearOpt(in, dumpYear, o)
	}
	if o.Round {
		var ys []int
		n := map[int]int{}
		for _, v := range votes {
			if v.source {
				n[v.y]++
			}
			ys = append(ys, v.y)
		}
		var keep []vote
		for _, v := range votes {
			if v.y > RoundUntil || v.y%100 != 0 || roundOK(v.y, n[v.y], ys) {
				keep = append(keep, v)
			}
		}
		if len(keep) > 0 {
			votes = keep
		}
	}
	if len(votes) == 0 {
		best := 0
		for _, e := range in.Editions {
			if e.Year > 0 && e.Year <= MaxYear && (best == 0 || e.Year < best) {
				best = e.Year
			}
		}
		for _, y := range in.BnF {
			if y >= PrintFrom && y <= MaxYear && (best == 0 || y < best) {
				best = y
			}
		}
		if best == 0 {
			return 0, KindNone
		}
		return best, KindFallback
	}
	choose := func(votes []vote) (int, Kind) {
		count := map[int]int{}
		solidN := map[int]int{}
		first := votes[0].y
		for _, v := range votes {
			count[v.y]++
			if v.solid {
				solidN[v.y]++
			}
			if v.y < first {
				first = v.y
			}
		}
		supported := func(y int, needSolid bool) bool {
			n, s := 0, 0
			for d := 0; d <= Window; d++ {
				n += count[y+d]
				s += solidN[y+d]
			}
			return n >= Support && (!needSolid || s > 0)
		}
		// backed: the vote is a catalogue record or a BnF year, or another record within LoneNear years
		// is one or has an ISBN that fits its year (two bare records do not back each other: The
		// Mammoth Hunters "1958" and "1960")
		backed := func(i int) bool {
			if votes[i].catalog {
				return true
			}
			for j, v := range votes {
				if j != i && v.backer && v.y >= votes[i].y-LoneNear && v.y <= votes[i].y+LoneNear {
					return true
				}
			}
			return false
		}
		// lifetime (fix round 3): the earliest supported year S comes after the first author's death,
		// so every supported edition is posthumous, and the lone year falls within the author's life:
		// the first edition is then usually the lone old record (Usher 1839 against 1900; The Raven 1845,
		// The Brothers Karamazov 1880, The Magic Faraway Tree 1943 against 1978)
		lifetime := func(y, S int) bool {
			return in.HasDied && S > in.Died && y <= in.Died && y != PlaceholderYear
		}
		pick := func(needSolid bool) (int, bool) {
			best, anySupported, S := 0, false, 0
			for _, v := range votes {
				if supported(v.y, needSolid) {
					anySupported = true
					if S == 0 || v.y < S {
						S = v.y
					}
				}
			}
			for i, v := range votes {
				sup := supported(v.y, needSolid)
				ok := sup || v.trusted
				if ok && !sup && LoneGuard && S > 0 && v.y < S-LoneGap && !backed(i) && !lifetime(v.y, S) {
					ok = false
				}
				if ok && (best == 0 || v.y < best) {
					best = v.y
				}
			}
			return best, anySupported
		}
		best, anySupported := 0, false
		if SolidSupport {
			best, anySupported = pick(true)
		}
		if !anySupported {
			best, anySupported = pick(false)
		}
		if !anySupported {
			return first, KindUnsupported // trusted years only count when some year is supported
		}
		return best, KindEditions
	}
	y, k := choose(votes)
	for o.Second {
		n, sure, all := 0, 0, map[int][2]int{} // year -> editions, library records
		for _, v := range votes {
			c := all[v.y]
			c[0]++
			if v.library {
				c[1]++
			}
			all[v.y] = c
			if v.y == y && v.sure {
				sure++
			}
		}
		n = all[y][0]
		if sure > 0 || !pile(y, n, all) {
			break
		}
		var keep []vote
		for _, v := range votes {
			if v.y != y {
				keep = append(keep, v)
			}
		}
		votes = keep
		y, k = choose(votes)
	}
	return y, k
}

// roundOK (Options.Round): a year ending in 00 is often a library's "18--" with the dashes lost. It
// counts when another edition is dated within RoundNear years after it; when RoundLib library or scan
// records carry it (not for 1800: "18--" is the commonest); or when no other edition is dated in that
// century, so that even "16--" would mean the 1600s (Much Ado About Nothing 1600, next edition 1734).
func roundOK(y, sourced int, years []int) bool {
	if y != 1800 && sourced >= RoundLib {
		return true
	}
	alone := true
	for _, x := range years {
		if x > y && x <= y+RoundNear {
			return true
		}
		if x > y && x < y+100 {
			alone = false
		}
	}
	return alone
}

// pile (Options.Second): the next dated year after y has a library record and many more editions than
// y: it is the book's real first edition. Catch-22 has two scans typed "1955" and fifteen records of
// 1961, with nothing in between.
func pile(y, n int, all map[int][2]int) bool {
	next := 0
	for x := range all {
		if x > y && (next == 0 || x < next) {
			next = x
		}
	}
	c := all[next]
	return next != 0 && c[1] > 0 && c[0] >= PileMin && c[0] >= PileTimes*n
}

// TitleMatch: main keys equal, or one is the other plus more words ("magic" ~ "magic a treatise"),
// or equal once spaces are removed ("box car children" ~ "boxcar children").
func TitleMatch(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b || strings.HasPrefix(a, b+" ") || strings.HasPrefix(b, a+" ") {
		return true
	}
	return strings.ReplaceAll(a, " ", "") == strings.ReplaceAll(b, " ", "")
}

// isbnRanges: ISBN-13 prefixes and the first year they can appear (one year of slack below).
var isbnRanges = []struct {
	prefix string
	from   int
}{{"9798", 2020}, {"97910", 2010}, {"97911", 2013}, {"97912", 2018}}

// Anachronic reports an ISBN that cannot be on an edition of that year: any ISBN before 1966,
// 979-8 before 2019, 979-10 before 2009, 979-11 before 2012, 979-12 before 2017.
func Anachronic(year int, isbns []string) bool {
	if len(isbns) == 0 {
		return false
	}
	if year < ISBNFrom {
		return true
	}
	for _, x := range isbns {
		for _, r := range isbnRanges {
			if strings.HasPrefix(x, r.prefix) && year < r.from-1 {
				return true
			}
		}
	}
	return false
}

var (
	centuryRe = regexp.MustCompile(`(?i)\bcentury\b|\bsi[eè]cle\b`)
	bceRe     = regexp.MustCompile(`(?i)\b(b\.?\s?c\.?\s?e?\.?|bce|av\.? j\.?-?c\.?|avant j|a\.\s?c\.|a\.\s?chr\.|v\.\s?chr\.)`)
	eraRe     = regexp.MustCompile(`(?i)^\s*(b\.?\s?c|bce|a\.?\s?d|ce\b|av)`)
	digitsRe  = regexp.MustCompile(`\d+`)
)

// ParseLifeYear reads an OL birth_date/death_date string. BCE markers give a negative year.
// The year is the first run of 3-4 digits, or of 1-2 digits followed by an era marker
// ("17 CE", "43 BCE"). Century strings give no year.
func ParseLifeYear(s string) (int, bool) {
	if s == "" || centuryRe.MatchString(s) {
		return 0, false
	}
	neg := bceRe.MatchString(s)
	for _, m := range digitsRe.FindAllStringIndex(s, -1) {
		g := s[m[0]:m[1]]
		if len(g) > 4 {
			continue
		}
		if len(g) >= 3 || eraRe.MatchString(s[m[1]:]) {
			y, _ := strconv.Atoi(g)
			if neg {
				y = -y
			}
			return y, true
		}
	}
	return 0, false
}

// CenturyMid is the middle of the century that contains a Wikidata century-precision year:
// +0300 -> 250, -0800 -> -750, +0050 -> 50 (never 0).
func CenturyMid(y int) int {
	a := y
	if a < 0 {
		a = -a
	}
	m := (a+99)/100*100 - 50
	if y < 0 {
		return -m
	}
	return m
}

// LifeYear combines Wikidata and Open Library for one birth or death year. Wikidata (P569/P570,
// negative = BCE) wins when its precision is a decade or better (>= 8). With century precision
// (< 8) the OL string wins when it parses, else the century's middle (+0300 -> 250, -0800 -> -750).
// stagedBorn is the builder's current birth year (stage/works.go), used for births only.
func LifeYear(wdYear, wdPrec int, hasWD bool, ol string, stagedBorn int) (int, bool) {
	if hasWD {
		if wdPrec >= 8 {
			return wdYear, true
		}
		if y, ok := ParseLifeYear(ol); ok {
			return y, true
		}
		return CenturyMid(wdYear), true
	}
	if ol != "" {
		return ParseLifeYear(ol)
	}
	if stagedBorn != 0 {
		return stagedBorn, true
	}
	return 0, false
}
