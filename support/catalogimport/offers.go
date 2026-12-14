package catalogimport

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/sharedcatalog"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/offerpricing"
)

var suppliers = db.Table("shop_suppliers")
var offers = db.Table("shop_offers")
var links = db.Table("shop_offer_variants")

type Supplier struct {
	AutoPrices bool   `json:"auto_prices"`
	Code       string `json:"-" db:"supplier"`
	Synced     int64  `json:"synced"`
	CursorID   int64  `json:"cursor_id"`
	Automatic  bool   `json:"automatic"`
	Version    int64  `json:"version"`
	Revision   int64  `json:"revision"`
}
type Offer struct {
	Hidden            db.JSON[[]string] `json:"hidden_images" db:"hidden_images"`
	InheritedCategory *int64            `json:"-" db:"inherited_category"`
	InheritedBrand    *int64            `json:"-" db:"inherited_brand"`
	Revision          int64             `json:"-" db:"revision"`
	ProductVersion    int64             `json:"product_version" db:"-"`
	OriginalID        int64             `json:"original_id"`
	ProductID         *int64            `json:"product_id"`
	Enabled           bool              `json:"enabled"`
	Excluded          db.JSON[[]int64]  `json:"excluded"`
	InheritedName     string            `json:"-" db:"inherited_name"`
}
type Change struct {
	Hidden   []string `json:"hidden_images"`
	ID       int64    `json:"id"`
	Enabled  bool     `json:"enabled"`
	Excluded []int64  `json:"excluded"`
}

func Selection(ctx context.Context, supplier string, ids []int64) (Supplier, []Offer, error) {
	s, err := suppliers.WhereEq("supplier", supplier).First[Supplier](ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return s, nil, err
	}
	if len(ids) == 0 {
		return s, []Offer{}, nil
	}
	rows, err := offers.WhereEq("supplier", supplier).WhereIn("original_id", ids).Get[Offer](ctx)
	if err != nil || len(rows) == 0 {
		return s, rows, err
	}
	versions, err := products.WhereIn("id", offers.WhereEq("supplier", supplier).WhereIn("original_id", ids).Select("product_id")).Select("id", "revision").Get[struct {
		ID       int64
		Revision int64
	}](ctx)
	if err != nil {
		return s, nil, err
	}
	byID := map[int64]int64{}
	for _, p := range versions {
		byID[p.ID] = p.Revision
	}
	for i, row := range rows {
		if row.ProductID != nil {
			rows[i].ProductVersion = byID[*row.ProductID]
		}
	}
	return s, rows, err
}

func SelectOffers(ctx context.Context, supplier string, rev, version int64, auto bool, changes []Change) error {
	c := sharedcatalog.Reader(ctx)
	if c == nil || rev <= 0 || len(changes) > 100 {
		return catalog.Invalid("supplier", "Selezione non valida.")
	}
	latest, err := c.Latest(ctx, supplier)
	if err != nil {
		return err
	}
	if latest != rev {
		return catalog.Invalid("supplier", "Catalogo aggiornato. Ricarica la selezione.")
	}
	ids := make([]int64, 0, len(changes))
	for _, ch := range changes {
		if ch.ID <= 0 || slices.Contains(ids, ch.ID) || len(ch.Excluded) > 2000 {
			return catalog.Invalid("supplier", "Selezione non valida.")
		}
		ids = append(ids, ch.ID)
	}
	batch, err := c.Batch(ctx, rev, ids)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := suppliers.InsertOrIgnore(ctx, db.Values{"supplier": supplier}); err != nil {
			return err
		}
		current, err := suppliers.WhereEq("supplier", supplier).LockForUpdate().First[Supplier](ctx)
		if err != nil {
			return err
		}
		if current.Version != version || current.Revision > rev {
			return catalog.Invalid("supplier", "Selezione modificata. Ricarica la pagina.")
		}
		if _, err := db.Table("shop_catalog_revisions").InsertOrIgnore(ctx, db.Values{"revision": rev}); err != nil {
			return err
		}
		for _, ch := range changes {
			item, ok := batch[ch.ID]
			if !ok {
				return catalog.Invalid("supplier", "Articolo non disponibile.")
			}
			if err := saveOffer(ctx, supplier, rev, ch, item); err != nil {
				return err
			}
		}
		_, err = suppliers.WhereEq("supplier", supplier).Update(ctx, db.Values{"automatic": auto, "version": version + 1, "revision": rev, "cursor_id": 0, "synced": 0})
		return err
	})
}

func saveOffer(ctx context.Context, supplier string, rev int64, ch Change, item sharedcatalog.Item) error {
	p := item.Product
	key := db.Values{"supplier": supplier, "original_id": ch.ID}
	q := offers.WhereEq("supplier", supplier).WhereEq("original_id", ch.ID)
	previous, err := q.First[Offer](ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	valid := map[int64]bool{}
	for _, v := range p.Variants {
		valid[v.ID] = true
	}
	// Keep merchant exclusions across temporary gaps in the supplier feed.
	for _, id := range previous.Excluded.V {
		if !valid[id] {
			valid[id] = true
			if !slices.Contains(ch.Excluded, id) {
				ch.Excluded = append(ch.Excluded, id)
			}
		}
	}
	for _, id := range ch.Excluded {
		if !valid[id] {
			return catalog.Invalid("supplier", "Variante non disponibile.")
		}
		delete(valid, id)
	}
	if ch.Excluded == nil {
		ch.Excluded = []int64{}
	}
	name := strings.TrimSpace(p.Italian.Name)
	if name == "" {
		name = strings.TrimSpace(p.English.Name)
	}
	values := db.Values{"revision": rev, "enabled": ch.Enabled, "excluded": db.NewJSON(ch.Excluded), "retired": false, "inherited_name": name}
	if ch.Hidden != nil {
		allowed := map[string]bool{}
		for _, pic := range item.Pictures() {
			allowed[pic.Key] = true
		}
		for _, name := range previous.Hidden.V {
			allowed[name] = true
		}
		for _, name := range ch.Hidden {
			if !allowed[name] {
				return catalog.Invalid("supplier", "Immagine non disponibile.")
			}
			delete(allowed, name)
		}
		values["hidden_images"] = db.NewJSON(ch.Hidden)
	}
	if !ch.Enabled && previous.ProductID == nil {
		return offers.UpdateOrInsert(ctx, key, values)
	}
	categoryKey := item.Category
	if item.CategoryID > 0 {
		categoryKey = fmt.Sprint("category:", item.CategoryID)
	}
	category, err := offerReference(ctx, "catalog_categories", supplier, categoryKey, item.Category)
	if err != nil {
		return err
	}
	brand, err := offerReference(ctx, "catalog_brands", supplier, strconv.FormatInt(item.Brand.ID, 10), item.Brand.Name)
	if err != nil {
		return err
	}
	values["inherited_category"] = category
	values["inherited_brand"] = brand
	if previous.ProductID == nil && ch.Enabled {
		id, err := createOfferDraft(ctx, supplier, item, valid, name, category, brand)
		if err != nil {
			return err
		}
		if _, err = products.WhereEq("id", id).Update(ctx, db.Values{"manage_stock": false}); err != nil {
			return err
		}
		values["product_id"] = id
		if err := offers.UpdateOrInsert(ctx, key, values); err != nil {
			return err
		}
		if len(p.Variants) > 0 {
			codes := make(map[string]int64, len(p.Variants))
			for _, v := range p.Variants {
				codes[offerCode(supplier, p.ID, v.ID)] = v.ID
			}
			rows, err := variants.WhereEq("product_id", id).Select("id", "sku").Get[struct {
				ID  int64
				SKU string
			}](ctx)
			if err != nil {
				return err
			}
			var values []db.Values
			for _, row := range rows {
				original, ok := codes[row.SKU]
				if !ok {
					return errors.New("codice variante non associato")
				}
				values = append(values, db.Values{"product_id": id, "original_id": original, "variant_id": row.ID})
			}
			if len(values) != len(p.Variants) {
				return errors.New("varianti locali incomplete")
			}
			return links.Insert(ctx, values...)
		}
		return nil
	}
	if previous.ProductID != nil {
		id := *previous.ProductID
		product, err := catalog.ProductForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if ch.Enabled && (previous.Revision != rev || !previous.Enabled) {
			if err := extendVariants(ctx, id, supplier, item, valid); err != nil {
				return err
			}
		}
		fields := db.Values{"manage_stock": false, "revision": product.Revision + 1, "updated_at": date.Now(ctx)}
		if !ch.Enabled {
			fields["status"] = "draft"
		}
		if sameReference(product.CategoryID, previous.InheritedCategory) {
			fields["category_id"] = category
		}
		if sameReference(product.BrandID, previous.InheritedBrand) {
			fields["brand_id"] = brand
		}
		if product.Name == previous.InheritedName {
			fields["name"] = name
		}
		if _, err = products.WhereEq("id", id).Update(ctx, fields); err != nil {
			return err
		}
		activeIDs := []int64{}
		for _, v := range p.Variants {
			if ch.Enabled && valid[v.ID] && v.Active {
				activeIDs = append(activeIDs, v.ID)
			}
		}
		activeJSON, err := json.Marshal(activeIDs)
		if err != nil {
			return err
		}
		if _, err = db.Exec(ctx, `UPDATE catalog_variants v SET active=t.enabled FROM
 (SELECT variant_id,original_id IN (SELECT value::bigint FROM jsonb_array_elements_text(?::jsonb)) AS enabled
 FROM shop_offer_variants WHERE product_id=?) t WHERE v.id=t.variant_id AND v.product_id=? AND v.active IS DISTINCT FROM t.enabled`, string(activeJSON), id, id); err != nil {
			return err
		}
	}
	if previous.ProductID != nil && ch.Enabled && len(p.Variants) > 0 {
		active := variants.WhereEq("product_id", *previous.ProductID).WhereEq("active", true)
		count, err := active.Count(ctx)
		if err != nil {
			return err
		}
		noPrice, err := active.WhereEq("price_cents", 0).Exists(ctx)
		if err != nil {
			return err
		}
		if count == 0 || noPrice {
			if _, err := products.WhereEq("id", *previous.ProductID).Update(ctx, db.Values{"status": "draft"}); err != nil {
				return err
			}
		}
	}
	return offers.UpdateOrInsert(ctx, key, values)
}

func offerCode(supplier string, id, variant int64) string {
	digest := sha256.Sum256([]byte("koala/" + supplier))
	return fmt.Sprintf("K-%X-%d-%d", digest[:8], id, variant)
}

func createOfferDraft(ctx context.Context, supplier string, item sharedcatalog.Item, valid map[int64]bool, name string, category, brand *int64) (int64, error) {
	p := item.Product
	code := offerCode(supplier, p.ID, 0)
	draft := Product{Model: code, Slug: strings.ToLower(code), Price: "0", MinimumQuantity: max(1, p.Minimum), Packs: max(1, p.Packs)}
	draft.Name = name
	draft.CategoryID = category
	draft.BrandID = brand
	if err := offerAxes(ctx, &draft, supplier, item, valid); err != nil {
		return 0, err
	}
	plan, err := planProduct(ctx, draft, map[string]bool{}, false)
	if err != nil {
		return 0, err
	}
	return createProduct(ctx, plan)
}

// RefreshOffers handles one bounded page per supplier. The cursor and drafts
// advance together, so a failed page can be retried after a catalog outage.
func RefreshOffers(ctx context.Context) error {
	_, err := RefreshPages(ctx, 1)
	return err
}

// RefreshPages yields between groups of pages so maintenance and other shops can run.
func RefreshPages(ctx context.Context, limit int) (bool, error) {
	c := sharedcatalog.Reader(ctx)
	if c == nil {
		return false, errors.New("catalogo non configurato")
	}
	tracked, err := db.SelectOne[bool](ctx, "SELECT to_regclass('shop_sync_status') IS NOT NULL AND to_regclass('shop_offer_sync') IS NOT NULL")
	if err != nil {
		return false, err
	}
	var problems []error
	failed := map[string]bool{}
	for range limit {
		stores, err := suppliers.Get[Supplier](ctx)
		if err != nil {
			return false, err
		}
		more := false
		for _, s := range stores {
			if failed[s.Code] {
				continue
			}
			pending := false
			if err := refreshSupplier(ctx, c, s, tracked, &pending); err != nil {
				failed[s.Code] = true
				problems = append(problems, fmt.Errorf("fornitore %s: %w", s.Code, err))
				if tracked {
					_, logErr := db.Exec(ctx, `INSERT INTO shop_sync_status(supplier,revision,processed,reused,started_at,updated_at,failed)
 SELECT supplier,revision,0,0,now(),now(),true FROM shop_suppliers WHERE supplier=? AND version=? AND cursor_id=? AND revision=? AND synced=?
 ON CONFLICT(supplier) DO UPDATE SET failed=true,updated_at=now()`, s.Code, s.Version, s.CursorID, s.Revision, s.Synced)
					if logErr != nil {
						problems = append(problems, logErr)
					}
				}
				continue
			}
			more = more || pending
		}
		if !more {
			return false, errors.Join(problems...)
		}
	}
	return true, errors.Join(problems...)
}

func refreshSupplier(ctx context.Context, c *sharedcatalog.Catalog, s Supplier, tracked bool, more *bool) error {
	rev, err := c.Latest(ctx, s.Code)
	if err != nil {
		return err
	}
	if rev == 0 || rev < s.Revision {
		return errors.New("revisione catalogo mancante")
	}
	if rev == s.Synced {
		if tracked {
			_, err = db.Exec(ctx, `UPDATE shop_sync_status SET failed=false,updated_at=clock_timestamp()
 WHERE supplier=? AND revision=? AND failed AND EXISTS
 (SELECT 1 FROM shop_suppliers WHERE supplier=? AND synced=? AND version=?)`, s.Code, rev, s.Code, rev, s.Version)
		}
		return err
	}
	cursor := s.CursorID
	if rev != s.Revision {
		cursor = 0
	}
	ids, digests, err := c.SyncPage(ctx, rev, cursor)
	if err != nil {
		return err
	}
	_, local, err := Selection(ctx, s.Code, ids)
	if err != nil {
		return err
	}
	selected := map[int64]Offer{}
	for _, o := range local {
		selected[o.OriginalID] = o
	}
	wanted := []int64{}
	for _, id := range ids {
		o, exists := selected[id]
		if o.Enabled || (!exists && s.Automatic) {
			wanted = append(wanted, id)
		}
	}
	batch, err := c.Batch(ctx, rev, wanted)
	if err != nil {
		return err
	}
	if len(batch) != len(wanted) {
		return errors.New("revisione catalogo incompleta")
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		cfg, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		q := suppliers.WhereEq("supplier", s.Code)
		current, err := q.LockForUpdate().First[Supplier](ctx)
		if err != nil {
			return err
		}
		if s != current {
			*more = true
			return nil
		}
		if _, err := db.Table("shop_catalog_revisions").InsertOrIgnore(ctx, db.Values{"revision": rev}); err != nil {
			return err
		}
		rules, err := offerpricing.Rules(ctx)
		if err != nil {
			return err
		}
		version, err := offerpricing.Version(ctx)
		if err != nil {
			return err
		}
		stamps := map[int64]string{}
		if tracked {
			for _, id := range wanted {
				stamps[id] = fmt.Sprintf("%s/%d/%d/%d/%t", digests[id], s.Version, version, cfg.Revision, s.AutoPrices)
			}
		}
		reused, err := advanceUnchanged(ctx, s, rev, stamps)
		if err != nil {
			return err
		}
		for _, id := range wanted {
			if reused[id] {
				delete(stamps, id)
				continue
			}
			item := batch[id]
			ch := Change{ID: id, Enabled: true, Excluded: selected[id].Excluded.V}
			if err := saveOffer(ctx, s.Code, rev, ch, item); err != nil {
				return err
			}
			safe, err := offerpricing.Recalculate(ctx, s.Code, rev, item, s.AutoPrices, rules, version, cfg)
			if err != nil {
				return err
			}
			if !safe && tracked {
				stamps[id] = ""
			}
		}
		if tracked {
			if err := recordPage(ctx, s.Code, rev, cursor, len(ids), len(reused), stamps); err != nil {
				return err
			}
		}
		progress := db.Values{"revision": rev}
		if len(ids) < 100 {
			stale := offers.WhereEq("supplier", s.Code).WhereEq("enabled", true).Where("revision", "<", rev)
			if _, err := products.WhereIn("id", stale.Select("product_id")).Update(ctx, db.Values{"status": "draft", "revision": db.Raw("revision + 1")}); err != nil {
				return err
			}
			if _, err := stale.Update(ctx, db.Values{"retired": true}); err != nil {
				return err
			}
			progress["synced"] = rev
			progress["cursor_id"] = 0
		} else {
			*more = true
			progress["cursor_id"] = ids[len(ids)-1]
		}
		_, err = q.Update(ctx, progress)
		return err
	})
}

func sameReference(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
func offerReference(ctx context.Context, table, supplier, key, name string) (*int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(name) > 120 {
		return nil, catalog.Invalid("supplier", "Nome categoria o marchio troppo lungo.")
	}
	slug := referenceSlug(supplier, key)
	q := db.Table(table)
	if _, err := q.InsertOrIgnore(ctx, db.Values{"name": name, "slug": slug}); err != nil {
		return nil, err
	}
	id, err := q.WhereEq("slug", slug).Value[int64](ctx, "id")
	return &id, err
}

func offerAxes(ctx context.Context, draft *Product, supplier string, item sharedcatalog.Item, valid map[int64]bool) error {
	p := item.Product
	color, size := false, false
	for _, v := range p.Variants {
		color = color || v.Color != ""
		size = size || v.Size != ""
	}
	if color {
		draft.NamedAxes = append(draft.NamedAxes, "Colore")
	}
	if size {
		draft.NamedAxes = append(draft.NamedAxes, "Taglia")
	}
	for _, v := range p.Variants {
		row := Variant{SKU: offerCode(supplier, p.ID, v.ID), Price: "0", Active: v.Active && valid[v.ID]}
		if color {
			row.ValueNames = append(row.ValueNames, v.Color)
		}
		if size {
			row.ValueNames = append(row.ValueNames, v.Size)
		}
		draft.Variants = append(draft.Variants, row)
	}
	if err := resolveNamedOptions(ctx, draft); err != nil {
		return err
	}

	return nil
}

func extendVariants(ctx context.Context, id int64, supplier string, item sharedcatalog.Item, valid map[int64]bool) error {
	var draft Product
	if err := offerAxes(ctx, &draft, supplier, item, valid); err != nil {
		return err
	}
	options, err := catalog.OptionIDs(ctx, id)
	if err != nil {
		return err
	}
	if !slices.Equal(options, draft.OptionIDs) {
		return catalog.Invalid("supplier", "Le opzioni del prodotto sono cambiate. Verifica le varianti prima di aggiornare.")
	}
	known, err := links.WhereEq("product_id", id).Select("original_id").Get[int64](ctx)
	if err != nil {
		return err
	}
	seen := map[int64]bool{}
	for _, original := range known {
		seen[original] = true
	}
	now := date.Now(ctx)
	for i, v := range item.Product.Variants {
		if seen[v.ID] {
			continue
		}
		row := draft.Variants[i]
		fields, err := planVariant(ctx, options, row, row.SKU, map[string]bool{}, false)
		if err != nil {
			return err
		}
		fields["product_id"] = id
		fields["created_at"] = now
		fields["updated_at"] = now
		vid, err := variants.InsertGetID(ctx, fields)
		if err != nil {
			return err
		}
		if err = catalog.SaveVariantValues(ctx, vid, row.ValueIDs); err != nil {
			return err
		}
		if err = links.Insert(ctx, db.Values{"product_id": id, "original_id": v.ID, "variant_id": vid}); err != nil {
			return err
		}
	}
	return nil
}

// Keep the original namespace so existing local associations survive upgrades.
func referenceSlug(supplier, key string) string {
	digest := sha256.Sum256([]byte("koala/" + supplier + "/" + key))
	return fmt.Sprintf("supplier-%x", digest[:12])
}
