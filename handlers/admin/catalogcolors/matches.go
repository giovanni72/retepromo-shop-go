package catalogcolors

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/models"
	"app/support/adminaccess"
	"app/support/media"
	"app/support/operationlog"
)

type Matches struct{}

type matchTarget struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	NameEN string `json:"name_en" db:"name_en"`
}

type review struct {
	Key   string
	Brand int64
	All   bool
	Rows  []suggestion
}

func reviewKey(r *web.Request, token string) string {
	return "remo:colors:" + adminaccess.SessionBinding(r, models.CurrentUser(r)) + ":" + token
}

func uncovered(f filter, all bool) *db.Query {
	q := colorValues(f).WhereRaw(`NOT EXISTS (SELECT 1 FROM catalog_brand_colors c WHERE c.value_id=v.id
		AND (c.brand_id IS NULL OR c.brand_id=?))`, f.Brand)
	if !all {
		return q.WhereRaw(`EXISTS (SELECT 1 FROM catalog_product_colors pc JOIN catalog_products p ON p.id=pc.product_id
			WHERE pc.value_id=v.id AND pc.color_id IS NULL AND (?=0 OR p.brand_id=?))`, f.Brand, f.Brand)
	}
	// Include inactive variants of this brand, never unrelated colours.
	if f.Brand != 0 {
		q = q.WhereRaw(`v.id IN (SELECT jsonb_array_elements_text(cv.value_ids)::bigint FROM catalog_variants cv
			JOIN catalog_products p ON p.id=cv.product_id WHERE p.brand_id=?)`, f.Brand)
	}
	return q
}

func (Matches) Store(r *web.Request) *web.Response {
	enabled, err := db.Table("admin_remo_settings").WhereEq("singleton", true).Value[bool](r, "enabled")
	if err != nil {
		return web.Fail(err)
	}
	if !enabled {
		return web.Abort(403)
	}
	f, err := r.Query[filter]()
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[struct {
		After    int64   `json:"after"`
		Scope    string  `json:"scope"`
		Snapshot bool    `json:"snapshot"`
		IDs      []int64 `json:"ids"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if !f.valid() || in.After < 0 || !slices.Contains([]string{"", "used", "all"}, in.Scope) {
		return web.Abort(422)
	}
	all := in.Scope == "all"
	if in.Snapshot && (in.After != 0 || in.IDs != nil) {
		return web.Abort(422)
	}
	if in.IDs != nil && (in.After != 0 || len(in.IDs) == 0 || len(in.IDs) > perPage || slices.Min(in.IDs) <= 0) {
		return web.Abort(422)
	}
	missing := uncovered(f, all).WhereGt("v.id", in.After)
	if in.Snapshot {
		ids, err := missing.OrderBy("v.id").Pluck[int64](r, "v.id")
		if err != nil {
			return web.Fail(err)
		}
		return web.JSON(map[string]any{"ids": ids})
	}
	if in.IDs != nil {
		missing = missing.WhereIn("v.id", in.IDs)
	}
	remaining, err := missing.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	targets, err := missing.Select("v.id", "v.name", "v.name_en").OrderBy("v.id").Limit(perPage + 1).Get[matchTarget](r)
	if err != nil {
		return web.Fail(err)
	}
	var next int64
	if len(targets) > perPage {
		targets = targets[:perPage]
		next = targets[perPage-1].ID
	}
	batch := review{Key: rand.Text(), Brand: f.Brand, All: all, Rows: []suggestion{}}
	token := ""
	if len(targets) > 0 {
		batch.Rows, err = suggest(r, f.Brand, targets, adminaccess.Current(r).Has(adminaccess.MediaRead))
		if err != nil {
			return web.Fail(err)
		}
		token = rand.Text()
		if err := cache.Put(r, reviewKey(r, token), batch, 30*time.Minute); err != nil {
			return web.Fail(err)
		}
	}
	return web.JSON(map[string]any{"rows": batch.Rows, "next": next, "token": token, "remaining": remaining, "ai_count": len(batch.candidates())})
}

type approval struct {
	Token     string   `json:"token"`
	Confirm   bool     `json:"confirm"`
	Automatic bool     `json:"automatic"`
	Selected  []choice `json:"selected"`
}

type choice struct {
	ID       int64    `json:"id"`
	HexCodes []string `json:"hex_codes"`
	UseImage bool     `json:"use_image"`
	Proof    string   `json:"proof"`
	MediaID  *int64   `json:"media_id"`
}

func (a *approval) Rules() validation.Rules {
	return validation.For(a,
		rule.Field(&a.Token, rule.Required, rule.Max(64)),
		rule.Field(&a.Selected, rule.Required, rule.Max(perPage)),
	)
}

func (a approval) valid() bool {
	if !a.Confirm || len(a.Selected) == 0 {
		return false
	}
	seen := map[int64]bool{}
	for _, item := range a.Selected {
		if item.ID <= 0 || seen[item.ID] || len(item.HexCodes) > 3 || len(item.HexCodes) == 0 && !item.UseImage {
			return false
		}
		if a.Automatic && item.UseImage || item.UseImage != (item.MediaID != nil) || item.MediaID != nil && *item.MediaID <= 0 {
			return false
		}
		seen[item.ID] = true
		for j, hex := range item.HexCodes {
			hex = strings.ToLower(strings.TrimSpace(hex))
			if !hexCode.MatchString(hex) {
				return false
			}
			item.HexCodes[j] = hex
		}
	}
	return true
}

var errChanged = errors.New("color review changed")

func (Matches) Update(r *web.Request) *web.Response {
	in, err := r.Validate[approval]()
	if err != nil {
		return web.Fail(err)
	}
	if !in.valid() {
		return web.Abort(422)
	}
	batch, found, err := cache.Pull[review](r, reviewKey(r, in.Token))
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(409)
	}
	if in.Automatic && !batch.reliable(in.Selected) {
		return web.Abort(422)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite)
		if err != nil {
			return err
		}
		enabled, err := db.Table("admin_remo_settings").WhereEq("singleton", true).SharedLock().Value[bool](ctx, "enabled")
		if err != nil {
			return err
		}
		if !enabled || !role.Has(adminaccess.ProductsRead) || !role.Has(adminaccess.ProductsBulk) {
			return auth.Allow(false)
		}
		return batch.apply(ctx, in.Selected, role.Has(adminaccess.MediaRead))
	})
	if errors.Is(err, errChanged) || errors.Is(err, sql.ErrNoRows) {
		return web.Abort(409)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]int{"count": len(in.Selected)})
}

func (batch review) reliable(selected []choice) bool {
	byID := make(map[int64]suggestion, len(batch.Rows))
	for _, row := range batch.Rows {
		byID[row.ID] = row
	}
	for _, item := range selected {
		row, ok := byID[item.ID]
		if !ok || row.ReviewOnly {
			return false
		}
		if row.Source == "palette" {
			if !slices.EqualFunc(row.HexCodes, item.HexCodes, strings.EqualFold) {
				return false
			}
		} else if batch.Key == "" || !hmac.Equal([]byte(item.Proof), []byte(shopmodules.ColorProof(batch.Key, item.ID, item.HexCodes))) {
			return false
		}
	}
	return true
}

func (batch review) apply(ctx context.Context, selected []choice, canReadMedia bool) error {
	var brand *int64
	if batch.Brand != 0 {
		brand = &batch.Brand
		if _, err := db.Table("catalog_brands").WhereEq("id", *brand).SharedLock().Value[int64](ctx, "id"); err != nil {
			return err
		}
	}
	original := make(map[int64]matchTarget, len(batch.Rows))
	for _, row := range batch.Rows {
		original[row.ID] = row.matchTarget
	}
	ids := make([]int64, 0, len(selected))
	images := []int64{}
	rows := make([]db.Values, 0, len(selected))
	now := date.Now(ctx)
	for _, item := range selected {
		if _, ok := original[item.ID]; !ok {
			return errChanged
		}
		if item.MediaID != nil {
			if !canReadMedia {
				return auth.Allow(false)
			}
			images = append(images, *item.MediaID)
		}
		if item.HexCodes == nil {
			item.HexCodes = []string{}
		}
		ids = append(ids, item.ID)
		rows = append(rows, db.Values{"value_id": item.ID, "brand_id": brand, "hex_codes": db.NewJSON(item.HexCodes),
			"media_id": item.MediaID, "active": true, "edited_at": now, "created_at": now, "updated_at": now})
	}
	current, err := uncovered(filter{Brand: batch.Brand}, batch.All).WhereIn("v.id", ids).
		Select("v.id", "v.name", "v.name_en").SharedLock().Get[matchTarget](ctx)
	if err != nil {
		return err
	}
	if len(current) != len(selected) {
		return errChanged
	}
	for _, target := range current {
		if original[target.ID] != target {
			return errChanged
		}
	}
	if len(images) > 0 {
		available, err := media.LockAvailable(ctx, images)
		if err != nil {
			return err
		}
		for _, id := range images {
			if !slices.Contains(available, id) {
				return errChanged
			}
		}
	}
	count, err := db.Table("catalog_brand_colors").InsertOrIgnore(ctx, rows...)
	if err == nil && count != int64(len(rows)) {
		return errChanged
	}
	return err
}
