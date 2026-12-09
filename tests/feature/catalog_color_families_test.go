package feature_test

import (
	"testing"

	"go.laravel.com/db"

	"app/tests"
)

func TestCatalogColorFamiliesFollowHexCodes(t *testing.T) {
	ctx := tests.New(t).Context()
	for hex, want := range map[string]string{
		`["#000000"]`: "black", `["#1b1b1b"]`: "black", `["#ffffff"]`: "white", `["#f5f5f0"]`: "white",
		`["#808080"]`: "grey", `["#767474", "#d6d6d6"]`: "grey", `["#1f2a44"]`: "blue", `["#1e3a8a"]`: "blue",
		`["#87ceeb"]`: "light-blue", `["#c8102e"]`: "red", `["#6d1a36"]`: "red", `["#f4a6c0"]`: "pink",
		`["#e0218a"]`: "pink", `["#ff8c00"]`: "orange", `["#ffd700"]`: "yellow", `["#228b22"]`: "green",
		`["#556b2f"]`: "green", `["#9caf88"]`: "green", `["#5c4033"]`: "brown", `["#f5f0dc"]`: "beige",
		`["#e8d8b8"]`: "beige", `["#6a0dad"]`: "purple", `["#00093c"]`: "blue", `["#81186d"]`: "red", `["#4b2a5e"]`: "purple", `["#ffffff", "#1f2a44"]`: "multi", `[]`: "",
	} {
		got, err := db.Select[*string](ctx, "SELECT catalog_color_family(?::jsonb)", hex)
		if err != nil {
			t.Fatal(err)
		}
		if family := ""; got[0] != nil {
			family = *got[0]
			if family != want {
				t.Errorf("%s: famiglia %q, attesa %q", hex, family, want)
			}
		} else if want != "" {
			t.Errorf("%s: nessuna famiglia, attesa %q", hex, want)
		}
	}
}
