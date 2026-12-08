package commands

import (
	"context"

	"app/jobs"
	"app/support/cart"
	"app/support/catalogimport"
	"app/support/checkout"
	"app/support/media"
	"go.laravel.com/schedule"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("inspire").Hourly()
	s.Call("cart:prune-expired", cart.PruneExpired).Hourly()
	s.Call("orders:send-receipts", checkout.SendReceipts).EveryMinute()
	s.Call("payments:register-methods", checkout.RegisterPaymentMethods).EveryMinute()
	s.Call("orders:reconcile-payments", checkout.RunOnlinePayments).EveryMinute()
	s.Call("catalog:run-imports", catalogimport.RunLocal).EveryMinute()
	s.Call("catalog:recover-koala", jobs.RecoverKoala).EveryMinute().WithoutOverlapping()
	s.Call("media:run-maintenance", media.RunMaintenance).EveryMinute()
	s.Command("media:prune").Hourly()
}
