package build

import (
	"bufio"
	"encoding/json"
	"os"

	"github.com/Aiteta/book-search/builder/internal/genre"
)

// genreDump writes what the round-5 genre rules look at, one line per work, before any borrowed genre (for design work only;
// set OLB_GENRE_DUMP to a file name). It changes nothing.
func genreDump(path string, M *genre.Model, d *candData, all []*gRec) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	type rec struct {
		OL    uint32             `json:"ol"`
		R     int                `json:"r"`
		T     string             `json:"t"`
		Sub   string             `json:"sub,omitempty"`
		EN    string             `json:"en,omitempty"`
		A     string             `json:"a"`
		S     string             `json:"s,omitempty"`
		Src   int                `json:"src"`
		G     []string           `json:"g"`
		Sc    []float64          `json:"sc"`
		Form  string             `json:"form"`
		Fic   string             `json:"fic"`
		Aud   string             `json:"aud"`
		Youth float64            `json:"y"`
		Class string             `json:"cl,omitempty"`
		Year  int                `json:"yr"`
		Pages int                `json:"pg"`
		Bnf   bool               `json:"bnf,omitempty"`
		FV    map[string]float64 `json:"fv,omitempty"`
		EF    map[string]int     `json:"ef,omitempty"`
		ES    int                `json:"es,omitempty"`
		ET    []string           `json:"et,omitempty"`
		Subj  []string           `json:"subj,omitempty"`
		Story string             `json:"story,omitempty"` // storyEvidence, whatever the rule
		Pic   []string           `json:"pic,omitempty"`   // the book's own headings that say "picture book"
		EPic  int                `json:"epic,omitempty"`  // editions with such a heading
		PicOn bool               `json:"picon,omitempty"` // saysPictureBook
	}
	out := make([][]byte, len(all))
	parallel(len(all), 12, func(i int) {
		g := all[i]
		r := rec{OL: g.ol, R: i + 1, T: g.dTitle, Sub: g.dSub, EN: g.titleEN, A: authorKey(d, g), S: edSeriesKey(d, g), Src: g.genreSrc, G: g.genres,
			Sc: g.gscores, Form: g.form, Fic: g.fiction, Aud: g.audience, Youth: g.youth, Class: g.bnfClass, Year: g.year, Pages: g.pages, Bnf: g.bnfOnly}
		if i < 100000 && !g.bnfOnly {
			r.FV = M.FormVotes(d.ws[g.canon].subjects)
			r.Story = storyEvidence(d, g)
			for _, s := range d.ws[g.canon].subjects {
				if pictureHeading([]string{s}) {
					r.Pic = append(r.Pic, s)
				}
			}
			r.EPic, _ = pictureEditions(d, g)
			r.PicOn = saysPictureBook(d, g)
			r.EF = map[string]int{}
			for _, m := range g.members {
				for _, e := range d.ws[m].eds {
					if len(e.subj) == 0 {
						continue
					}
					r.ES++
					for f := range M.FormVotes(e.subj) {
						r.EF[f]++
					}
				}
			}
			r.Subj = d.ws[g.canon].subjects
			if len(r.Subj) > 60 {
				r.Subj = r.Subj[:60]
			}
			n := 0
			for _, m := range g.members {
				for _, e := range d.ws[m].eds {
					if e.lang&3 != 0 && n < 40 {
						r.ET = append(r.ET, e.title+" | "+e.sub)
						n++
					}
				}
			}
		}
		out[i], _ = json.Marshal(r)
	})
	w := bufio.NewWriterSize(f, 1<<20)
	for _, b := range out {
		w.Write(b)
		w.WriteByte('\n')
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return f.Close()
}
