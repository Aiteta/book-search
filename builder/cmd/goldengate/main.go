// goldengate runs the golden cases on files that are already built, with any golden file: the gate of
// the tier step without a build. It writes the report and exits 1 when the gate fails.
//
//	goldengate -master <scratch>/master.db -tier <256 MB file> -golden golden_cases.tsv [-rules default] -report report.tsv
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"

	"github.com/Aiteta/book-search/builder/internal/build"
)

func main() {
	master := flag.String("master", "", "master.db")
	tier := flag.String("tier", "", "the 256 MB file")
	golden := flag.String("golden", "", "golden_cases.tsv")
	rules := flag.String("rules", "default", "the rules the files were built with")
	report := flag.String("report", "", "report to write")
	flag.Parse()
	if *master == "" || *tier == "" || *golden == "" || *report == "" {
		flag.Usage()
		os.Exit(2)
	}
	fail := func(err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	for _, p := range []string{*master, *tier} {
		_, err := os.Stat(p)
		fail(err)
	}
	on, err := build.ParseRules(*rules)
	fail(err)
	cases, err := build.ReadGolden(*golden)
	fail(err)
	res, gate, track, err := build.RunGolden(cases, on, *master, *tier)
	fail(err)
	fail(build.WriteGoldenReport(*report, res))
	n := map[string]int{}
	for _, r := range res {
		n[r.Outcome]++
	}
	fmt.Println("outcomes:", n)
	var ks []string
	for k := range track {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		fmt.Printf("  %-26s evaluated %d, rate failures %d, core failures %d\n", k, track[k][0], track[k][1], track[k][2])
	}
	if len(gate) > 0 {
		for _, g := range gate {
			fmt.Println("GATE:", g)
		}
		os.Exit(1)
	}
	fmt.Println("gate passes")
}
