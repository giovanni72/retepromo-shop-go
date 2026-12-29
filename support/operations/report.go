package operations

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/storage"

	"app/services"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/customerregistration"
	"app/support/media"
	"app/support/storecontent"
	"app/support/storefront"
)

type Report struct {
	Infrastructure []Check   `json:"infrastructure"`
	Commerce       []Check   `json:"commerce"`
	CheckedAt      time.Time `json:"checked_at"`
}

func Inspect(ctx context.Context) Report {
	report := Report{Infrastructure: Infrastructure(ctx), Commerce: []Check{}, CheckedAt: date.Now(ctx).UTC()}
	if Blocked(report.Infrastructure) {
		return report
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	report.Infrastructure = append(report.Infrastructure, mediaStorage(ctx))
	report.Commerce = []Check{storeAvailability(ctx), catalogAvailability(ctx)}
	report.Commerce = append(report.Commerce, checkoutCoverage(ctx)...)
	report.Commerce = append(report.Commerce, accountConfirmation(ctx), informationCheck(ctx))
	return report
}

func mediaStorage(ctx context.Context) Check {
	label := lang.Get(ctx, "Media storage")
	files, err := media.Files.WhereNull("trashed_at").WhereEq("purging", false).
		OrderByDesc("id").Limit(5).Get[media.File](ctx)
	if err != nil {
		return Check{label, Error, lang.Get(ctx, "The media library could not be read.")}
	}
	if len(files) == 0 {
		return Check{label, OK, lang.Get(ctx, "The library has no active originals to check.")}
	}
	disk := storage.Use(media.Disk)
	for _, file := range files {
		original, err := disk.ReadStream(ctx, file.Original())
		if err != nil {
			return Check{label, Error, lang.Get(ctx, "At least one of the last five active originals is not accessible.")}
		}
		if err := original.Close(); err != nil {
			return Check{label, Error, lang.Get(ctx, "The check of the originals could not be completed.")}
		}
	}
	return Check{label, OK, fmt.Sprintf(lang.Get(ctx, "Opened the originals of the %d most recent active files."), len(files))}
}

func storeAvailability(ctx context.Context) Check {
	label := lang.Get(ctx, "Storefront access")
	identity, err := storefront.Identity(ctx)
	if err != nil {
		return Check{label, Error, lang.Get(ctx, "The store settings could not be read.")}
	}
	if identity.MaintenanceEnabled != nil && *identity.MaintenanceEnabled {
		return Check{label, Attention, lang.Get(ctx, "Maintenance mode is active.")}
	}
	return Check{label, OK, lang.Get(ctx, "The storefront is open to the public.")}
}

func catalogAvailability(ctx context.Context) Check {
	label := lang.Get(ctx, "Public catalogue")
	available, err := catalog.PublicProducts.WhereRaw(catalog.AvailabilityExpression).Exists(ctx)
	if err != nil {
		return Check{label, Error, lang.Get(ctx, "Catalogue availability could not be checked.")}
	}
	if !available {
		return Check{label, Attention, lang.Get(ctx, "No public products are available to buy.")}
	}
	return Check{label, OK, lang.Get(ctx, "At least one public product is available.")}
}

func checkoutCoverage(ctx context.Context) []Check {
	coverage, err := checkout.ConfiguredCoverage(ctx)
	if err != nil {
		return []Check{{"Checkout", Error, lang.Get(ctx, "The shipping and payment configuration could not be read.")}}
	}
	if len(coverage.Countries) == 0 {
		return []Check{{lang.Get(ctx, "Destination countries"), Attention, lang.Get(ctx, "No country is enabled for orders.")}}
	}
	return []Check{
		coverageCheck(ctx, lang.Get(ctx, "Delivery methods"), coverage.WithoutShipping),
		coverageCheck(ctx, lang.Get(ctx, "Payment methods available"), coverage.WithoutPayment),
	}
}

func coverageCheck(ctx context.Context, label string, missing []string) Check {
	if len(missing) != 0 {
		return Check{label, Attention, fmt.Sprintf(lang.Get(ctx, "Enabled countries without a configured method: %s."), strings.Join(missing, ", "))}
	}
	return Check{label, OK, lang.Get(ctx, "At least one method is configured for every enabled country.")}
}

func accountConfirmation(ctx context.Context) Check {
	label := lang.Get(ctx, "Customer email confirmation")
	settings, err := customerregistration.LoadSettings(ctx)
	if err != nil {
		return Check{label, Error, lang.Get(ctx, "The registration settings could not be read.")}
	}
	if settings.Mode != customerregistration.Confirmation {
		return Check{label, OK, lang.Get(ctx, "Email confirmation does not block the first sign-in.")}
	}
	if err := customerregistration.CheckConfirmationMail(ctx); err != nil {
		return Check{label, Attention, lang.Get(ctx, "Mandatory confirmation requires a valid SMTP and public URL configuration.")}
	}
	return Check{label, OK, lang.Get(ctx, "The configuration for mandatory confirmation is available.")}
}

func templateCheck(ctx context.Context) Check {
	label := lang.Get(ctx, "Information templates")
	templates, err := storecontent.LatestTemplates(ctx)
	if err != nil {
		return Check{label, Error, lang.Get(ctx, "The store settings could not be read.")}
	}
	return Check{label, OK, fmt.Sprintf(lang.Get(ctx, "%d templates available for stores."), len(templates))}
}

func informationCheck(ctx context.Context) Check {
	label := lang.Get(ctx, "Essential information")
	svc := services.From(ctx)
	if svc.Network != nil || svc.CentralInstallation {
		return templateCheck(ctx)
	}
	// During activation doctor runs with the store environment alone, before the network starts.
	if !svc.Managed {
		registry, err := db.From(ctx).Writer().Schema().HasTable(ctx, "managed_shops")
		if err != nil {
			return Check{label, Error, lang.Get(ctx, "The essential tables could not be checked.")}
		}
		if registry {
			return templateCheck(ctx)
		}
	}
	coverage, err := storecontent.Inspect(ctx)
	if err != nil {
		return Check{label, Error, lang.Get(ctx, "The store settings could not be read.")}
	}
	if coverage.Complete() && coverage.Review {
		return Check{label, Attention, lang.Get(ctx, "Store data changed. Review the affected pages.")}
	}
	status := OK
	if !coverage.Complete() {
		status = Attention
	}
	return Check{label, status, fmt.Sprintf(lang.Get(ctx, "%d of %d topics published in all store languages."), coverage.Ready, len(coverage.Items))}
}
