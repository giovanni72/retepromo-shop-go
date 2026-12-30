package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/internal/shopmodules"
	"app/internal/shops"
	"app/modules/product-configurator/rules"
	"app/services"
	"app/support/customization"
	"app/tests"
)

// Only allow catalogue relations. Temporary tables shadow the empty test schema
// for this request transaction, without importing customer or order records.
func loadRemoCatalogue(t *testing.T, ctx context.Context, path string) {
	t.Helper()
	const tables = "catalog_tax_classes catalog_tax_rates catalog_tax_rules catalog_tax_settings catalog_tax_zone_countries catalog_tax_zone_rules catalog_tax_zones catalog_brands catalog_categories catalog_option_values catalog_options catalog_product_categories catalog_product_colors catalog_product_options catalog_products catalog_variants catalog_variant_values print_codes print_types print_positions print_combinations print_prices print_tiers product_print_codes product_print_exclusions customer_groups customer_group_quantity_tiers shop_checkout_settings"
	remaining := strings.Fields(tables)
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	dec := json.NewDecoder(file)
	if !db.From(ctx).InTransaction() {
		t.Fatal("missing test transaction")
	}
	for {
		var fixture struct {
			Table string
			Rows  json.RawMessage
		}
		if err := dec.Decode(&fixture); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		idx := slices.Index(remaining, fixture.Table)
		if idx < 0 {
			t.Fatal("unexpected catalogue relation")
		}
		name := remaining[idx]
		remaining = slices.Delete(remaining, idx, idx+1)
		if _, err := db.Exec(ctx, "CREATE TEMP TABLE "+name+" ON COMMIT DROP AS SELECT * FROM json_populate_recordset(NULL::public."+name+", ?::json)", string(fixture.Rows)); err != nil {
			t.Fatal(name, err)
		}
	}
	if len(remaining) != 0 {
		t.Fatal("missing", remaining)
	}
	for _, index := range []string{"catalog_products(id)", "catalog_product_options(product_id)", "catalog_variants(product_id)", "catalog_product_categories(product_id)", "catalog_product_categories(category_id)", "catalog_product_colors(product_id)", "catalog_categories(id)", "product_print_codes(product_id)", "print_combinations(code_id)", "print_prices(combination_id)", "catalog_option_values(id)"} {
		if _, err := db.Exec(ctx, "CREATE INDEX ON "+index); err != nil {
			t.Fatal(err)
		}
	}
}

func localRemoWorker(t *testing.T) *shopmodules.AIClient {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "remo-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	binary := filepath.Join(root, "worker")
	if data, err := exec.Command("go", "build", "-o", binary, "../../modules/ai-assistant").CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if err = shopmodules.EnsureToken(root, shopmodules.Assistant); err != nil {
		t.Fatal(err)
	}
	token, err := shopmodules.Token(root, shopmodules.Assistant)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), binary, "serve")
	cmd.Env = []string{shopmodules.SocketEnv + "=" + shopmodules.Socket(root, shopmodules.Assistant), shopmodules.TokenEnv + "=" + token, "SHOP_AI_SETTINGS=" + filepath.Join(home, ".omlx", "settings.json")}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Signal(os.Interrupt); cmd.Wait() })
	client, err := shopmodules.NewAIClient(root, shopmodules.Entry{ID: shopmodules.Assistant, Version: shopmodules.ColorWorkerVersion, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if client.Ready(t.Context()) == nil {
			return client
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("local worker unavailable")
	return nil
}

type catalogueHit struct {
	Model      string              `json:"model"`
	Name       string              `json:"name"`
	Slug       string              `json:"slug"`
	Estimate   catalogueEstimate   `json:"estimate"`
	Techniques []catalogueEstimate `json:"techniques,omitempty"`
}

type catalogueEstimate struct {
	Family       string `json:"family"`
	SKU          string `json:"sku"`
	Variant      int64  `json:"variant_id"`
	VariantLabel string `json:"variant,omitempty"`
	Quantity     int    `json:"quantity"`
	Example      bool   `json:"example"`
	Managed      bool   `json:"managed"`
	Net          int64  `json:"net"`
	Gross        int64  `json:"gross"`
	PrintGross   int64  `json:"print_gross"`
	Technique    string `json:"technique,omitempty"`
	Position     string `json:"position,omitempty"`
	Combination  int64  `json:"combination,omitempty"`
	PrintNet     int64  `json:"print_net"`
	Tier         int    `json:"tier_minimum,omitempty"`
}

func checkRemoQuote(t *testing.T, shop *laraveltest.Client, hit catalogueHit) {
	t.Helper()
	e := hit.Estimate
	data := map[string]any{"country": "IT", "lines": []map[string]any{{"variant_id": e.Variant, "quantity": e.Quantity}}}
	q := shop.PostJSON("/products/"+hit.Slug+"/quote", data).AssertOK().JSON[struct {
		Net     int64 `json:"goods_net,string"`
		Gross   int64 `json:"goods_gross,string"`
		Options []struct {
			Upload bool  `json:"allows_upload"`
			ID     int64 `json:"combination_id"`
			Net    int64 `json:"net,string"`
			Gross  int64 `json:"gross,string"`
		} `json:"options"`
	}]()
	net, gross := q.Net, q.Gross
	if e.Combination != 0 {
		found := false
		for _, o := range q.Options {
			if e.Combination == o.ID {
				if !o.Upload || strings.Contains(strings.ToLower(e.Technique), "imbustamento") {
					t.Error("not an artwork position", e)
				}
				net += o.Net
				gross += o.Gross
				found = true
			}
		}
		if !found {
			t.Error("missing print combination", e)
		}
	}
	if net != e.Net || gross != e.Gross || e.PrintGross != gross-q.Gross {
		t.Errorf("%s checkout mismatch %d/%d vs %d/%d", hit.Model, net, gross, e.Net, e.Gross)
	}
}

func remoLab(t *testing.T) (*laraveltest.Client, *shopmodules.AIClient) {
	t.Helper()
	path := os.Getenv("REMO_REAL_CATALOGUE")
	if path == "" {
		t.Skip("requires a local catalogue snapshot")
	}
	shop := tests.New(t)
	loadRemoCatalogue(t, shop.Context(), path)
	engine, _ := rulesSocket(t, rules.Evaluate)
	svc := services.From(shop.Context())
	svc.ModuleConfigurator = engine
	svc.Configurator = customization.External(engine)
	svc.AISearch = true
	return catalogOperatorClient(withRulesVersion(shop)), localRemoWorker(t)
}

func TestRemoCatalogueLab(t *testing.T) {
	shop, client := remoLab(t)
	report, err := os.OpenFile(os.Getenv("REMO_REAL_REPORT"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer report.Close()
	type scenario struct {
		id, message string
		quantity    int
		printed     bool
		ceiling     int64
		want        string
		empty       bool
	}
	cases := []scenario{
		{"idee", "Consigliami dei gadget da regalare con il mio logo", 0, true, 0, "", false},
		{"fiera", "Consigliami dei gadget con il mio logo da regalare in fiera. Sono 500 pezzi, massimo 2 euro l’uno.", 500, true, 100000, "", false},
		{"penne", "Cerco 500 penne con logo per un congresso, massimo 2 euro a pezzo.", 500, true, 100000, "penn", false},
		{"rosse", "Cerco 500 penne rosse con logo per un congresso.", 500, true, 0, "penn", false},
		{"borracce", "Consigliami 100 borracce con logo entro 8 euro a pezzo.", 100, true, 80000, "borracc", false},
		{"economiche", "Vorrei 300 penne neutre, budget totale 120 euro.", 300, false, 12000, "penn", false},
		{"tazze", "Confronta delle tazze stampate per 80 persone. Budget totale 600 euro.", 80, true, 60000, "tazz", true},
		{"tazze-96", "Verifica 96 pezzi", 96, true, 60000, "tazz", false},
		{"tazze-144", "Confronta 144 tazze stampate. Massimo 600 euro in tutto.", 144, true, 60000, "tazz", false},
		{"cambio", "Mi correggo, 500 pezzi e al massimo 2 euro l’uno. Niente penne.", 500, true, 100000, "!penn", false},
		{"quantita", "Mostrami le penne in plastica.", 500, true, 100000, "penn", false},
		{"zaini", "Mi servono 50 zaini personalizzati per i dipendenti.", 50, true, 0, "zain", false},
		{"abbigliamento", "Consigliami 100 polo uomo manica corta con logo.", 100, true, 0, "polo uomo manica corta", false},
		{"ricamo", "Vorrei 100 polo uomo manica corta taglia M con ricamo lato cuore.", 100, true, 0, "polo uomo manica corta", false},
		{"tecnica-assente", "Vorrei 500 penne con ricamo.", 500, true, 0, "penn", true},
		{"no-penne", "Devo distribuire 500 gadget con logo in fiera entro 2 euro al pezzo. Niente penne.", 500, true, 100000, "!penn", false},
		{"troppo-basso", "Cerco 100 borracce con logo a massimo 0,01 € ciascuna.", 100, true, 100, "borracc", true},
		{"no-stampa", "Cercami 100 portachiavi personalizzati con il logo.", 100, true, 0, "portachiav", true},
		{"stock", "Vorrei 900000 borracce neutre.", 900000, false, 0, "borracc", true},
		{"neutro", "Confrontami 150 portachiavi neutri per una festa.", 150, false, 0, "portachiav", false},
	}
	budget := os.Getenv("REMO_BUDGET_LAB") == "1"
	if budget {
		cases = []scenario{
			{"clienti", "Ho un budget complessivo di 500 euro. Vorrei regalare delle borracce personalizzate ai miei clienti. Quante ne posso acquistare?", 0, true, 50000, "borracc", false},
			{"acciaio", "Con un budget di 500 euro, quante borracce in acciaio con logo posso regalare ai clienti?", 0, true, 50000, "borracc", false},
			{"confezioni", "Con 500 euro quante tazze stampate posso acquistare?", 0, true, 50000, "tazz", false},
			{"rosse", "Con 120 euro in tutto quante penne rosse con logo posso acquistare?", 0, true, 12000, "penn", false},
			{"netto", "Budget totale di 350 euro IVA esclusa. Quante shopper con logo posso ordinare?", 0, true, 35000, "shopper", false},
			{"due-limiti", "Vorrei delle borracce personalizzate, budget totale di 500 euro e massimo 4 euro al pezzo. Quante ne posso ordinare?", 0, true, 50000, "borracc", false},
			{"polo", "Quante polo uomo manica corta taglia M personalizzate posso ordinare con un budget di 650 euro?", 0, true, 65000, "polo uomo manica corta", false},
			{"ricamo", "Budget totale 800 euro per polo uomo manica corta taglia M con ricamo lato cuore. Quante ne posso acquistare?", 0, true, 80000, "polo uomo manica corta", false},
			{"neutre", "Con 250 euro quante borracce neutre posso ordinare?", 0, false, 25000, "borracc", false},
			{"revisionato", "Invece quante ne posso comprare con un budget di 400 euro?", 0, true, 40000, "borracc", false},
			{"minimo", "Quante tazze con stampa posso avere con un budget di 1 euro?", 0, true, 100, "tazz", true},
			{"unitario", "Cerco penne con logo a 1 euro al pezzo. Quante ne posso avere?", 0, true, 0, "penn", true},
			{"inclusa", "Vorrei borracce con logo. Budget 500 euro spedizione inclusa. Quante ne posso avere?", 0, true, 50000, "borracc", true},
			{"vincolo", "Voglio 100 polo uomo manica corta taglia M con il logo per il team, budget totale 1200 euro.", 100, true, 120000, "polo uomo manica corta", false},
		}
	}
	for mi, model := range shopmodules.AIModels() {
		if only := os.Getenv("REMO_LAB_MODEL"); only != "" && model != only {
			continue
		}
		for i, c := range cases {
			if only := os.Getenv("REMO_LAB_CASE"); only != "" && c.id != only {
				continue
			}
			t.Run(fmt.Sprintf("%d-%s", mi, c.id), func(t *testing.T) {
				browser := shop.WithIP(fmt.Sprintf("192.0.2.%d", i+1+mi*50))
				prompt := shopmodules.ConversationInput{Locale: "it", Message: c.message}
				if c.id == "revisionato" {
					prompt.History = []shopmodules.Exchange{{Customer: "Vorrei 100 borracce con logo per i clienti", Answer: "Controllo il catalogo."}}
				}
				if c.id == "tazze-96" {
					prompt.History = []shopmodules.Exchange{{Customer: "Confronta delle tazze stampate per 80 persone. Budget totale 600 euro.", Answer: "La quantità richiesta non rispetta le confezioni disponibili. Verifico 96 pezzi?"}}
				}
				if c.id == "cambio" || c.id == "quantita" {
					prompt.History = []shopmodules.Exchange{{Customer: "Consigliami dei gadget da regalare con il mio logo", Answer: "Per quale occasione?"}, {Customer: "Per una fiera, 500 pezzi entro 2 euro l’uno.", Answer: "Preferisci penne o borracce?"}}
					if c.id == "cambio" {
						prompt.History[1].Customer = "Per una fiera, 300 pezzi entro 4 euro l’uno."
					}
				}
				in := browser.PostJSON(shops.ConversationPath, prompt).AssertOK().JSON[struct {
					Conversation shopmodules.ConversationInput `json:"conversation"`
					Quantity     int                           `json:"quantity"`
				}]()
				start := time.Now()
				out, err := client.Generate(t.Context(), shopmodules.AIInput{Model: model, Scope: "@catalog", Conversation: &in.Conversation})
				if err != nil {
					stats, _ := client.Stats(t.Context(), "@catalog")
					t.Fatal(err, in.Conversation.Valid(), len(in.Conversation.Catalogue), stats)
				}
				aiMS := time.Since(start).Milliseconds()
				out.Advice.KeepQuantity(in.Quantity)
				start = time.Now()
				req := map[string]any{"conversation": prompt, "families": out.Advice.Families, "country": "IT"}
				if query := out.Advice.Search; query != "" {
					vocab := browser.PostJSON("/ai-search", map[string]string{"locale": "it", "q": query, "chat": "browse"}).AssertOK().JSON[struct {
						Input  shopmodules.SearchInput `json:"input"`
						Brands map[string]string       `json:"brands"`
					}]()
					search := shopmodules.AIInput{Model: model, Scope: "@catalog", Search: &vocab.Input}
					if !search.Valid() || vocab.Input.Chat != "browse" {
						t.Fatal("invalid vocabulary", query)
					}
					res, err := client.Generate(t.Context(), search)
					if err != nil {
						res, err = client.Generate(t.Context(), search)
					}
					if err != nil {
						stats, _ := client.Stats(t.Context(), "@catalog")
						t.Fatal("ricerca", err, query, stats)
					}
					req["brand"], req["color"], req["size"] = vocab.Brands[res.Filters.Brand], res.Filters.Color, res.Filters.Size
				}
				searchMS := time.Since(start).Milliseconds()
				start = time.Now()
				data := browser.PostJSON("/assistant/recommendations", req).AssertOK().JSON[struct {
					Items    []catalogueHit `json:"items"`
					Maximize bool           `json:"maximize"`
					Net      bool           `json:"net_budget"`
					NextPack int            `json:"next_pack"`
					Quantity int            `json:"quantity"`
					Printed  bool           `json:"printed"`
				}]()
				hits := data.Items
				if data.Maximize != (budget && c.quantity == 0 && c.ceiling != 0) || data.Net != (c.id == "netto") {
					t.Errorf("budget mode %s maximize=%v net=%v", c.id, data.Maximize, data.Net)
				}
				if budget && c.id == "polo" && !slices.ContainsFunc(hits, func(h catalogueHit) bool { return len(h.Techniques) > 0 }) {
					t.Error("missing comparison between techniques")
				}
				if data.Quantity != c.quantity || data.Printed != c.printed {
					t.Errorf("%s wrong quantity or print setting %d %v", c.id, data.Quantity, data.Printed)
				}
				if c.id == "tazze" && data.NextPack != 96 {
					t.Error("wrong pack suggestion", data.NextPack)
				}
				elapsed := time.Since(start).Milliseconds()
				if err := json.NewEncoder(report).Encode(map[string]any{"id": c.id, "model": model, "conversation": prompt, "next_pack": data.NextPack, "advice": out.Advice, "items": hits, "ai_ms": aiMS, "search_ms": searchMS, "catalogue_ms": elapsed}); err != nil {
					t.Fatal(err)
				}
				t.Log(model, c.id, out.Advice.Families, len(hits), aiMS, elapsed)
				if (len(hits) == 0) != c.empty || len(hits) > 3 {
					t.Errorf("unexpected result count %d for %s", len(hits), c.id)
				}
				for _, h := range hits {
					e := h.Estimate
					if e.Family == "Borracce" && strings.Contains(strings.ToLower(h.Name), "portabicchiere") {
						t.Error("holder offered as bottle", h.Model)
					}
					variants := db.Table("catalog_variants").WhereEq("id", e.Variant).WhereEq("sku", e.SKU).WhereEq("active", true).WhereRaw("stock >= ?", e.Quantity)
					if c.id == "rosse" {
						variants = variants.WhereRaw("EXISTS (SELECT FROM catalog_product_colors pc WHERE pc.product_id=catalog_variants.product_id AND 'red'=ANY(pc.families) AND value_ids::jsonb @> jsonb_build_array(pc.value_id))")
					}
					if c.id == "acciaio" {
						variants = variants.WhereRaw("EXISTS (SELECT FROM catalog_products p WHERE p.id=catalog_variants.product_id AND lower(split_part(p.description, 'tappo', 1)) LIKE '%acciaio%' AND lower(p.description) NOT LIKE '%alluminio%')")
					}
					if c.id == "ricamo" {
						variants = variants.WhereRaw("EXISTS (SELECT FROM catalog_option_values v JOIN catalog_options o ON o.id=v.option_id WHERE o.name='Taglia' AND v.name='M' AND value_ids::jsonb @> jsonb_build_array(v.id))")
						if !strings.HasPrefix(e.Technique, "Ricamo") || e.Position != "Lato Cuore" {
							t.Error("wrong print", e)
						}
					}
					if e.Example != (c.quantity == 0 && !data.Maximize) {
						t.Error("example label", e)
					}
					if valid, err := variants.Exists(browser.Context()); err != nil || !valid {
						t.Error("wrong variant, color or stock", e.SKU, err)
					}
					if e.Quantity < 1 || c.quantity != 0 && e.Quantity != c.quantity || c.printed != (e.Combination != 0) || e.Gross <= 0 || c.ceiling != 0 && !data.Net && e.Gross > c.ceiling {
						t.Error(c.id, h)
					}
					if c.want != "" && strings.Contains(strings.ToLower(e.Family), strings.TrimPrefix(c.want, "!")) == strings.HasPrefix(c.want, "!") {
						t.Error("irrelevant", c.id, e.Family)
					}
					checkRemoQuote(t, browser, h)
					if budget {
						options := append([]catalogueEstimate{e}, h.Techniques...)
						for i, o := range options {
							if i > 0 {
								alt := h
								alt.Estimate = o
								checkRemoQuote(t, browser, alt)
								if o.Quantity > e.Quantity || o.Technique == e.Technique || o.VariantLabel == "" {
									t.Error("wrong print alternative", o)
								}
							}
							total := o.Gross
							if data.Net {
								total = o.Net
							}
							if total > c.ceiling || (c.id == "due-limiti" && total > 400*int64(o.Quantity)) {
								t.Error("budget exceeded", o)
							}
							if data.Maximize {
								checkNextPack(t, browser, h.Slug, o, c.ceiling, data.Net, c.id == "due-limiti")
							}
						}
					}
				}
			})
		}
	}
}

// Check the next complete pack against the public quote, independently of the optimizer.
func checkNextPack(t *testing.T, shop *laraveltest.Client, slug string, e catalogueEstimate, ceiling int64, net, unit bool) {
	t.Helper()
	row, err := db.Table("catalog_variants AS v").Join("catalog_products AS p", "v.product_id", "=", "p.id").WhereEq("v.id", e.Variant).Select("p.packs", "v.stock").First[struct{ Packs, Stock int }](shop.Context())
	if err != nil {
		t.Fatal(err)
	}
	if row.Packs < 1 || e.Quantity%row.Packs != 0 {
		t.Fatal("invalid pack size", e)
	}
	next := e.Quantity + row.Packs
	if e.Managed && next > row.Stock || next > 999999 {
		return
	}
	data := map[string]any{"country": "IT", "lines": []map[string]any{{"variant_id": e.Variant, "quantity": next}}}
	q := shop.PostJSON("/products/"+slug+"/quote", data).AssertOK().JSON[struct {
		Net     int64 `json:"goods_net,string"`
		Gross   int64 `json:"goods_gross,string"`
		Options []struct {
			ID    int64 `json:"combination_id"`
			Net   int64 `json:"net,string"`
			Gross int64 `json:"gross,string"`
		} `json:"options"`
	}]()
	if e.Combination != 0 {
		found := false
		for _, o := range q.Options {
			if e.Combination == o.ID {
				q.Net += o.Net
				q.Gross += o.Gross
				found = true
			}
		}
		if !found {
			t.Fatal("print option disappeared", slug)
		}
	}
	price := q.Gross
	if net {
		price = q.Net
	}
	if price <= ceiling && (!unit || price <= 400*int64(next)) {
		t.Error("another pack fits", slug, next, price, ceiling)
	}
}

func TestRemoLocalColorEstimates(t *testing.T) {
	if os.Getenv("REMO_REAL_COLORS") != "1" {
		t.Skip("set REMO_REAL_COLORS=1 to test the local oMLX worker")
	}
	client := localRemoWorker(t)
	input := shopmodules.ColorInput{Brand: "Example", Rows: []shopmodules.ColorName{
		{Number: 1, Name: "Verde salvia"},
		{Number: 2, Name: "Blu petrolio"},
		{Number: 3, Name: "Avorio / Verde bosco"},
		{Number: 4, Name: "Antracite melange"},
		{Number: 5, Name: "LM+", PhotoHex: "#7ac667"},
		{Number: 6, Name: "C12", NameEN: "Dusty rose"},
		{Number: 7, Name: "Rosso bianco blu"},
		{Number: 8, Name: "Non specificato"},
	}}
	out, err := client.Generate(t.Context(), shopmodules.AIInput{Model: shopmodules.Qwen4, Scope: "@catalog", Colors: &input})
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range []int{1, 1, 2, 1, 1, 1, 3, 0} {
		codes := out.Colors.Colors[i].HexCodes
		certain := out.Colors.Colors[i].Certain
		t.Logf("%s %v certain=%t", input.Rows[i].Name, codes, certain)
		if (i == 0 && !certain) || (i == 4 || i == 7) && certain {
			t.Errorf("unexpected confidence for %s", input.Rows[i].Name)
		}
		if len(codes) != n {
			t.Errorf("expected %d codes for %s", n, input.Rows[i].Name)
		}
	}
	t.Logf("oMLX input %d output %d", out.InputTokens, out.OutputTokens)
	for i, name := range []string{"Ecrù blu", "Rosso bianco", "Bianco arancio", "Bianco blu", "Bianco giallo", "Bianco rosso", "Bianco verde", "Bianco nero"} {
		input.Rows[i] = shopmodules.ColorName{Number: i + 1, Name: name}
	}
	out, err = client.Generate(t.Context(), shopmodules.AIInput{Model: shopmodules.Qwen4, Scope: "@catalog", Colors: &input})
	if err != nil {
		t.Fatal(err)
	}
	for i, row := range out.Colors.Colors {
		if len(row.HexCodes) != 2 {
			t.Errorf("expected two codes for %s, got %v", input.Rows[i].Name, row.HexCodes)
		}
	}
	t.Logf("oMLX two-tone input %d output %d", out.InputTokens, out.OutputTokens)
	input.Brand = ""
	for i, name := range []string{"camouflage bianco", "rainbow", "design", "test1", "test2", "test3", "ecru blu", "rosso bianco"} {
		input.Rows[i] = shopmodules.ColorName{Number: i + 1, Name: name}
	}
	out, err = client.Generate(t.Context(), shopmodules.AIInput{Model: shopmodules.Qwen4, Scope: "@catalog", Colors: &input})
	if err != nil {
		t.Fatal(err)
	}
	for i, row := range out.Colors.Colors {
		t.Logf("%s %v", input.Rows[i].Name, row.HexCodes)
		if i == 1 && len(row.HexCodes) != 0 {
			t.Error("rainbow must stay unassigned")
		}
		if i >= 6 && len(row.HexCodes) != 2 {
			t.Errorf("missing two-tone estimate for %s", input.Rows[i].Name)
		}
	}
}
