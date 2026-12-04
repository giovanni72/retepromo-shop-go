package commands

import (
	"context"

	"app/support/cart"
	"app/support/catalogimport"
	"app/support/checkout"
	"app/support/koalaimport"
	"app/support/media"
	"go.laravel.com/schedule"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("inspire").Hourly()
	s.Call("cart:prune-expired", cart.PruneExpired).Hourly()
	s.Call("orders:send-receipts", checkout.SendReceipts).EveryMinute()
	s.Call("payments:register-methods", checkout.RegisterPaymentMethods).EveryMinute()
	s.Call("orders:reconcile-payments", checkout.RunOnlinePayments).EveryMinute()
	s.Call("catalog:run-imports", catalogimport.Run).EveryMinute()
	s.Call("catalog:read-koala", koalaimport.Run).EveryMinute()
	s.Call("catalog:read-koala-images", koalaimport.RunMedia).EveryMinute()
	s.Call("catalog:read-koala-taxonomy", koalaimport.RunTaxonomy).EveryMinute()
	s.Call("media:run-maintenance", media.RunMaintenance).EveryMinute()
	s.Command("media:prune").Hourly()
}
