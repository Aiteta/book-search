// Package study finds books about one single novel, play or poem (owner decision 2026-12-23): essay
// collections and guides for students, such as Harold Bloom's "George Orwell's 1984". Books on an author's
// life or whole work, books on literature in general, and novels, films or cookbooks inspired by a classic
// are no study books. The rules are in study.go; internal/build/owner.go feeds them.
package study

// Rec is what the rules read for one final work.
type Rec struct {
	Pos      int      `json:"pos"` // place in score order, 1 = most popular
	Key      string   `json:"key"`
	Title    string   `json:"t"` // shown title and subtitle
	Sub      string   `json:"s"`
	OwnTitle string   `json:"ot"` // the record's own title and subtitle
	OwnSub   string   `json:"os"`
	Names    []string `json:"tt"` // its other titles (English, French, alternative)
	Authors  []string `json:"a"`  // display names, first author first
	IDs      []uint32 `json:"ai"`
	Year     int      `json:"y"`
	Form     string   `json:"f"`
	Fiction  int      `json:"fi"` // 1 fiction, 0 non-fiction, -1 unknown
	Genres   []string `json:"g"`
	GenreOwn bool     `json:"go"` // the genres come from the book's own subject headings
	Readers  int      `json:"r"`
	NEd      int      `json:"n"`
	EdTitles []string `json:"et"` // distinct edition titles, "title: subtitle"
	Pubs     []string `json:"p"`
	Series   []string `json:"se"` // distinct series of the editions
	Subjects []string `json:"su"`
	Credits  []string `json:"c"`  // statements of responsibility
	French   bool     `json:"fr"` // known from the French national library only
}
