package commands

import (
	"context"

	"go.laravel.com/console"

	"app/support/operations"
)

type Doctor struct{}

func (*Doctor) Name() string { return "doctor" }
func (*Doctor) Description() string {
	return "Verifica database, archivio immagini e configurazione del negozio"
}

func (*Doctor) Run(ctx context.Context, c *console.Console) error {
	report := operations.Inspect(ctx)
	writeChecks(c, "Infrastruttura", report.Infrastructure)
	if len(report.Commerce) != 0 {
		c.NewLine()
		writeChecks(c, "Configurazione di vendita", report.Commerce)
	}
	if operations.Blocked(report.Infrastructure) || operations.Blocked(report.Commerce) {
		return console.Exit(1)
	}
	return nil
}

func writeChecks(c *console.Console, title string, checks []operations.Check) {
	c.Line(title)
	rows := make([][]string, 0, len(checks))
	for _, check := range checks {
		status := "OK"
		switch check.Status {
		case operations.Attention:
			status = "Da verificare"
		case operations.Error:
			status = "Errore"
		}
		rows = append(rows, []string{check.Label, status, check.Message})
	}
	c.Table([]string{"Controllo", "Esito", "Dettaglio"}, rows)
}
