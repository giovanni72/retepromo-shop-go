package shopmodules

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"app/internal/releasefeed"
	"app/support/paymentgateways"
)

func ServePayment(ctx context.Context, socket, token string, health Health, gateway paymentgateways.Gateway) error {
	if !health.Policy.Valid() || gateway.Scope() != health.Policy.Scope {
		return errors.New("configurazione di esecuzione del modulo non valida")
	}
	return serve(ctx, socket, token, paymentHandler(token, health, gateway), 43*time.Second, 35*time.Second)
}

func serve(ctx context.Context, socket, token string, handler http.Handler, writeTimeout, drainTimeout time.Duration) error {
	if !filepath.IsAbs(socket) || !releasefeed.ValidDigest(token) {
		return errors.New("configurazione di esecuzione del modulo non valida")
	}
	root, err := os.Lstat(filepath.Dir(socket))
	if err != nil || !root.IsDir() || root.Mode().Perm() != 0o700 {
		return errors.New("il socket del modulo richiede una directory privata")
	}
	info, err := os.Lstat(socket)
	if err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("il percorso del socket del modulo è occupato")
		}
		if err := os.Remove(socket); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := os.Chmod(socket, 0o600); err != nil {
		return err
	}

	server := &http.Server{Handler: handler,
		ReadHeaderTimeout: time.Second, ReadTimeout: 4 * time.Second, WriteTimeout: writeTimeout}
	ended := make(chan error, 1)
	go func() { ended <- server.Serve(listener) }()
	select {
	case err := <-ended:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), drainTimeout)
		defer cancel()
		if err := server.Shutdown(drain); err != nil {
			_ = server.Close()
			return err
		}
	}
	return nil
}

func paymentHandler(token string, health Health, gateway paymentgateways.Gateway) http.Handler {
	mux := http.NewServeMux()
	localized, ok := gateway.(paymentgateways.CheckoutLocaleSupport)
	supportsCheckoutLocale := ok && localized.SupportsCheckoutLocale()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if supportsCheckoutLocale {
			w.Header().Set(checkoutLocaleHeader, "1")
			if ext, ok := gateway.(paymentgateways.ExtendedLocales); ok && ext.SupportsExtendedLocales() {
				w.Header().Set("X-RetePromo-Extra-Locales", "fr,de,es")
			}
		}
		_ = json.NewEncoder(w).Encode(health)
	})
	mux.HandleFunc("POST /payment", func(w http.ResponseWriter, r *http.Request) {
		var input paymentRequest
		if decodeJSON(r.Body, 384<<10, &input) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if input.Action == "create" && (!health.Policy.Allows(input.Charge.Currency, input.Charge.Cents) ||
			(input.Charge.Locale != "" && !supportsCheckoutLocale)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		response, err := performPayment(ctx, gateway, input)
		if errors.Is(err, paymentgateways.ErrInvalidEvent) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	})
	return authorizeModule(token, health.Policy.Scope, mux)
}

func authorizeModule(token, scope string, handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get(scopeHeader) != scope {
			w.WriteHeader(http.StatusConflict)
			return
		}
		handler.ServeHTTP(w, r)
	})
}

func performPayment(ctx context.Context, gateway paymentgateways.Gateway, input paymentRequest) (response paymentResponse, err error) {
	switch input.Action {
	case "create":
		response.Session, err = gateway.Create(ctx, input.Charge)
	case "capture":
		capture, ok := gateway.(paymentgateways.CaptureGateway)
		if !ok {
			return response, ErrUnavailable
		}
		response.Session, err = capture.Capture(ctx, input.ID, input.Reference)
	case "verify":
		verifier, ok := gateway.(paymentgateways.ConnectionVerifier)
		if !ok {
			return response, ErrUnavailable
		}
		err = verifier.Verify(ctx, input.Reference)
	case "inspect":
		response.Session, err = gateway.Inspect(ctx, input.ID)
	case "inspect-elements":
		elements, ok := gateway.(paymentgateways.ElementsGateway)
		if !ok || elements.ElementsKey() == "" {
			return response, ErrUnavailable
		}
		response.Session, response.ClientSecret, err = elements.InspectElements(ctx, input.ID)
	case "expire":
		response.Session, err = gateway.Expire(ctx, input.ID, input.Reference)
	case "refund":
		response.Refund, err = gateway.CreateRefund(ctx, input.Intent, input.Cents, input.Charge.Currency, input.Reference)
	case "inspect-refund":
		response.Refund, err = gateway.InspectRefund(ctx, input.ID)
	case "list-refunds":
		response.List, err = gateway.ListRefunds(ctx, input.Intent)
	case "event":
		response.Event, err = gateway.Event(input.Body, input.Signature, input.Now)
	default:
		err = errors.New("operazione di pagamento non riconosciuta")
	}
	return response, err
}
