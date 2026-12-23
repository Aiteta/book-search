# olsearch: the search server

A small Go server that opens a lookup file built by `builder/` (64 MB, 256 MB or 1 GB; 256 MB is
the default) read-only and serves:

- search as you type by title and/or author, with typo tolerance;
- exact ISBN lookup;
- one work with all its ISBNs;
- an online fallback (Open Library and the BnF, Google Books kept apart when keyed) for books the
  file does not have.

Go (stdlib + `modernc.org/sqlite`, no cgo).

## Run

```
go build -o olsearch ./cmd/olsearch
./olsearch -db openlibrary-256mb.db -addr 127.0.0.1:8080 \
  -contact "BookClub/1.0 (+https://club.example; admin@club.example)" \
  -cache /var/cache/olsearch \
  -download-url https://example.org/openlibrary-256mb.db.gz
```

Main flags (`./olsearch -h` lists all):

| Flag | Default | Meaning |
| --- | --- | --- |
| `-db` | `openlibrary.db` | lookup file, opened read-only |
| `-addr` | `127.0.0.1:8080` | listen address |
| `-offline` | false | never call an online API |
| `-contact` | none | User-Agent for online lookups: app name plus a contact (Open Library asks for one) |
| `-cache` | none | folder for the online-answer cache |
| `-no-bnf` | false | do not ask the BnF |
| `-isbn-online` | true | on a local ISBN miss, `/isbn` asks the online sources |
| `-web-deadline`, `-web-grace` | 3 s, 600 ms | longest wait for an online search; wait for the other sources once one has answered |
| `-pause-ms`, `-min-chars`, `-few` | 700, 4, 3 | when the `/search` hint suggests an online search |
| `-search-rules` | `api` | how typed text is read (see below); `none` is the search as it was before round 5 |
| `-download-url` | none | where members can download the file; shown in `/health` (ODbL) |

Environment: `OLSEARCH_GOOGLE_KEY` turns Google Books on (read from the environment only, so the
key never shows in process lists).

Tests: `go vet ./... && go test ./...`. Some tests need a real book file and skip without one: set
`OLSEARCH_DB256` to the path of a 256 MB file to run them.

### Search rules

`api`, the default, won the blind test of round 5. With it the search also understands:

- "title by author", "titre de auteur", "titre par auteur";
- joined or separate initials: "jk rowling", "rl stine";
- numbers written another way: "the 4 agreements", "catch twenty two", "les 3 mousquetaires";
- "&" for "and" or "et", a missing apostrophe or hyphen ("lalchimiste", "spiderman"), and oe for œ;
- "the diary of anne frank": the diary first, the play with that title second. This holds for any book that is found by the start of its
  title and its author's name, as long as it is better known than the version by others that has exactly that title and credits the same author later.

It also skips the search for typos when a popular book already is what was typed. `-search-rules` takes a comma list too:
`api,-numbers` leaves one rule out. The switches are listed in `search/rules5.go`. One of them, `samesigns`, is not part
of `api`: it was never blind-tested. In Go, `search.OpenOptions{}` uses `api`; set `Rules` for anything else.

## Endpoints (JSON)

| Endpoint | Answer |
| --- | --- |
| `GET /search?q=&limit=&lang=` | local results (default 10, max 50) plus a `web` hint: whether to search online, after how many ms. Never calls the web. |
| `GET /isbn/{isbn}?online=0\|1` | 200 with the local work (or the online answer). 404: nobody has it. **504 with `incomplete: true`**: not found locally, and an online source was late, failed or was cancelled; when `retry_after_ms` is set (a source was late), ask again once after that delay. |
| `GET /work/{key}` | one work and all its ISBNs. `key`: `OL123W`, `123`, a merged key (the answer then has `requested_key`), or a BnF ark `ark:/12148/…`. 404: not in this file. |
| `GET /web?q=&local=&sources=` | online search (Open Library + BnF merged; Google apart), without the books whose keys are in `local=`. Also `title=&author=&lang=`. 503 when the server is offline. |
| `GET /health` | file, features, online sources, counters, and `about` (licence, credits, dump date, build, download URL) plus a ready `attribution` line. |

Search results carry `key` (store it), `display_title` (show it), `title` and `subtitle` (with
`title_en`/`title_fr` when they differ), `authors`, `year`, `cover_url`, `pages`, `best_isbn`, `genres`
(best first) and `genre_scores`, `themes`, `audience`, `isbn_count`, `also` (collapsed duplicates) and
`match` (why it matched). `display_title` is `title`, plus `": " + subtitle` when another row of the
same answer has the same title: the books of a series ("dog man" gives *Dog Man: A Tale of Two
Kitties*, *Dog Man: Fetch-22*, …, all by Dav Pilkey) would otherwise be identical rows. A client that
builds its own label should do the same. `rank` is the popularity rank in this file and changes with
every build: never store it.

## Client contract

1. On every keystroke, abort the previous `/search` and send the new one; ignore answers whose
   `query` is not the current text. Also cancel the online timer, abort any open `/web` and remove
   online rows of an older text.
2. Call `/web` only when `web.suggest` is true, after `web.after_ms` with no typing (at once when
   `after_ms` is 0, an ISBN scan), or at once when the member taps the always-present "Not here?
   Search online" row. Send `local=` with every key shown, `also` keys included.
3. Show online rows in their own section below the local rows; never re-sort the local rows.
   A row with `local_key` opens `/work/{local_key}`.
4. Late sources: if a `/web` answer has a non-empty `late`, or `/isbn` answers 504 with
   `retry_after_ms`, re-fetch once after that delay (about 1.5 s). The server keeps the late source
   running and caches its answer, so the re-fetch is cheap.
5. Show `display_title` (not `title`) on each row; keep `title` and `subtitle` as separate fields
   when the book is added.
6. Store `key` and `best_isbn` (unless the member picks an edition). If `/work/{stored key}` answers
   with `requested_key`, store the new `key`. A 404 means the work left the file: use `/web`.

## Using the file (licence and credits)

The lookup file is a database under the **Open Database License (ODbL 1.0)**: it includes Ville de
Paris library data (ODbL) and BnF records (Licence Ouverte / Etalab, which asks for the source to be
credited). Search results shown to members are a "produced work" of that database (ODbL 4.3), so an
app that uses this API must show a notice such as:

> Book data: Open Library (openlibrary.org), Bibliothèque nationale de France, Ville de Paris and
> Wikidata. Database available under the Open Database License (ODbL 1.0).

The same line is in `/health` → `attribution`; the full credits are in `/health` → `about.credits`
(from the file's `meta` table) and in the NOTICE published with the file. Link to where the file
can be downloaded (set `-download-url`; ODbL 4.6), and link covers back to Open Library: covers are
never copied, `cover_url` points at `covers.openlibrary.org`.

Online answers come from Open Library and the BnF (and Google Books when keyed) under their own
terms.
