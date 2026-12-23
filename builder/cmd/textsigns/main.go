// textsigns makes signs.db, the input of the textbook rule (textbook_two), in one pass over the
// editions dump (about two minutes). olbuild makes it itself in the stage step (stager "signs"); this
// command adds it to a scratch folder that was staged before round 5, without staging again:
//
//	textsigns -editions dumps/<date>/ol_dump_editions_<date>.txt.gz -out work/build/<date>/signs.db
package main

import (
	"flag"
	"log"
	"time"

	"github.com/Aiteta/book-search/builder/internal/stage"
)

func main() {
	in := flag.String("editions", "", "ol_dump_editions_<date>.txt.gz")
	out := flag.String("out", "", "file to write, normally <scratch>/signs.db")
	flag.Parse()
	if *in == "" || *out == "" {
		log.Fatal("usage: textsigns -editions ol_dump_editions_<date>.txt.gz -out <scratch>/signs.db")
	}
	t := time.Now()
	st, err := stage.StageSigns(*in, *out)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%s written in %s: %v", *out, time.Since(t).Round(time.Second), st)
}
