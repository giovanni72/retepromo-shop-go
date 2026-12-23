package translations

import (
	"app/resources/translations"
	"app/support/catalog"
	"context"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"maps"
)

type draft struct {
	Version  int64
	Revision int64
	Phrases  db.JSON[translations.Lines]
}

func (input change) apply(ctx context.Context, actor int64, values translations.Lines, latest int64) error {
	q := db.Table("translation_drafts").WhereEq("actor", actor).WhereEq("locale", input.Locale).WhereEq("area", input.Area)
	rows, err := q.Get[draft](ctx)
	if err != nil {
		return err
	}
	var old draft
	if len(rows) > 0 {
		old = rows[0]
	}
	if input.DraftVersion != old.Version {
		return catalog.Invalid("payload", lang.Get(ctx, "The draft has changed. Reload the page."))
	}
	if old.Version > 0 && old.Revision != latest && input.Action != "discard" && !input.Reviewed {
		return catalog.Invalid("payload", lang.Get(ctx, "Compare the draft with the current revision."))
	}
	if _, err = q.Delete(ctx); err != nil {
		return err
	}
	if input.Action == "discard" {
		return nil
	}
	save := func(base int64) error {
		return db.Table("translation_drafts").Insert(ctx, db.Values{"actor": actor, "locale": input.Locale, "area": input.Area, "revision": base, "phrases": db.NewJSON(values)})
	}
	if input.Action == "draft" {
		return save(latest)
	}
	published := values
	if input.Action == "selected" {
		if len(input.Selected) == 0 {
			return catalog.Invalid("payload", lang.Get(ctx, "Select at least one entry."))
		}
		published = translations.Lines{}
		if latest > 0 {
			row, err := db.Table("translation_revisions").WhereEq("locale", input.Locale).WhereEq("area", input.Area).WhereEq("revision", latest).First[translations.Edition](ctx)
			if err != nil {
				return err
			}
			published = translations.Expand(input.Area, row.Phrases.V)
		}
		for _, k := range input.Selected {
			if _, ok := translations.Standard()[input.Area][k]; !ok {
				return catalog.Invalid("payload", lang.Get(ctx, "Unknown key."))
			}
			if v := values[k]; v != "" {
				published[k] = v
			} else {
				delete(published, k)
			}
		}
		if !maps.Equal(values, published) {
			if err := save(latest + 1); err != nil {
				return err
			}
		}
	} else if input.Action != "" && input.Action != "publish" {
		return catalog.Invalid("payload", lang.Get(ctx, "Invalid action."))
	}
	return db.Table("translation_revisions").Insert(ctx, db.Values{"actor": actor, "area": input.Area, "locale": input.Locale, "revision": latest + 1, "phrases": db.NewJSON(published)})
}
