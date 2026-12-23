package search

// IsArticle reports whether a folded token is a leading article the search
// treats as optional ("the", "a", "an", "le", "la", "les", "l", "un", "une").
func IsArticle(t string) bool { return articles[t] }

// Surname returns the folded surname of an author name: "Mauvignier,
// Laurent" -> "mauvignier", "Kazuo Ishiguro" -> "ishiguro".
func Surname(author string) string { return surname(author) }
