package build

// Fix round 3: per-work overrides (data/work_overrides.tsv) for well-known books the dump cannot
// settle: translations with no translation_of, shared ISBN or shared title to join on, and years
// set by one misdated library record (a rule cannot tell Sphere "1980" from The Long Winter 1940).

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
)

//go:embed data/work_overrides.tsv
var workOverridesTSV string

// workOverride: one row. sw is the rule that must be on for the row to count: rows after a line
// "#switch <rule>" belong to that rule ("" = always, the rows of fix round 3), so a build without
// the round-5 rules gives the file it gave before.
type workOverride struct{ kind, key, value, sw string }

// on: every rule named in the switch line is on ("textbook_two+textbook_fixed").
func (o workOverride) on(c *Config) bool {
	for _, r := range strings.Split(o.sw, "+") {
		if !c.on(r) {
			return false
		}
	}
	return true
}

// overridesOn returns the rows whose rule is on.
func overridesOn(c *Config, ov []workOverride) []workOverride {
	var out []workOverride
	for _, o := range ov {
		if o.sw == "" || o.on(c) {
			out = append(out, o)
		}
	}
	return out
}

func parseWorkOverrides(s string) ([]workOverride, error) {
	var out []workOverride
	seen := map[string]bool{}
	sw := ""
	for _, line := range strings.Split(s, "\n") {
		if r, ok := strings.CutPrefix(line, "#switch "); ok {
			sw = strings.TrimSpace(r)
			if sw != "keep_list" && sw != "hand_years" && sw != "textbook_fixed" && sw != "drop_list" && sw != "textbook_two+textbook_fixed" && sw != "textbook_guarded" && sw != "exempt_list" {
				return nil, fmt.Errorf("work_overrides.tsv: unknown rule %q", line)
			}
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 3 {
			return nil, fmt.Errorf("work_overrides.tsv: bad line %q", line)
		}
		o := workOverride{f[0], f[1], f[2], sw}
		switch o.kind {
		case "same", "translation":
			if !workKeyOK(o.value) || o.key == o.value {
				return nil, fmt.Errorf("work_overrides.tsv: bad target %q", line)
			}
		case "year":
			if y, err := strconv.Atoi(o.value); err != nil || y < 1000 || y > 2100 {
				return nil, fmt.Errorf("work_overrides.tsv: bad year %q", line)
			}
		case "keep":
			if strings.TrimSpace(o.value) == "" || !strings.HasPrefix(o.key, "OL") {
				return nil, fmt.Errorf("work_overrides.tsv: a kept volume needs an OL key and its name %q", line)
			}
			if len(f) < 4 || !strings.Contains(f[3], "source:") {
				return nil, fmt.Errorf("work_overrides.tsv: a kept volume needs a reason and a source %q", line)
			}
		case "not_textbook", "drop": // repairs.go
			if len(f) < 4 || !strings.Contains(f[3], "source:") {
				return nil, fmt.Errorf("work_overrides.tsv: a drop, or a book kept from one, needs a reason and a source %q", line)
			}
			if o.kind == "drop" && o.value != "copycat" && o.value != "textbook" && o.value != "nonbook" {
				return nil, fmt.Errorf("work_overrides.tsv: a hand-set drop is counted under copycat, textbook or nonbook %q", line)
			}
		case "exempt", "isbn": // exempt.go
			if err := exemptRowOK(o, f); err != nil {
				return nil, fmt.Errorf("work_overrides.tsv: %v %q", err, line)
			}
		case "title":
			if strings.TrimSpace(o.value) == "" {
				return nil, fmt.Errorf("work_overrides.tsv: empty title %q", line)
			}
		default:
			return nil, fmt.Errorf("work_overrides.tsv: unknown kind %q", line)
		}
		id := o.kind + "|" + o.key
		if o.kind == "translation" {
			id = "same|" + o.key
		}
		if o.kind != "isbn" && !workKeyOK(o.key) || seen[id] {
			return nil, fmt.Errorf("work_overrides.tsv: bad or repeated key %q", line)
		}
		seen[id] = true
		out = append(out, o)
	}
	return out, nil
}

func workKeyOK(k string) bool {
	return strings.HasPrefix(k, "ark:/") || strings.HasPrefix(k, "OL") && strings.HasSuffix(k, "W")
}

// applyOverrides merges and dates the listed works (M11, after the same-book rules). A key also
// finds the work it was merged into. Works that are not candidates or were dropped are counted, not
// an error: another dump may lack them.
func applyOverrides(d *candData, final []*gRec, ov []workOverride) ([]*gRec, map[string]int, []string) {
	st := map[string]int{}
	var ex []string
	idx := map[string]*gRec{}
	pos := map[*gRec]int{}
	for i, g := range final {
		pos[g] = i
		if g.bnfOnly {
			idx[g.ark] = g
			continue
		}
		for _, m := range g.members {
			idx[fmt.Sprintf("OL%dW", d.ws[m].work)] = g
		}
		for _, a := range g.aliasKeys {
			idx[fmt.Sprintf("OL%dW", a)] = g
		}
	}
	for _, g := range final {
		if !g.bnfOnly { // a work's own key wins over an alias
			idx[fmt.Sprintf("OL%dW", g.ol)] = g
		}
	}
	find := func(k string) *gRec {
		g := idx[k]
		for g != nil && g.mergedTo != nil {
			g = g.mergedTo
		}
		if g == nil || g.drop != "" {
			return nil
		}
		return g
	}
	for _, o := range ov {
		if o.kind == "keep" || o.kind == "not_textbook" || o.kind == "drop" || o.kind == "exempt" || o.kind == "isbn" {
			continue // read before M5 (keep.go), by the drop rules (repairs.go, exempt.go)
		}
		g := find(o.key)
		if g == nil {
			st["key not in the file"]++
			continue
		}
		if o.kind == "title" {
			if g.dTitle != o.value {
				ex = append(ex, fmt.Sprintf("#%d %q: title -> %q", pos[g]+1, g.dTitle, o.value))
				g.dTitle, g.dSub = o.value, ""
				st["title set"]++
			}
			continue
		}
		if o.kind == "year" {
			y, _ := strconv.Atoi(o.value)
			g.yearSet = true
			if g.year != y {
				ex = append(ex, fmt.Sprintf("#%d %q: year %d -> %d", pos[g]+1, g.dTitle, g.year, y))
				g.year, g.yearKind = y, 0
				st["year set"]++
			} else {
				st["year already right"]++
			}
			continue
		}
		r := find(o.value)
		switch {
		case r == nil:
			st["target not in the file"]++
			continue
		case r == g:
			st["already one work"]++
			continue
		}
		mergeInto(d, r, g, o.kind == "translation")
		g.mergedTo = r
		g.dropReason = "same book as #" + fmt.Sprint(pos[r]+1) + " (override)"
		st["merged"]++
		ex = append(ex, fmt.Sprintf("#%d %q -> #%d %q", pos[g]+1, g.dTitle, pos[r]+1, r.dTitle))
	}
	kept := final[:0]
	for _, g := range final {
		if g.drop == "" {
			kept = append(kept, g)
		}
	}
	return kept, st, ex
}
