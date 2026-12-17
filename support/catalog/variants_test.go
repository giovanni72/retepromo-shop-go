package catalog

import (
	"errors"
	"testing"

	"go.laravel.com/web"
)

func TestInvalidVariantValuesFailBeforeDatabaseAccess(t *testing.T) {
	for _, ids := range [][]int64{{1}, {1, 1}, {0, 2}, {1, -2}} {
		var invalid *web.InputError
		if err := CheckVariantValues(t.Context(), []int64{10, 20}, ids); !errors.As(err, &invalid) || len(invalid.Fields.Messages("value_ids")) == 0 {
			t.Fatalf("values %v: %v", ids, err)
		}
	}
}
