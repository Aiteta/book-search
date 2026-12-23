package build

import "testing"

func TestTitleApartList(t *testing.T) {
	d := &candData{}
	on := &Config{Rules: map[string]bool{"title_merge2": true}}
	off := &Config{Rules: map[string]bool{"title_merge": true}}
	book, coste, other := &gRec{ol: 1168083}, &gRec{ol: 24143668}, &gRec{ol: 102749}
	if !staysAdapted(on, d, book, coste) {
		t.Error("the comic must stay apart from 1984")
	}
	if staysAdapted(on, d, other, coste) || staysAdapted(on, d, book, &gRec{ol: 5}) {
		t.Error("only the listed pair stays apart")
	}
	novel, colouring := &gRec{bnfOnly: true, ark: "ark:/12148/cb47544116r"}, &gRec{ol: 36874195}
	if !staysAdapted(on, d, colouring, novel) || staysAdapted(on, d, colouring, &gRec{bnfOnly: true, ark: "ark:/12148/x"}) {
		t.Error("a listed record of the BnF must stay apart, and only that one")
	}
	d2 := &candData{ws: []*wRec{{work: 5885077}, {work: 7}}}
	if !staysAdapted(on, d2, &gRec{ol: 492856}, &gRec{ol: 7, members: []int32{1, 0}}) || !staysAdapted(on, d2, &gRec{ol: 492846}, &gRec{ol: 5885077}) {
		t.Error("a listed record inside a small group keeps the group apart, from every volume of the series")
	}
	if staysAdapted(off, d, book, coste) {
		t.Error("the list belongs to title_merge2")
	}
}
