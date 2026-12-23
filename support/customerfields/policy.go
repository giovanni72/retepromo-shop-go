package customerfields

import (
	"context"

	"go.laravel.com/db"

	"app/models"
	texts "app/resources/translations"
)

type Mode string

const (
	Hidden   Mode = "hidden"
	Optional Mode = "optional"
	Required Mode = "required"
)

type Scope string

const (
	All      Scope = ""
	Account  Scope = "customer"
	Shipping Scope = "shipping"
	Billing  Scope = "billing"
)

type Field struct {
	Name         string `json:"name"`
	Scope        Scope  `json:"scope"`
	Label        string `json:"label"`
	LabelEN      string `json:"label_en"`
	MaxLength    int    `json:"maxLength"`
	Autocomplete string `json:"autocomplete"`
	Locked       bool   `json:"locked"`
	private      Mode
	business     Mode
}

var fields = []Field{
	{"email", Account, "Email", "Email", 254, "email", true, Required, Required},
	{"first_name", Account, "Nome", "First name", 100, "given-name", false, Required, Required},
	{"last_name", Account, "Cognome", "Last name", 100, "family-name", false, Required, Required},
	{"account_phone", Account, "Telefono di contatto", "Contact phone", 40, "tel", false, Optional, Optional},
	{"phone", Shipping, "Telefono", "Phone", 40, "shipping tel", false, Required, Required},
	{"recipient_first_name", Shipping, "Nome del destinatario", "Recipient first name", 100, "shipping given-name", false, Required, Required},
	{"recipient_last_name", Shipping, "Cognome del destinatario", "Recipient last name", 100, "shipping family-name", false, Required, Required},
	{"shipping_company", Shipping, "Azienda", "Company", 160, "shipping organization", false, Optional, Optional},
	{"shipping_country", Shipping, "Paese", "Country", 2, "shipping country", true, Required, Required},
	{"shipping_street", Shipping, "Via o piazza", "Street", 160, "off", false, Required, Required},
	{"shipping_number", Shipping, "Numero civico", "House number", 20, "off", false, Required, Required},
	{"shipping_extra", Shipping, "Scala, interno o altre indicazioni", "Apartment, suite or other details", 160, "shipping address-line2", false, Optional, Optional},
	{"shipping_postal", Shipping, "CAP o codice postale", "Postal code", 20, "shipping postal-code", false, Required, Required},
	{"shipping_city", Shipping, "Città", "City", 100, "shipping address-level2", false, Required, Required},
	{"shipping_region", Shipping, "Provincia o stato", "State or province", 100, "shipping address-level1", false, Required, Required},
	{"delivery_notes", Shipping, "Note per la consegna", "Delivery notes", 1000, "off", false, Optional, Optional},
	{"billing_first_name", Billing, "Nome dell’intestatario", "Billing first name", 100, "billing given-name", false, Optional, Hidden},
	{"billing_last_name", Billing, "Cognome dell’intestatario", "Billing last name", 100, "billing family-name", false, Optional, Hidden},
	{"billing_company", Billing, "Ragione sociale", "Legal company name", 160, "billing organization", false, Hidden, Required},
	{"billing_country", Billing, "Paese", "Country", 2, "billing country", true, Required, Required},
	{"billing_street", Billing, "Via o piazza", "Street", 160, "off", false, Required, Required},
	{"billing_number", Billing, "Numero civico", "House number", 20, "off", false, Required, Required},
	{"billing_extra", Billing, "Scala, interno o altre indicazioni", "Apartment, suite or other details", 160, "billing address-line2", false, Optional, Optional},
	{"billing_postal", Billing, "CAP o codice postale", "Postal code", 20, "billing postal-code", false, Required, Required},
	{"billing_city", Billing, "Città", "City", 100, "billing address-level2", false, Required, Required},
	{"billing_region", Billing, "Provincia o stato", "State or province", 100, "billing address-level1", false, Required, Required},
	{"vat_id", Billing, "Partita IVA", "VAT number", 40, "off", false, Hidden, Required},
	{"tax_id", Billing, "Codice fiscale", "Tax identification number", 40, "off", false, Required, Optional},
	{"recipient_code", Billing, "Codice destinatario SDI", "SDI recipient code", 7, "off", false, Hidden, Optional},
	{"pec", Billing, "PEC", "Certified email (PEC)", 254, "off", false, Hidden, Optional},
}

type Choices map[models.CustomerType]map[string]Mode

type Policy struct {
	translate func(string) string
	Revision  int64            `json:"revision"`
	Overrides db.JSON[Choices] `json:"-"`
}

func Load(ctx context.Context) (Policy, error) {
	policy, err := db.Table("customer_field_policy").WhereEq("id", 1).First[Policy](ctx)
	policy.translate = func(key string) string { return texts.Get(ctx, key) }
	return policy, err
}

func (p Policy) text(italian, english string) string {
	if p.translate != nil {
		return p.translate(english)
	}
	return italian
}

func (p Policy) mode(field Field, kind models.CustomerType) Mode {
	if value, ok := p.Overrides.V[kind][field.Name]; ok {
		return value
	}
	if kind == models.BusinessCustomer {
		return field.business
	}
	return field.private
}

func (p Policy) Choices(scope Scope) Choices {
	selected := fields
	if scope != All {
		selected = Fields(scope)
	}
	choices := Choices{}
	for _, kind := range []models.CustomerType{models.PrivateCustomer, models.BusinessCustomer} {
		choices[kind] = make(map[string]Mode, len(selected))
		for _, field := range selected {
			choices[kind][field.Name] = p.mode(field, kind)
		}
	}
	return choices
}

func (p Policy) ForAdministration() Policy {
	modes := p.Choices(All)
	for _, fields := range modes {
		for name, mode := range fields {
			if mode == Hidden {
				fields[name] = Optional
			}
		}
	}
	p.Overrides = db.NewJSON(modes)
	return p
}

func Save(ctx context.Context, revision int64, overrides Choices) (bool, error) {
	updated, err := db.Table("customer_field_policy").WhereEq("id", 1).WhereEq("revision", revision).
		Update(ctx, db.Values{"overrides": db.JSON[Choices]{V: overrides}, "revision": revision + 1})
	return updated == 1, err
}

func Overrides(choices Choices) (Choices, bool) {
	defaults := Policy{}.Choices(All)
	if len(choices) != len(defaults) {
		return nil, false
	}
	overrides := Choices{}
	for kind, defaultModes := range defaults {
		if len(choices[kind]) != len(defaultModes) {
			return nil, false
		}
		overrides[kind] = map[string]Mode{}
		for _, field := range fields {
			mode := choices[kind][field.Name]
			if (mode != Hidden && mode != Optional && mode != Required) || (field.Locked && mode != Required) {
				return nil, false
			}
			if mode != defaultModes[field.Name] {
				overrides[kind][field.Name] = mode
			}
		}
	}
	return overrides, true
}

func Fields(scope Scope) []Field {
	selected := make([]Field, 0)
	for _, field := range fields {
		if field.Scope == scope {
			selected = append(selected, field)
		}
	}
	return selected
}

func (p Policy) Visible(scope Scope, kind models.CustomerType, stored map[string]any) map[string]string {
	visible := map[string]string{}
	for _, field := range Fields(scope) {
		if p.mode(field, kind) != Hidden {
			visible[field.Name], _ = stored[field.Name].(string)
		}
	}
	return visible
}
