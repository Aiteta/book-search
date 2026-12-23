// yearlab runs the first-year rule on the inputs a build wrote with OLBUILD_YEARTRACE, in seconds.
//
//	yearlab want  TRACE dates.tsv N       records whose date type is still to be read (stdout: edition, work, year, lang); want2 = for the corrected reader
//	yearlab calc  TRACE dates.tsv N       one JSON line per work with the year under each set of switches
//
// dates.tsv is the output of marc_dates.py. The output holds books of both halves: filter it by the split before reading it.
package main

import (
	"os"
	"strconv"

	"github.com/Aiteta/book-search/builder/internal/build"
)

func main() {
	n, _ := strconv.Atoi(os.Args[4])
	if err := build.YearLab(os.Args[1], os.Args[2], os.Args[3], n, os.Stdout); err != nil {
		panic(err)
	}
}
