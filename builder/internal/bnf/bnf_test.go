package bnf

import (
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
)

// testdata/samples.mrc holds 10 real records, in this order:
//
//	0 Luxury (retro 2025 file 27): old "1 vol. (442 p.)", 214 publisher + printer, class 803
//	1 La crique aux roseaux (monthly 2611): new "1 volume/102 pages", 500 $3 work, 210 publisher
//	2 Les 7 péchés capitaux (2611): "1 volume 79 p", printer Amazon in 210 $g
//	3 Florine, fée des fleurs (2611): class AE, "non paginé"
//	4 Maia, Volume 1 (2611): 200 $h part, 225 series, 500 without $3
//	5 an analytic record (2611, leader "naa")
//	6 Catalogue des périodiques (retro file 0, 1973): no ISBN, class "00 "
//	7 Italie, Michelin (retro file 10): ISBN-10 ending in X, corporate author 710, old class "91"
//	8 Géo collection nature (file 10): translation (101 $c ger), 200 $h + $i, ISBN-10 with X
//	9 Le président (file 10): no ISBN, no 686
func samples(t *testing.T) []*Edition {
	t.Helper()
	f, err := os.Open("testdata/samples.mrc")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rd := NewReader(f)
	var out []*Edition
	for {
		r, err := rd.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, FromRecord(r))
	}
	if len(out) != 10 {
		t.Fatalf("got %d records, want 10", len(out))
	}
	return out
}

func TestSamples(t *testing.T) {
	e := samples(t)
	type want struct {
		ark, isbn, title, author, publisher string
		year, pages                         int
		lang, class, work, status           string
		mono, french                        bool
	}
	cases := []want{
		{"ark:/12148/cb47521717m", "9782376527473", "Luxury", "Mady Flynn", "Butterfly éditions", 2022, 442, "fre", "803", "", "full", true, true},
		{"ark:/12148/cb47612735r", "9782956848462", "La crique aux roseaux", "Agathe Marin", "Agathe Marin", 2024, 102, "fre", "803", "ark:/12148/cb20032229n", "full", true, true},
		{"ark:/12148/cb48554924x", "9782494765443", "Les 7 péchés capitaux", "Steffy", "Heaven dream éditions", 2023, 79, "fre", "801", "ark:/12148/cb210915764", "full", true, true},
		{"ark:/12148/cb48621518q", "9782958236342", "Florine, fée des fleurs", "Aniane", "Éditions Chuilla", 2025, 0, "fre", "AE", "ark:/12148/cb21822632z", "full", true, true},
		{"ark:/12148/cb486298530", "9782366372137", "Maia. Volume 1", "Lucinda Riley", "VDB éditions", 2025, 435, "fre", "803", "", "full", true, true},
		{"ark:/12148/cb486401043", "", "", "Robert Allan", "", 0, 0, "", "", "", "sparse", false, false},
		{"ark:/12148/cb34548541h", "", "Catalogue des périodiques... 1973", "Centre de documentation Benjamin Franklin", "Centre de documentation Benjamin Franklin", 1973, 31, "fre", "00", "", "full", true, true},
		{"ark:/12148/cb37109243h", "9782060000053", "Italie", "Manufacture française des pneumatiques Michelin", "Michelin, éd. du voyage", 2000, 511, "fre", "91", "", "full", true, true},
		{"ark:/12148/cb371092545", "9782842481810", "Géo. Volume 1. Europe, Mammifères, amphibiens, reptiles", "", "SGED", 2000, 360, "fre", "59", "", "full", true, true},
		{"ark:/12148/cb371112622", "", "Le président", "Roger Lombardot", "Diff. Edib", 1986, 61, "fre", "", "", "sparse", true, true},
	}
	for i, w := range cases {
		g := e[i]
		got := want{g.ARK, g.ISBN13, g.Title, g.Author, g.Publisher, g.Year, g.Pages, g.Lang, g.Class, g.WorkARK, g.Status, g.IsMonograph(), g.IsFrench()}
		if !reflect.DeepEqual(got, w) {
			t.Errorf("record %d:\n got  %+v\n want %+v", i, got, w)
		}
	}
	if e[8].OrigLang != "ger" {
		t.Errorf("translation: orig lang %q, want ger", e[8].OrigLang)
	}
	if e[4].Series != "Les sept soeurs" || e[4].SeriesNum != "1" {
		t.Errorf("series %q %q", e[4].Series, e[4].SeriesNum)
	}
	if e[2].Printer != "Amazon" || e[0].Printer != "Impr. ICN" {
		t.Errorf("printers %q %q", e[2].Printer, e[0].Printer)
	}
	if e[0].AuthorID != "17943683" {
		t.Errorf("author id %q", e[0].AuthorID)
	}
	if e[1].PagesRaw != "1 volume/102 pages" {
		t.Errorf("pages raw %q", e[1].PagesRaw)
	}
	if DropReason(e[3]) != "class_AE" || DropReason(e[0]) != "" || DropReason(e[4]) != "" {
		t.Errorf("drop reasons: %q %q %q", DropReason(e[3]), DropReason(e[0]), DropReason(e[4]))
	}
	if !IsReading(e[0].Class) || IsReading(e[6].Class) || !IsReading(e[7].Class) {
		t.Error("reading classes")
	}
	for in, want := range map[string]string{"803": "803", "83": "803", "823": "803", "81": "801", "61": "610", "92": "920", "00": "00", "AE": "AE", "34": "340", "1": "100"} {
		if got := NormClass(in); got != want {
			t.Errorf("NormClass(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestISBN13(t *testing.T) {
	for in, want := range map[string]string{
		"978-2-37652-747-3":      "9782376527473",
		"2-06-000005-X":          "9782060000053",
		"2-84248-181-X":          "9782842481810",
		"2070360245":             "9782070360246",
		"2-07-036024-5 (br.)":    "9782070360246",
		"978-2-37652-747-4":      "", // bad check digit
		"2-07-036024-6":          "",
		"3530941026281":          "", // EAN, not an ISBN
		"":                       "",
		"9791032918562":          "9791032918562",
		"978 2 37652 747 3 rel.": "9782376527473",
	} {
		if got := ISBN13(in); got != want {
			t.Errorf("ISBN13(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPages(t *testing.T) {
	for in, want := range map[string]int{
		"1 vol. (743 p.)":            743,
		"1 volume/227 pages":         227,
		"1 volume 79 p":              79,
		"XII-320 p.":                 320,
		"[12] p.":                    12,
		"2 vol. (318, 412 p.)":       412,
		"1 volume non paginé":        0,
		"1 vol. (non paginé) : ill.": 0,
		"1 vol. (16 pl.)":            0,
		"511 p.":                     511,
		"1 vol. (1 page)":            1,
		"1 volume (XV-1234 pages)":   1234,
		"1 vol. (99999 p.)":          0,
	} {
		if got := Pages(in); got != want {
			t.Errorf("Pages(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestArkFromID(t *testing.T) {
	for in, want := range map[string]string{
		"47521717": "ark:/12148/cb47521717m",
		"20032229": "ark:/12148/cb20032229n", // checked live: a work authority, "La crique aux roseaux"
		"34548541": "ark:/12148/cb34548541h",
		"x":        "",
	} {
		if got := ArkFromID(in); got != want {
			t.Errorf("ArkFromID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSelfPublishing(t *testing.T) {
	for in, want := range map[string]bool{
		"BoD-Books on Demand": true, "Librinova": true, "Le Lys bleu éditions": true, "Éditions Baudelaire": true,
		"Gallimard": false, "Éditions du Seuil": false, "Independently published": true, "": false,
		"Les Éditions du Net": true, "les Éditions du Panthéon": true, "Éditions Jets d'encre": true, "Bouquinerie lulu": false,
	} {
		if got := IsSelfPublished(in); got != want {
			t.Errorf("IsSelfPublished(%q) = %v, want %v", in, got, want)
		}
	}
	if Key("Éditions  de l'Œil") != "editions de l oeil" {
		t.Errorf("Key: %q", Key("Éditions  de l'Œil"))
	}
}

func TestMalformed(t *testing.T) {
	data, err := os.ReadFile("testdata/samples.mrc")
	if err != nil {
		t.Fatal(err)
	}
	recs := strings.Split(string(data), "\x1d")
	bad := []byte(recs[0])
	copy(bad[12:17], "99999") // base address past the end
	stream := recs[1] + "\x1d" + string(bad) + "\x1d" + "garbage\x1d" + recs[2] + "\x1d"
	rd := NewReader(strings.NewReader(stream))
	var ok, skipped int
	for {
		_, err := rd.Next()
		if err == io.EOF {
			break
		}
		if errors.Is(err, ErrSkip) {
			skipped++
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		ok++
	}
	if ok != 2 || skipped != 2 {
		t.Errorf("ok %d skipped %d, want 2 and 2", ok, skipped)
	}
}
