# Paris libraries sources

Downloaded 2026-12-18. Licence: **Open Database License (ODbL) 1.0**. Credit: "Ville de Paris,
bibliothèques de prêt, « Tous les documents des bibliothèques de prêt », ODbL". A published
database that contains a substantial part of this data must itself be shared under the ODbL.

| File | Bytes | Rows | SHA-256 |
| --- | ---: | ---: | --- |
| `paris_docs_2026-12-07.csv` | 240,867,688 | 888,785 (+ header) | `ad1b3e23ce4bf6f5f1d238ea8dd996393604078ab4ed7b58d42e6f00f97f5b27` |

- Dataset: `tous-les-documents-des-bibliotheques-de-pret` on opendata.paris.fr (also listed on
  data.gouv.fr). Dataset metadata at download time: modified 2026-12-07T13:15:10Z,
  data processed 2026-12-07T13:27:59Z, 888,785 records. The file name carries that date.
- Export URL (CSV, `;`-separated, only the 16 columns we use):

  ```
  https://opendata.paris.fr/api/explore/v2.1/catalog/datasets/tous-les-documents-des-bibliotheques-de-pret/exports/csv
    ?select=ndeg_de_notice,isbn,ean,langue,titre,editeur,date,format,auteur_nom,auteur_prenom,
            libelle_v_smart_et_webopac,nombre_de_localisations,nombre_de_prets_2024,
            nombre_de_prets_2025,nombre_d_exemplaires,categorie_statistique_1
    &delimiter=;
  ```

  One request, generic User-Agent, HTTP 200. Left out: per-branch columns (about 60), loans
  2021–2023 (all zero in this export), series, collection, author dates.
- Updated about once a year (the December snapshot). 2026 loans are not in it yet.
