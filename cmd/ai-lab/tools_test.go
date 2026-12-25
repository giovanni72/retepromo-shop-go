package main

import (
	"testing"

	"go.laravel.com"
	"go.laravel.com/aitest"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
)

func TestQuoteTools(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Env: config.NewEnv(map[string]string{"APP_ENV": "testing"})})
	fake := aitest.New(client).PreventStrayPrompts()
	fake.Respond(
		aitest.Call("cerca", productQuery{"penna"}),
		aitest.Call("variante", variantQuery{"P84", "blu"}),
		aitest.Call("scorte", stockQuery{"B72"}),
		aitest.Call("stampa", printQuery{"B72", 2}),
		aitest.Call("preventivo", quoteQuery{"B72", 500, "T19"}),
		aitest.Text(`{"esito":"ok","totale_centesimi":62300,"messaggio":"Totale 623 euro."}`),
	)
	r := runTrial(client.Context(), "fake", models[0], scenarios[0], 1)
	if r.Error != "" || len(r.Calls) != 5 || string(r.Calls[4].Result) != "62300" {
		t.Fatalf("%+v", r)
	}
	fake.AssertPromptedCount(6)
	if grade(scenarios[1], r) != "decisione" {
		t.Fatal("budget superato ignorato")
	}
	if grade(scenarios[3], r) != "sequenza" {
		t.Fatal("preventivo senza disponibilità accettato")
	}
	r.Calls[4].Args = []byte(`{"tecnica":"T19","quantita":499,"sku":"B72"}`)
	if grade(scenarios[0], r) != "argomenti" {
		t.Fatal("quantità errata accettata")
	}
}
