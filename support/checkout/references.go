package checkout

import (
	"strconv"
	"strings"

	"go.laravel.com/db"
)

func OrderByReference(query *db.Query, reference string) *db.Query {
	reference = strings.TrimSpace(reference)
	if id, err := strconv.ParseInt(reference, 10, 64); err == nil && id > 0 {
		return query.WhereEq("shop_orders.id", id)
	}
	return query.WhereEq("shop_orders.reference", strings.ToUpper(reference))
}
