# olbuild: Open Library lookup files

`olbuild` builds small SQLite files from the monthly Open Library data dumps. An app uses them to
find a book by title, author or ISBN quickly, and to get a clean title, author list, first-published
year, page count, cover id, genres and a popularity rank. The local file only has to answer most
books well; anything missing goes to an online fallback.

## Tiers

| File | Target | Contents |
| --- | --- | --- |
| `openlibrary-<date>-64mb.db` | 64 MB | most popular works, ISBNs of the 5 most-logged editions per work, BnF-only works only if Paris libraries hold them |
| `openlibrary-<date>-256mb.db` | 256 MB | more works, every ISBN, up to 150,000 BnF-only works |
| `openlibrary-<date>-1gb.db` | 1 GB (decimal) | as many works as fit, every ISBN, every BnF-only work |

Each tier is filled to 97-100% of its target; `work.id` is the popularity rank. A `.gz` copy, a
`SHA256SUMS-<date>` and a `NOTICE-<date>.txt` are written next to them. `openlibrary-256mb.db` (and the
other undated names) are symbolic links to the newest dated file, swapped atomically after the
checks pass.

## Usage

```
go build -o olbuild ./builder/cmd/olbuild
olbuild -root /path/to/data -date 2026-11-30
```

Run the `go build` commands on this page from the top folder of the repository. `-root` is a data folder
of your own, outside the repository: it holds `dumps/`, `work/` and `out/`.

Flags:

- `-root`: project folder. No default: falls back to `$OLBUILD_ROOT`, then the current folder if it
  holds `dumps/`.
- `-date`: dump date (default: newest folder in `dumps/`).
- `-tiers 64,256,1000`: size tiers in decimal MB.
- `-scratch`, `-out`: scratch folder (default `<root>/work/build/<date>`) and output folder (default `<root>/out`).
- `-rules`: switched-on rules (below). Default
  `guides,omnibus,parts,approved,display_switch,memoir_as_biography,nonbook,copycat,same_book,french_display,genre_order,audience_majority,empty_record,genre_fix,title_fix`
  (this first part alone is `round4`), then round 5:
  `measure,new,drops_guarded,textbook_guarded,textbook_rest,exam_wide,copies_title,keep_list,hand_years,graphic_form`. Accepts rule names, the
  group tiers `approved`, `measure`, `new`, `default`, `round4`, and `-name` to switch one off.
- `-refcut 685036`: the omnibus reference cut N_ref.
- `-checks`: local known-book checks (TSV `ol_work`, title word, author surname). Default
  `<root>/checks.local.tsv` when present.
- `-golden`: golden cases file (default `<root>/research/round4-spec/golden_cases.tsv` when present).
- `-isbn-work-index`: add an `isbn(work)` index to the tiers (off: it costs about 61 MB at 256 MB).
- `-only a,b`, `-force a`: run only some steps; re-run a step and every step after it.
- `-cand 5500000`: candidate works carried into the merge.
- `-stagers a,b`: run only these stagers in the `stage` step (default all; fix round 2 added `edx`, round 5 `signs`).

Steps: `verify` (md5 against `files.xml`), `stage` (stream the dumps into SQLite), `index`, `score`
(popularity), `merge` (dedupe, parts, drop rules, display fields, year, BnF, genres, omnibus;
writes `master.db`), `tiers` (cut, check, publish). Each step leaves `<step>.done` with its stats
and is skipped next time unless forced or an earlier step is newer.

**Textbook signs (round 5).** The textbook rules read `signs.db`: the number of each printed edition
statement ("5th ed.") and how many works are a solutions manual, study guide, test bank or workbook for a
title. The `stage` step makes it from the editions dump (stager `signs`: one more pass over the dump, 1.5 minutes
measured, 43 MB). A scratch folder staged before round 5 lacks it; make it without staging again (`index` and `score` stay valid) with

```
go build -o textsigns ./builder/cmd/textsigns
textsigns -editions dumps/<date>/ol_dump_editions_<date>.txt.gz -out <scratch>/signs.db
```

`OLB_SIGNS=<file>` reads it from elsewhere. Without it `merge` stops at once and says how to make it.

`cmd/goldengate` runs the golden cases on files already built (`-master`, `-tier`, `-golden`, `-report`).

## Building from scratch

Requirements: Go 1.27.5 (`go.mod`; the only dependency is `modernc.org/sqlite`), `gzip`, about 45
GB of disk (measured here: dumps 18 GB, scratch folder 21 GB, `work/fr` 1.2 GB, tier files 2 GB with
their `.gz`), and **about 50 GB of memory**: merge peaked at
49.0 GB footprint (30.4 GB RSS) in the round-4 build (`/usr/bin/time -l`). On a smaller
machine merge will swap or fail.

1. **Open Library dumps** (described as public domain by the Internet Archive; see the NOTICE file). The monthly item is
   `https://archive.org/download/ol_dump_<date>/`. Put these in `dumps/<date>/`:
   - `ol_dump_<type>_<date>.txt.gz` for each type: `editions`, `works`, `authors`, `redirects`,
     `deletes`, `ratings`, `reading-log`, `wikidata`, `covers_metadata` (also `lists`, `other`: not
     used), from `https://archive.org/download/ol_dump_<date>/ol_dump_<type>_<date>.txt.gz`;
   - `files.xml`, saved from `https://archive.org/download/ol_dump_<date>/ol_dump_<date>_files.xml`.
     The `verify` step checks each dump's md5 against it and stops on a mismatch.
2. **French inputs** (one-off; the builder reads the results, not the raw files):
   - BnF "BNF Livres" UNIMARC UTF-8 files: the yearly set into `dumps/bnf/retro-2025/` and the
     monthly files into `dumps/bnf/monthly/`. Share links, file names, sizes and SHA-256 are in
     [`sources/bnf.md`](sources/bnf.md) (Licence Ouverte).
   - Paris libraries catalogue CSV into `dumps/paris/`. The export URL (16 columns) is in
     [`sources/paris.md`](sources/paris.md) (ODbL).
   - Build `work/fr/bnf.db` and `work/fr/paris.db`:

     ```
     go build -o ingest-fr ./builder/cmd/ingest-fr
     ingest-fr -retro dumps/bnf/retro-2025 -monthly dumps/bnf/monthly \
       -paris dumps/paris/paris_docs_<date>.csv -out work/fr
     ```

   The BnF may have replaced the yearly set by a newer extract, so counts can differ from ours.
3. **Build:** `go build -o olbuild ./builder/cmd/olbuild`, then
   `olbuild -root /path/to/data -date <date>`. Run it in the background: about 80
   minutes on the machine below.

Resources on a 48 GB, 18-core Mac (round-4 build, measured): stage 2.5 minutes, score 4, merge 34
(peak 30.4 GB RSS, 49 GB footprint), tiers 4-7; about 41 minutes in all. Fix round 2 (measured):
merge 48-55 minutes, peak 31.8 GB RSS and 49.7-52.9 GB footprint (two runs), tiers 4. Fix round 3, the build now in `out/` (measured): merge 69
minutes on a shared machine, peak 50.7 GB footprint, tiers 4; about 80 minutes for a full build (estimate).

**The code is newer than the published 2026-11-30 files.** These changes were made after that build, have
unit tests only, and take effect at the next build: the first year of *Le Comte de Monte-Cristo* (the files say
1800), duplicate records of *Schindler's List* and *Confessions of a Shopaholic*, and the grouping of
*Fahrenheit 451* and *Les Fleurs du mal*.

## Rules

| Rule | Default | What it does |
| --- | --- | --- |
| `parts` | on | volumes of one book (`[1/3]`, "tome 2") merge into the whole book; their ISBNs carry `isbn.part` |
| `guides` | on | study guides, summaries and workbooks about another book are dropped |
| `omnibus` | on | box sets and omnibus records are dropped; an ISBN whose editions name one part moves to that part. Fix round 3: a late pass after same_book drops lists ("A / B", "A/B/C", "A & B") naming 2+ kept works of the author, and collections named by their form ("Works (…)", "Three Screenplays (…)") with one part a kept work |
| approved groups: `colouring`, `puzzle`, `examprep`, `junk` | on | non-reading records dropped |
| measure groups: `school`, `academic`, `catalogue`, `calendar`, `music`, `map` | on | round 5, with `drops_guarded` |
| new groups: `travelguide`, `govdoc`, `language`, `bible`, `manual`, `law`, `microform` | on | round 5, with `drops_guarded` |
| `drops_guarded` | on | the 13 groups above drop their members, also those named only by a publisher, a format or a subject heading; at least half of the edition titles must agree, and each group has a list of neighbours that stay (dictionaries, grammars, almanacs, price guides, music methods, travel writing, home atlases, self-help workbooks). `internal/rules/groups/refine.go` and `guarded.go`. Of the records known only from the BnF it drops clear travel guides and language courses; the other groups leave them alone (round 5) |
| `drops_narrow` | off | the older choice (at most one of the two is on): only clear cases by title form are dropped; a music method is no school book. Records known only from the BnF keep the round-4 behaviour: only the approved groups drop them (round 5) |
| `textbook_guarded` | on | takes the place of `textbook_two` since the decision that all textbooks go: with a textbook publisher for half of the publishers one of the three signs is enough, with two signs a publisher of both textbooks and other books counts too. Books that are no textbooks stay: trade publishers, handbooks and atlases, practical guides (`internal/rules/groups/guard.go`) and the rows below `#switch textbook_guarded` in `work_overrides.tsv` (round 5) |
| `textbook_wide` | off | the same reach without those protections; at most one of the three textbook rules is on (round 5) |
| `textbook_rest` | on | what a dropped textbook leaves behind goes too: bundles, access cards, loose-leaf copies, smaller records with its title and author; an ISBN of the textbook on a bare record of another author's book is taken away (round 5, `internal/build/textbooks.go`) |
| `textbook_two` | off | the older rule: a book that calls itself a textbook, or one from a textbook house with two of three signs (three or more numbered editions, a companion book such as a solutions manual, a textbook subject), is dropped as `textbook`; needs `signs.db` (round 5) |
| `exam_wide` | on | more exam names, school-exam courses and exam publishers, dropped as `examprep` (round 5) |
| `copies_title` | on | `copycat` keeps a real book that names a famous one; study aids and books titled like it still go (round 5) |
| `keep_list` | on | the volumes of kind `keep` in `work_overrides.tsv` stay one book next to their parts (round 5, `internal/build/keep.go`) |
| `hand_years` | on | years checked by hand, 39 of or near the top 1,000 and 20 of the top 10,000, rows below `#switch hand_years` in `work_overrides.tsv` (round 5) |
| `graphic_form` | on | a non-fiction book with no comics genre and fewer than 1 comic in 20 editions, and that is no series record, loses the form `graphic` (Sapiens) (round 5) |
| `textbook_fixed` | on | repairs of `textbook_two`; `-textbook_fixed` gives the rule as it was blind-tested. "Free Press of Glencoe" is not Glencoe, "Lehrbuch" counts only in the title shown, a book about textbooks is none, a reference manual stays, and the rows of kind `not_textbook` in `work_overrides.tsv` stay (round 5) |
| `isbn_release` | on | when a textbook leaves, an ISBN filed under it whose authors and title are another book's goes to that book, if it is kept (round 5, `internal/build/repairs.go`) |
| `comic_subject` | on | `graphic_form` leaves a book whose subject is exactly "Graphic novels" alone (round 5) |
| `school_edition` | on | the group `school` lets a single "Student Edition" of a kept novel by the same author through; it is dropped after all if it does not join the novel (round 5) |
| `drop_list` | on | the rows of kind `drop` in `work_overrides.tsv` are dropped, under the rule the row names (`copycat`, `nonbook`, or `textbook` when a textbook rule is on) (round 5) |
| `outline_press` | on | a record whose every edition is from Academic Internet Publishers (AIPI, Cram101: outlines printed under the textbook's own title) counts as a study guide: it leaves its duplicate group and is dropped as `guide` before any join (round 5, `internal/build/outlines.go`) |
| `lang_b` | on | language courses are dropped as `language`; dictionaries, grammars and phrase books stay (owner's decision; round 5, blind test own-a, `internal/rules/groups/course.go`). `lang_a` is the careful version, off |
| `study_b` | on | books about one single novel, play or poem are dropped as `study`, after the joins (owner's decision; round 5, blind test own-b, `internal/build/owner.go`). `study_a` is the careful version, off |
| `exempt_list` | on | rows below `#switch exempt_list` in `work_overrides.tsv`: `exempt` keeps a record from `lang_b`, `study_b` or the groups of `drops_guarded` (value `language`, `study`, `group`), `isbn` gives an ISBN of a study book that leaves to the work it is an edition of (round 5, `internal/build/exempt.go`) |
| `title_merge2` | on | small double records of a famous book join it, unless a third of their editions say they are an adaptation; `data/title_apart.tsv` (`*` = joins no book by its title; also other books of a series under its name, and arks of the BnF) and `data/title_not.tsv` hold the exceptions (round 5, second blind test) |
| `stories_wide_fixed` | on | wider tags Short Story Collections and Poetry, not on picture books; eight rows of `genre_overrides.tsv` belong to it (round 5, second blind test) |
| `year_dates2`, `year_second` | on | a library record that gives no definite year ("[18--]") does not count, one probable year ("[1877?]") does; a typed record or a scan without an ISBN needs a second source (round 5, second blind test) |
| `display_switch` | on | show the English (or French) title most editions use when the original title is rare in English/French editions |
| `memoir_as_biography` | on | genre Memoir is written as Biography |
| `nonbook` | on | blank journals, soundtracks and sheet music, poster books and stationery publishers (Paperblanks, Moleskine, Leuchtturm1917) are dropped (fix round 1) |
| `copycat` | on | a short or workbook-titled record by another author with the title of a much more popular book is dropped (fix round 1); so is a book about a famous book: its title plus the author's name or a guide word (fix round 2), "<Author>'s <Title>" whatever its genre, untagged one-word-title guides with the author's name, and named guide series ("Modern Critical Interpretations") tagged as fiction (fix round 3) |
| `french_display` | on | a French book first published in French is shown with its French title (fix round 1) |
| `genre_order` | on | Classics added to old popular fiction as the last genre; Literary Fiction always, and Classics only over a weak plot genre (score < 40 in the file) or for a pre-1900 book with its own Classics subjects, put before a plot genre (fix rounds 1-2) |
| `audience_majority` | on | Kids & YA follows the majority of a series (the editions' series field first, then the title family and series subject), and of an author with mostly Kids & YA books. The majority adds the tag; it removes it only when a volume of the series has an adult-romance genre. A series with a third tagged, two thirds with a youth signal and no adult genre is tagged (fix rounds 1-3) |
| `same_book` | on | named parts, tomes of a classic, spellings and translations of one book by one author merge into it; a title_en/title_fr shared by two different books of one author is removed. Fix round 3: a small record titled like another work's English, French or alternative title (or the head of "Title; or, Subtitle"), a tome record "Title [n/m]", a school edition ("Animal Farm with Connections"), a tiny late duplicate, and a work titled exactly like another's title_en/title_fr also merge; then the hand-checked merges, titles and years of `internal/build/data/work_overrides.tsv` are applied (fix rounds 1-3) |
| `empty_record` | on | an OL work with no year, no cover and no page count is dropped (fix round 2) |
| `genre_fix` | on | a novel whose work subjects read as non-fiction takes its genres from its edition subjects; a graphic-novel genre that leads a book with few comic editions goes last (fix round 2). Fix round 3: per-work overrides in `internal/genre/data/genre_overrides.tsv`; Poetry, Short Story Collections and Plays are dropped from a novel that has other genres |
| `title_fix` | on | junk descriptors leave display titles ("[UNABRIDGED CD]", "[12 stories]", a bracketed date); a work title that almost no edition carries gives way to the commonest edition title (the Bible); title_en and title_fr become searchable alternative titles, or are removed when they are the title of another book by the author ("Six of Crows" on Crooked Kingdom); article-only alternative titles and those that are another work's title by the same author are dropped (fix round 3) |

The first-year rule also has a guard (fix round 2, `firstyear.LoneGuard`): a lone "trusted" record
several years before every supported year is ignored unless it is a library-catalogue (MARC) record
or another record within two years backs it. Fix round 3: a lone record within the author's life is kept
when every supported year is after the author's death (The Fall of the House of Usher 1839). A lone catalogue record can still be misdated and no rule tells
it from a true first edition, so well-known cases (Sphere, Winter, The Tell-Tale Heart...) are set by hand in `work_overrides.tsv`. The `edx` stager (`edx.db`) gives each edition its
source kinds (MARC, scan, trade feed), series and translation_of.

Dropped works go to the online fallback. `master.db` keeps a `dropped(key, rule, stage, pos)` table
for checking.

## Schema (tier file)

```sql
work(id integer primary key,      -- popularity rank
  ol integer,                     -- Open Library work number (OL{ol}W); 0 = BnF-only work
  title text not null, subtitle text, authors text,    -- display title and " & " author string
  year integer, year_kind integer,                     -- first-published year; 1 ancient, 2 French edition
  cover integer, pages integer, pages_n integer, langs integer, form text,
  audience text,                                       -- 'kids' or NULL
  fiction integer, edition_count integer, isbn_n integer, best_isbn integer, genre_src integer,
  ark text,                                            -- BnF ark of a BnF-only work, else NULL
  title_en text, title_fr text,                        -- when different from the display title
  grp integer)                                         -- first work with the same title + author surname (volumes and named books of a series apart)
author(id integer primary key, ol integer, name text, name_fr text)
author_alt(author, name)            work_author(work, author, pos)
isbn(isbn13 integer primary key, work, pages, cover, lang, year, part)
work_alias(ol integer primary key, work)   -- other Open Library work numbers that resolve to a work
alt_title(work, title, lang)        genre(id, name, shelf)   work_genre(work, genre, score)
theme(id, name)                     work_theme(work, theme)  meta(key, value)
work_fts                            -- FTS5, contentless: title (+ subtitle, alt titles), authors
```

`meta` holds the dump date, build time, the rules switched on, drop counts and the credits.

## Checks before publishing

Integrity (quick_check, foreign keys, FTS integrity, 236 genres, size 97-100%), keys (`ol` xor
`ark`, aliases, `best_isbn`, years), known public books, golden cases (`golden-report.tsv` in the
scratch folder), drift bands on the drop counts (the round-5 groups are counted but have no band until a full build has measured them), coverage at 256 MB, and the published checksums and
NOTICE. A failed check leaves `*.new.db` and keeps the previous link.

## Licences

The code is under the MIT licence ([`LICENSE`](../LICENSE)). The book files it makes are under the Open
Database License (ODbL 1.0), because they contain Ville de Paris data. `olbuild` writes a NOTICE with the
sources and credits next to each build: publish it with the file.

## Notes

"Round" and "fix round" on this page, and the `REPORT.md`, `BRIEF.md` and `research/` files named in code
comments, refer to working notes that are not published here.
