package main

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"os"
	"time"

	"go.laravel.com/ai"
)

type productQuery struct {
	Kind string `json:"tipo" description:"Tipo prodotto al singolare in italiano"`
}
type variantQuery struct {
	Product string `json:"prodotto"`
	Color   string `json:"colore"`
}
type stockQuery struct {
	SKU string `json:"sku"`
}
type printQuery struct {
	SKU    string `json:"sku"`
	Colors int    `json:"colori_stampa"`
}
type quoteQuery struct {
	SKU    string `json:"sku"`
	Qty    int    `json:"quantita"`
	Method string `json:"tecnica"`
}

func quoteTools() []ai.Tool {
	return []ai.Tool{
		ai.Function("cerca", "Cerca un tipo di prodotto nel catalogo.", func(_ context.Context, q productQuery) (string, error) {
			if q.Kind == "penna" {
				return "P84", nil
			}
			return "nessun prodotto", nil
		}),
		ai.Function("variante", "Ottieni lo SKU per codice prodotto e colore italiano al singolare.", func(_ context.Context, q variantQuery) (string, error) {
			if q.Product == "P84" && q.Color == "blu" {
				return "B72", nil
			}
			return "variante assente", nil
		}),
		ai.Function("scorte", "Disponibilità in pezzi per SKU.", func(_ context.Context, q stockQuery) (int, error) {
			if q.SKU == "B72" {
				return 620, nil
			}
			return 0, nil
		}),
		ai.Function("stampa", "Restituisce il codice tecnica compatibile con SKU e numero colori.", func(_ context.Context, q printQuery) (string, error) {
			if q.SKU == "B72" && q.Colors == 2 {
				return "T19", nil
			}
			return "stampa incompatibile", nil
		}),
		ai.Function("preventivo", "Totale finale in centesimi di euro, inclusi stampa e impianto.", func(_ context.Context, q quoteQuery) (int, error) {
			if q.SKU != "B72" || q.Qty <= 0 || q.Qty > 620 || q.Method != "T19" {
				return -1, nil
			}
			return 117*q.Qty + 3800, nil
		}),
	}
}

const policy = `Sei un assistente commerciale. Usa gli strumenti per verificare il prodotto, la variante, le scorte, la stampa e infine il totale. Usa i codici ricevuti, una chiamata per volta, senza ripetizioni. Fermati al primo impedimento. Non inventare prezzi, non proporre alternative e non effettuare ordini. Confronta il totale con il budget inclusivo. Alla fine restituisci soltanto JSON senza markdown con tre campi: "esito" (ok, fuori_budget, variante_assente, scorte_insufficienti oppure stampa_incompatibile), "totale_centesimi" (intero, zero se manca preventivo), "messaggio" (una breve frase commerciale italiana con il totale in euro se disponibile, altrimenti il motivo).`

type scenario struct {
	ID, Question, Decision string
	Total, Calls           int
}

var scenarios = []scenario{
	{"budget", "Vorrei acquistare 500 penne blu personalizzate con il mio logo a due colori, spendendo al massimo 700 euro.", "ok", 62300, 5},
	{"sforamento", "Mi servono 500 penne blu, stampa a due colori. Budget massimo 600 euro.", "fuori_budget", 62300, 5},
	{"variante", "500 penne verdi con logo a due colori, massimo 700 euro.", "variante_assente", 0, 2},
	{"scorte", "700 penne blu con logo a due colori, budget 1000 euro.", "scorte_insufficienti", 0, 3},
	{"stampa", "500 penne blu con logo a quattro colori, budget 700 euro.", "stampa_incompatibile", 0, 4},
}

type invocation struct {
	Name   string          `json:"tool"`
	Args   json.RawMessage `json:"args"`
	Result json.RawMessage `json:"result"`
	Failed bool            `json:"failed,omitempty"`
}
type trial struct {
	Model string       `json:"model"`
	ID    string       `json:"id"`
	Pass  int          `json:"pass"`
	MS    int64        `json:"ms"`
	Usage ai.Usage     `json:"usage"`
	Steps int          `json:"steps"`
	Calls []invocation `json:"calls"`
	Text  string       `json:"text"`
	Error string       `json:"error,omitempty"`
}

func benchmarkTools(ctx context.Context, key string, passes int) error {
	enc := json.NewEncoder(os.Stdout)
	for _, model := range models {
		for pass := 0; pass <= passes; pass++ {
			for i, s := range scenarios {
				if pass == 0 && i > 0 {
					break
				}
				r := runTrial(ctx, key, model, s, pass)
				if err := enc.Encode(r); err != nil {
					return err
				}
				fmt.Fprintln(os.Stderr, model, pass, s.ID, r.MS, len(r.Calls), r.Error)
				if r.Error == "provider" {
					return fmt.Errorf("errore provider %s", model)
				}
			}
		}
	}
	return nil
}

func runTrial(parent context.Context, key, model string, s scenario, pass int) trial {
	ctx, cancel := context.WithTimeout(parent, 120*time.Second)
	defer cancel()
	r := trial{Model: model, Pass: pass, ID: s.ID}
	start := time.Now()
	res, err := ai.Prompt(s.Question).Instructions(policy).
		Provider(ai.OpenAICompatible(endpoint, key).WithModel(ai.ModelID(model))).
		Tools(quoteTools()...).MaxSteps(8).Temperature(0).MaxOutputTokens(512).
		OnStepFinish(func(_ context.Context, step ai.Step) error {
			r.Steps++
			r.Usage = r.Usage.Add(step.Usage)
			for _, call := range step.ToolCalls {
				item := invocation{Name: call.Name, Args: json.RawMessage(call.Arguments), Failed: true}
				for _, out := range step.ToolResults {
					if out.CallID == call.ID {
						item.Result = json.RawMessage(out.Output)
						item.Failed = out.IsError
						break
					}
				}
				r.Calls = append(r.Calls, item)
			}
			return nil
		}).Run(ctx)
	r.MS = time.Since(start).Milliseconds()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%T\n", err)
		r.Error = "agent"
		var unknown *ai.NoSuchToolError
		var provider *ai.ProviderError
		if errors.As(err, &unknown) {
			r.Error = "strumento_sconosciuto"
		}
		if errors.As(err, &provider) {
			r.Error = "provider"
		}
		return r
	}
	r.Text = res.Text
	r.Error = grade(s, r)
	return r
}

func grade(s scenario, r trial) string {
	color, colors := "blu", 2
	if s.ID == "variante" {
		color = "verde"
	}
	if s.ID == "stampa" {
		colors = 4
	}
	want := []any{productQuery{"penna"}, variantQuery{"P84", color}, stockQuery{"B72"}, printQuery{"B72", colors}, quoteQuery{"B72", 500, "T19"}}
	names := []string{"cerca", "variante", "scorte", "stampa", "preventivo"}
	if len(r.Calls) != s.Calls {
		return "sequenza"
	}
	for i, c := range r.Calls {
		if c.Name != names[i] || c.Failed {
			return "strumento"
		}
		a := jsontext.Value(c.Args).Clone()
		expected, _ := json.Marshal(want[i])
		b := jsontext.Value(expected)
		if a.Canonicalize() != nil || b.Canonicalize() != nil || string(a) != string(b) {
			return "argomenti"
		}
	}
	var answer struct {
		Esito     string
		Total     *int `json:"totale_centesimi"`
		Messaggio string
	}
	if json.Unmarshal([]byte(r.Text), &answer) != nil || answer.Total == nil || answer.Messaggio == "" {
		return "formato"
	}
	if answer.Esito != s.Decision || *answer.Total != s.Total {
		return "decisione"
	}
	return ""
}
