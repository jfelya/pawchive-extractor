package creators

import (
	"testing"

	"pawchive-extractor/internal/pawchive"
)

func testCatalogue() *Catalogue {
	return &Catalogue{items: []pawchive.Creator{
		{ID: "5043939", Name: "Lewdua", PublicID: "lewdua", Service: "patreon", Favorited: 3062},
		{ID: "44514730", Name: "Lewdia", PublicID: "lewdia", Service: "fanbox", Favorited: 3},
		{ID: "59261102", Name: "EggCandy", PublicID: "eggcandy", Service: "fanbox", Favorited: 4333},
		{ID: "3295915", Name: "Maplestar", PublicID: "maplestar", Service: "patreon", Favorited: 2000},
		{ID: "79018763", Name: "AlexTheAnteater", PublicID: "alextheanteater", Service: "patreon", Favorited: 318},
	}}
}

func TestCatalogueExactBeatsSimilar(t *testing.T) {
	got := testCatalogue().Search("lewdia", 10)
	if len(got) < 2 {
		t.Fatalf("expected at least two results, got %+v", got)
	}
	if got[0].Name != "Lewdia" {
		t.Fatalf("exact match must be first: %+v", got)
	}
	if got[1].Name != "Lewdua" {
		t.Fatalf("close name should follow: %+v", got)
	}
}

func TestCatalogueHandlesTypos(t *testing.T) {
	got := testCatalogue().Search("maplstr", 3)
	if len(got) == 0 || got[0].Name != "Maplestar" {
		t.Fatalf("typo search failed: %+v", got)
	}
}

func TestCatalogueIgnoresMultibyteNoise(t *testing.T) {
	c := &Catalogue{items: []pawchive.Creator{
		{ID: "1", Name: "かぷろにうむ", PublicID: "capronium", Service: "fanbox"},
	}}
	if got := c.Search("maplstr", 5); len(got) != 0 {
		t.Fatalf("unrelated name matched: %+v", got)
	}
}

func TestCataloguePrefixAndEmpty(t *testing.T) {
	got := testCatalogue().Search("egg", 5)
	if len(got) == 0 || got[0].Name != "EggCandy" {
		t.Fatalf("prefix search failed: %+v", got)
	}
	if got := testCatalogue().Search("zzzzzz", 5); len(got) != 0 {
		t.Fatalf("unexpected results: %+v", got)
	}
}

func TestLevenshtein(t *testing.T) {
	if d := levenshtein("lewdia", "lewdua"); d != 1 {
		t.Fatalf("distance = %d", d)
	}
	if d := levenshtein("", "abc"); d != 3 {
		t.Fatalf("distance = %d", d)
	}
}
