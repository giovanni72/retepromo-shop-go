package suppliers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"app/internal/supplierconnectors/camac"
	"app/models"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/fiscal"
	"go.laravel.com/db"
)

type Item struct {
	Supplier          string `json:"supplier"`
	ID                int64  `json:"id"`
	Missing, Excluded bool
	Model             string                 `json:"model"`
	Brand             string                 `json:"brand"`
	RunID             int64                  `json:"run_id"`
	Data              db.JSON[camac.Product] `json:"data"`
}
type Brand struct {
	Code        string            `json:"code"`
	Name        string            `json:"name"`
	BrandID     *int64            `json:"brand_id"`
	CategoryIDs db.JSON[[]int64]  `json:"category_ids"`
	Excluded    bool              `json:"excluded"`
	Rules       db.JSON[[]string] `json:"rules"`
}

var BrandsWithCategories = Brands.Select("supplier_brands.*").SelectRaw(`to_jsonb(ARRAY(SELECT c.category_id FROM supplier_brand_categories c WHERE c.supplier=supplier_brands.supplier AND c.code=supplier_brands.code ORDER BY c.category_id)) AS category_ids`)

type offer struct {
	Invalid    bool
	SKU        string `json:"sku"`
	Net, Stock *int64

	PriceRun *int64 `json:"price_run" db:"price_run"`
}
type Amount struct {
	ID            int64
	Price         int64
	Stock         int
	Active        bool
	Media         *int64
	Key           *string
	Revision      int64
	StockRevision int64
	Color, Size   string
}
type State struct {
	StockCheck               *stockCheck `json:",omitempty"`
	Status                   string
	ID, Revision, Source     int64
	Model, Name, Description string
	Images, Rich, Managed    bool
	Packs                    int
	Brand, Tax, Media        *int64
	Categories               []int64

	Key      *string
	Gallery  []string
	Variants map[string]Amount
}

// Previously saved previews and restore points stored a single Category.
func (s *State) UnmarshalJSON(data []byte) error {
	type snapshot State
	var v struct {
		snapshot
		Category *int64
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*s = State(v.snapshot)
	s.Categories = catalog.CategorySet(s.Categories, v.Category)
	if s.Categories == nil {
		s.Categories = []int64{}
	}
	return nil
}

type Link struct {
	ProductID int64             `json:"product_id"`
	Baseline  db.JSON[State]    `json:"baseline"`
	Protected db.JSON[[]string] `json:"protected"`
}
type Change struct {
	ItemID  int64           `json:"item_id"`
	Before  db.JSON[State]  `json:"before_data" db:"before_data"`
	After   db.JSON[State]  `json:"after_data" db:"after_data"`
	Applied *db.JSON[State] `json:"applied"`
	State   string          `json:"state"`
	Message string          `json:"message"`
}

func Selection(supplier string, o Options) *db.Query {
	q := Items.WhereEq("supplier", supplier)
	if o.Brand != "" {
		q = q.WhereEq("brand", o.Brand)
	}
	if len(o.IDs) > 0 {
		q = q.WhereIn("id", o.IDs)
	}
	if s := strings.TrimSpace(o.Query); s != "" {
		q = q.WhereRaw("(model ILIKE ? OR name ILIKE ? OR EXISTS(SELECT 1 FROM jsonb_array_elements(nullif(data->'Variants','null'::jsonb)) v WHERE v->>'SKU' ILIKE ?))", "%"+s+"%", "%"+s+"%", "%"+s+"%")
	}
	const linked = "SELECT item_id FROM supplier_links"
	switch o.Filter {
	case "new":
		q = q.WhereRaw("id NOT IN (" + linked + ")")
	case "linked":
		q = q.WhereRaw("id IN (" + linked + ")")
	case "issues":
		q = q.WhereRaw("problem<>''")
	case "excluded":
		q = q.WhereRaw("(excluded OR data->>'Excluded'<>'')")
	case "missing":
		q = q.WhereEq("missing", true)
	case "modified":
		q = q.WhereRaw("EXISTS(SELECT FROM supplier_links l WHERE l.item_id=supplier_products.id AND (l.baseline->>'Source')::bigint<>run_id)")
	}
	return q
}
func Current(ctx context.Context, item Item, lock bool) (State, error) {
	q := db.Table("catalog_products").WhereEq("model", item.Model)
	if lock {
		q = q.LockForUpdate()
	}
	p, err := q.First[models.CatalogProduct](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return State{Categories: []int64{}, Gallery: []string{}, Model: item.Model, Variants: map[string]Amount{}}, nil
	}
	if err != nil {
		return State{}, err
	}
	s := State{Status: p.Status, ID: p.ID, Revision: p.Revision, Model: p.Model, Name: p.Name, Description: p.Description, Rich: p.DescriptionRich, Packs: p.Packs, Brand: p.BrandID, Tax: p.TaxClassID, Media: p.MediaID, Key: p.ImageKey, Managed: p.ManageStock, Variants: map[string]Amount{}}
	s.Categories, err = catalog.CategoryIDs(ctx, p.ID)
	if s.Categories == nil {
		s.Categories = []int64{}
	}
	if err != nil {
		return s, err
	}
	vq := db.Table("catalog_variants").WhereEq("product_id", p.ID).OrderBy("id")
	if lock {
		vq = vq.LockForUpdate()
	}
	vs, err := vq.Get[models.CatalogVariant](ctx)
	if err != nil {
		return s, err
	}
	for _, v := range vs {
		s.Variants[v.SKU] = Amount{ID: v.ID, Price: v.PriceCents, Stock: v.Stock, Media: v.MediaID, Key: v.ImageKey, Revision: v.Revision, StockRevision: v.StockRevision, Active: v.Active}
	}
	s.Gallery, err = catalog.ProductGallery(ctx, p.ID)
	if len(s.Gallery) == 0 {
		s.Gallery = []string{}
	}
	return s, err
}

func (r Run) preview(ctx context.Context) error {
	o := r.Options.V
	q := Selection(r.Supplier, o).WhereEq("excluded", false).WhereEq("missing", false).WhereRaw("data->>'Excluded'='' AND brand IN (SELECT code FROM supplier_brands WHERE supplier=? AND NOT excluded)", r.Supplier)
	if r.Operation == "stock" {
		q = Selection(r.Supplier, o).WhereEq("excluded", false).WhereRaw("brand IN (SELECT code FROM supplier_brands WHERE supplier=? AND NOT excluded)", r.Supplier)
	}
	if r.Operation == "restore" {
		q = Items.WhereEq("supplier", r.Supplier).WhereRaw("id IN (SELECT item_id FROM supplier_changes WHERE run_id=? AND state='applied')", o.Restore)
	}
	if r.direct() {
		q = Selection(r.Supplier, o).WhereEq("run_id", r.ID).WhereEq("missing", r.Operation == "outlet")
		if r.Operation != "import" {
			q = q.WhereIn("model", db.Table("catalog_products").WhereEq("brand_id", o.DirectBrand).Select("model"))
		}
	} else if r.Operation != "import" && r.Operation != "reconcile" && r.Operation != "restore" {
		q = q.WhereRaw("id IN (SELECT item_id FROM supplier_links WHERE primary_source)")
	}
	q = q.WhereRaw("id NOT IN (SELECT item_id FROM supplier_changes WHERE run_id=?)", r.ID)
	n := 50
	if r.Operation == "outlet" {
		n = 1
	}
	if o.Limit > 0 {
		n = min(n, o.Limit-r.Cursor)
	}
	var items []Item
	var err error
	if n > 0 {
		items, err = q.OrderBy("id").Limit(n).Get[Item](ctx)
		if err != nil {
			return err
		}
	}
	if len(items) == 0 {
		return r.finishPreview(ctx)
	}
	settings, err := fiscal.Load(ctx)
	if err != nil {
		return err
	}
	rows := []db.Values{}
	for _, item := range items {
		before, err := Current(ctx, item, false)
		if err != nil {
			return err
		}
		after, state, msg, err := r.plan(ctx, item, before, settings)
		if err != nil {
			return err
		}
		if r.Operation == "outlet" && state == "ready" {
			if e := r.checkOutlet(ctx, item); e != nil {
				if temporary(e.Error()) {
					return e
				}
				after, state, msg = before, "error", e.Error()
			}
		}
		if r.direct() && state == "warning" {
			state = "error"
			after = before
		}
		if state == "unchanged" {
			positive := 0
			for _, v := range before.Variants {
				if v.Stock > 0 {
					positive++
				}
			}
			compact := db.NewJSON(map[string]any{"Model": item.Model, "Positive": positive, "StockCheck": after.StockCheck})
			rows = append(rows, db.Values{"run_id": r.ID, "item_id": item.ID, "before_data": compact, "after_data": compact, "state": state, "message": msg})
			continue
		}
		rows = append(rows, db.Values{"run_id": r.ID, "item_id": item.ID, "before_data": db.NewJSON(before), "after_data": db.NewJSON(after), "state": state, "message": msg})
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := Changes.Insert(tx, rows...); err != nil {
			return err
		}
		return r.progress(tx, r.State, r.Cursor+len(rows), 0, r.Message)
	})
}
func (r Run) finishPreview(ctx context.Context) error {
	states, err := Changes.WhereEq("run_id", r.ID).Select("state").Get[string](ctx)
	if err != nil {
		return err
	}
	ready, issues := 0, 0
	for _, s := range states {
		switch s {
		case "ready":
			ready++
		case "warning":
			ready++
			issues++
		case "error":
			issues++
		}
	}
	if r.direct() {
		if r.Operation == "outlet" && ready > 0 {
			published, e := db.Table("catalog_products").WhereEq("brand_id", r.Options.V.DirectBrand).WhereEq("status", models.CatalogPublished).WhereRaw("model ~ '^CMC-[A-Z0-9]+$'").Count(ctx)
			if e != nil {
				return e
			}
			r.MassOutlet = ready*5 > published
			return r.progress(ctx, "review", 0, ready, fmt.Sprintf("%d prodotti da riportare in bozza su %d · %d anomalie · verifica l’elenco prima di confermare", ready, published, issues))
		}
		state := "applying"
		if ready == 0 {
			state = "completed"
			if issues > 0 {
				state = "partial"
			}
		}
		return r.progress(ctx, state, 0, ready, r.Message+" · "+fmt.Sprintf("%d da applicare · %d invariati · %d anomalie", ready, len(states)-ready-issues, issues))
	}
	summary := r.Message
	if (r.Operation == "stock" || r.Operation == "prices" || r.Operation == "import" && slices.Contains(r.Options.V.Fields, "stock")) && len(states) > 0 {
		stats, e := Changes.WhereEq("run_id", r.ID).SelectRaw(`count(*) AS total,
 count(*) FILTER(WHERE (after_data->'StockCheck'->>'Unmatched')::boolean OR message='Nessuno SKU aggiornabile') AS unmatched,
 coalesce(sum((after_data->'StockCheck'->>'Checked')::int),0) AS checked,
 coalesce(sum(jsonb_array_length(after_data->'StockCheck'->'Missing')),0) AS missing,
 coalesce(sum(jsonb_array_length(after_data->'StockCheck'->'Limited')),0) AS limited,
 coalesce(sum(coalesce((before_data->>'Positive')::bigint,(SELECT count(*) FROM jsonb_each(nullif(before_data->'Variants','null'::jsonb)) AS v WHERE (v.value->>'Stock')::int>0))),0) AS positive,
 coalesce(sum((SELECT count(*) FROM jsonb_each(nullif(before_data->'Variants','null'::jsonb)) AS v WHERE (v.value->>'Stock')::int>0 AND (after_data->'Variants'->v.key->>'Stock')::int=0)),0) AS cleared`).First[struct{ Total, Unmatched, Positive, Cleared, Checked, Missing, Limited int64 }](ctx)
		if e != nil {
			return e
		}
		summary += fmt.Sprintf(" · %d prodotti senza corrispondenze · %d azzeramenti", stats.Unmatched, stats.Cleared)
		if stats.Missing+stats.Limited > 0 {
			summary += fmt.Sprintf(" · %d SKU assenti · %d SKU esclusi o non validi", stats.Missing, stats.Limited)
		}
		if stats.Unmatched == stats.Total {
			return r.progress(ctx, "failed", 0, 0, summary)
		}
		if stats.Cleared*5 > stats.Positive || stats.Unmatched*5 > stats.Total || (stats.Missing+stats.Limited)*5 > stats.Checked {
			issues++
			summary += " · controllo manuale richiesto"
		}
	}
	state := "review"
	if ready == 0 && issues > 0 {
		state = "partial"
	}
	if ready == 0 && issues == 0 {
		state = "completed"
	}
	if r.Automatic && issues == 0 && ready > 0 {
		state = "applying"
	}
	msg := strings.TrimSpace(fmt.Sprintf("%s · %d da applicare · %d anomalie", summary, ready, issues))
	if len(states) == 0 {
		if r.Operation == "stock" || r.Operation == "prices" {
			return r.progress(ctx, "completed", 0, 0, summary+" · nessun prodotto collegato nella selezione")
		}
		msg = "Nessun prodotto compatibile con la selezione"
		state = "failed"
	}
	return r.progress(ctx, state, 0, ready, msg)
}
func (r Run) plan(ctx context.Context, item Item, before State, settings fiscal.Settings) (State, string, string, error) {
	problem := func(msg string) (State, string, string, error) { return before, "error", msg, nil }
	p := item.Data.V
	if r.Operation == "restore" {
		ch, err := Changes.WhereEq("run_id", r.Options.V.Restore).WhereEq("item_id", item.ID).First[Change](ctx)
		if err != nil {
			return before, "", "", err
		}
		if ch.Applied != nil && ch.Applied.V.Status == "" {
			ch.Applied.V.Status = before.Status
			ch.Before.V.Status = before.Status
		}
		if ch.Applied != nil {
			// A sale must not be reversed when restoring a non-stock change.
			for sku, current := range before.Variants {
				old, ok := ch.Before.V.Variants[sku]
				applied, exists := ch.Applied.V.Variants[sku]
				if ok && exists && old.Stock == applied.Stock && current.ID == applied.ID {
					old.Stock = current.Stock
					applied.Stock = current.Stock
					applied.StockRevision = current.StockRevision
					ch.Before.V.Variants[sku] = old
					ch.Applied.V.Variants[sku] = applied
				}
			}
		}
		if ch.Applied == nil || !reflect.DeepEqual(before, ch.Applied.V) {
			return problem("Modificato dopo il lotto")
		}
		if ch.Before.V.ID == 0 || len(ch.Before.V.Variants) != len(before.Variants) {
			return problem("Nuovi articoli o varianti da verificare manualmente")
		}
		return ch.Before.V, "ready", "Ripristino", nil
	}
	b, err := BrandsWithCategories.WhereEq("supplier", r.Supplier).WhereEq("code", item.Brand).First[Brand](ctx)
	if err != nil {
		return before, "", "", err
	}
	if r.direct() {
		if b.BrandID == nil || *b.BrandID != r.Options.V.DirectBrand || b.Excluded || item.RunID != r.ID || item.Brand != r.Options.V.Brand {
			return problem("Marchio o catalogo cambiato")
		}
		if item.Excluded {
			return before, "unchanged", "Escluso manualmente", nil
		}
		if r.Operation == "outlet" {
			if !item.Missing || before.Brand == nil || *before.Brand != *b.BrandID || !strings.HasPrefix(item.Model, camac.Prefix) {
				return problem("Appartenenza a Camac non verificata")
			}
			if before.Status != models.CatalogPublished {
				return before, "unchanged", "Già in bozza", nil
			}
			other, e := Links.WhereEq("product_id", before.ID).WhereRaw("item_id<>?", item.ID).Exists(ctx)
			if e != nil {
				return before, "", "", e
			}
			if other {
				return problem("Prodotto associato ad altra sorgente")
			}
			next := before
			next.Status = models.CatalogDraft
			next.Source = item.RunID
			return next, "ready", "Assente dal marchio Camac", nil
		}
		if p.Problem != "" && (r.Operation == "import" || r.Operation == "descriptions") {
			return problem(p.Problem)
		}
		if p.Excluded != "" {
			return problem(p.Excluded)
		}
		if r.Operation == "import" && before.ID != 0 {
			return before, "unchanged", "Già in catalogo", nil
		}
	}
	if item.Excluded || r.Operation != "stock" && (item.Missing || p.Excluded != "") {
		return problem("Articolo escluso o non disponibile")
	}
	if b.BrandID == nil || b.Excluded {
		return problem("Associa prima il marchio")
	}
	link, err := Links.WhereEq("item_id", item.ID).First[Link](ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return before, "", "", err
	}
	if r.direct() && before.ID != 0 && link.ProductID == 0 {
		if len(p.Variants) == 0 {
			return problem("Varianti assenti")
		}
		for _, v := range p.Variants {
			if before.Variants[v.SKU].ID == 0 {
				return problem("Verifica SKU e collegamento")
			}
		}
		link.ProductID = before.ID
	}
	if link.ProductID != before.ID && r.Operation != "reconcile" {
		return problem("Verifica il collegamento al prodotto centrale")
	}
	if before.ID > 0 && (!reflect.DeepEqual(b.BrandID, before.Brand) || len(before.Variants) == 0) {
		return problem("Marchio o tipo di prodotto diverso")
	}
	if r.Operation == "reconcile" {
		if link.ProductID != 0 {
			return before, "unchanged", "Già collegato", nil
		}
		if before.ID == 0 || len(before.Variants) != len(p.Variants) {
			return problem("Modello o varianti non coincidenti")
		}
		for _, v := range p.Variants {
			if before.Variants[v.SKU].ID == 0 {
				return problem("SKU non coincidenti")
			}
		}
		return before, "ready", "Collega senza modificare il prodotto", nil
	}
	if p.Problem != "" && (r.Operation == "import" || r.Operation == "refresh") {
		return problem(p.Problem)
	}
	o := r.Options.V
	field := func(f string) bool {
		if slices.Contains(link.Protected.V, f) || len(b.Rules.V) > 0 && !slices.Contains(b.Rules.V, f) {
			return false
		}
		if r.Operation == "descriptions" {
			return f == "description"
		}
		if r.Operation == "refresh" {
			return f == "prices"
		}
		if r.Operation == "import" {
			return slices.Contains(o.Fields, f)
		}
		return r.Operation == f
	}
	next := before
	next.Variants = maps.Clone(before.Variants)
	fresh := before.ID == 0
	if fresh {
		if r.Operation != "import" {
			return problem("Prodotto non collegato")
		}
		next.Brand = b.BrandID
		next.Categories = b.CategoryIDs.V
		next.Tax = settings.DefaultClassID
		if o.TaxID > 0 {
			next.Tax = &o.TaxID
		}
		next.Managed = true
	}
	baseline := link.Baseline.V
	if fresh || field("name") && (o.Force || before.Name == baseline.Name) {
		next.Name = p.Name
	}
	if fresh || field("description") && (o.Force || r.direct() && r.Operation == "descriptions" || before.Description == baseline.Description && before.Rich == baseline.Rich) {
		next.Description = p.Description
		next.Rich = false
	}
	if fresh || field("packs") && (o.Force || before.Packs == baseline.Packs) {
		next.Packs = int(p.Packs)
	}
	if (fresh || field("packs")) && next.Packs < 1 || (fresh || field("name")) && !catalog.ValidText(next.Name, 120, true, false) || (fresh || field("description")) && !catalog.ValidText(next.Description, 16000, false, true) {
		return problem("Nome, descrizione o confezione non validi")
	}
	var basis int64
	if fresh || field("prices") || field("variants") {
		if next.Tax == nil || settings.Currency != "EUR" {
			return problem("Verifica classe fiscale e valuta EUR")
		}
		basis, err = catalogimport.BaseTaxRate(ctx, *next.Tax)
		if err != nil {
			return problem("Classe fiscale non disponibile")
		}
	}
	skus := []string{}
	for _, v := range p.Variants {
		skus = append(skus, v.SKU)
	}
	if r.Operation == "stock" {
		skus = slices.Sorted(maps.Keys(before.Variants))
	}
	var offers []offer

	if r.Operation == "prices" || r.Operation == "stock" {
		col, ref := "stock", "stock_run"
		if r.Operation == "prices" {
			col, ref = "net", "price_run"
		}
		offers, err = db.Table("supplier_proposals").SelectRaw("sku,invalid,amount AS "+col+",run_id AS "+ref).WhereEq("run_id", r.ID).WhereIn("sku", skus).WhereRaw("NOT EXISTS(SELECT FROM supplier_values v WHERE v.supplier=? AND v.sku=supplier_proposals.sku AND v."+ref+">supplier_proposals.run_id)", r.Supplier).Get[offer](ctx)
	} else {
		offers, err = db.Table("supplier_values").SelectRaw("sku,net,stock,price_run,false AS invalid").WhereEq("supplier", r.Supplier).WhereIn("sku", skus).Get[offer](ctx)
	}

	if err != nil {
		return before, "", "", err
	}
	index := map[string]offer{}
	for _, x := range offers {
		index[x.SKU] = x
	}
	warning := ""
	matched := 0
	if r.Operation == "stock" {
		if !field("stock") || !next.Managed {
			return before, "unchanged", "Giacenze protette o non gestite", nil
		}
		return r.stockPlan(ctx, item, before, next, index)
	}
	if r.Supplier != "camac" && r.Operation == "import" && field("stock") {
		check := &stockCheck{Checked: len(p.Variants), Unmatched: true}
		for _, v := range p.Variants {
			if index[v.SKU].Stock == nil {
				check.Missing = append(check.Missing, v.SKU)
			} else {
				check.Unmatched = false
			}
		}
		if check.Unmatched {
			return problem("Nessuna giacenza acquisita")
		}
		if len(check.Missing) > 0 {
			warning = fmt.Sprintf("%d SKU assenti · %.100s", len(check.Missing), check.Missing[0])
		}
		next.StockCheck = check
	}
	for _, v := range p.Variants {
		a, exists := next.Variants[v.SKU]
		if !exists && !fresh && !field("variants") {
			continue
		}
		x := index[v.SKU]
		if !exists {
			a.Active = true
			a.Color = v.Color
			a.Size = v.Size
		}
		if x.Stock != nil && field("stock") && next.Managed {
			if *x.Stock > catalog.MaxQuantity {
				return problem("Disponibilità fuori limite")
			}
			a.Stock = int(*x.Stock)
			matched++
		}
		manual := r.Supplier != "camac" && exists && a.Price != baseline.Variants[v.SKU].Price
		if !exists || !manual && field("prices") && (r.Operation != "prices" || x.PriceRun != nil && *x.PriceRun == r.ID) {
			net := v.Net
			if x.PriceRun != nil && UseListPrice(net, x.Net, *x.PriceRun, item.RunID) {
				net = *x.Net
			}
			if net <= 0 {
				return problem("Prezzo mancante per " + v.SKU)
			}
			a.Price = (net + 50) / 100
			if settings.PriceMode == fiscal.Inclusive {
				a.Price = (net*(10000+basis) + 500000) / 1000000
			}
			if a.Price <= 0 || a.Price > 999999999999 {
				return problem("Prezzo fuori limite")
			}
			if exists && (a.Price*2 < before.Variants[v.SKU].Price || a.Price*2 > 3*before.Variants[v.SKU].Price) {
				warning = "Variazione prezzo anomala"
			}
			matched++
		}
		next.Variants[v.SKU] = a
	}
	if r.Operation == "prices" {
		if matched == 0 {
			return before, "unchanged", "Nessuno SKU aggiornabile", nil
		}
		if matched*2 < len(before.Variants) {
			warning = "Copertura inferiore al 50%"
		}
	}
	if field("images") && (len(p.Images) > 0 && before.Media == nil && before.Key == nil || len(before.Gallery) < min(12, len(p.Images)-1) || slices.ContainsFunc(p.Variants, func(v camac.Variant) bool {
		a, ok := next.Variants[v.SKU]
		return ok && a.Media == nil && a.Key == nil && v.Image != ""
	})) {
		next.Images = true
	}
	if r.direct() && r.Operation == "images" && field("images") {
		next.Images = len(p.Images) > 0 || slices.ContainsFunc(p.Variants, func(v camac.Variant) bool { return v.Image != "" })
		if !next.Images {
			return problem("Nessuna foto disponibile")
		}
	}
	comparable := next
	comparable.StockCheck = before.StockCheck
	if reflect.DeepEqual(comparable, before) {
		return next, "unchanged", "", nil
	}
	next.Source = item.RunID
	if warning != "" {
		return next, "warning", warning, nil
	}
	if fresh {
		return next, "ready", "Nuova bozza", nil
	}
	return next, "ready", "Aggiornamento", nil
}

// UseListPrice compares acquisition order, independent of when an administrator confirms a batch.
func UseListPrice(catalog int64, list *int64, priceRun, catalogRun int64) bool {
	return list != nil && (catalog <= 0 || priceRun > catalogRun)
}
