package storagebox

import "context"

type progressKey struct{}

func WithProgress(ctx context.Context, notify func(string)) context.Context {
	return context.WithValue(ctx, progressKey{}, notify)
}

func Progress(ctx context.Context, stage string) {
	if notify, ok := ctx.Value(progressKey{}).(func(string)); ok {
		notify(stage)
	}
}
