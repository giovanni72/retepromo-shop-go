package translations

import "testing"

func TestLegacyOverrides(t *testing.T) {
	expanded := Expand("admin", Lines{"Active": "Legacy", "adminCatalog.active": "Prodotti attivi"})
	if expanded["adminCatalog.active"] != "Prodotti attivi" || expanded["adminCustomers.active"] != "Legacy" || expanded["Active"] != "" {
		t.Fatal(expanded)
	}
}

func TestLocalizedCatalogs(t *testing.T) {
	for _, code := range []string{"fr", "de", "es"} {
		lines, err := Additions(code)
		if err != nil {
			t.Fatal(err)
		}
		for area, dict := range Standard() {
			for key, p := range dict {
				if !Valid(p.English, lines[key]) {
					t.Errorf("%s %s %q: %q", code, area, key, lines[key])
				}
			}
		}
	}
	ctx := With(t.Context(), Overrides{"configurator": {"Supply": "Locale"}})
	if Localized(ctx, "configurator", "fr")["Supply"] != "Locale" || Localized(t.Context(), "configurator", "fr")["Supply"] != "Fourniture" {
		t.Fatal("cross-store phrase leak")
	}
}
