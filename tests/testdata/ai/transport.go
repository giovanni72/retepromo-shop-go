// Included only in the temporary worker built by test-shop-network.sh.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"io"
	"net/http"
	"strings"
)

type fixtureTransport struct{}

func init() { inferenceTransport = fixtureTransport{} }

func (fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Header.Get("Authorization") != "Bearer fixture" || r.URL.String() != endpoint+"/chat/completions" {
		return nil, fmt.Errorf("unexpected inference destination")
	}
	var body struct {
		Messages []struct {
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) == 0 {
		return nil, fmt.Errorf("invalid request")
	}
	raw := body.Messages[len(body.Messages)-1].Content
	var prompt string
	if json.Unmarshal(raw, &prompt) != nil {
		var parts []struct {
			Text  string
			Image struct{ URL string } `json:"image_url"`
		}
		if err := json.Unmarshal(raw, &parts); err != nil || len(parts) != 2 {
			return nil, fmt.Errorf("expected text and one photo")
		}
		var input struct {
			Options []struct {
				Number int
				Path   string
			}
			Conditions  []string
			Description string
			Printing    bool
		}
		var img string
		for _, part := range parts {
			if part.Text != "" {
				if err := json.Unmarshal([]byte(part.Text), &input); err != nil {
					return nil, err
				}
			}
			if part.Image.URL != "" {
				img = part.Image.URL
			}
		}
		data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(img, "data:image/jpeg;base64,"))
		if err != nil {
			return nil, err
		}
		photo, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		red, _, blue, _ := photo.At(5, 5).RGBA()
		expected := "Campioni blu"
		if red > blue {
			expected = "Campioni rossi"
		}
		if len(input.Conditions) == 1 && input.Conditions[0] == "colore "+strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(expected, "rossi", "rosso"), "Campioni ")) {
			prompt = "feature"
		}
		for _, opt := range input.Options {
			if (opt.Path == expected || input.Printing && strings.HasSuffix(opt.Path, " · "+expected)) && strings.Contains(input.Description, "monocromatico") {
				prompt = fmt.Sprintf("vision-%d", opt.Number)
			}
		}
	}
	text := ""
	switch {
	case strings.Contains(prompt, `"name":"Verde salvia"`):
		text = `{"colors":[{"number":1,"hex_codes":["#A3B18A"],"certain":true}]}`
	case strings.Contains(prompt, "Consigliami dei gadget con il mio logo"):
		text = `{"families":"","reply":"Valuterei shopper o taccuini per dare visibilità al logo. Per quale occasione?","search":""}`
		if strings.Contains(prompt, "Mostrami le borse") && strings.Contains(prompt, "100") && strings.Contains(prompt, "shopper") {
			text = `{"families":"","reply":"Verifichiamo le borse per la fiera, mantenendo i 100 pezzi con logo.","search":"100 borse Alba"}`
		}
	case prompt == "feature":
		text = `{"observations":[{"number":1,"verdict":"yes","evidence":"Colore uniforme nella foto"}]}`
	case strings.Contains(prompt, "nella foto si vede"):
		area, target, feature := "categories", "Campioni rossi", "colore rosso"
		if strings.Contains(prompt, "colore blu") {
			target, feature = "Campioni blu", "colore blu"
		}
		if strings.Contains(prompt, "codice stampa") {
			area, target = "printing", "CENTRALA1"
			if strings.Contains(prompt, "SHOPA1") {
				target = "SHOPA1"
			}
		}
		text = fmt.Sprintf(`{"rules":[{"line":1,"area":%q,"action":"assign","all":["Russell"],"visual":%q,"any":[],"none":[],"targets":[%q]}]}`, area, feature, target)
	case strings.Contains(prompt, "Per il marchio Russell"):
		prefix := "SHOP"
		if strings.Contains(prompt, "CENTRALA1") {
			prefix = "CENTRAL"
		}
		text = fmt.Sprintf(`{"rules":[{"line":1,"area":"printing","action":"assign","visual":"","all":["Russell"],"any":[],"none":[],"targets":["%sA1"]},{"line":2,"area":"printing","action":"assign","visual":"","all":[],"any":["polo","felpe"],"none":[],"targets":["%sA2"]}]}`, prefix, prefix)
	case strings.Contains(prompt, "Per i taccuini"):
		target := "campioni rossi"
		if strings.Contains(prompt, "campioni blu") {
			target = "campioni blu"
		}
		text = fmt.Sprintf(`{"rules":[{"line":1,"area":"categories","action":"assign","visual":"","all":["taccuini"],"any":[],"none":[],"targets":[%q]}]}`, target)
	case strings.HasPrefix(prompt, "vision-"):
		text = fmt.Sprintf(`{"choice":%s,"certain":true,"evidence":"Colore visibile nella foto"}`, strings.TrimPrefix(prompt, "vision-"))
	case strings.Contains(prompt, "prodotti russel"):
		text = `{"tool":"explain_categories","missing_image":false,"q":"","model":"","brand":"russel","category":"","status":"","type":"","missing_category":true,"missing_print":false,"price":"","price_op":"","stock":"","stock_op":""}`
	case strings.Contains(prompt, "senza immagine"):
		text = `{"tool":"search_products","missing_image":true,"q":"","model":"","brand":"","category":"","status":"","type":"","missing_category":false,"missing_print":false,"price":"","price_op":"","stock":"","stock_op":""}`
	case strings.Contains(prompt, "Verifica collegamento"):
		text = "PRONTO"
	case strings.Contains(prompt, "Borraccia Alba"):
		text = "Borraccia da 500 ml"
	case strings.Contains(prompt, "Solo prodotti blu"):
		text = `{"color":"blue","available":true}`
	case strings.Contains(prompt, `"query":"biro"`):
		text = `{"term":"penne"}`
	case strings.Contains(prompt, "50 oppure 100"):
		text = `{"quantity":50,"compare":100}`
	case strings.Contains(prompt, "1000 borse"):
		text = `{"category":"Borse","brand":"Alba","quantity":1000}`
	case strings.Contains(prompt, "100 borse"):
		text = `{"category":"Borse","brand":"Alba","quantity":100}`
	case strings.Contains(prompt, "borse Alba"):
		text = `{"category":"Borse","brand":"Alba"}`
	default:
		return nil, fmt.Errorf("unknown synthetic query")
	}
	if strings.HasPrefix(text, "{") && !strings.Contains(text, `"reply"`) && !strings.Contains(text, `"tool"`) && !strings.Contains(text, "evidence") && !strings.Contains(text, `"rules"`) && !strings.Contains(text, `"colors"`) {
		fields := map[string]any{"term": "", "category": "", "brand": "", "quantity": 0, "size": "", "compare": 0, "partial": false, "available": false, "color": ""}
		if err := json.Unmarshal([]byte(text), &fields); err != nil {
			return nil, err
		}
		data, _ := json.Marshal(fields)
		text = string(data)
	}
	content, _ := json.Marshal(text)
	response := fmt.Sprintf(`{"id":"fixture","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":%s},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":4,"total_tokens":16}}`, content)
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(response)), Request: r}, nil
}
