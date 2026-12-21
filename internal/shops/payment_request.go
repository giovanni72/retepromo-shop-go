package shops

import (
	"app/internal/shopmodules"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"time"
)

const PaymentConnectionPath = "/admin/payment-connections"

// Intercept only this resource. The shop validates the session, CSRF and
// password. Neither the provider secrets nor registry access enter its process.
func (n *Network) paymentRequest(w http.ResponseWriter, r *http.Request, s Store, site *Instance) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if !n.ownerPayments(s.Domain) || s.AssistedOwnerID != 0 || s.hold != "" || s.Removal != "" {
		w.WriteHeader(403)
		return
	}
	var input struct {
		paymentInput
		Password string
		Active   *bool
		Reveal   string `json:"reveal"`
	}
	if r.Method == http.MethodPost {
		body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
		if e != nil || json.Unmarshal(body, &input) != nil || input.Password == "" || len(input.Password) > 1024 {
			w.WriteHeader(422)
			_, _ = w.Write([]byte(`{"errors":{"payment":["Dati non validi. Controlla la password."]}}`))
			return
		}
		if input.Reveal != "" && (input.Active != nil || input.Verify || input.PayPal != nil || input.Stripe != nil || input.Operation != "" || input.Revision == nil || *input.Revision != s.Revision || !slices.Contains(s.Modules, input.Provider)) {
			w.WriteHeader(http.StatusConflict)
			return
		}
		data := map[string]any{"password": input.Password}
		if input.Active != nil {
			if input.Revision == nil || *input.Revision != s.Revision || !slices.Contains(s.Modules, input.Provider) || input.Stripe != nil || input.PayPal != nil || input.Verify {
				w.WriteHeader(409)
				return
			}
			data["active"] = *input.Active
			data["provider"] = input.Provider
			data["webhook"] = n.origin(s.Domain) + "/api/payments/" + input.Provider + "/webhook"
			if input.Provider == shopmodules.PayPal && s.PayPalConfigured {
				if k, e := n.paypalKeys(s); e == nil {
					data["webhook"] = n.paypalWebhook(s.Domain, k.Mode)
				}
			}
		}
		auth, _ := json.Marshal(data)
		r.Body = io.NopCloser(bytes.NewReader(auth))
		r.ContentLength = int64(len(auth))
		r.Header.Del("Content-Length")
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("X-Shop-Payment-Bridge", site.paymentBridge)
	r.Header.Set("Accept", "application/json")
	r.Header.Del("Accept-Encoding")
	res := httptest.NewRecorder()
	site.traffic.serve(res, r, site)
	for _, cookie := range res.Header().Values("Set-Cookie") {
		w.Header().Add("Set-Cookie", cookie)
	}
	var id paymentIdentity
	var events map[string]int64
	_ = json.Unmarshal(res.Body.Bytes(), &events)
	proof := "view"
	if r.Method == http.MethodPost {
		proof = "confirmed"
	}
	if res.Code != 200 || res.Header().Get("X-Shop-Payment-Owner") != proof || json.Unmarshal(res.Body.Bytes(), &id) != nil || id.Actor < 1 {
		if res.Code == 422 || res.Code == 429 || res.Code == 419 {
			w.WriteHeader(res.Code)
			if res.Code == 422 {
				_, _ = w.Write([]byte(`{"errors":{"payment":["Controlla password, credenziali, webhook e valuta del metodo."]}}`))
			}
		} else {
			w.WriteHeader(403)
		}
		return
	}
	if r.Method == http.MethodPost {
		if input.Reveal != "" {
			value := n.savedPaymentField(s, input.Provider, input.Reveal)
			if value == "" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if err := n.writeActivity(s.Domain, 0, "Consultazione "+input.Provider, fmt.Sprintf("Proprietario locale %d · campo %s · revisione %d", id.Actor, input.Reveal, s.Revision)); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"value": value})
			return
		}
		if input.Active != nil {
			n.Record(s.Domain, 0, "Stato checkout "+input.Provider, fmt.Sprintf("Proprietario locale %d · attivo %t", id.Actor, *input.Active))
			_ = json.NewEncoder(w).Encode(map[string]string{"result": "updated"})
			return
		}
		if input.Verify && input.Stripe == nil && input.PayPal == nil {
			switch input.Provider {
			case shopmodules.PayPal:
				if k, e := n.paypalKeys(s); e == nil {
					input.PayPal = &k
				}
			case shopmodules.Stripe:
				if k, e := n.stripeKeys(s); e == nil {
					input.Stripe = &k
				}
			}
		}
		input.bridge = site.paymentBridge
		result, e := n.connections.submit(s, id, input.paymentInput, time.Now())
		if e != nil {
			w.WriteHeader(409)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]string{"result": result})
		return
	}
	result := ""
	if op := r.URL.Query().Get("operation"); op != "" {
		result = n.connections.status(s, id, op)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"result": result, "revision": s.Revision, "connections": n.paymentCards(s, events)})
}

func (n *Network) savedPaymentField(s Store, provider, field string) string {
	switch provider {
	case shopmodules.Stripe:
		if s.StripeConfigured {
			if k, e := n.stripeKeys(s); e == nil {
				return map[string]string{"account": k.Account, "secret": k.Secret, "webhook": k.Webhook, "publishable": k.Publishable}[field]
			}
		}
	case shopmodules.PayPal:
		if s.PayPalConfigured {
			if k, e := n.paypalKeys(s); e == nil {
				return map[string]string{"merchant": k.Merchant, "secret": k.Secret, "webhook": k.Webhook, "client": k.Client}[field]
			}
		}
	}
	return ""
}

type paymentCard struct {
	Publishable bool   `json:"publishable,omitempty"`
	Provider    string `json:"provider"`
	Account     string `json:"account"`
	Mode        string `json:"mode"`
	URL         string `json:"url"`
	SandboxURL  string `json:"sandboxUrl,omitempty"`
	EventAt     int64  `json:"eventAt"`
	Unavailable bool   `json:"unavailable"`
}

func masked(v string) string {
	if len(v) <= 4 {
		return "••••"
	}
	return "••••" + v[len(v)-4:]
}
func (n *Network) paymentCards(s Store, events map[string]int64) []paymentCard {
	out := []paymentCard{}
	for _, provider := range s.Modules {
		card := paymentCard{Provider: provider, EventAt: events[provider], URL: n.origin(s.Domain) + "/api/payments/" + provider + "/webhook"}
		switch provider {
		case shopmodules.Stripe:
			card.Unavailable = s.StripeUnavailable
			if s.StripeConfigured {
				k, e := n.stripeKeys(s)
				if e == nil {
					card.Account = masked(k.Account)
					card.Mode = stripeMode(k)
					card.Publishable = k.Publishable != ""
				} else {
					card.Unavailable = true
				}
			}
		case shopmodules.PayPal:
			card.SandboxURL = n.sandboxWebhook(s.Domain)
			card.Unavailable = s.PayPalUnavailable
			if s.PayPalConfigured {
				k, e := n.paypalKeys(s)
				if e == nil {
					card.Account = masked(k.Merchant)
					card.Mode = k.Mode
				} else {
					card.Unavailable = true
				}
			}
		default:
			continue
		}
		out = append(out, card)
	}
	return out
}
