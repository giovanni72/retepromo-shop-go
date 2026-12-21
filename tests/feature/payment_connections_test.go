package feature_test

import (
	"app/database/factories"
	"app/models"
	"app/tests"
	"go.laravel.com/factory"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"testing"
)

func TestPaymentConnectionsRequireInstanceAndPassword(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"MANAGED_SHOP": "fixture", "SHOP_PAYMENT_BRIDGE": "per-instance"}))
	const path = "/admin/payment-connections"
	const password = "Password-owner-test"
	hashed, e := hash.Make(c.Context(), password)
	if e != nil {
		t.Fatal(e)
	}
	user := c.Create(factories.User.State(factories.Admin).State(func(_ *factory.Faker, u *models.User) { u.Password = hashed }))
	owner := c.NewBrowser().ActingAs(&user)
	owner.Get(path).AssertForbidden()
	owner.WithHeader("X-Shop-Payment-Bridge", "old-instance").PostJSON(path, map[string]any{"password": password}).AssertForbidden()
	owner.WithHeader("X-Shop-Payment-Bridge", "per-instance").PostJSON(path, map[string]any{"password": "wrong"}).AssertUnprocessable()
	owner.WithHeader("X-Shop-Payment-Bridge", "per-instance").PostJSON(path, map[string]any{"password": password}).AssertOK().AssertJSONPath("actor", user.ID)
	owner.WithHeader("X-Shop-Payment-Bridge", "per-instance").PostJSON(path, map[string]any{"password": password, "active": true, "provider": "stripe"}).AssertUnprocessable()
}
