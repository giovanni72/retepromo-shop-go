package paymentgateways

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

var ErrInvalidEvent = errors.New("invalid payment webhook")

func ValidHostedURL(raw string) bool {
	hosted, err := url.Parse(raw)
	return err == nil && hosted.Scheme == "https" && hosted.Hostname() != "" && hosted.User == nil && hosted.Opaque == ""
}

type Gateway interface {
	Scope() string
	Allows(currency string, cents int64) bool
	AllowsReturnURL(string) bool
	Create(context.Context, Charge) (Session, error)
	Inspect(context.Context, string) (Session, error)
	Expire(context.Context, string, string) (Session, error)
	CreateRefund(ctx context.Context, intent string, cents int64, currency, reference string) (Refund, error)
	InspectRefund(context.Context, string) (Refund, error)
	ListRefunds(context.Context, string) (RefundList, error)
	Event(body []byte, signature string, now time.Time) (Event, error)
}

type ElementsGateway interface {
	ElementsKey() string
	InspectElements(context.Context, string) (Session, string, error)
}

type CurrencySupport interface {
	SupportsCurrency(string) bool
}

type ExtendedLocales interface{ SupportsExtendedLocales() bool }

func ProviderLocale(g any, code, fallback string) string {
	if code == "en" || code == "it" {
		return code
	}
	if ext, ok := g.(ExtendedLocales); ok && ext.SupportsExtendedLocales() {
		switch code {
		case "fr", "de", "es":
			return code
		}
	}
	if fallback == "en" {
		return "en"
	}
	return "it"
}

type CheckoutLocaleSupport interface {
	SupportsCheckoutLocale() bool
}

type CaptureGateway interface {
	Capture(context.Context, string, string) (Session, error)
}
type ConnectionVerifier interface {
	Verify(context.Context, string) error
}

type ShippingAddress struct{ Street, Number, City, Region, Postal, Country, FirstName, LastName string }
type Charge struct {
	Shipping     *ShippingAddress `json:",omitempty"`
	Reference    string
	ReturnURL    string
	Label        string
	Currency     string
	Cents        int64
	ExpiresAt    time.Time
	Presentation string `json:",omitempty"`
	Email        string `json:",omitempty"`
	Locale       string `json:",omitempty"`
}

type AmountRange struct {
	Minimum int64 `json:"minimum"`
	Maximum int64 `json:"maximum"`
}

func (r AmountRange) Valid() bool {
	return r.Minimum > 0 && r.Maximum >= r.Minimum
}

func (r AmountRange) Allows(cents int64) bool {
	return r.Valid() && cents >= r.Minimum && cents <= r.Maximum
}

type Session struct {
	ID           string
	Intent       string
	Reference    string
	URL          string
	Currency     string
	Cents        int64
	State        string
	Presentation string `json:",omitempty"`
}

const (
	HostedPresentation   = "hosted"
	ElementsPresentation = "elements"
)

func ValidElementsKey(key string) bool {
	if len(key) > 256 {
		return false
	}
	mode, value, ok := strings.Cut(strings.TrimPrefix(key, "pk_"), "_")
	return strings.HasPrefix(key, "pk_") && ok && (mode == "test" || mode == "live") && value != "" &&
		!strings.ContainsFunc(value, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_')
		})
}

type Event struct {
	RefundID  string `json:",omitempty"`
	Reversal  bool   `json:",omitempty"`
	ID        string
	SessionID string
	Reference string
	IntentID  string
}

type Refund struct {
	Reference string `json:",omitempty"`
	ID        string
	IntentID  string
	Currency  string
	Cents     int64
	State     string
}

type RefundList struct {
	Partial bool `json:",omitempty"`
	Items   []Refund
	More    bool
}

const (
	Approved        = "approved"
	Review          = "review"
	Open            = "open"
	Processing      = "processing"
	Paid            = "paid"
	Expired         = "expired"
	RefundPending   = "pending"
	RefundSucceeded = "succeeded"
	RefundFailed    = "failed"
)
