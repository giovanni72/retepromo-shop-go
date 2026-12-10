package cartitems_test

import (
	"context"
	"errors"
	"testing"

	"app/handlers/shop/cartitems"
	"app/tests"
	"go.laravel.com/web"
)

func TestArtworkPositionErrors(t *testing.T) {
	ctx := tests.New(t).Context()
	_, err := cartitems.ArtworkPositionFor(ctx, -1)
	var invalid *web.InputError
	if !errors.As(err, &invalid) || len(invalid.Fields) != 1 || invalid.Fields[0].Field != "configuration" {
		t.Fatalf("expected a configuration error for an unknown combination, got %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = cartitems.ArtworkPositionFor(cancelled, -1)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected query cancellation to propagate, got %v", err)
	}
}
