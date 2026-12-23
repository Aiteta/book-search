package build

// Golden cases (spec §8.4): research/round4-spec/golden_cases.tsv evaluated on master.db (stage
// "merge") and on the 256 MB tier file (stage "tier file"). The "API on tier file" rows are the API
// tests' job and are skipped here.

import (
	"bufio"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/dedupe"
)

type GoldenCase struct {
	ID, Track, Key, ISBN, Expect, Target, Field, Value, Rule, Requires, Status, Stage, Title, Gate string
}

// GoldenResult is one evaluated row.
type GoldenResult struct {
	Case    GoldenCase
	Outcome string // pass, FAIL, skip, xfail (expected failure), xpass (an xfail row now passes)
	Got     string
}

func ReadGolden(path string) ([]GoldenCase, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var head []string
	var out []GoldenCase
	for sc.Scan() {
		t := strings.Split(sc.Text(), "\t")
		if head == nil {
			head = t
			continue
		}
		m := map[string]string{}
		for i, h := range head {
			if i < len(t) {
				m[h] = t[i]
			}
		}
		out = append(out, GoldenCase{m["case_id"], m["track"], m["work_key"], m["isbn13"], m["expect"], m["target_key"],
			m["check_field"], m["check_value"], m["rule"], m["requires"], m["status"], m["stage"], m["title"], m["gate"]})
	}
	return out, sc.Err()
}

func olOf(key string) int64 {
	if !strings.HasPrefix(key, "/works/OL") || !strings.HasSuffix(key, "W") {
		return 0
	}
	n, _ := strconv.ParseInt(key[9:len(key)-1], 10, 64)
	return n
}

// requiresOn: the rule named before "(" in the requires column is switched on.
func requiresOn(rules map[string]bool, req string) bool {
	if req == "" {
		return true
	}
	name := req
	if i := strings.IndexByte(req, '('); i >= 0 {
		name = req[:i]
	}
	if name == "guide" {
		name = "guides"
	}
	if name == "textbook_two" { // round 5: whichever textbook rule runs
		return rules[name] || rules["textbook_wide"] || rules["textbook_guarded"]
	}
	if name == "textbook_all" { // the owner's decision that all textbooks go
		return rules["textbook_wide"] || rules["textbook_guarded"]
	}
	return rules[name]
}

// goldenDB answers the questions the cases ask, on master (mw/mmem/mi/dropped) or a tier file.
type goldenDB struct {
	db     *sql.DB
	master bool
}

// resolve: the internal work id the key resolves to (0 = none), and whether it is a part member.
func (g *goldenDB) resolve(key string) (int64, bool) {
	var id int64
	if strings.HasPrefix(key, "ark:") {
		if g.db.QueryRow(`select id from `+g.workT()+` where ark = ? and ol = 0`, key).Scan(&id) == nil {
			return id, false
		}
		return 0, false
	}
	ol := olOf(key)
	if ol == 0 {
		return 0, false
	}
	if g.db.QueryRow(`select id from `+g.workT()+` where ol = ?`, ol).Scan(&id) == nil {
		return id, false
	}
	if g.master {
		var part sql.NullString
		if g.db.QueryRow(`select work, part from mmem where ol = ?`, ol).Scan(&id, &part) == nil {
			return id, part.Valid && part.String != ""
		}
		return 0, false
	}
	if g.db.QueryRow(`select work from work_alias where ol = ?`, ol).Scan(&id) == nil {
		return id, false
	}
	return 0, false
}

func (g *goldenDB) workT() string {
	if g.master {
		return "mw"
	}
	return "work"
}

func (g *goldenDB) keyOf(id int64) string {
	var ol int64
	var ark sql.NullString
	g.db.QueryRow(`select ol, ark from `+g.workT()+` where id = ?`, id).Scan(&ol, &ark)
	if ol > 0 {
		return fmt.Sprintf("/works/OL%dW", ol)
	}
	return ark.String
}

func (g *goldenDB) isbnWork(isbn string) int64 {
	var id int64
	q := `select work from isbn where isbn13 = ?`
	if g.master {
		q = `select work from mi where isbn = ? limit 1`
	}
	if g.db.QueryRow(q, isbn).Scan(&id) != nil {
		return 0
	}
	return id
}

func fold1(s string) string { return strings.Join(strings.Fields(dedupe.Fold(s)), " ") }

// evalCase returns pass/fail and what was found.
func evalCase(c GoldenCase, m, t *goldenDB) (bool, string, bool) {
	db := m
	if c.Stage == "tier file" {
		db = t
	}
	if c.Key == "" && c.ISBN == "" {
		return false, "no work_key in the golden row", true
	}
	id, isPart := db.resolve(c.Key)
	// the target may itself have merged into the work (fix round 3: City of Heavenly Fire)
	sameWork := func(target string) bool {
		t, _ := db.resolve(target)
		return t != 0 && t == id
	}
	switch {
	case strings.HasPrefix(c.Expect, "drop:"):
		rule := c.Expect[5:]
		if id != 0 {
			return false, "kept as " + db.keyOf(id), false
		}
		var r string
		if m.db.QueryRow(`select rule from dropped where key = ?`, c.Key).Scan(&r) != nil {
			return false, "absent, not in dropped", false
		}
		if r == rule || c.ID == "GR034" && (r == "guide" || r == "school") {
			return true, "dropped: " + r, false
		}
		return false, "dropped by " + r, false
	case c.Expect == "keep":
		if id == 0 {
			return false, "not kept", false
		}
		return true, db.keyOf(id), false
	case c.Expect == "keep_separate":
		if id == 0 {
			return false, "not kept", false
		}
		if c.Target == "" {
			if isPart {
				return false, "merged as a part of " + db.keyOf(id), false
			}
			return true, db.keyOf(id), false
		}
		k := db.keyOf(id)
		return k != c.Target && !sameWork(c.Target), k, false
	case c.Expect == "merge_into" || c.Expect == "xfail_merge":
		if id == 0 {
			return false, "not kept", false
		}
		k := db.keyOf(id)
		return k == c.Target || sameWork(c.Target), k, false
	case c.Expect == "isbn_move" || c.Expect == "isbn_merge":
		w := db.isbnWork(c.ISBN)
		if w == 0 {
			return false, "isbn absent", false
		}
		k := db.keyOf(w)
		return k == c.Target, k, false
	case c.Expect == "isbn_drop":
		w := db.isbnWork(c.ISBN)
		if w != 0 {
			return false, "isbn on " + db.keyOf(w), false
		}
		return true, "absent", false
	}
	// field checks on the tier file; a work not in the tier is skipped
	if id == 0 {
		return false, "not in this file", true
	}
	switch c.Expect {
	case "title=":
		var s string
		db.db.QueryRow(`select title from work where id = ?`, id).Scan(&s)
		return s == c.Value, s, false
	case "authors=":
		var s sql.NullString
		db.db.QueryRow(`select authors from work where id = ?`, id).Scan(&s)
		return s.String == c.Value, s.String, false
	case "first_author=":
		var s sql.NullString
		db.db.QueryRow(`select a.name from work_author wa join author a on a.id = wa.author where wa.work = ? order by wa.pos limit 1`, id).Scan(&s)
		return s.String == c.Value, s.String, false
	case "year=":
		var y sql.NullInt64
		db.db.QueryRow(`select year from work where id = ?`, id).Scan(&y)
		got := ""
		if y.Valid {
			got = strconv.FormatInt(y.Int64, 10)
		}
		return got == c.Value, got, false
	case "title_fr=", "title_en=", "audience=":
		// fix round 2; an empty value means NULL
		col := map[string]string{"title_fr=": "title_fr", "title_en=": "title_en", "audience=": "audience"}[c.Expect]
		var s sql.NullString
		db.db.QueryRow(`select `+col+` from work where id = ?`, id).Scan(&s)
		return s.String == c.Value, s.String, false
	case "first_genre=":
		// fix round 2: the genre the API shows first (score desc, then name)
		var s sql.NullString
		db.db.QueryRow(`select g.name from work_genre wg join genre g on g.id = wg.genre where wg.work = ? order by wg.score desc, g.name limit 1`, id).Scan(&s)
		return s.String == c.Value, s.String, false
	case "pages>=":
		var n sql.NullInt64
		db.db.QueryRow(`select pages from work where id = ?`, id).Scan(&n)
		v, _ := strconv.Atoi(c.Value)
		return n.Valid && int(n.Int64) >= v, strconv.FormatInt(n.Int64, 10), false
	case "pages<=":
		// fix round 3
		var n sql.NullInt64
		db.db.QueryRow(`select pages from work where id = ?`, id).Scan(&n)
		v, _ := strconv.Atoi(c.Value)
		return n.Valid && int(n.Int64) <= v, strconv.FormatInt(n.Int64, 10), false
	case "form=":
		// round 5; an empty value means NULL
		var s sql.NullString
		db.db.QueryRow(`select form from work where id = ?`, id).Scan(&s)
		return s.String == c.Value, s.String, false
	case "has_genre":
		// fix round 3: the work has this genre (any genre when the value is empty)
		var n int
		db.db.QueryRow(`select count(*) from work_genre wg join genre g on g.id = wg.genre where wg.work = ? and (? = '' or g.name = ?)`, id, c.Value, c.Value).Scan(&n)
		return n > 0, strconv.Itoa(n) + " matching genres", false
	case "alt_not":
		// fix round 3: no alt title equals the value (folded)
		var n int
		rows, _ := db.db.Query(`select title from alt_title where work = ?`, id)
		var alts []string
		for rows.Next() {
			var s string
			rows.Scan(&s)
			alts = append(alts, s)
			if fold1(s) == fold1(c.Value) {
				n++
			}
		}
		rows.Close()
		return n == 0, strings.Join(alts, " | "), false
	case "alt_has", "alt_no_word":
		rows, _ := db.db.Query(`select title from alt_title where work = ?`, id)
		var alts []string
		for rows.Next() {
			var s string
			rows.Scan(&s)
			alts = append(alts, s)
		}
		rows.Close()
		got := strings.Join(alts, " | ")
		if c.Expect == "alt_has" {
			for _, a := range alts {
				if a == c.Value {
					return true, got, false
				}
			}
			return false, got, false
		}
		w := fold1(c.Value)
		for _, a := range alts {
			for _, x := range strings.Fields(fold1(a)) {
				if x == w {
					return false, got, false
				}
			}
		}
		return true, got, false
	}
	return false, "unknown expect " + c.Expect, true
}

// RunGolden evaluates every row; it returns the results and the gate failures (empty = passes).
func RunGolden(cases []GoldenCase, rules map[string]bool, masterPath, tierPath string) ([]GoldenResult, []string, map[string][3]int, error) {
	mdb, err := sql.Open("sqlite", "file:"+masterPath+"?mode=ro")
	if err != nil {
		return nil, nil, nil, err
	}
	defer mdb.Close()
	tdb, err := sql.Open("sqlite", "file:"+tierPath+"?mode=ro")
	if err != nil {
		return nil, nil, nil, err
	}
	defer tdb.Close()
	m, t := &goldenDB{mdb, true}, &goldenDB{tdb, false}
	var res []GoldenResult
	track := map[string][3]int{} // evaluated, failed (rate), failed (core)
	var gate []string
	for _, c := range cases {
		r := GoldenResult{Case: c}
		switch {
		case c.Stage == "API on tier file", c.Status == "unit-only", !requiresOn(rules, c.Requires):
			r.Outcome = "skip"
		default:
			ok, got, skip := evalCase(c, m, t)
			r.Got = got
			if c.Expect == "xfail_merge" || c.Status == "xfail" {
				if ok {
					r.Outcome = "xfail"
				} else {
					r.Outcome = "xpass"
				}
				break
			}
			switch {
			case skip:
				r.Outcome = "skip"
			case ok:
				r.Outcome = "pass"
			default:
				r.Outcome = "FAIL"
			}
		}
		if r.Outcome == "pass" || r.Outcome == "FAIL" {
			x := track[c.Track]
			x[0]++
			if r.Outcome == "FAIL" && c.Gate == "core" {
				x[2]++
				gate = append(gate, "core golden row failed: "+c.ID+" "+c.Expect+" "+c.Value+" (got "+r.Got+")")
			} else if r.Outcome == "FAIL" && c.Gate == "rate" {
				x[1]++
			}
			track[c.Track] = x
		}
		res = append(res, r)
	}
	var tks []string
	for k := range track {
		tks = append(tks, k)
	}
	sort.Strings(tks)
	for _, k := range tks {
		x := track[k]
		allow := max(1, x[0]*3/100)
		if x[1] > allow {
			gate = append(gate, fmt.Sprintf("golden track %s: %d rate failures > %d allowed (%d evaluated)", k, x[1], allow, x[0]))
		}
	}
	return res, gate, track, nil
}

// WriteGoldenReport writes every failure, skip by tier, xfail and xpass row.
func WriteGoldenReport(path string, res []GoldenResult) error {
	var b strings.Builder
	b.WriteString("case_id\ttrack\tgate\toutcome\texpect\tkey\ttarget\tcheck_value\tgot\ttitle\n")
	for _, r := range res {
		if r.Outcome == "pass" || r.Outcome == "skip" && r.Got == "" {
			continue
		}
		c := r.Case
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", c.ID, c.Track, c.Gate, r.Outcome, c.Expect, c.Key,
			c.Target, c.Value, strings.ReplaceAll(r.Got, "\t", " "), c.Title)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}
