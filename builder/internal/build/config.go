// Package build turns the staged dumps into the lookup files.
package build

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/rules/groups"
)

// Config is shared by every step.
type Config struct {
	Root, Date, Scratch, Out string
	MaxYear, DumpYear        int
	CandN                    int
	Tiers                    []int
	Rules                    map[string]bool // switched-on rules (ParseRules)
	RefCut                   int             // omnibus_ref_cut (N_ref), spec §2.4
	ChecksFile               string          // optional checks.local.tsv
	ISBNWorkIndex            bool            // add an isbn(work) index to the tier files
	GoldenFile               string          // golden_cases.tsv ("" = none)
	Logf                     func(string, ...any)
}

// DefaultRefCut is N_ref: the 256 MB tier size the omnibus research measured (spec §2.4).
const DefaultRefCut = 685036

// DefaultRules: guides, omnibus, parts, the approved group tier, display switch, memoir fold.
// Fix round 1 adds nonbook, copycat, same_book, french_display, genre_order and audience_majority.
// Fix round 2 adds empty_record and genre_fix; fix round 3 adds title_fix. Round 5 adds the winners of
// its blind tests: the group tiers measure and new in the version drops_guarded, textbook_two,
// exam_wide and copies_title; the volumes the owner keeps (keep_list), the years checked by hand
// (hand_years, both rows of data/work_overrides.tsv) and graphic_form. The second blind tests add
// title_merge2, stories_wide_fixed, year_dates2 and year_second; the reading of the combined trial adds
// textbook_fixed (repairs of textbook_two; off = the tested rule) and four data repairs (repairs.go);
// the check of that trial adds outline_press (outlines.go); the blind tests own-a and own-b add lang_b and
// study_b (owner.go): beginner language courses and books about one single novel, play or poem go. The owner's decision that all textbooks go puts
// textbook_guarded in the place of textbook_two and adds textbook_rest. (Its blind test, course-books, named no
// winner: see research/round5/all-textbooks/RESULT.md.) exempt_list (exempt.go) puts back by hand what lang_b and
// study_b take wrongly.
const DefaultRules = Round4Rules + ",measure,new,drops_guarded,textbook_guarded,textbook_rest,exam_wide,copies_title,keep_list,hand_years,graphic_form" +
	",title_merge2,stories_wide_fixed,year_dates2,year_second,textbook_fixed,isbn_release,comic_subject,school_edition,drop_list,outline_press,lang_b,study_b,exempt_list"

// Round4Rules is the default before round 5 ("round4" in -rules).
const Round4Rules = "guides,omnibus,parts,approved,display_switch,memoir_as_biography,nonbook,copycat,same_book,french_display,genre_order,audience_majority,empty_record,genre_fix,title_fix"

// ParseRules expands a -rules value: rule names, tier names (approved, measure, new), "default", "round4",
// and "-name" to switch one off.
func ParseRules(s string) (map[string]bool, error) {
	on := map[string]bool{}
	tier := func(t string) []string {
		var out []string
		for _, g := range groups.Groups {
			if g.Tier == t && !g.Report {
				out = append(out, g.Name)
			}
		}
		switch t {
		case "approved":
			out = append(out, "junk")
		case "new":
			out = append(out, "microform")
		}
		return out
	}
	known := map[string]bool{"guides": true, "omnibus": true, "parts": true, "display_switch": true, "memoir_as_biography": true,
		"nonbook": true, "copycat": true, "same_book": true, "french_display": true, "genre_order": true, "audience_majority": true,
		"empty_record": true, "genre_fix": true, "title_fix": true,
		"textbook_two": true, "exam_wide": true, "copies_title": true, "keep_list": true, "hand_years": true, "graphic_form": true,
		"textbook_rest": true, "textbook_fixed": true, "isbn_release": true, "comic_subject": true, "school_edition": true, "drop_list": true, "outline_press": true, "exempt_list": true,
		"title_merge": true, "title_merge2": true,
		"year_dates": true, "year_dates2": true, "year_round": true, "year_recount": true, "year_second": true}
	for _, set := range oneOf { // round 5; at most one of a set, stories_wide_fixed by default
		for _, r := range set {
			known[r] = true
		}
	}
	for _, n := range groups.Names() {
		known[n] = true
	}
	var apply func(tok string, v bool) error
	apply = func(tok string, v bool) error {
		switch tok {
		case "":
			return nil
		case "default", "round4":
			for _, x := range strings.Split(map[string]string{"default": DefaultRules, "round4": Round4Rules}[tok], ",") {
				apply(x, v)
			}
		case "approved", "measure", "new":
			for _, x := range tier(tok) {
				on[x] = v
			}
		default:
			if !known[tok] {
				return fmt.Errorf("unknown rule %q", tok)
			}
			on[tok] = v
		}
		return nil
	}
	for _, t := range strings.Split(s, ",") {
		t = strings.TrimSpace(t)
		v := true
		if strings.HasPrefix(t, "-") {
			t, v = t[1:], false
		}
		if err := apply(t, v); err != nil {
			return nil, err
		}
	}
	for k, v := range on {
		if !v {
			delete(on, k)
		}
	}
	if err := checkOneOf(on); err != nil {
		return nil, err
	}
	return on, nil
}

// RulesString lists the switched-on rules, sorted.
func RulesString(on map[string]bool) string {
	var out []string
	for k := range on {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// TierName is the dated base name of a tier's file.
func TierName(date string, mb int) string {
	if mb >= 1000 && mb%1000 == 0 {
		return fmt.Sprintf("openlibrary-%s-%dgb", date, mb/1000)
	}
	if mb >= 1024 && mb%1024 == 0 {
		return fmt.Sprintf("openlibrary-%s-%dgb", date, mb/1024)
	}
	return fmt.Sprintf("openlibrary-%s-%dmb", date, mb)
}

func (c *Config) path(name string) string { return filepath.Join(c.Scratch, name) }
func (c *Config) on(rule string) bool     { return c.Rules[rule] }

// textbooks: one of the three textbook rules is on (textbookRules, at most one).
func (c *Config) textbooks() bool { return pickRule(c, textbookRules) != "" }
