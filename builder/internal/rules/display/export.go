package display

// Exported helpers for the builder (the reference code keeps them lower-case).

// Surname is the folded last word of a name ("Dostoevsky, Fyodor" -> "dostoevsky").
func Surname(n string) string { return surname(n) }

// Toks: folded tokens of s.
func Toks(s string) []string { return toks(s) }

// StripParens removes parenthesised and bracketed text.
func StripParens(s string) string { return parenRe.ReplaceAllString(s, " ") }

// JoinPrefix restores a title_prefix ("The ", "L'") onto a title.
func JoinPrefix(p, t string) string { return joinPrefixT(p, t) }

// DisplayMax: authors shown in work.authors.
const DisplayMax = displayMax
