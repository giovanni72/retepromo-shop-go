package checkout

import (
	"context"
	"slices"

	"go.laravel.com/db"

	"app/support/fiscal"
	"app/support/paymentgateways"
)

type Coverage struct {
	Countries       []string
	WithoutShipping []string
	WithoutPayment  []string
}

// ConfiguredCoverage checks settings before an actual cart applies thresholds and provider limits.
func ConfiguredCoverage(ctx context.Context) (Coverage, error) {
	var coverage Coverage
	countries, err := AllowedCountries.OrderBy("country").Pluck[string](ctx, "country")
	if err != nil || len(countries) == 0 {
		return coverage, err
	}
	coverage.Countries = countries
	methods, err := All(ctx)
	if err != nil {
		return coverage, err
	}
	settings, err := fiscal.Load(ctx)
	if err != nil {
		return coverage, err
	}
	classes, err := db.Table("catalog_tax_classes AS c").Join("catalog_tax_rates AS r", "c.rate_id", "=", "r.id").
		WhereEq("c.active", true).WhereEq("r.active", true).Pluck[int64](ctx, "c.id")
	if err != nil {
		return coverage, err
	}
	usable := make([]Method, 0, len(methods))
	for _, method := range methods {
		if !method.Active || !method.ValidBankDetails() {
			continue
		}
		class := method.Class(settings)
		if class == nil && method.FeeValue != 0 || class != nil && !slices.Contains(classes, *class) {
			continue
		}
		if method.Kind == OnlineCheckout {
			if method.ProviderID == nil {
				continue
			}
			gateway := OnlineGateway(ctx, *method.ProviderID)
			if gateway == nil {
				continue
			}
			if currencies, ok := gateway.(paymentgateways.CurrencySupport); ok && !currencies.SupportsCurrency(settings.Currency) {
				continue
			}
		}
		usable = append(usable, method)
	}
	for _, country := range countries {
		shipping, payment := false, false
		for _, method := range usable {
			covers := slices.Contains(method.Countries, country)
			shipping = shipping || IsShipping(method.Kind) && covers
			payment = payment || IsCheckoutPayment(method.Kind) && (covers || len(method.Countries) == 0)
		}
		if !shipping {
			coverage.WithoutShipping = append(coverage.WithoutShipping, country)
		}
		if !payment {
			coverage.WithoutPayment = append(coverage.WithoutPayment, country)
		}
	}
	return coverage, nil
}
