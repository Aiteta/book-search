package genre

// FormVotes returns the form weights that Score sums for these subjects ("novel", "short-stories", "poetry", "drama", ...).
// Round 5: the genre rules ask how strongly a book's own subjects, or one edition's, name a form.
func (M *Model) FormVotes(subjects []string) map[string]float64 {
	fw := map[string]float64{}
	seen := map[string]bool{}
	for _, s := range subjects {
		k := Norm(s)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		best := map[string]float64{}
		for _, r := range M.lookup(s) {
			if r.kind == "form" && r.w > best[r.target] {
				best[r.target] = r.w
			}
		}
		for f, w := range best {
			fw[f] += w
		}
	}
	return fw
}

// GenreKind: "fiction", "nonfiction" or "either" (genres_reviewed.csv).
func (M *Model) GenreKind(g string) string { return M.gform[g] }

// GenreForm: the literary form a genre belongs to ("poetry", "drama", "graphic", "short-stories"), or "".
func (M *Model) GenreForm(g string) string { return formBound[M.tier[g]] }
