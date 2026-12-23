// olbuild builds the Open Library lookup files (64 MB, 256 MB, 1 GB) from the dated dumps.
//
//	olbuild -root /path/to/openlibrary-data -date 2026-11-30
//
// -root falls back to $OLBUILD_ROOT, then to the current directory when it holds dumps/.
//
// Steps (each resumable: a finished step leaves <scratch>/<step>.done and is skipped next time):
//
//	verify   md5 of each dump against files.xml
//	stage    stream the gzip dumps into SQLite (editions, works, authors, popularity, covers, wikidata)
//	index    indexes on the staged tables
//	score    per-work features and the popularity score, all candidate works ranked
//	merge    dedupe, parts, drop rules, display fields, year rule, BnF, genres, omnibus (round-4 spec M1-M12)
//	tiers    write each size tier, run the acceptance checks, gzip, sha256, NOTICE
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Aiteta/book-search/builder/internal/build"
	"github.com/Aiteta/book-search/builder/internal/rules/firstyear"
	"github.com/Aiteta/book-search/builder/internal/stage"
)

var (
	root     = flag.String("root", "", "project root (holds dumps/, work/fr/); default $OLBUILD_ROOT, else the current directory if it holds dumps/")
	scratchF = flag.String("scratch", "", "scratch directory (default <root>/work/build/<date>)")
	outF     = flag.String("out", "", "output directory (default <root>/out)")
	rulesF   = flag.String("rules", build.DefaultRules, "switched-on rules: names, tiers (approved, measure, new), default, round4 (the default before round 5), -name")
	refCut   = flag.Int("refcut", build.DefaultRefCut, "omnibus_ref_cut N_ref (spec 2.4)")
	checksF  = flag.String("checks", "", "local known-book checks (TSV: ol_work, title word, author surname); default <root>/checks.local.tsv")
	goldenF  = flag.String("golden", "", "golden_cases.tsv (default <root>/research/round4-spec/golden_cases.tsv when present)")
	stagersF = flag.String("stagers", "", "stage only these stagers (comma list: editions,edx,works,authors,popularity,covers,wikidata,signs); default all")
	isbnIdx  = flag.Bool("isbn-work-index", false, "add an isbn(work) index to the tier files (about 61 MB at 256 MB; off per spec 6)")
	date     = flag.String("date", "", "dump date (YYYY-MM-DD); default: newest folder in dumps/")
	tiersArg = flag.String("tiers", "64,256,1000", "size tiers in MB (decimal megabytes; 1000 = 1 GB)")
	only     = flag.String("only", "", "run only these steps (comma-separated)")
	force    = flag.String("force", "", "re-run these steps even if done (comma-separated)")
	candN    = flag.Int("cand", 5500000, "number of top-ranked candidate works carried into the merge step")
)

type runner struct {
	scratch string
	log     *os.File
	timings []string
}

func (r *runner) logf(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	log.Print(s)
	fmt.Fprintf(r.log, "%s %s\n", time.Now().Format("15:04:05"), s)
}

func has(list, x string) bool {
	for _, s := range strings.Split(list, ",") {
		if strings.TrimSpace(s) == x {
			return true
		}
	}
	return false
}

var steps = []string{"verify", "stage", "index", "score", "merge", "tiers"}

// forced: -force X re-runs X and every later step (spec 7.6).
func forced(name string) bool {
	for _, s := range steps {
		if has(*force, s) {
			return true
		}
		if s == name {
			return false
		}
	}
	return false
}

// step runs fn unless its marker exists and is newer than the previous step's; the marker records
// the stats fn returns.
func (r *runner) step(name string, fn func() (any, error)) {
	marker := filepath.Join(r.scratch, name+".done")
	if *only != "" && !has(*only, name) {
		return
	}
	if fi, err := os.Stat(marker); err == nil && !forced(name) {
		stale := false
		for i, s := range steps {
			if s == name && i > 0 {
				if pi, err := os.Stat(filepath.Join(r.scratch, steps[i-1]+".done")); err == nil && pi.ModTime().After(fi.ModTime()) {
					stale = true
				}
			}
		}
		if !stale {
			r.logf("step %s: already done, skipped", name)
			return
		}
		r.logf("step %s: an earlier step is newer, re-running", name)
	}
	t0 := time.Now()
	r.logf("step %s: start", name)
	stats, err := fn()
	d := time.Since(t0).Round(time.Second)
	if err != nil {
		b, _ := json.MarshalIndent(stats, "", "  ")
		os.WriteFile(filepath.Join(r.scratch, name+".failed.json"), append(b, '\n'), 0o644)
		r.logf("step %s: FAILED after %s: %v\n%s", name, d, err, b)
		os.Exit(1)
	}
	b, _ := json.MarshalIndent(stats, "", "  ")
	os.WriteFile(marker, append(b, '\n'), 0o644)
	r.timings = append(r.timings, fmt.Sprintf("%s\t%s", name, d))
	r.logf("step %s: done in %s\n%s", name, d, b)
}

func main() {
	flag.Parse()
	if *root == "" {
		*root = os.Getenv("OLBUILD_ROOT")
	}
	if *root == "" {
		if wd, err := os.Getwd(); err == nil {
			if fi, err := os.Stat(filepath.Join(wd, "dumps")); err == nil && fi.IsDir() {
				*root = wd
			}
		}
	}
	if *root == "" {
		log.Fatal("no project root: pass -root, set OLBUILD_ROOT, or run from the folder that holds dumps/")
	}
	rules, perr := build.ParseRules(*rulesF)
	if perr != nil {
		log.Fatal(perr)
	}
	if *date == "" {
		ents, _ := os.ReadDir(filepath.Join(*root, "dumps"))
		var ds []string
		for _, e := range ents {
			if e.IsDir() && len(e.Name()) == 10 && e.Name()[4] == '-' {
				ds = append(ds, e.Name())
			}
		}
		sort.Strings(ds)
		if len(ds) == 0 {
			log.Fatal("no dated dump folder in dumps/")
		}
		*date = ds[len(ds)-1]
	}
	dumpYear, _ := strconv.Atoi((*date)[:4])
	maxYear := dumpYear + 1
	firstyear.MaxYear = maxYear
	dumps := filepath.Join(*root, "dumps", *date)
	scratch := filepath.Join(*root, "work", "build", *date)
	if *scratchF != "" {
		scratch = *scratchF
	}
	outDir := filepath.Join(*root, "out")
	if *outF != "" {
		outDir = *outF
	}
	golden := *goldenF
	if golden == "" {
		if p := filepath.Join(*root, "research", "round4-spec", "golden_cases.tsv"); fileExists(p) {
			golden = p
		}
	}
	os.MkdirAll(scratch, 0o755)
	os.MkdirAll(outDir, 0o755)
	lf, err := os.OpenFile(filepath.Join(scratch, "build.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		log.Fatal(err)
	}
	r := &runner{scratch: scratch, log: lf}
	var tiers []int
	for _, s := range strings.Split(*tiersArg, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			log.Fatal("bad -tiers")
		}
		tiers = append(tiers, n)
	}
	// Skip a month already built: every tier's dated file exists in out/.
	if *only == "" && *force == "" && fileExists(filepath.Join(scratch, "tiers.done")) {
		all := true
		for _, t := range tiers {
			if _, err := os.Stat(filepath.Join(outDir, build.TierName(*date, t)+".db")); err != nil {
				all = false
			}
		}
		if all {
			r.logf("all tiers for %s already exist in %s: nothing to do", *date, outDir)
			return
		}
	}
	t0 := time.Now()
	r.logf("olbuild %s: dumps %s, scratch %s, out %s, tiers %v", *date, dumps, scratch, outDir, tiers)
	dump := func(kind string) string { return filepath.Join(dumps, "ol_dump_"+kind+"_"+*date+".txt.gz") }
	kinds := []string{"editions", "works", "authors", "redirects", "deletes", "ratings", "reading-log", "wikidata", "covers_metadata"}

	r.step("verify", func() (any, error) {
		var names []string
		for _, k := range kinds {
			names = append(names, filepath.Base(dump(k)))
		}
		return stage.Verify(dumps, names, filepath.Join(scratch, "verified.txt"))
	})

	r.step("stage", func() (any, error) {
		files := map[string][]string{"editions": {"ed", "ed_isbn", "ed_subj", "edo"}, "edx": {"edx"}, "works": {"wk"},
			"authors": {"au"}, "popularity": {"pop"}, "covers": {"cov"}, "wikidata": {"wd"}, "signs": {"signs"}}
		want := func(name string) bool { return *stagersF == "" || has(*stagersF, name) }
		for name, fs := range files {
			if want(name) {
				for _, f := range fs {
					os.Remove(filepath.Join(scratch, f+".db"))
				}
			}
		}
		tk := time.Now()
		keys, err := stage.LoadKeys(dump("redirects"), dump("deletes"))
		if err != nil {
			return nil, err
		}
		r.logf("keys loaded in %s: %v", time.Since(tk).Round(time.Second), keys.Stats)
		out := map[string]any{"keys": keys.Stats}
		var mu sync.Mutex
		var wg sync.WaitGroup
		var firstErr error
		run := func(name string, fn func() (any, error)) {
			if !want(name) {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				ts := time.Now()
				st, err := fn()
				mu.Lock()
				defer mu.Unlock()
				if err != nil && firstErr == nil {
					firstErr = fmt.Errorf("%s: %w", name, err)
				}
				out[name] = st
				out[name+" time"] = time.Since(ts).Round(time.Second).String()
				r.logf("  stage %s done in %s", name, time.Since(ts).Round(time.Second))
			}()
		}
		run("editions", func() (any, error) { return stage.StageEditions(dump("editions"), scratch, keys, maxYear) })
		run("edx", func() (any, error) { return stage.StageEditionExtras(dump("editions"), scratch, keys) })
		run("works", func() (any, error) { return stage.StageWorks(dump("works"), scratch, keys, maxYear) })
		run("authors", func() (any, error) { return stage.StageAuthors(dump("authors"), scratch, keys) })
		run("popularity", func() (any, error) {
			return stage.StagePopularity(dump("reading-log"), dump("ratings"), scratch, keys)
		})
		run("covers", func() (any, error) { return stage.StageCovers(dump("covers_metadata"), scratch) })
		run("signs", func() (any, error) {
			return stage.StageSigns(dump("editions"), filepath.Join(scratch, stage.SignsFile))
		})
		run("wikidata", func() (any, error) { return stage.StageWikidata(dump("wikidata"), scratch, keys) })
		wg.Wait()
		return out, firstErr
	})

	cfg := &build.Config{Root: *root, Date: *date, Scratch: scratch, Out: outDir, MaxYear: maxYear,
		DumpYear: dumpYear, CandN: *candN, Tiers: tiers, Logf: r.logf, Rules: rules, RefCut: *refCut,
		ChecksFile: *checksF, ISBNWorkIndex: *isbnIdx, GoldenFile: golden}
	r.logf("rules: %s; N_ref %d; golden %s", build.RulesString(rules), *refCut, golden)
	r.step("index", func() (any, error) { return build.Index(cfg) })
	r.step("score", func() (any, error) { return build.Score(cfg) })
	r.step("merge", func() (any, error) { return build.Merge(cfg) })
	r.step("tiers", func() (any, error) { return build.Tiers(cfg) })
	r.logf("total %s; step timings:\n%s", time.Since(t0).Round(time.Second), strings.Join(r.timings, "\n"))
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
