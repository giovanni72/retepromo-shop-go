package checkout

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
)

func TestCommercialTransactionRetriesOnlyTransactionConflicts(t *testing.T) {
	serialization := &db.QueryError{Err: errors.New("conflitto di serializzazione"), Code: "40001"}
	deadlock := &db.QueryError{Err: errors.New("deadlock"), Code: "40P01"}
	timeout := &db.QueryError{Err: errors.New("attesa lock scaduta"), Code: "55P03"}
	stale := errors.New("preventivo scaduto")
	tests := []struct {
		name        string
		failures    []error
		cancel      bool
		attempts    int
		expectedErr error
	}{
		{name: "recovers after two conflicts", failures: []error{serialization, deadlock}, attempts: 3},
		{name: "returns the final conflict", failures: []error{serialization, deadlock, serialization}, attempts: 3, expectedErr: serialization},
		{name: "does not retry a lock timeout", failures: []error{timeout}, attempts: 1, expectedErr: timeout},
		{name: "returns validation failure after a recheck", failures: []error{serialization, stale}, attempts: 2, expectedErr: stale},
		{name: "does not restart a canceled request", failures: []error{deadlock}, cancel: true, attempts: 1, expectedErr: deadlock},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(new(db.DB).Context(t.Context()))
			defer cancel()
			attempts := 0
			transaction := func(ctx context.Context, work func(context.Context) (int, error)) (int, error) {
				attempts++
				return work(ctx)
			}
			result, err := retryCommercialTransaction(ctx, transaction, func(context.Context) (int, error) {
				if tt.cancel {
					cancel()
				}
				if attempts <= len(tt.failures) {
					return 0, tt.failures[attempts-1]
				}
				return 42, nil
			})
			if attempts != tt.attempts || err != tt.expectedErr || (err == nil && result != 42) {
				t.Fatalf("tentativi = %d, risultato = %d, errore = %v", attempts, result, err)
			}
		})
	}
}
