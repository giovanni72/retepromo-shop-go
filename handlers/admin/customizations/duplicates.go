package customizations

import (
	"context"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/support/catalog"
)

type match struct {
	ID       int64  `json:"id"`
	Revision int64  `json:"revision"`
	Label    string `json:"label"`
}
type duplicateGroup struct {
	Rows               []match `json:"rows"`
	Lists              []match `json:"lists"`
	Prices             []price `json:"prices"`
	GuaranteedQuantity int     `json:"guaranteed_quantity"`
	GuaranteedCents    int64   `json:"guaranteed_cents"`
}

// Compare every tier (including inactive tiers), without combination or list identifiers.
func duplicates(ctx context.Context) ([]duplicateGroup, error) {
	rows, err := db.Select[struct{ Data db.JSON[duplicateGroup] }](ctx, `
 WITH sources AS (
 SELECT false AS shared,b.id,b.revision,concat_ws(' · ',c.code,t.name,s.name) AS label,
 b.guaranteed_quantity,b.guaranteed_cents,
 (SELECT jsonb_agg(to_jsonb(r)-'combination_id' ORDER BY tier_id) FROM print_prices r WHERE combination_id=b.id) AS prices
 FROM print_combinations b JOIN print_types t ON t.id=b.type_id JOIN print_positions s ON s.id=b.position_id
 JOIN print_codes c ON c.id=b.code_id WHERE b.list_id IS NULL
 UNION ALL
 SELECT true,l.id,l.revision,concat_ws(' · ',l.code,l.name),l.guaranteed_quantity,l.guaranteed_cents,
 (SELECT jsonb_agg(to_jsonb(r)-'list_id' ORDER BY tier_id) FROM print_list_prices r WHERE list_id=l.id)
 FROM print_lists l
 ), entries AS (
 SELECT *,jsonb_build_object('id',id,'revision',revision,'label',label) AS item FROM sources WHERE prices IS NOT NULL
 )
 SELECT jsonb_build_object('rows',jsonb_agg(item ORDER BY label,id) FILTER(WHERE NOT shared),
 'lists',coalesce(jsonb_agg(item ORDER BY label,id) FILTER(WHERE shared),'[]'),
 'prices',prices,'guaranteed_quantity',guaranteed_quantity,'guaranteed_cents',guaranteed_cents) AS data
 FROM entries GROUP BY prices,guaranteed_quantity,guaranteed_cents
 HAVING count(*)>1 AND bool_or(NOT shared) ORDER BY min(id) FILTER(WHERE NOT shared)`)
	if err != nil {
		return nil, err
	}
	groups := make([]duplicateGroup, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, row.Data.V)
	}
	return groups, nil
}

func MergeLists(r *web.Request) *web.Response {
	f, err := r.Bind[struct {
		Code      string  `json:"code"`
		Name      string  `json:"name"`
		Currency  string  `json:"currency"`
		PriceMode string  `json:"price_mode"`
		Rows      []match `json:"rows"`
		List      match   `json:"list"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	f.Code = strings.ToUpper(strings.TrimSpace(f.Code))
	f.Name = strings.TrimSpace(f.Name)
	if len(f.Rows) == 0 || len(f.Rows) == 1 && f.List.ID == 0 {
		return web.Invalid("rows", lang.Get(r, "Choose at least two jobs or an existing list."))
	}
	if f.List.ID == 0 && (f.Code == "" || f.Name == "" || utf8.RuneCountInString(f.Code) > 64 || utf8.RuneCountInString(f.Name) > 120) {
		return web.Invalid("code", lang.Get(r, "Indicates valid code and description."))
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := lockPrices(ctx, f.Currency, f.PriceMode); err != nil {
			return err
		}
		groups, err := duplicates(ctx)
		if err != nil {
			return err
		}
		for _, group := range groups {
			if !group.includes(f.Rows, f.List) {
				continue
			}
			id := f.List.ID
			if id == 0 {
				id, err = db.Table("print_lists").InsertGetID(ctx, db.Values{"code": f.Code, "name": f.Name, "guaranteed_quantity": group.GuaranteedQuantity, "guaranteed_cents": group.GuaranteedCents})
				if err != nil {
					return err
				}
				if _, err = db.Exec(ctx, `INSERT INTO print_list_prices SELECT ?,tier_id,unit_cents,setup_cents FROM print_prices WHERE combination_id=?`, id, f.Rows[0].ID); err != nil {
					return err
				}
			}
			for _, row := range f.Rows {
				n, err := db.Table("print_combinations").WhereEq("id", row.ID).WhereEq("revision", row.Revision).WhereNull("list_id").Update(ctx, db.Values{"list_id": id, "revision": row.Revision + 1, "template_prices": false})
				if err != nil {
					return err
				}
				if n != 1 {
					return catalog.Invalid("rows", lang.Get(ctx, stale))
				}
			}
			_, err = db.Exec(ctx, "UPDATE print_lists SET revision=revision+1 WHERE id=?", id)
			return err
		}
		return catalog.Invalid("rows", lang.Get(r, "The amounts or associations have changed. Reload the page."))
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("code", lang.Get(r, "List code already used."))
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(base + "/lists")
}

func (g duplicateGroup) includes(rows []match, list match) bool {
	members := map[int64]int64{}
	for _, row := range g.Rows {
		members[row.ID] = row.Revision
	}
	for _, row := range rows {
		if rev, ok := members[row.ID]; !ok || rev != row.Revision {
			return false
		}
		delete(members, row.ID)
	}
	if list.ID == 0 {
		return true
	}
	for _, l := range g.Lists {
		if l.ID == list.ID && l.Revision == list.Revision {
			return true
		}
	}
	return false
}
