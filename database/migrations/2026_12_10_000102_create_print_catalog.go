package migrations

import (
	"context"
	_ "embed"
	"strings"

	"go.laravel.com/db"
)

//go:embed print_catalog.sql
var printCatalogSQL string

func createPrintCatalog(ctx context.Context) error {
	for statement := range strings.SplitSeq(printCatalogSQL, ";") {
		if strings.TrimSpace(statement) != "" {
			if _, err := db.Exec(ctx, statement); err != nil {
				return err
			}
		}
	}
	return nil
}
