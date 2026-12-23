// Command olq prints what the search box shows for each query given on the
// command line: the local results and the online-search hint.
//
//	go run ./cmd/olq -db ../out/openlibrary-256mb.db "kitchen yoshimoto" "the land and its people sedaris"
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Aiteta/book-search/search"
	"github.com/Aiteta/book-search/web"
)

func main() {
	dbPath := flag.String("db", "../out/openlibrary-256mb.db", "lookup file (read-only)")
	limit := flag.Int("limit", 5, "results shown")
	searchRules := flag.String("search-rules", search.DefaultRules, "search rules, as for olsearch")
	flag.Parse()
	rules, err := search.ParseRules(*searchRules)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ix, err := search.Open(*dbPath, search.OpenOptions{NoISBNs: true, Rules: &rules})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, q := range flag.Args() {
		r, err := ix.Search(context.Background(), q, search.Options{Limit: 10})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		h := web.Decide(q, r, 10, web.DefaultTrigger)
		fmt.Printf("%q: %d results, stage %s, hint %+v\n", q, len(r.Works), r.Stage, h)
		for i, w := range r.Works {
			if i >= *limit {
				break
			}
			mt := ""
			if w.Match.MatchedTitle != "" {
				mt = " (matched: " + w.Match.MatchedTitle + ")"
			}
			fmt.Printf("  %d. %s — %s (%d) %s typos=%d starts=%v exact=%v title_words=%d author_words=%d%s\n", i+1, w.Title, strings.Join(w.Authors, ", "), w.Year, w.Key, w.Match.Typos, w.Match.Starts, w.Match.Exact, w.Match.TitleWords, w.Match.AuthorWords, mt)
		}
	}
}
