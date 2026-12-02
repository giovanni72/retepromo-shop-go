package feature_test

import (
	"testing"

	"app/tests"
)

func TestThePromotionsPageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/promotions").AssertOK().AssertInertia("Promotions/Index")
}

func TestTheAdminDashboardRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/admin").AssertOK().AssertInertia("Admin/Dashboard")
}
