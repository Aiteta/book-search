package parts

// The "one book sold in parts" merge (round-4 spec §4.1), ported from the frozen reference
// research/round4-spec/reference/parts/rule.go. The decision logic (parentOK, partOK, classic,
// pageEvidence, famPages, seriesYears, the named-volume and orphan rules) is copied unchanged;
// only the data loading changed: the builder fills one Work per dedupe group and calls Run.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Ed is one staged edition (English, French or untagged) of a group.
type Ed struct {
	Lang, Pages, Fm, Year int
	Title, Sub, Pub       string
}

// Work is one dedupe group as the parts pass sees it (rwork in the reference).
type Work struct {
	ID         int32 // rank (1 = most popular), candidate score order
	Title, Sub string
	Form       string // pre-score form
	Year       int    // yPre (F+ with the OL first author's dates)
	Edc        int    // edition count
	A1         int64  // OL first author id (0 = none)
	A1Name     string
	A1Alts     []string // OL alternate names and Wikidata names of the first author
	Born       int      // OL first author birth year (0 = unknown)
	Comics     bool     // pre-score genres 109-113 or form graphic (comic publishers are added by Run)
	Eds        []Ed

	mk, fl, vt, nk  string
	aks             []string
	mark            Mark
	interesting     bool
	nPub, nComicPub int
	nAdaptEd        int
	seriesNote      bool
	nEF             int
	edKey           map[string]int
	mEdKey          map[string]int
	mEdName         map[string]int
	ymin            int
	p50, p90, pn    int
}

// Decision is one emitted decision. Rule: "part" (merge into Parent), "named" (named volume is
// its own book: merge into Parent, R4), "orphan" (n/m set without a whole: merge into Parent = the
// set's first part, R5), "canon" (the R5 set's canonical part), "keep".
type Decision struct {
	ID, Parent int32
	Rule       string
	Reason     string
	Kind       string
	N, M       int
	Name       string
	Label      string // isbn.part label ("2/3", "tome 2", "part one")
}

// MarkOf exposes the part marker (after the series-note check) for callers.
func (w *Work) MarkOf() Mark { return w.mark }

type pcand struct {
	id  int32
	via string
}

// thresholds (see REPORT.md)
const (
	ownBookRatio = 20  // a named volume is its own book when that book ranks within 20x the parent
	pageRatio    = 1.6 // modern authors: the parent's long editions are >= 1.6x a part's pages
	minPartPages = 80
	classicBorn  = 1900
	lateBorn     = 1860 // 1860-1899: trail numbers need pages, omnibus tomes stay (verifier follow-up)
	omnibusPages = 900
)

// Run applies the rule to ws (ws[i].ID == i+1, rank order) and returns every decision.
func Run(ws []*Work, stats map[string]int) []Decision {
	at := func(id int32) *Work { return ws[id-1] }
	par(len(ws), func(i int) { // builder change (speed only): independent per-work keys on several cores
		w := ws[i]
		w.vt = volTag(w.Title, w.Sub)
		w.fl = flags(w.Title, w.Sub)
		w.mark = partMark(w.Title, w.Sub, "")
		if w.mark.Kind != "" && w.mark.Kind != "range" && !w.mark.Attached {
			w.seriesNote = true // "City of Bones : The Mortal Instruments Book 1": the book itself
			w.mark = Mark{}
		}
		w.mk = wkey(w.Title, w.mark)
		if nk := nameKeys(w.A1Name); len(nk) > 0 {
			w.nk = nk[0]
		} else if w.A1 != 0 {
			w.nk = fmt.Sprintf("a%d", w.A1)
		}
		if w.A1 != 0 {
			set := map[string]bool{}
			add := func(k string) {
				if k != "" && !set[k] {
					set[k] = true
					w.aks = append(w.aks, k)
				}
			}
			add(fmt.Sprintf("a%d", w.A1))
			for _, nm := range append([]string{w.A1Name}, w.A1Alts...) {
				for _, k := range nameKeys(nm) {
					add(k)
				}
			}
		}
	})
	partAuthors := map[string]bool{}
	for _, w := range ws {
		if w.mark.Kind != "" && w.mark.Kind != "range" {
			for _, k := range w.aks {
				partAuthors[k] = true
			}
		}
	}
	for _, w := range ws {
		for _, k := range w.aks {
			if partAuthors[k] {
				w.interesting = true
				break
			}
		}
	}
	// builder change (speed only): the per-work edition pass runs on several cores
	par(len(ws), func(i int) {
		if ws[i].interesting {
			loadEditions(ws[i])
		}
		ws[i].Eds = nil
	})
	idx := map[string][]pcand{}
	for _, w := range ws {
		if !w.interesting || !parentOK(w) {
			continue
		}
		eks := make([]string, 0, len(w.edKey))
		for ek := range w.edKey {
			eks = append(eks, ek)
		}
		sort.Strings(eks)
		for _, ak := range w.aks {
			idx[w.mk+"|"+ak] = append(idx[w.mk+"|"+ak], pcand{w.ID, "title"})
			for _, ek := range eks {
				c := w.edKey[ek]
				if w.mEdName[ek+"|"+w.mk] > 0 {
					continue
				}
				if ek != w.mk && (c >= 10 || c >= 2 && float64(c) >= 0.1*float64(w.nEF)) && !generic[ek] {
					idx[ek+"|"+ak] = append(idx[ek+"|"+ak], pcand{w.ID, "ed"})
				}
			}
		}
	}
	best := func(key string, aks []string, not ...int32) (int32, string) {
		var b int32
		via := ""
		for _, ak := range aks {
		outer:
			for _, c := range idx[key+"|"+ak] {
				for _, x := range not {
					if c.id == x {
						continue outer
					}
				}
				if b == 0 || c.id < b {
					b, via = c.id, c.via
				}
			}
		}
		return b, via
	}
	var out []Decision
	emit := func(p *Work, parent int32, rule, reason string) {
		out = append(out, Decision{ID: p.ID, Parent: parent, Rule: rule, Reason: reason, Kind: p.mark.Kind,
			N: p.mark.N, M: p.mark.M, Name: p.mark.Name, Label: label(p)})
	}
	for _, w := range ws {
		if w.seriesNote {
			stats["series note, not a part"]++
		}
	}
	type cand struct {
		p   *Work
		W   int32
		via string
	}
	var cands []cand
	seriesByYears := map[int32]bool{}
	fams := map[string][]*Work{}
	for _, p := range ws {
		if p.mark.Kind == "" || len(p.aks) == 0 {
			continue
		}
		switch {
		case p.mark.Kind == "range":
			stats["skip range (omnibus track)"]++
			continue
		case strings.Contains(p.fl, "g:") || strings.Contains(p.fl, "a:"):
			stats["skip guide/adaptation"]++
			continue
		case p.nAdaptEd > 0 && 2*p.nAdaptEd >= p.nEF:
			stats["skip guide/adaptation (edition titles)"]++
			continue
		case p.mk == "" || generic[p.mk] || len(p.mk) < 3:
			stats["skip generic title"]++
			continue
		}
		W, via := best(p.mk, p.aks, p.ID)
		if p.mark.Name != "" {
			nk := keyOf(p.mark.Name)
			if nk != "" && nk != p.mk && !generic[nk] {
				if W2, _ := best(nk, p.aks, p.ID, W); W2 > 0 && int(W2) <= ownBookRatio*minRank(W, p.ID) && !at(W2).Comics && !p.Comics {
					emit(p, W2, "named", "named volume is its own book")
					stats["named volume -> its own book"]++
					continue
				}
			}
		}
		if W == 0 {
			fams[p.mk+"|"+p.aks[0]] = append(fams[p.mk+"|"+p.aks[0]], p)
			continue
		}
		if p.mark.Name != "" && p.Born > 0 && p.Year > 0 && at(W).Year > 0 && p.Year <= p.Born+85 && p.Year >= at(W).Year+2 {
			seriesByYears[W] = true
		}
		cands = append(cands, cand{p, W, via})
	}
	partPages := map[int32]map[int][]int{}
	for _, c := range cands {
		if c.p.mark.Kind == "word" && c.p.mark.Name == "" && c.p.p50 > 0 {
			if partPages[c.W] == nil {
				partPages[c.W] = map[int][]int{}
			}
			partPages[c.W][c.p.mark.N] = append(partPages[c.W][c.p.mark.N], c.p.p50)
		}
	}
	famPages := map[int32]bool{}
	for W, byN := range partPages {
		if len(byN) < 2 {
			continue
		}
		sum := 0
		var meds []int
		for _, l := range byN {
			sort.Ints(l)
			sum += l[len(l)-1]
			meds = append(meds, l[len(l)-1])
		}
		sort.Ints(meds)
		w := at(W)
		famPages[W] = w.pn >= 3 && float64(w.p90) >= 0.75*float64(sum) && float64(w.p50) >= 1.2*float64(meds[(len(meds)-1)/2])
	}
	for _, c := range cands {
		reason, ok := partOK(c.p, at(c.W), seriesByYears[c.W], famPages[c.W])
		if !ok {
			emit(c.p, c.W, "keep", reason)
			stats["keep: "+reason]++
			continue
		}
		emit(c.p, c.W, "part", reason)
		stats["part -> parent ("+reason+")"]++
	}
	var keys []string
	for k := range fams {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		l := fams[k]
		sort.Slice(l, func(i, j int) bool { return l[i].ID < l[j].ID })
		nums := map[int]bool{}
		var set []*Work
		for _, p := range l {
			if p.mark.Kind == "slash" && !p.Comics {
				nums[p.mark.N] = true
				set = append(set, p)
			} else {
				emit(p, 0, "keep", "no parent")
				stats["keep: no parent ("+p.mark.Kind+")"]++
			}
		}
		for i, p := range set {
			switch {
			case len(nums) < 2:
				emit(p, 0, "keep", "no parent: one part number only")
				stats["keep: no parent, n/m set with one part number"]++
			case i == 0:
				emit(p, 0, "canon", "no parent: n/m set")
				stats["no parent: n/m set, canonical part"]++
			default:
				emit(p, set[0].ID, "orphan", "no parent: n/m set")
				stats["no parent: n/m set, part -> first part"]++
			}
		}
	}
	return out
}

var labelWordRe = regexp.MustCompile(`(?i)\b(vol|vols|volume|tome|t|part|pt|partie|book|bk|livre|band|bd|teil|deel|libro|parte)\.?\s*(\d{1,3}|[ivxlc]{1,6}|one|two|three|four|five|six|seven|eight|nine|ten|first|second|third|fourth|fifth|sixth|premier|premiere|seconde?|deuxieme|troisieme|quatrieme|cinquieme|sixieme|1st|2nd|3rd|[4-9]th|1er|1re|2e|3e|4e|5e)\b`)

// label: the isbn.part text of a part ("2/3", "tome 2", "part one", "#3").
func label(p *Work) string {
	m := p.mark
	switch m.Kind {
	case "slash":
		if m.M > 0 {
			return fmt.Sprintf("%d/%d", m.N, m.M)
		}
		return fmt.Sprintf("%d/?", m.N)
	case "word":
		if x := labelWordRe.FindStringSubmatch(foldKeep(p.Title + " : " + p.Sub)); x != nil {
			w := strings.ToLower(x[1])
			switch w {
			case "t":
				w = "tome"
			case "vol", "vols":
				w = "vol."
			case "bk":
				w = "book"
			case "pt":
				w = "part"
			case "bd":
				w = "band"
			}
			return w + " " + strings.ToLower(x[2])
		}
		if m.N > 0 {
			return fmt.Sprintf("part %d", m.N)
		}
	case "hash":
		return fmt.Sprintf("#%d", m.N)
	case "trail":
		return fmt.Sprintf("%d", m.N)
	}
	return ""
}

// wkey: the key a work is matched on: the title before its part marker, else its main title.
func wkey(title string, m Mark) string {
	if m.Kind != "" && m.Kind != "range" {
		return m.Key
	}
	h, _ := splitTitle(title)
	return keyOf(volRe.ReplaceAllString(h, " "))
}

// parentOK: can this work be the whole book that parts attach to?
func parentOK(w *Work) bool {
	if w.mark.Kind != "" || w.mk == "" || generic[w.mk] || len(w.aks) == 0 {
		return false
	}
	if strings.HasPrefix(w.vt, "v") {
		return false
	}
	if strings.Contains(w.Title, " / ") {
		return false
	}
	if strings.Contains(w.fl, "g:") || strings.Contains(w.fl, "a:") || strings.Contains(w.fl, "o:") {
		return false
	}
	if k := keyOf(w.A1Name); k != "" && (w.mk == k || w.mk == keyOf(lastFirst(w.A1Name))) {
		return false
	}
	return true
}

func minRank(W, p int32) int {
	if W > 0 && W < p {
		return int(W)
	}
	return int(p)
}

func lastFirst(n string) string {
	f := strings.Fields(n)
	if len(f) < 2 {
		return n
	}
	return f[len(f)-1] + " " + strings.Join(f[:len(f)-1], " ")
}

func classic(p, w *Work) bool {
	if p.Born > 0 {
		return p.Born < classicBorn
	}
	return w.Year > 0 && w.Year < classicBorn && p.Year > 0 && p.Year < classicBorn
}

func partOK(p, w *Work, seriesYears, famPages bool) (string, bool) {
	named := p.mark.Name != ""
	switch {
	case p.Comics || w.Comics:
		return "series: comics", false
	case p.mark.Kind == "hash":
		return "series: #n numbering", false
	case p.mark.Kind == "slash":
		return "n/m set", true
	case wholeIsVolume(p, w):
		return "whole is itself another numbered volume", false
	case wholeIsDatedVolume(p, w):
		return "whole is another dated volume", false
	case classic(p, w) && named && seriesYears:
		return "series: named volumes published years apart", false
	case classic(p, w) && lateClassic(p) && p.mark.Kind == "trail":
		if pageEvidence(p, w) || famPages {
			return "pages: parent is the whole", true
		}
		return "series: 1860-1899 author, numbered title", false
	case classic(p, w) && lateClassic(p) && omnibusVolume(p, w):
		return "series: 1860-1899 author, omnibus volume", false
	case classic(p, w):
		return "classic author", true
	case named:
		return "series: modern author, named volume", false
	case p.mark.Kind == "trail":
		return "series: modern author, numbered title", false
	case pageEvidence(p, w) || famPages:
		return "pages: parent is the whole", true
	}
	return "series: modern author, no page evidence", false
}

func lateClassic(p *Work) bool { return p.Born >= lateBorn && p.Born < classicBorn }

func omnibusVolume(p, w *Work) bool {
	return p.p50 >= omnibusPages && w.p50 > 0 && p.p50 >= 2*w.p50
}

var wholeVolRe = regexp.MustCompile(`(?i)\b(?:vol|vols|volume|tome|t|book|part|livre|band)\.?\s*(\d{1,3}|[ivx]{1,5})\b`)

func wholeIsVolume(p, w *Work) bool {
	m := wholeVolRe.FindAllStringSubmatch(w.Title+" : "+w.Sub, -1)
	if len(m) == 0 || p.mark.N == 0 {
		return false
	}
	for _, x := range m {
		if numOf(x[1]) == p.mark.N {
			return false
		}
	}
	return true
}

var yearRangeRe = regexp.MustCompile(`\b(1[5-9]\d\d|20\d\d)\s*[-–]\s*\d{2,4}\b`)

func wholeIsDatedVolume(p, w *Work) bool {
	wy := yearRangeRe.FindAllStringSubmatch(w.Title+" : "+w.Sub, -1)
	py := yearRangeRe.FindAllStringSubmatch(p.Title+" : "+p.Sub, -1)
	if len(wy) == 0 || len(py) == 0 {
		return false
	}
	for _, a := range wy {
		for _, b := range py {
			if a[1] == b[1] {
				return false
			}
		}
	}
	return true
}

func pageEvidence(p, w *Work) bool {
	return p.p50 >= minPartPages && w.pn >= 3 && float64(w.p90) >= pageRatio*float64(p.p50) && float64(w.p50) >= 1.2*float64(p.p50)
}

// loadEditions: the per-work edition statistics of the reference loadEditions.
func loadEditions(w *Work) {
	w.edKey, w.mEdKey, w.mEdName = map[string]int{}, map[string]int{}, map[string]int{}
	var pages []int
	for _, e := range w.Eds {
		var mk string
		var mrk Mark
		var plain, adapt bool
		if e.Lang&3 != 0 {
			mrk = partMark(e.Title, e.Sub, "")
			if mrk.Kind != "" && mrk.Kind != "range" && !mrk.Attached {
				mrk = Mark{}
			}
			mk = wkey(e.Title, mrk)
			plain = mrk.Kind == "" && remKey(e.Title, e.Sub) == ""
			fl := flags(e.Title, e.Sub)
			adapt = strings.Contains(fl, "a:") || strings.Contains(fl, "g:")
		}
		if e.Pages > 0 && e.Fm == 0 {
			pages = append(pages, e.Pages)
		}
		if e.Pub != "" {
			w.nPub++
			if comicPubRe.MatchString(strings.ToLower(e.Pub)) {
				w.nComicPub++
			}
		}
		if e.Year > 0 && (w.ymin == 0 || e.Year < w.ymin) {
			w.ymin = e.Year
		}
		if e.Lang&3 == 0 || mk == "" {
			continue
		}
		w.nEF++
		if adapt {
			w.nAdaptEd++
		}
		if plain {
			w.edKey[mk]++
		} else if mrk.Kind != "" && mrk.Kind != "range" {
			w.mEdKey[mk]++
			if mrk.Name != "" {
				w.mEdName[mrk.Name]++
				w.mEdName[mk+"|"+mrk.Name]++
			}
		}
	}
	if w.nComicPub > 0 && 2*w.nComicPub >= w.nPub {
		w.Comics = true
	}
	if len(pages) > 0 {
		sort.Ints(pages)
		w.p50 = pages[(len(pages)-1)/2]
		w.p90 = pages[int(0.9*float64(len(pages)-1))]
		w.pn = len(pages)
	}
}

// IsComicPub reports a comics/manga publisher.
func IsComicPub(p string) bool { return comicPubRe.MatchString(strings.ToLower(p)) }

// PartMarkOf exposes partMark (with the series-note check) for the builder.
func PartMarkOf(title, sub string) Mark {
	m := partMark(title, sub, "")
	if m.Kind != "" && m.Kind != "range" && !m.Attached {
		return Mark{}
	}
	return m
}

var comicPubRe = regexp.MustCompile(`\b(dark horse|marvel|miklo|dc comics|image comics|idw|boom! studios|boom studios|viz media|viz llc|viz,|yen press|kodansha|seven seas|tokyopop|udon|titan comics|dynamite|glenat|glénat|casterman|dupuis|dargaud|delcourt|soleil|kana|pika|ki-oon|kurokawa|panini comics|le lombard|lombard|futuropolis|rue de s[eè]vres|bamboo [eé]dition|vents d.ouest|humano[iï]des|random house graphic|first second|graphix|papercutz|oni press|fantagraphics|drawn (&|and) quarterly|top shelf|selfmadehero|self made hero|ablaze|ahoy comics|scholastic graphix|shueisha|shogakukan|square enix manga|vertical comics|j-novel)\b`)

// par runs f(0..n-1) on 12 goroutines.
func par(n int, f func(int)) {
	var wg sync.WaitGroup
	next := int64(-1)
	for k := 0; k < 12; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(atomic.AddInt64(&next, 1))
				if i >= n {
					return
				}
				f(i)
			}
		}()
	}
	wg.Wait()
}
