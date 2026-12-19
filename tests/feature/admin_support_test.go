package feature_test

import (
	"testing"
	"time"

	"app/database/factories"
	"app/support/adminaccess"
	"app/tests"
)

func TestShopSupportCodeExpiresAfterFiveMinutes(t *testing.T) {
	client := tests.NewAdmin(t)
	owner := client.Create(factories.User.State(factories.Admin))
	client.PostJSON("/admin/shops/support", nil).AssertUnauthorized()
	client.Get("/admin/support").AssertNotFound()
	client.PostJSON("/admin/support", nil).AssertNotFound()
	issue := func() string {
		t.Helper()
		token, err := adminaccess.IssueSupport(client.Context(), 42, "https://central.test/admin/shops")
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	first := issue()
	client.Travel(4*time.Minute + 59*time.Second)
	grant, user, err := adminaccess.RedeemSupport(client.Context(), first)
	if err != nil || user == nil || user.ID != owner.ID || grant.Actor != 42 {
		t.Fatalf("codice valido rifiutato: %v", err)
	}
	second := issue()
	client.Travel(5*time.Minute + time.Second)
	if _, user, err = adminaccess.RedeemSupport(client.Context(), second); err != nil || user != nil {
		t.Fatalf("scadenza codice non rispettata: %v", err)
	}
}
