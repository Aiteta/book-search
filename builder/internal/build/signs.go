package build

// Round 5: the switches of the drop rules (drops_narrow, drops_guarded, textbook_two, exam_wide) and the staged signs
// the textbook rule reads.

import (
	"fmt"
	"os"

	"github.com/Aiteta/book-search/builder/internal/rules/groups"
	"github.com/Aiteta/book-search/builder/internal/stage"
)

// dropSigns: what the textbook rule reads besides the candidates (stage.StageSigns).
type dropSigns struct {
	edn  map[uint32]uint8 // edition id -> number of its printed edition statement ("5th ed." = 5)
	comp map[string]int   // title key -> works that are a solutions manual, study guide, ... for it
}

// setDropRules sets the group package's switches from the rule list, and loads the signs when the
// textbook rule is on.
func setDropRules(c *Config) (*dropSigns, error) {
	groups.Narrow, groups.Guarded = c.on("drops_narrow"), c.on("drops_guarded")
	groups.Textbooks, groups.ExamWide = c.textbooks(), c.on("exam_wide")
	groups.TextbookWide, groups.TextbookGuarded = c.on("textbook_wide") || c.on("textbook_guarded"), c.on("textbook_guarded")
	groups.TextbookFixed = c.on("textbook_fixed")
	if !groups.Textbooks {
		return nil, nil
	}
	return loadSigns(c)
}

// signsPath: <scratch>/signs.db, or the file named by OLB_SIGNS (to share one between scratch folders).
func signsPath(c *Config) string {
	if p := os.Getenv("OLB_SIGNS"); p != "" {
		return p
	}
	return c.path(stage.SignsFile)
}

func loadSigns(c *Config) (*dropSigns, error) {
	p := signsPath(c)
	if _, err := os.Stat(p); err != nil {
		return nil, fmt.Errorf("the rule %s needs %s, which is missing. The stage step makes it; for a scratch folder "+
			"staged before round 5 run: textsigns -editions <root>/dumps/%s/ol_dump_editions_%s.txt.gz -out %s "+
			"(or switch the rule off with -rules default,-%s)", pickRule(c, textbookRules), p, c.Date, c.Date, c.path(stage.SignsFile), pickRule(c, textbookRules))
	}
	db, err := stage.OpenRO(p)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	s := &dropSigns{edn: map[uint32]uint8{}, comp: map[string]int{}}
	rows, err := db.Query("select id, n from edn")
	if err != nil {
		return nil, fmt.Errorf("%s is not a signs file: %w", p, err)
	}
	defer rows.Close()
	for rows.Next() {
		var i uint32
		var n uint8
		if err := rows.Scan(&i, &n); err != nil {
			return nil, err
		}
		s.edn[i] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = db.Query("select k, n from comp")
	if err != nil {
		return nil, fmt.Errorf("%s is not a signs file: %w", p, err)
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		s.comp[k] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(s.edn) == 0 || len(s.comp) == 0 {
		return nil, fmt.Errorf("%s is empty: %d numbered editions, %d companion titles", p, len(s.edn), len(s.comp))
	}
	c.Logf("  textbook signs: %d numbered editions, %d companion titles (%s)", len(s.edn), len(s.comp), p)
	return s, nil
}

// classify: the 13 groups and the approved ones, then the added exam patterns, then the textbook rule.
// Measured-only groups never drop.
func classify(r *groups.Rec) (string, string) {
	if n, why := groups.Classify(r); n != "" && !groups.IsReport(n) {
		return n, why
	}
	if why := groups.CourseReason(r); why != "" {
		return "language", why
	}
	if why := groups.ExamReason(r); why != "" {
		return "examprep", why
	}
	if why := groups.TextbookReason(r); why != "" {
		return "textbook", why
	}
	return "", ""
}
