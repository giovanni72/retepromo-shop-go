package shopmodules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"app/support/paymentgateways"
)

const (
	SocketEnv            = "SHOP_MODULE_SOCKET"
	TokenEnv             = "SHOP_MODULE_TOKEN"
	scopeHeader          = "X-RetePromo-Module-Scope"
	checkoutLocaleHeader = "X-RetePromo-Checkout-Locale"
)

var ErrUnavailable = errors.New("modulo di pagamento non disponibile")

type Policy struct {
	Scope         string                                 `json:"scope"`
	Currency      string                                 `json:"currency,omitempty"`
	Minimum       int64                                  `json:"minimum,omitempty"`
	Maximum       int64                                  `json:"maximum,omitempty"`
	AmountLimits  map[string]paymentgateways.AmountRange `json:"amount_limits,omitempty"`
	AllowHTTP     bool                                   `json:"allow_http"`
	WebhookHeader string                                 `json:"webhook_header,omitempty"`
	ElementsKey   string                                 `json:"elements_key,omitempty"`
}

var webhookHeader = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,59}$`)
var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

func (p Policy) Valid() bool {
	if p.Scope == "" || len(p.Scope) > 120 || strings.ContainsAny(p.Scope, " \t\r\n") ||
		!p.validLimits() ||
		(p.ElementsKey != "" && !paymentgateways.ValidElementsKey(p.ElementsKey)) {
		return false
	}
	switch strings.ToLower(p.WebhookHeader) {
	case "":
		return true
	case "authorization", "proxy-authorization", "cookie", "x-retepromo-module-scope":
		return false
	default:
		return webhookHeader.MatchString(p.WebhookHeader)
	}
}

func (p Policy) validLimits() bool {
	if p.AmountLimits == nil {
		return len(p.Currency) == 3 && p.legacyRange().Valid()
	}
	if len(p.AmountLimits) == 0 || p.Currency != "" || p.Minimum != 0 || p.Maximum != 0 {
		return false
	}
	for currency, limit := range p.AmountLimits {
		if !currencyCode.MatchString(currency) || !limit.Valid() {
			return false
		}
	}
	return true
}

func (p Policy) legacyRange() paymentgateways.AmountRange {
	return paymentgateways.AmountRange{Minimum: p.Minimum, Maximum: p.Maximum}
}

func (p Policy) Allows(currency string, cents int64) bool {
	return p.amountRange(currency).Allows(cents)
}

func (p Policy) amountRange(currency string) paymentgateways.AmountRange {
	if p.AmountLimits != nil {
		return p.AmountLimits[currency]
	}
	if currency == p.Currency {
		return p.legacyRange()
	}
	return paymentgateways.AmountRange{}
}

type Health struct {
	Descriptor Descriptor `json:"descriptor"`
	Policy     Policy     `json:"policy"`
}

type paymentRequest struct {
	Action    string
	Charge    paymentgateways.Charge
	ID        string
	Intent    string
	Reference string
	Cents     int64
	Body      []byte
	Signature string
	Now       time.Time
}

type paymentResponse struct {
	Session      paymentgateways.Session
	Refund       paymentgateways.Refund
	List         paymentgateways.RefundList
	Event        paymentgateways.Event
	ClientSecret string `json:",omitempty"`
}

type PaymentClient struct {
	eventAt         atomic.Int64
	tenantSocket    string
	packageBlocked  atomic.Bool
	token           string
	expect          Health
	client          *http.Client
	checkoutLocale  atomic.Bool
	extendedLocales atomic.Bool
}

func NewPaymentClient(root string, entry Entry) (*PaymentClient, error) {
	if entry.Settings == nil {
		return nil, ErrUnavailable
	}
	token, err := Token(root, entry.ID)
	if err != nil {
		return nil, err
	}
	return &PaymentClient{
		token: token, client: unixClient(Socket(root, entry.ID), 45*time.Second), expect: Health{
			Descriptor: Descriptor{ID: entry.ID, Version: entry.Version, Protocol: Protocol, Capability: PaymentGateway},
			Policy:     entry.Settings.Policy,
		},
	}, nil
}

func unixClient(socket string, timeout time.Duration) *http.Client {

	dialer := net.Dialer{Timeout: time.Second}
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		},
	}
	return &http.Client{Transport: transport, Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (c *PaymentClient) Scope() string           { return c.expect.Policy.Scope }
func (c *PaymentClient) SignatureHeader() string { return c.expect.Policy.WebhookHeader }

func (c *PaymentClient) Allows(currency string, cents int64) bool {
	return c.expect.Policy.Allows(currency, cents)
}

func (c *PaymentClient) AmountRange(currency string) paymentgateways.AmountRange {
	return c.expect.Policy.amountRange(currency)
}

func (c *PaymentClient) SupportsCurrency(currency string) bool {
	return c.expect.Policy.amountRange(currency).Valid()
}

func (c *PaymentClient) SupportsExtendedLocales() bool { return c.extendedLocales.Load() }
func (c *PaymentClient) SupportsCheckoutLocale() bool  { return c.checkoutLocale.Load() }

func (c *PaymentClient) AllowsReturnURL(raw string) bool {
	origin, err := url.Parse(raw)
	return err == nil && origin.Hostname() != "" && origin.User == nil &&
		(origin.Scheme == "https" || (c.expect.Policy.AllowHTTP && origin.Scheme == "http"))
}

func (c *PaymentClient) PackageBlocked() bool { return c.packageBlocked.Load() }

func (c *PaymentClient) Version() string { return c.expect.Descriptor.Version }

func (c *PaymentClient) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var health Health
	headers, err := c.call(ctx, http.MethodGet, "/health", nil, &health)
	if err != nil || !reflect.DeepEqual(health, c.expect) {
		c.extendedLocales.Store(false)
		c.checkoutLocale.Store(false)
		return ErrUnavailable
	}
	c.extendedLocales.Store(headers.Get("X-RetePromo-Extra-Locales") == "fr,de,es")
	c.checkoutLocale.Store(headers.Get(checkoutLocaleHeader) == "1")
	return nil
}

func (c *PaymentClient) Create(ctx context.Context, charge paymentgateways.Charge) (paymentgateways.Session, error) {
	if !c.Allows(charge.Currency, charge.Cents) {
		return paymentgateways.Session{}, errors.New("importo o valuta fuori dai limiti del modulo di pagamento")
	}
	response, err := c.payment(ctx, paymentRequest{Action: "create", Charge: charge})
	return response.Session, err
}

func (c *PaymentClient) Capture(ctx context.Context, id, reference string) (paymentgateways.Session, error) {
	response, err := c.payment(ctx, paymentRequest{Action: "capture", ID: id, Reference: reference})
	return response.Session, err
}
func (c *PaymentClient) Verify(ctx context.Context, address string) error {
	_, err := c.payment(ctx, paymentRequest{Action: "verify", Reference: address})
	return err
}
func (c *PaymentClient) Inspect(ctx context.Context, id string) (paymentgateways.Session, error) {
	response, err := c.payment(ctx, paymentRequest{Action: "inspect", ID: id})
	return response.Session, err
}

func (c *PaymentClient) ElementsKey() string { return c.expect.Policy.ElementsKey }

func (c *PaymentClient) InspectElements(ctx context.Context, id string) (paymentgateways.Session, string, error) {
	if c.ElementsKey() == "" {
		return paymentgateways.Session{}, "", ErrUnavailable
	}
	response, err := c.payment(ctx, paymentRequest{Action: "inspect-elements", ID: id})
	return response.Session, response.ClientSecret, err
}

func (c *PaymentClient) Expire(ctx context.Context, id, reference string) (paymentgateways.Session, error) {
	response, err := c.payment(ctx, paymentRequest{Action: "expire", ID: id, Reference: reference})
	return response.Session, err
}

func (c *PaymentClient) CreateRefund(ctx context.Context, intent string, cents int64, currency, reference string) (paymentgateways.Refund, error) {
	response, err := c.payment(ctx, paymentRequest{Action: "refund", Charge: paymentgateways.Charge{Currency: currency}, Intent: intent, Cents: cents, Reference: reference})
	return response.Refund, err
}

func (c *PaymentClient) InspectRefund(ctx context.Context, id string) (paymentgateways.Refund, error) {
	response, err := c.payment(ctx, paymentRequest{Action: "inspect-refund", ID: id})
	return response.Refund, err
}

func (c *PaymentClient) ListRefunds(ctx context.Context, intent string) (paymentgateways.RefundList, error) {
	response, err := c.payment(ctx, paymentRequest{Action: "list-refunds", Intent: intent})
	return response.List, err
}

func (c *PaymentClient) LastSignedEvent() int64 { return c.eventAt.Load() }

func (c *PaymentClient) Event(body []byte, signature string, now time.Time) (paymentgateways.Event, error) {
	timeout := 3 * time.Second
	if c.expect.Descriptor.ID == PayPal {
		timeout = 35 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	response, err := c.payment(ctx, paymentRequest{Action: "event", Body: body, Signature: signature, Now: now})
	if err == nil && response.Event.ID != "" {
		c.eventAt.Store(now.Unix())
	}
	return response.Event, err
}

func (c *PaymentClient) payment(ctx context.Context, input paymentRequest) (paymentResponse, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return paymentResponse{}, err
	}
	var response paymentResponse
	_, err = c.call(ctx, http.MethodPost, "/payment", bytes.NewReader(raw), &response)
	return response, err
}

func (c *PaymentClient) call(ctx context.Context, method, path string, body io.Reader, output any) (http.Header, error) {
	request, err := http.NewRequestWithContext(ctx, method, "http://module"+path, body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set(scopeHeader, c.Scope())
	request.Header.Set("Content-Type", "application/json")
	response, err := c.client.Do(request)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnprocessableEntity && path == "/payment" {
		return nil, paymentgateways.ErrInvalidEvent
	}
	if response.StatusCode != http.StatusOK || decodeJSON(response.Body, 256<<10, output) != nil {
		return nil, ErrUnavailable
	}
	return response.Header, nil
}

func decodeJSON(reader io.Reader, limit int64, sink any) error {
	raw, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return errors.New("messaggio del modulo troppo grande")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(sink); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("messaggio del modulo con dati aggiuntivi")
	}
	return nil
}
