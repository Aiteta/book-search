package parts

import "testing"

func TestMarks(t *testing.T) {
	cases := [][3]string{
		{"Les Misérables, tome 2", "Cosette", ""},
		{"Misérables - Tome I - Fantine", "", ""},
		{"Les Misérables Tome 2 : Cosette : Les Misérables Tome 2", "", ""},
		{"Les Miserables II", "", ""},
		{"Pride and Prejudice [1/2]", "", ""},
		{"Moby Dick. 2/2", "", ""},
		{"Battle Cry of Freedom Part 1 of 3", "", ""},
		{"Little Women", "Book One", ""},
		{"MISERABLES (Omnibus) Vol. 3-4", "", ""},
		{"Persepolis 1 & 2", "", ""},
		{"Hunger Games T.5 : Lever de soleil sur la moisson", "", ""},
		{"L'Arabe du futur, tome 1", "Une jeunesse au Moyen-Orient (1978-1984)", ""},
		{"Don't I Know You", "", ""},
		{"Naruto 01", "", ""},
		{"Catch-22", "", ""},
		{"Le Deuxieme Sexe Tome 1", "", ""},
		{"A Hunger Like No Other (The Immortals After Dark Series, Book 1)", "", ""},
		{"À la recherche du temps perdu, tome 1", "Du côté de chez Swann", ""},
		{"Le Seigneur des anneaux, tome 1 : La Communauté de l'anneau", "", ""},
		{"Les trois mousquetaires T.2", "", ""},
		{"Monstress, Vol. 2", "", ""},
		{"Absolute Batman Vol. 1: The Zoo", "", ""},
		{"The No. 1 Ladies' Detective Agency", "", ""},
		{"Guerre et paix, tome 1", "", ""},
		{"Vingt ans après II", "", ""},
		{"Les Misérables", "Première partie : Fantine", ""},
		{"The Lord of the Rings", "Part One: The Fellowship of the Ring", ""},
		{"City of Bones", "The Mortal Instruments Book 1", ""},
		{"Henry IV, Part 1", "", ""},
		{"Henry V", "", ""},
		{"Irish Thoroughbred (Silhouette Romance, #81)", "", ""},
		{"The Story of Civilization II", "The Life of Greece", ""},
		{"The Second World War, Vol. I", "The Gathering Storm", ""},
		{"Beast Quest", "Ferno The Fire Dragon, Vol 1", ""},
		{"Russian Roulette - Alex Rider #10", "", ""},
		{"Les Misérables, tome 1", "Jean Valjean", ""},
		{"Books of Blood Volume One", "", ""},
		{"Vox, Edge Chronicles Book 6 (Edge Chronicles)", "", ""},
		{"Oh, Baby! #3 (Katie Kazoo, Switcheroo)", "", ""},
		{"California Diaries #1", "Dawn", ""},
		{"Mark Twain's Letters V1", "", ""},
		{"Sodome et Gomorrhe", "À la recherche du temps perdu, tome 4", ""},
		{"Henry V", "", ""},
	}
	for _, c := range cases {
		m := partMark(c[0], c[1], "")
		t.Logf("%-70q %+v parentKey=%q", c[0]+" | "+c[1], m, keyOf(func() string { h, _ := splitTitle(c[0]); return h }()))
	}
}
