# Test fixtures

- `ol_*.json`, `bnf_maison.xml`: real Open Library and BnF responses recorded on 2026-12-18.
- `gb_quota_error.json`, `gb_synthetic_klara.json`: written by hand in the shape of the Google Books
  API documentation. Ids and the publisher are made up; no Google Books data is stored here.
- `round4/`: real Open Library and BnF responses recorded on 2026-12-19. `round4/index.tsv` says which
  request each file answers (`ol q <q>`, `ol path <path>`, `bnf query <cql>`); `round4_test.go` serves them.
