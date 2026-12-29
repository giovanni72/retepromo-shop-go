package shopmodules

import (
	"strings"
	"testing"
)

func TestConversationKeepsEstablishedQuantity(t *testing.T) {
	for input, want := range map[string]string{"borse Alba": "100 borse Alba", "50 borse": "50 borse", "": "", "borraccia da 500 ml": "borraccia da 500 ml", strings.Repeat("a", 120): strings.Repeat("a", 120)} {
		a := Advice{Search: input}
		a.KeepQuantity(100)
		if a.Search != want {
			t.Fatal(input, a.Search)
		}
	}
}

func TestConversationPaperFormatsAreNotAmounts(t *testing.T) {
	in := ConversationInput{Locale: "it", Message: "Verranno 260 persone. Vorrei qualcosa per prendere appunti."}
	advice := Advice{Reply: "Per 260 persone ti suggerisco un taccuino A5 o un blocco A6."}
	if !in.Accepts(advice) {
		t.Fatal("paper format refused")
	}
	advice.Search = "260 taccuini A5"
	if in.Accepts(advice) {
		t.Fatal("unrequested format in search")
	}
	in.Message = "Cerco 260 taccuini a5"
	if !in.Accepts(advice) || in.Accepts(Advice{Reply: "Costano 5 euro."}) || in.Accepts(Advice{Reply: "Consegna in 5 giorni."}) {
		t.Fatal("paper format confused with numeric value")
	}
}

func TestConversationBoundaries(t *testing.T) {
	step := Exchange{Customer: "Per la fiera, 500 pezzi entro 1,50 € ciascuno", Answer: "Preferisci qualcosa da scrivania?"}
	input := ConversationInput{Locale: "it", Message: "Mostrami i taccuini", History: []Exchange{step}}
	in := AIInput{Model: Qwen4, Conversation: &input}
	if !in.Valid() || !in.acceptsOutput(AIOutput{Advice: &Advice{Reply: "Verifichiamo il tuo limite di 1,50 €.", Search: "500 taccuini"}}) {
		t.Fatal("valid handoff refused")
	}
	for _, bad := range []ConversationInput{
		{Locale: "it", Message: " "},
		{Locale: "it", Message: strings.Repeat("è", 501)},
		{Locale: "it\n", Message: "Aiuto"},
		{Locale: "it", Message: "Aiuto", History: []Exchange{{Customer: "ciao"}}},
		{Locale: "it", Message: "Aiuto", History: []Exchange{{Customer: "ciao", Answer: strings.Repeat("a", 801)}}},
		{Locale: "it", Message: "Aiuto", History: []Exchange{step, step, step, step, step, step, step, step, step}},
	} {
		if bad.Valid() {
			t.Errorf("accepted invalid conversation %+v", bad)
		}
	}
	for _, bad := range []Advice{
		{Reply: "Che articolo stai cercando?"},
		{Reply: "Disponibili a 1 euro."},
		{Reply: "Consegna in 48 ore."},
		{Reply: "Ho un'offerta.", Search: "200 taccuini"},
		{Reply: "<img>"},
		{Reply: "Visita https://example.com"},
		{Reply: "Quale colore? Quale prezzo?"},
		{Reply: "Consultiamo il catalogo", Search: strings.Repeat("z", 121)},
	} {
		if in.acceptsOutput(AIOutput{Advice: &bad}) {
			t.Error(bad)
		}
	}
	if in.acceptsOutput(AIOutput{Text: "PRONTO"}) {
		t.Fatal("wrong response type")
	}
	in.Search = &SearchInput{Query: "borse"}
	if in.Valid() {
		t.Fatal("mixed tasks")
	}
}
