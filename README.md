# book-search

Search for books as you type, from one small file on your own server. No search engine to run, no API key,
and nothing sent to anyone unless you turn on the online lookup.

It has two halves:

- **The builder** reads the monthly [Open Library](https://openlibrary.org/developers/dumps) data dumps, adds
  French catalogue data, cleans it all up, and writes one SQLite file.
- **The search** opens that file and answers in a few milliseconds: titles and authors with typing mistakes,
  ISBNs, and, if you allow it, an online lookup for books the file doesn't have.

Written in Go, with one direct dependency ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), no cgo).

**Status: early (v0).** The Go packages and the file format may still change.

## What's in the file

English and French books, chosen by how much they are read. Each has a title, authors, the year it first came
out, a typical page count, a cover link, genres and its ISBNs. Built from the dumps of 2026-11-30:

| File | Size | Zipped | Books | ISBNs | Server memory, about |
| --- | ---: | ---: | ---: | ---: | ---: |
| 64 MB | 63 MB | 36 MB | 177,573 | 629,938 | 70 MB |
| 256 MB (the usual choice) | 252 MB | 138 MB | 714,513 | 3,690,666 | 155 MB |
| 1 GB | 977 MB | 522 MB | 3,649,448 | 9,693,892 | 400 MB |

The data is good, not perfect. First years in particular are often a year off, and some books have no page
count or cover. The 1 GB file finds more rare books, but also more odd and duplicate records. Let people correct
what a search fills in.

## Download a file

Get one from the [releases page](https://github.com/Aiteta/book-search/releases), or in a terminal:

```sh
curl -LO https://github.com/Aiteta/book-search/releases/download/v0.1.0/openlibrary-2026-11-30-256mb.db.gz
curl -LO https://github.com/Aiteta/book-search/releases/download/v0.1.0/SHA256SUMS-2026-11-30
shasum -a 256 -c --ignore-missing SHA256SUMS-2026-11-30
gunzip openlibrary-2026-11-30-256mb.db.gz
mv openlibrary-2026-11-30-256mb.db openlibrary-256mb.db
```

For the other sizes, put `64mb` or `1gb` in place of `256mb`. On Linux, `sha256sum` works in place of
`shasum -a 256`.

You can also build the files yourself: see [`builder/README.md`](builder/README.md). That takes about 45 GB of
disk and 50 GB of memory.

## Run the search server

```sh
go install github.com/Aiteta/book-search/cmd/olsearch@latest
olsearch -db openlibrary-256mb.db -addr 127.0.0.1:8080 -offline
curl 'http://127.0.0.1:8080/search?q=pride+and+predjudice'
```

Leave out `-offline` to also look online, in Open Library and the French national library (BnF). Then set
`-contact` to your app's name and a contact address, which Open Library asks for. All flags, the endpoints
and the rules for a search box are in [`docs/server.md`](docs/server.md).

## Use it in a Go program

```sh
go get github.com/Aiteta/book-search
```

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/Aiteta/book-search/search"
)

func main() {
	books, err := search.Open("openlibrary-256mb.db", search.OpenOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer books.Close()

	res, err := books.Search(context.Background(), "pride and predjudice", search.Options{Limit: 5})
	if err != nil {
		log.Fatal(err)
	}
	for _, w := range res.Works {
		fmt.Println(w.DisplayTitle, w.Authors, w.Year)
	}
}
```

`books.EditionIn(ctx, work.Key, "en")` picks an edition of a book in English or French (its ISBN, pages and
cover), for a translated book whose `BestISBN` is in the original language.

`books.Editions(ctx, work.Key)` lists every edition of a book (ISBN, year, language, pages and cover), and
`books.EditionsByISBN(ctx, isbns...)` describes the ones you already have the ISBNs of.

Package `web` does the online lookup, and decides when one is worth making.

## Layout

| Folder | What it is |
| --- | --- |
| `search/` | search as you type, ISBN and book lookups in the file |
| `web/` | online lookup: Open Library, BnF, and Google Books if you give it a key |
| `cmd/olsearch` | the search server |
| `cmd/olq` | prints what a search box would show for a query |
| `builder/` | makes the book file from the dumps |

## Licences and credits

- **Code:** MIT, see [`LICENSE`](LICENSE).
- **Book files** made by the builder: [Open Database License (ODbL) 1.0](https://opendatacommons.org/licenses/odbl/1-0/),
  because they contain data from the city of Paris. An app that shows search results from the file needs a line like:

  > Book data: Open Library (openlibrary.org), Bibliothèque nationale de France, Ville de Paris and
  > Wikidata. Database available under the Open Database License (ODbL 1.0).

- **Small data samples in this repository** (test fixtures and the builder's word lists) come from the same
  sources and keep their licences: Open Library, BnF
  ([Licence Ouverte](https://www.etalab.gouv.fr/licence-ouverte-open-licence/)), and Ville de Paris (ODbL,
  `builder/internal/paris/testdata/`).

This project isn't affiliated with Open Library or the Internet Archive. Their data is free because people
keep improving it: [you can too](https://openlibrary.org/).
