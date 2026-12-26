package shopmodules

import (
	"strings"
	"testing"
)

func TestCategoryInputIsBoundedAndDisjoint(t *testing.T) {
	valid := CategoryInput{Name: "Articolo", Options: []CategoryOption{{Number: 1, Path: "Abiti / Polo"}}}
	in := AIInput{Category: &valid, Scope: "@catalog", Model: Qwen4}
	if !in.Valid() {
		t.Fatal("text only")
	}
	for _, bad := range []AIInput{
		{Category: &valid, Model: Qwen4, Product: "ciao"},
		{Category: &valid, Model: Qwen4, Admin: &AdminPrompt{Question: "ciao"}},
		{Category: &valid, Model: Qwen4, Search: &SearchInput{Query: "borse"}},
		{Category: &CategoryInput{Name: "abc", Options: []CategoryOption{{Number: 2, Path: "X"}}}, Model: Qwen4},
		{Category: &CategoryInput{Name: "abc", Options: valid.Options, Photos: [][]byte{[]byte("https://example.test/")}}, Model: Qwen4},
		{Category: &CategoryInput{Name: "abc", Options: []CategoryOption{{Number: 1, Path: strings.Repeat("x", MaxCategoryText+1)}}}, Model: Qwen4},
	} {
		if bad.Valid() {
			t.Fatal("invalid inference accepted")
		}
	}
	for _, prediction := range []CategoryPrediction{{-1, true, "errore"}, {2, true, "fuori lista"}, {0, true, "assente"}, {1, true, ""}, {1, true, "<b>non valido</b>"}} {
		if in.acceptsOutput(AIOutput{Prediction: &prediction}) {
			t.Fatalf("invalid prediction %+v", prediction)
		}
	}
	for _, prediction := range []CategoryPrediction{{0, false, "Dati insufficienti"}, {1, true, "Polo con colletto"}} {
		if !in.acceptsOutput(AIOutput{Prediction: &prediction}) {
			t.Fatal(prediction)
		}
	}
}
