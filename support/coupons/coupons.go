package coupons

import (
	"context"
	"database/sql"
	"errors"
	"math/big"
	"regexp"
	"sort"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

var Coupons = db.Table("shop_coupons")
var Uses = db.Table("shop_coupon_uses")
var ErrUnavailable = errors.New("coupon unavailable")
var codePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{0,39}$`)

type Coupon struct {
	ID         int64  `json:"id"`
	Code       string `json:"code"`
	Kind       string `json:"kind"`
	Value      int64  `json:"value"`
	Active     bool   `json:"active"`
	ExpiresOn  string `json:"expires_on"`
	UsageLimit *int64 `json:"usage_limit"`
	Uses       int64  `json:"uses"`
	Revision   int64  `json:"revision"`
}

type Applied struct {
	ID       int64  `json:"id"`
	Code     string `json:"code"`
	Revision int64  `json:"revision"`
	Kind     string `json:"kind,omitempty"`
	Value    int64  `json:"value,omitempty"`
	Discount int64  `json:"discount,string"`
}

func Normalize(code string) (string, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	return code, codePattern.MatchString(code)
}

func List() *db.Query {
	return Coupons.Select("id", "code", "kind", "value", "active", "usage_limit", "revision").
		SelectRaw("coalesce(to_char(expires_on,'YYYY-MM-DD'),'') AS expires_on, (SELECT count(*) FROM shop_coupon_uses WHERE coupon_id=shop_coupons.id) AS uses")
}

func Available(ctx context.Context, code string) (Coupon, error) {
	return available(ctx, List().WhereEq("code", code))
}

func AvailableByID(ctx context.Context, id int64) (Coupon, error) {
	return available(ctx, List().WhereEq("id", id))
}

func available(ctx context.Context, query *db.Query) (Coupon, error) {
	row, err := query.SelectRaw("(expires_on IS NULL OR expires_on >= timezone((SELECT time_zone FROM store_regional_settings WHERE id = 1), ?::timestamptz)::date) AS valid_today", date.Now(ctx).UTC()).
		First[struct {
		Coupon
		ValidToday bool
	}](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return row.Coupon, ErrUnavailable
	}
	if err != nil {
		return row.Coupon, err
	}
	if !row.Active || !row.ValidToday || (row.UsageLimit != nil && row.Uses >= *row.UsageLimit) {
		return row.Coupon, ErrUnavailable
	}
	return row.Coupon, nil
}

func (c Coupon) Discount(merchandise int64) int64 {
	if c.Kind == "fixed" {
		return min(c.Value, merchandise)
	}
	return merchandise/10000*c.Value + (merchandise%10000*c.Value+5000)/10000
}

// Allocate rounds down each proportional share, then assigns remaining cents by largest remainder.
func Allocate(amounts []int64, total, discount int64) []int64 {
	shares := make([]int64, len(amounts))
	if discount == 0 || total == 0 {
		return shares
	}
	type remainder struct {
		index int
		value int64
	}
	parts := make([]remainder, 0, len(amounts))
	divisor := big.NewInt(total)
	factor := big.NewInt(discount)
	remaining := discount
	for i, amount := range amounts {
		if amount == 0 {
			continue
		}
		product := new(big.Int).Mul(big.NewInt(amount), factor)
		pennies, residual := new(big.Int), new(big.Int)
		pennies.QuoRem(product, divisor, residual)
		shares[i] = pennies.Int64()
		remaining -= shares[i]
		parts = append(parts, remainder{i, residual.Int64()})
	}
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].value > parts[j].value })
	for _, part := range parts[:int(remaining)] {
		shares[part.index]++
	}
	return shares
}
