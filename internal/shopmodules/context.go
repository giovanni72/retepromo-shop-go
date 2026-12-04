package shopmodules

import "context"

type offlineKey struct{}

func WithOffline(ctx context.Context) context.Context {
	return context.WithValue(ctx, offlineKey{}, true)
}

func Offline(ctx context.Context) bool { return ctx.Value(offlineKey{}) == true }
