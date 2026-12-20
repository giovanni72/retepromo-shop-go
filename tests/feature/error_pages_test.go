package feature_test

import (
	"app/tests"
	"testing"
)

func TestErrorPages(t *testing.T) {
	for _, area := range []string{"shop", "admin"} {
		t.Run(area, func(t *testing.T) {
			newClient, path := tests.New, "/missing-page/example"
			if area == "admin" {
				newClient, path = tests.NewAdmin, "/admin/missing-page/example"
			}
			client := newClient(t)
			client.Get(path).AssertStatus(404).AssertHeader("X-Robots-Tag", "noindex, nofollow").AssertHeader("Cache-Control", "no-store").
				AssertInertia("Error").AssertProp("errorArea", area).
				AssertProp("errorMethod", "GET").AssertProp("error.status", 404)
			client.GetJSON(path).AssertStatus(404).AssertDontSee("errorArea")
		})
	}
}
