package storecontent

import (
	"context"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/support/shoplocale"
)

var Popups = db.Table("store_popups")

type Popup struct {
	ID       int64  `json:"id"`
	Revision *int64 `json:"revision"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	TitleEN  string `json:"title_en"`
	Body     string `json:"body"`
	BodyEN   string `json:"body_en"`
	Href     string `json:"href"`
	Targets  string `json:"targets"`
	Tone     string `json:"tone"`
	MediaID  *int64 `json:"media_id"`
	Priority int    `json:"priority"`
	Delay    int    `json:"delay"`
	Starts   string `json:"starts"`
	Ends     string `json:"ends"`
	Active   bool   `json:"active"`
}

type StorefrontPopup struct {
	ID        int64  `json:"id"`
	Revision  int64  `json:"revision"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Href      string `json:"href"`
	Tone      string `json:"tone"`
	MediaID   *int64 `json:"media_id"`
	Delay     int    `json:"delay"`
	ExpiresAt int64  `json:"expires_at,omitempty,omitzero"`
}

const storeZone = " AT TIME ZONE (SELECT time_zone FROM store_regional_settings WHERE id=1)"
const popupEnd = "(NULLIF(ends,'')::timestamp" + storeZone + ")"

func ActivePopups(ctx context.Context) *db.Query {
	now := date.Now(ctx)
	return Popups.WhereEq("active", true).
		WhereRaw("(starts='' OR (NULLIF(starts,'')::timestamp"+storeZone+") <= ?)", now).
		WhereRaw("(ends='' OR "+popupEnd+" > ?)", now)
}

func PopupPath(path string) string {
	_, local := shoplocale.Split("/" + strings.Trim(path, "/"))
	return local
}

func PublicPopups(ctx context.Context, path, locale string, customer int64) ([]StorefrontPopup, error) {
	path = PopupPath(path)
	q := ActivePopups(ctx).WhereRaw(`(targets='' OR EXISTS (SELECT 1 FROM unnest(string_to_array(targets,chr(10))) AS target
 WHERE target=? OR (right(target,2)='/*' AND starts_with(?,left(target,-1)))))`, path, path)
	if customer != 0 {
		q = q.WhereRaw(`(kind='fixed' OR NOT EXISTS (SELECT 1 FROM store_popup_views v WHERE v.popup_id=store_popups.id AND v.revision=store_popups.revision AND v.customer_id=?))`, customer)
	}
	title, body := shoplocale.Column("store_popups", "name", "title", locale)+" AS title", shoplocale.Column("store_popups", "description", "body", locale)+" AS body"
	if locale == "en" {
		title = "COALESCE(NULLIF(title_en,''),title) AS title"
		body = "COALESCE(NULLIF(body_en,''),body) AS body"
	}
	items, err := q.Select("id", "revision", "kind", "href", "tone", "media_id", "delay").SelectRaw(title).SelectRaw(body).
		SelectRaw("COALESCE(EXTRACT(EPOCH FROM " + popupEnd + ")::bigint,0) AS expires_at").
		OrderByDesc("priority").OrderByDesc("id").Get[StorefrontPopup](ctx)
	if err != nil {
		return nil, err
	}
	result := []StorefrontPopup{}
	seen := map[string]bool{}
	for _, p := range items {
		if seen[p.Kind] && (customer != 0 || p.Kind == "fixed") {
			continue
		}
		seen[p.Kind] = true
		result = append(result, p)
	}
	return result, nil
}
