package commands

import (
	"context"

	"app/jobs"
	"app/services"
	"app/support/cart"
	"app/support/catalogimport"
	"app/support/checkout"
	"app/support/media"
	"go.laravel.com/db"
	"go.laravel.com/schedule"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	svc := services.From(ctx)
	s.Call("queue:prune-publications", prunePublications).Hourly()
	s.Call("cart:prune-expired", cart.PruneExpired).Hourly()
	s.Call("orders:send-receipts", checkout.SendReceipts).EveryMinute()
	s.Call("payments:register-methods", checkout.RegisterPaymentMethods).EveryMinute()
	s.Call("orders:reconcile-payments", checkout.RunOnlinePayments).EveryMinute()
	s.Call("catalog:run-imports", catalogimport.RunLocal).EveryMinute()
	if !svc.Managed && svc.Suppliers != nil {
		s.Call("catalog:run-suppliers", jobs.RecoverSuppliers).EveryMinute().WithoutOverlapping()
	}
	if svc.Koala.ModuleEnabled() {
		s.Call("catalog:recover-koala", jobs.RecoverKoala).EveryMinute().WithoutOverlapping()
	}
	s.Call("media:run-maintenance", media.RunMaintenance).EveryMinute()
	// Scheduled CLI subprocesses would inherit the central shop environment.
	if svc.Managed {
		s.Call("media:prune", func(ctx context.Context) error { _, err := media.Prune(ctx, false); return err }).Hourly().WithoutOverlapping()
	} else {
		s.Command("media:prune").Hourly()
	}
}

func prunePublications(ctx context.Context) error {
	_, err := db.Exec(ctx, `DELETE FROM queue_publications WHERE recorded_at < now() - interval '24 hours'`)
	return err
}
