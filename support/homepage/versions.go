package homepage

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
	"app/support/operationlog"
	"app/support/shoplocale"
)

type Version struct {
	Superseded bool      `json:"superseded"`
	Revision   int64     `json:"revision"`
	Name       string    `json:"name"`
	Mode       string    `json:"mode"`
	StartsAt   int64     `json:"starts_at"`
	EndsAt     int64     `json:"ends_at"`
	CreatedAt  time.Time `json:"created_at"`
}

type Editor struct {
	VisibleRevision int64     `json:"visible_revision"`
	InitialRevision int64     `json:"initial_revision"`
	Page            int       `json:"page"`
	More            bool      `json:"more"`
	Timeline        []Version `json:"timeline"`
	Prunable        int       `json:"prunable"`
	ServerTime      int64     `json:"server_time"`
	Revision        int64     `json:"revision"`
	Current         int64     `json:"current"`
	Base            int64     `json:"base"`
	History         []Version `json:"history"`
}

type Input struct {
	Replace  int64  `json:"replace"`
	Fork     bool   `json:"fork"`
	Revision *int64 `json:"revision"`
	Name     string `json:"name"`
	Mode     string `json:"mode"`
	StartsAt int64  `json:"starts_at"`
	EndsAt   int64  `json:"ends_at"`
	Sections Layout `json:"sections"`
}

type Template struct {
	Name     string `json:"name"`
	Sections Layout `json:"sections"`
}

var versions = db.Table("store_home_versions")
var editor = db.Table("store_home_editor").WhereEq("id", 1)
var base = versions.WhereIn("mode", []string{"published", "standard"}).OrderByDesc("revision").Limit(1)

// Campaigns override the latest permanent page only during their half-open interval.
const baseRevision = `COALESCE((SELECT max(revision) FROM store_home_versions WHERE mode IN ('published','standard')),0)`
const currentRevision = `COALESCE((SELECT revision FROM store_home_versions
 WHERE mode='scheduled' AND NOT superseded AND starts_at<=? AND ends_at>? LIMIT 1),` + baseRevision + `)`

func PublicMedia(ctx context.Context, id int64) *db.Query {
	now := date.Now(ctx).Unix()
	return db.Table("store_home_media").Select("media_id").WhereEq("media_id", id).WhereEq("visible", true).
		WhereRaw("starts_at<=? AND (ends_at=0 OR ends_at>?)", now, now).WhereRaw("revision="+currentRevision, now, now)
}

type document struct {
	Mode     string
	Name     string
	Sections db.JSON[Layout]
}

func Current(ctx context.Context) (Layout, error) {
	now := date.Now(ctx).Unix()
	row, err := versions.WhereRaw("revision="+currentRevision, now, now).Select("sections").First[document](db.Writer(ctx))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return row.Sections.V, err
}

func visibleVersions(ctx context.Context) *db.Query {
	return versions.WhereRaw("(mode<>'draft' OR author_id IS NULL OR author_id=?)", models.CurrentUser(ctx).ID)
}

func Get(ctx context.Context, rev int64) (Template, error) {
	row, err := visibleVersions(ctx).Select("name", "mode", "sections").WhereEq("revision", rev).First[document](db.Writer(ctx))
	if err != nil {
		return Template{}, err
	}
	layout := row.Sections.V
	if err := layout.Bind(ctx, false); err != nil {
		return Template{}, err
	}
	return Template{row.Name, layout}, nil
}

func Templates(ctx context.Context) ([]Template, error) {
	rows, err := versions.WhereEq("mode", "template").Select("name", "sections").OrderByDesc("revision").Limit(20).Get[document](ctx)
	if err != nil {
		return nil, err
	}
	out := []Template{}
	for _, row := range rows {
		if row.Sections.V.Check(ctx, true, true) == nil {
			out = append(out, Template{row.Name, row.Sections.V})
		}
	}
	return out, nil
}

const pageSize = 20

func Open(ctx context.Context) (Editor, *Template, error) {
	var initial *Template
	state, err := db.TransactionValue(ctx, func(ctx context.Context) (Editor, error) {
		if _, err := editor.SharedLock().Value[int64](ctx, "revision"); err != nil {
			return Editor{}, err
		}
		state, err := read(ctx, 0)
		if err != nil {
			return Editor{}, err
		}
		if state.InitialRevision > 0 {
			item, err := Get(ctx, state.InitialRevision)
			if err != nil {
				return Editor{}, err
			}
			initial = &item
		}
		return state, nil
	})
	return state, initial, err
}

func History(ctx context.Context, page int) (Editor, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (Editor, error) {
		if _, err := editor.SharedLock().Value[int64](ctx, "revision"); err != nil {
			return Editor{}, err
		}
		return read(ctx, page)
	})
}

func prunable(ctx context.Context, now int64) *db.Query {
	keep := visibleVersions(ctx).Select("revision").OrderByDesc("revision").Limit(pageSize)
	return visibleVersions(ctx).WhereRaw(`mode<>'template' AND revision<>`+baseRevision+`
  AND (mode<>'scheduled' OR superseded OR ends_at<=?)
  AND (mode<>'draft' OR revision<>(SELECT COALESCE(max(revision),0) FROM store_home_versions WHERE mode='draft' AND (author_id IS NULL OR author_id=?)))`, now, models.CurrentUser(ctx).ID).
		WhereNotIn("revision", keep)
}

func read(ctx context.Context, page int) (Editor, error) {
	ctx = db.Writer(ctx)
	now := date.Now(ctx).Unix()
	state, err := db.SelectOne[Editor](ctx, `SELECT revision,`+baseRevision+` AS base,`+currentRevision+` AS current,
 GREATEST(public_revision,(SELECT max(revision) FROM store_home_versions WHERE mode='draft' AND (author_id IS NULL OR author_id=?))) AS visible_revision,
 COALESCE((SELECT CASE WHEN mode='standard' THEN 0 ELSE revision END FROM store_home_versions
 WHERE mode IN ('published','standard') OR (mode='draft' AND (author_id IS NULL OR author_id=?))
 ORDER BY revision DESC LIMIT 1),0) AS initial_revision
 FROM store_home_editor WHERE id=1`, now, now, models.CurrentUser(ctx).ID, models.CurrentUser(ctx).ID)
	if err != nil {
		return Editor{}, err
	}
	state.ServerTime, state.Page = now, page
	fields := []string{"revision", "name", "mode", "created_at", "starts_at", "ends_at", "superseded"}
	state.History, err = visibleVersions(ctx).Select(fields...).OrderByDesc("revision").Offset(page * pageSize).Limit(pageSize + 1).Get[Version](ctx)
	if err != nil {
		return Editor{}, err
	}
	if len(state.History) > pageSize {
		state.More = true
		state.History = state.History[:pageSize]
	}
	state.Timeline, err = versions.Select(fields...).WhereRaw("(revision=? OR (mode='scheduled' AND NOT superseded AND ends_at>?))", state.Base, now).OrderBy("starts_at").Limit(pageSize + 1).Get[Version](ctx)
	if err != nil {
		return Editor{}, err
	}
	if state.More || page > 0 {
		state.Prunable, err = prunable(ctx, now).Count(ctx)
	}
	return state, err
}

// Revision numbers are global for ordering. Private drafts never invalidate another editor's publication.
func advance(ctx context.Context, revision *int64, draft, fork bool) (int64, error) {
	head, err := editor.LockForUpdate().Select("revision", "public_revision").First[struct{ Revision, PublicRevision int64 }](ctx)
	if err != nil {
		return 0, err
	}
	conflict := catalog.Invalid("conflict", lang.Get(ctx, "The home page changed in another session. Your edits are still in the editor."))
	if revision == nil || *revision < 0 || *revision > head.Revision {
		return 0, conflict
	}
	if *revision != head.Revision && !(draft && fork) {
		if *revision < head.PublicRevision {
			return 0, conflict
		}
		newer, err := visibleVersions(ctx).WhereEq("mode", "draft").Where("revision", ">", *revision).Exists(ctx)
		if err != nil {
			return 0, err
		}
		if newer {
			return 0, conflict
		}
	}
	revisionID := head.Revision + 1
	values := db.Values{"revision": revisionID}
	if !draft {
		values["public_revision"] = revisionID
	}
	_, err = editor.Update(ctx, values)
	return revisionID, err
}

func Prune(ctx context.Context, revision *int64) (Editor, error) {
	return change(ctx, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.PagesWrite); err != nil {
			return err
		}
		if _, err := advance(ctx, revision, false, false); err != nil {
			return err
		}
		_, err := prunable(ctx, date.Now(ctx).Unix()).Delete(ctx)
		return err
	})
}

func CheckMedia(ctx context.Context, sections Layout, role adminaccess.Role) error {
	var ids []int64
	for _, s := range sections {
		ids = append(ids, s.Media()...)
	}
	if len(ids) == 0 {
		return nil
	}
	if !role.Has(adminaccess.MediaRead) {
		return auth.Allow(false)
	}
	available, err := media.LockAvailable(ctx, ids)
	if err != nil {
		return err
	}
	for i, s := range sections {
		for j, tile := range s.Tiles {
			if tile.Image > 0 && !slices.Contains(available, tile.Image) {
				return copyError(ctx, i, j, "", "image", lang.Get(ctx, "The image is no longer available. Choose another from the library."))
			}
			if tile.Mobile > 0 && !slices.Contains(available, tile.Mobile) {
				return copyError(ctx, i, j, "", "mobile", lang.Get(ctx, "The image is no longer available. Choose another from the library."))
			}
		}
	}
	return nil
}

func change(ctx context.Context, write func(context.Context) error) (Editor, error) {
	return operationlog.TransactionValue(ctx, func(ctx context.Context) (Editor, error) {
		if err := write(ctx); err != nil {
			return Editor{}, err
		}
		return read(ctx, 0)
	})
}

func Save(ctx context.Context, in Input, central bool) (Editor, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !oneOf(in.Mode, "draft", "published", "scheduled", "standard", "template") || !catalog.ValidText(in.Name, 100, true, false) {
		return Editor{}, catalog.Invalid("name", lang.Get(ctx, "Enter a version name and choose how to save it."))
	}
	if in.Replace < 0 || in.Replace != 0 && in.Mode != "scheduled" || in.Fork && in.Mode != "draft" {
		return Editor{}, catalog.Invalid("revision", lang.Get(ctx, "Check the text and version."))
	}
	if in.Mode == "standard" {
		in.Sections = Layout{}
	} else if err := in.Sections.Check(ctx, in.Mode != "draft" && in.Mode != "template", false); err != nil {
		return Editor{}, err
	}
	if in.Mode == "scheduled" {
		if !interval(in.StartsAt, in.EndsAt) || in.StartsAt == 0 || in.EndsAt <= date.Now(ctx).Unix() {
			return Editor{}, catalog.Invalid("ends_at", lang.Get(ctx, "Enter a valid period ending in the future."))
		}
	} else if in.StartsAt != 0 || in.EndsAt != 0 {
		return Editor{}, catalog.Invalid("starts_at", lang.Get(ctx, "Only campaigns can have publication dates."))
	}
	if in.Mode == "published" || in.Mode == "scheduled" {
		start := max(in.StartsAt, date.Now(ctx).Unix())
		if !slices.ContainsFunc(in.Sections, func(s Section) bool {
			return !s.Hidden && s.Kind != "divider" && (s.End == 0 || s.End > start) && (in.EndsAt == 0 || s.Start < in.EndsAt)
		}) {
			return Editor{}, catalog.Invalid("sections", lang.Get(ctx, "No section is visible during the publication period. Check the section dates."))
		}
	}
	return change(ctx, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.PagesWrite)
		if err != nil {
			return err
		}
		if in.Mode == "template" && (!central || !role.Owner()) {
			return auth.Allow(false)
		}
		rev, err := advance(ctx, in.Revision, in.Mode == "draft", in.Fork)
		if err != nil {
			return err
		}
		if in.Mode == "scheduled" {
			if in.Replace != 0 {
				n, err := versions.WhereEq("mode", "scheduled").WhereEq("revision", in.Replace).WhereEq("superseded", false).Where("ends_at", ">", date.Now(ctx).Unix()).Update(ctx, db.Values{"superseded": true})
				if err != nil {
					return err
				}
				if n != 1 {
					return catalog.Invalid("replace", lang.Get(ctx, "This campaign has ended or has already been replaced."))
				}
			}
			overlap, err := versions.WhereEq("mode", "scheduled").WhereEq("superseded", false).WhereRaw("starts_at<? AND ends_at>?", in.EndsAt, in.StartsAt).Exists(ctx)
			if err != nil {
				return err
			}
			if overlap {
				return catalog.Invalid("starts_at", lang.Get(ctx, "This period overlaps another campaign."))
			}
		}
		if err := in.Sections.Bind(ctx, in.Mode == "template"); err != nil {
			return err
		}
		languages, err := shoplocale.Load(ctx)
		if err != nil {
			return err
		}
		for i := range in.Sections {
			in.Sections[i].Names = nil
			if in.Sections[i].Fallback == "" {
				in.Sections[i].Fallback = languages.Primary
			}
			if in.Mode == "template" {
				in.Sections[i].Fallback = ""
			}
		}
		if in.Mode == "template" {
			if err := in.Sections.Check(ctx, true, true); err != nil {
				return err
			}
			count, err := versions.WhereEq("mode", "template").Count(ctx)
			if err != nil {
				return err
			}
			if count >= 20 {
				return catalog.Invalid("name", lang.Get(ctx, "The library already contains 20 templates. Remove one to continue."))
			}
		}
		if err := CheckMedia(ctx, in.Sections, role); err != nil {
			return err
		}

		if err := versions.Insert(ctx, db.Values{"author_id": models.CurrentUser(ctx).ID, "revision": rev, "name": in.Name, "mode": in.Mode, "sections": db.NewJSON(in.Sections), "starts_at": in.StartsAt, "ends_at": in.EndsAt, "created_at": date.Now(ctx)}); err != nil {
			return err
		}
		var usage []db.Values
		for i, s := range in.Sections {
			for _, id := range s.Media() {
				usage = append(usage, db.Values{"revision": rev, "media_id": id, "position": i, "visible": !s.Hidden, "starts_at": s.Start, "ends_at": s.End})
			}
		}
		if len(usage) > 0 {
			return db.Table("store_home_media").Insert(ctx, usage...)
		}
		return nil
	})
}

func Delete(ctx context.Context, id int64, revision *int64) (Editor, error) {
	return change(ctx, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.PagesWrite)
		if err != nil {
			return err
		}
		item, err := visibleVersions(ctx).WhereEq("revision", id).Select("mode").First[Version](ctx)
		if err != nil {
			return err
		}
		if _, err := advance(ctx, revision, item.Mode == "draft", false); err != nil {
			return err
		}
		if item.Mode == "template" && !role.Owner() {
			return auth.Allow(false)
		}
		protected, err := versions.WhereEq("revision", id).WhereIn("revision", base.Select("revision")).Exists(ctx)
		if err != nil {
			return err
		}
		if protected {
			return catalog.Invalid("revision", lang.Get(ctx, "Publish a new permanent home page first."))
		}
		_, err = versions.WhereEq("revision", id).Delete(ctx)
		return err
	})
}
