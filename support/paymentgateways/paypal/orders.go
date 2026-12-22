package paypal

import (
	pg "app/support/paymentgateways"
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const orders = "/v2/checkout/orders"

type object = map[string]any
type money struct {
	Currency string `json:"currency_code"`
	Value    string `json:"value"`
}

func (m money) cents() int64 {
	a, b, _ := strings.Cut(m.Value, ".")
	if a == "" || len(b) > 2 || strings.Trim(a+b, "0123456789") != "" {
		return -1
	}
	v, err := strconv.ParseInt(a+(b + "00")[:2], 10, 64)
	if err != nil {
		return -1
	}
	return v
}

type link struct{ Rel, Href string }
type transaction struct {
	ID, Status string
	Amount     money
	Links      []link
}
type unit struct {
	Reference string `json:"reference_id"`
	Amount    money
	Payee     struct {
		Merchant string `json:"merchant_id"`
	}
	Payments struct{ Captures []transaction }
}
type order struct {
	ID, Status, Intent string
	Units              []unit `json:"purchase_units"`
	Links              []link
}

func (g *Gateway) Create(ctx context.Context, c pg.Charge) (pg.Session, error) {
	if !g.Allows(c.Currency, c.Cents) || !g.AllowsReturnURL(c.ReturnURL) || !identifier.MatchString(c.Reference) {
		return pg.Session{}, invalid
	}
	locale := "it-IT"
	switch c.Locale {
	case "fr":
		locale = "fr-FR"
	case "de":
		locale = "de-DE"
	case "es":
		locale = "es-ES"
	case "en":
		locale = "en-US"
	}
	exp := object{"return_url": c.ReturnURL, "cancel_url": c.ReturnURL, "locale": locale, "user_action": "PAY_NOW", "shipping_preference": "NO_SHIPPING"}
	purchase := object{"reference_id": c.Reference, "custom_id": c.Reference, "description": c.Label, "amount": money{c.Currency, fmt.Sprintf("%d.%02d", c.Cents/100, c.Cents%100)}}
	if a := c.Shipping; a != nil {
		exp["shipping_preference"] = "SET_PROVIDED_ADDRESS"
		addr := object{"address_line_1": strings.TrimSpace(a.Street + " " + a.Number), "admin_area_2": a.City, "postal_code": a.Postal, "country_code": a.Country}
		if region := a.Region; region != "" {
			addr["admin_area_1"] = region
		}
		shipping := object{"address": addr}
		if name := strings.TrimSpace(a.FirstName + " " + a.LastName); name != "" {
			shipping["name"] = object{"full_name": name}
		}
		purchase["shipping"] = shipping
	}
	body := object{"intent": "CAPTURE", "purchase_units": []object{purchase}, "payment_source": object{"paypal": object{"experience_context": exp}}}
	var result order
	if err := g.call(ctx, orders, c.Reference, body, &result); err != nil {
		return pg.Session{}, err
	}
	if !identifier.MatchString(result.ID) {
		return pg.Session{}, invalid
	}
	if len(result.Units) == 0 || result.Units[0].Payee.Merchant == "" {
		return g.Inspect(ctx, result.ID)
	}
	return g.session(result)
}
func (g *Gateway) Inspect(ctx context.Context, id string) (pg.Session, error) {
	if !identifier.MatchString(id) {
		return pg.Session{}, invalid
	}
	var o order
	if err := g.call(ctx, orders+"/"+id, "", nil, &o); err != nil {
		return pg.Session{}, err
	}
	if o.ID != id {
		return pg.Session{State: pg.Review}, nil
	}
	return g.session(o)
}
func (g *Gateway) Capture(ctx context.Context, id, ref string) (pg.Session, error) {
	if !identifier.MatchString(id) || ref == "" {
		return pg.Session{}, invalid
	}
	var o order
	if err := g.call(ctx, orders+"/"+id+"/capture", ref, object{}, &o); err != nil {
		return pg.Session{}, err
	}
	if o.ID != id {
		return pg.Session{State: pg.Review}, nil
	}
	return g.Inspect(ctx, id)
}
func (g *Gateway) Expire(ctx context.Context, id, ref string) (pg.Session, error) {
	return g.Inspect(ctx, id)
}
func (g *Gateway) session(o order) (pg.Session, error) {
	s := pg.Session{ID: o.ID, State: pg.Review}
	if !identifier.MatchString(o.ID) || len(o.Units) != 1 || o.Intent != "CAPTURE" {
		return s, nil
	}
	u := o.Units[0]
	if u.Payee.Merchant != g.merchant {
		return s, nil
	}
	s.Reference = u.Reference
	s.Currency = u.Amount.Currency
	s.Cents = u.Amount.cents()
	if len(u.Payments.Captures) > 0 {
		if len(u.Payments.Captures) != 1 {
			return s, nil
		}
		cap := u.Payments.Captures[0]
		if !identifier.MatchString(cap.ID) || cap.Amount.Currency != s.Currency || cap.Amount.cents() != s.Cents {
			return s, nil
		}
		s.Intent = cap.ID
		switch cap.Status {
		case "COMPLETED":
			s.State = pg.Paid
		case "PENDING":
			s.State = pg.Processing
		case "FAILED", "DECLINED", "DENIED":
			s.State = pg.Expired
		}
		return s, nil
	}
	switch o.Status {
	case "CREATED", "PAYER_ACTION_REQUIRED", "SAVED":
		for _, l := range o.Links {
			if l.Rel != "approve" && l.Rel != "payer-action" {
				continue
			}
			a, e := url.Parse(l.Href)
			if e == nil && a.Scheme == "https" && a.Host == g.host && a.User == nil && a.Query().Get("token") == o.ID {
				s.URL = l.Href
				s.State = pg.Open
				break
			}
		}
	case "APPROVED":
		s.State = pg.Approved
	case "VOIDED":
		s.State = pg.Expired
	}
	return s, nil
}
