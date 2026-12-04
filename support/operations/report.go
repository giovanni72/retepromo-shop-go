package operations

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/storage"

	"app/support/catalog"
	"app/support/checkout"
	"app/support/customerregistration"
	"app/support/media"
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
	report.Commerce = append(report.Commerce, accountConfirmation(ctx))
	return report
}

func mediaStorage(ctx context.Context) Check {
	const label = "Archivio media"
	files, err := media.Files.WhereNull("trashed_at").WhereEq("purging", false).
		OrderByDesc("id").Limit(5).Get[media.File](ctx)
	if err != nil {
		return Check{label, Error, "Impossibile leggere la libreria media."}
	}
	if len(files) == 0 {
		return Check{label, OK, "La libreria non contiene originali attivi da verificare."}
	}
	disk := storage.Use(media.Disk)
	for _, file := range files {
		original, err := disk.ReadStream(ctx, file.Original())
		if err != nil {
			return Check{label, Error, "Almeno uno degli ultimi cinque originali attivi non è accessibile."}
		}
		if err := original.Close(); err != nil {
			return Check{label, Error, "Impossibile completare il controllo degli originali."}
		}
	}
	return Check{label, OK, fmt.Sprintf("Aperti gli originali dei %d file attivi più recenti.", len(files))}
}

func storeAvailability(ctx context.Context) Check {
	const label = "Accesso alla vetrina"
	identity, err := storefront.Identity(ctx)
	if err != nil {
		return Check{label, Error, "Impossibile leggere le impostazioni del negozio."}
	}
	if identity.MaintenanceEnabled != nil && *identity.MaintenanceEnabled {
		return Check{label, Attention, "La modalità manutenzione è attiva."}
	}
	return Check{label, OK, "La vetrina è aperta al pubblico."}
}

func catalogAvailability(ctx context.Context) Check {
	const label = "Catalogo pubblico"
	available, err := catalog.PublicProducts.WhereRaw(catalog.AvailabilityExpression).Exists(ctx)
	if err != nil {
		return Check{label, Error, "Impossibile verificare la disponibilità del catalogo."}
	}
	if !available {
		return Check{label, Attention, "Non ci sono prodotti pubblici disponibili all’acquisto."}
	}
	return Check{label, OK, "Almeno un prodotto pubblico risulta disponibile."}
}

func checkoutCoverage(ctx context.Context) []Check {
	coverage, err := checkout.ConfiguredCoverage(ctx)
	if err != nil {
		return []Check{{"Checkout", Error, "Impossibile leggere la configurazione di spedizioni e pagamenti."}}
	}
	if len(coverage.Countries) == 0 {
		return []Check{{"Destinazioni", Attention, "Nessun paese è abilitato a ricevere ordini."}}
	}
	return []Check{
		coverageCheck("Consegna", coverage.WithoutShipping),
		coverageCheck("Pagamento", coverage.WithoutPayment),
	}
}

func coverageCheck(label string, missing []string) Check {
	if len(missing) != 0 {
		return Check{label, Attention, "Paesi abilitati senza un metodo configurato: " + strings.Join(missing, ", ") + "."}
	}
	return Check{label, OK, "Almeno un metodo configurato per ogni paese abilitato."}
}

func accountConfirmation(ctx context.Context) Check {
	const label = "Conferma email clienti"
	settings, err := customerregistration.LoadSettings(ctx)
	if err != nil {
		return Check{label, Error, "Impossibile leggere le impostazioni di registrazione."}
	}
	if settings.Mode != customerregistration.Confirmation {
		return Check{label, OK, "La conferma email non blocca il primo accesso."}
	}
	if err := customerregistration.CheckConfirmationMail(ctx); err != nil {
		return Check{label, Attention, "Per la conferma obbligatoria serve una configurazione SMTP e URL pubblico valida."}
	}
	return Check{label, OK, "Configurazione per la conferma obbligatoria disponibile."}
}
