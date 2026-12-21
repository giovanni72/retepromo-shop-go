package shops

import (
	"app/internal/shopmodules"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"time"
)

const PaymentConnectionPath = "/admin/payment-connections"

// Intercept only this resource. The shop validates the session, CSRF and
// password. Neither the provider secrets nor registry access enter its process.
func (n *Network) paymentRequest(w http.ResponseWriter, r *http.Request, s Store, site *Instance) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if n.paymentsDisabled || s.AssistedOwnerID != 0 || s.hold != "" || s.Removal != "" {
		w.WriteHeader(403)
		return
	}
	var input struct {
		paymentInput
		Password string
	}
	if r.Method == http.MethodPost {
		body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
		if e != nil || json.Unmarshal(body, &input) != nil || input.Password == "" || len(input.Password) > 1024 {
			w.WriteHeader(422)
			return
		}
		auth, _ := json.Marshal(map[string]string{"password": input.Password})
		r.Body = io.NopCloser(bytes.NewReader(auth))
		r.ContentLength = int64(len(auth))
		r.Header.Del("Content-Length")
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Del("Accept-Encoding")
	res := httptest.NewRecorder()
	site.traffic.serve(res, r, site)
	for _, cookie := range res.Header().Values("Set-Cookie") {
		w.Header().Add("Set-Cookie", cookie)
	}
	var id paymentIdentity
	if res.Code != 200 || res.Header().Get("X-Shop-Payment-Owner") != "confirmed" || json.Unmarshal(res.Body.Bytes(), &id) != nil || id.Actor < 1 {
		if res.Code == 422 || res.Code == 429 || res.Code == 419 {
			w.WriteHeader(res.Code)
		} else {
			w.WriteHeader(403)
		}
		return
	}
	if r.Method == http.MethodPost {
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
	_ = json.NewEncoder(w).Encode(map[string]any{"result": result, "revision": s.Revision, "modules": s.Modules})
}
