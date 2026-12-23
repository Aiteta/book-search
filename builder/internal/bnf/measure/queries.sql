-- Queries behind REPORT.md. Run with: sqlite3 ':memory:' then ATTACH the files read-only, e.g.
--   ATTACH 'file:work/fr/bnf.db?mode=ro' AS b; ATTACH 'file:work/fr/paris.db?mode=ro' AS p;
-- The OL join needs ol_hits.tsv from ol_join.py imported as table hit(isbn13, ol_id, has_pages).

-- Pages coverage
SELECT count(*), round(100.0*count(pages)/count(*),1) FROM b.bnf_editions;
SELECT count(*), round(100.0*count(pages)/count(*),1) FROM b.bnf_editions WHERE reading = 1;

-- By decade
SELECT CASE WHEN year < 1970 THEN '<1970' ELSE (year/10)*10 END AS dec, count(*), sum(reading),
       sum(isbn13 IS NOT NULL), round(100.0*count(pages)/count(*),1)
FROM b.bnf_editions GROUP BY dec ORDER BY dec;

-- By class (after NormClass)
SELECT class_norm, count(*), sum(class = class_norm), reading, round(100.0*count(pages)/count(*),1)
FROM b.bnf_editions GROUP BY class_norm ORDER BY 2 DESC;

-- AE share per publisher, 2025-26 records (evidence for the imprint list)
WITH a AS (SELECT publisher, class FROM b.bnf_editions WHERE year >= 2024 AND created >= '20250101'
           UNION ALL SELECT publisher, class FROM b.bnf_dropped WHERE year >= 2024
             AND source NOT LIKE 'P174_1%' AND source NOT LIKE 'P174_0%')
SELECT publisher, count(*) n, sum(class = 'AE') ae, round(100.0*sum(class = 'AE')/count(*)) pct
FROM a GROUP BY publisher HAVING n >= 20 ORDER BY pct DESC, n DESC;

-- Paris ISBNs found in BnF
SELECT count(*), sum(isbn13 IN (SELECT isbn13 FROM b.bnf_isbn))
FROM p.paris_isbn WHERE lang = 'français' AND loans_2024 + loans_2025 > 0;

-- OL match per edition (any of its ISBNs)
CREATE TEMP TABLE m AS SELECT e.ark, e.year, e.class_norm, e.reading, e.isbn13 IS NOT NULL AS has_isbn,
  EXISTS (SELECT 1 FROM b.bnf_isbn i JOIN hit h USING (isbn13) WHERE i.ark = e.ark) AS in_ol
FROM b.bnf_editions e;
SELECT (year/10)*10, count(*), sum(in_ol), round(100.0*sum(in_ol)/count(*),1) FROM m WHERE reading AND has_isbn GROUP BY 1;
