package translations

import "testing"

func TestLegacyOverrides(t *testing.T) {
	expanded := Expand("admin", Lines{"Active": "Legacy", "adminCatalog.active": "Prodotti attivi"})
	if expanded["adminCatalog.active"] != "Prodotti attivi" || expanded["adminCustomers.active"] != "Legacy" || expanded["Active"] != "" {
		t.Fatal(expanded)
	}
}
