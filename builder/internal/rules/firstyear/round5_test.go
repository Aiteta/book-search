package firstyear

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// eds reads votes such as "1800mt*2 1819ct": m library record, c scan, i ISBN, t title match, u undated.
func eds(t *testing.T, s string) (out []Edition) {
	re := regexp.MustCompile(`^(\d{4})([mcitu]*)(?:\*(\d+))?$`)
	for _, w := range strings.Fields(s) {
		m := re.FindStringSubmatch(w)
		if m == nil {
			t.Fatalf("bad vote %q", w)
		}
		y, _ := strconv.Atoi(m[1])
		n := 1
		if m[3] != "" {
			n, _ = strconv.Atoi(m[3])
		}
		has := func(x string) bool { return strings.Contains(m[2], x) }
		for ; n > 0; n-- {
			out = append(out, Edition{Year: y, Source: has("m") || has("c"), Scan: has("c"), ISBN: has("i"), TitleMatch: has("t"),
				Undated: has("u"), Anachronic: has("i") && y < ISBNFrom})
		}
	}
	return
}

func TestRound5(t *testing.T) {
	d, r, s := Options{Dates: true}, Options{Round: true}, Options{Second: true}
	all := Options{Dates: true, Round: true, Second: true}
	for _, c := range []struct {
		name       string
		votes      string
		born, died int
		o          Options
		off, on    int
	}{
		// Dates
		{"undated library records do not count", "1832mtu 1859mt*12 1859ct*7", 1812, 1870, d, 1832, 1859},
		{"dated records keep the year", "1900mtu*2 1900mt*2 1907mt*3", 1871, 1945, d, 1900, 1900},
		{"nothing but undated records: better than no year", "1890mtu 1890mtu", 1850, 1894, d, 1890, 1890},
		{"unread records count as before", "1832mt 1859mt*12", 1812, 1870, d, 1832, 1832},
		// Round
		{"1800, next edition 19 years later", "1800mt*5 1819mt 1819ct 1820mt*3", 1771, 1832, r, 1800, 1819},
		{"1800, next edition a year later", "1800mt*3 1801mt 1802mt*4", 1768, 1849, r, 1800, 1800},
		{"1900, next edition within three years (Oz)", "1900mt*2 1900ct 1903mt*3", 1856, 1919, r, 1900, 1900},
		{"1900, next edition within three years (Sister Carrie)", "1900mt*2 1900ct*2 1901mt 1907mt", 1871, 1945, r, 1900, 1900},
		{"1600, no other edition in that century (Much Ado)", "1600mt 1734mt*3", 1564, 1616, r, 1600, 1600},
		{"1600, three records, next edition in the same century (The Merchant of Venice)", "1600ct*2 1600mt 1619mt*2", 1564, 1616, r, 1600, 1600},
		{"1600, one record, five years early (Don Quixote)", "1600mt 1605mt*2 1607mt", 1547, 1616, r, 1600, 1605},
		{"1900, two records, ten years early", "1900mt 1900ct 1910mt 1912mt*4", 1872, 1970, r, 1900, 1910},
		{"only round years: kept", "1900mt*2", 1850, 1920, r, 1900, 1900},
		{"2000 is not checked", "2000mit 2009mit*4", 1960, 0, r, 2000, 2000},
		// Second
		{"two scans before the first edition (Catch-22)", "1955ct*2 1961mt*6 1961ct*5 1962mt", 1923, 1999, s, 1955, 1961},
		{"two typed records (Huckleberry Finn)", "1876t*2 1884mt*7 1884t*3 1885mt*9", 1835, 1910, s, 1876, 1884},
		{"a library record is a second source", "1955mt 1955ct 1961mt*8", 1923, 1999, s, 1955, 1955},
		{"a scanned book with its ISBN is a second source (The London Eye Mystery)", "2007cit*2 2008it*7 2008mit*3", 1960, 2007, s, 2007, 2007},
		{"typed with an ISBN is not (Night School)", "2014it*2 2016mit*2 2016it*10", 1954, 0, s, 2014, 2016},
		{"the later year is no pile", "1866t*5 1884mt*2 1885mt*2", 1821, 1881, s, 1866, 1866},
		{"not three times as many", "1912t*3 1917mt*2 1917ct*5", 1875, 1950, s, 1912, 1912},
		{"other editions in between", "1991it*2 1995it*2 2009mit*9", 1958, 0, s, 1991, 1991},
		// together
		{"undated and round", "1800mtu 1800mt 1815mt*5", 1775, 1817, all, 1800, 1815},
	} {
		in := Input{Editions: eds(t, c.votes), Born: c.born, HasBorn: c.born != 0, Died: c.died, HasDied: c.died != 0}
		if y, _ := Year(in, 2026); y != c.off {
			t.Errorf("%s: shipped rule %d, want %d", c.name, y, c.off)
		}
		if y, _ := YearOpt(in, 2026, c.o); y != c.on {
			t.Errorf("%s: %d, want %d", c.name, y, c.on)
		}
	}
}
