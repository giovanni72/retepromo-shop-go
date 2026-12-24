package suppliers

import (
	"context"
	"database/sql"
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
	ID                int64 `json:"id"`
	Missing, Excluded bool
	Model             string                 `json:"model"`
	Brand             string                 `json:"brand"`
	RunID             int64                  `json:"run_id"`
	Data              db.JSON[camac.Product] `json:"data"`
}
type Brand struct {
	Code       string            `json:"code"`
	Name       string            `json:"name"`
	BrandID    *int64            `json:"brand_id"`
	CategoryID *int64            `json:"category_id"`
	Excluded   bool              `json:"excluded"`
	Rules      db.JSON[[]string] `json:"rules"`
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
	ID, Revision, Source        int64
	Model, Name, Description    string
	Images, Rich, Managed       bool
	Packs                       int
	Brand, Category, Tax, Media *int64
	Key                         *string
	Gallery                     []string
	Variants                    map[string]Amount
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

func Selection(o Options) *db.Query {
	q := Items.WhereEq("supplier", "camac")
	if o.Brand != "" {
		q = q.WhereEq("brand", o.Brand)
	}
	if len(o.IDs) > 0 {
		q = q.WhereIn("id", o.IDs)
	}
	if s := strings.TrimSpace(o.Query); s != "" {
		q = q.WhereRaw("(model ILIKE ? OR name ILIKE ? OR EXISTS(SELECT 1 FROM jsonb_array_elements(data->'Variants') v WHERE v->>'SKU' ILIKE ?))", "%"+s+"%", "%"+s+"%", "%"+s+"%")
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
		return State{Gallery: []string{}, Model: item.Model, Variants: map[string]Amount{}}, nil
	}
	if err != nil {
		return State{}, err
	}
	s := State{ID: p.ID, Revision: p.Revision, Model: p.Model, Name: p.Name, Description: p.Description, Rich: p.DescriptionRich, Packs: p.Packs, Brand: p.BrandID, Category: p.CategoryID, Tax: p.TaxClassID, Media: p.MediaID, Key: p.ImageKey, Managed: p.ManageStock, Variants: map[string]Amount{}}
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
	q := Selection(o).WhereEq("excluded", false).WhereEq("missing", false).WhereRaw("data->>'Excluded'='' AND brand IN (SELECT code FROM supplier_brands WHERE supplier='camac' AND NOT excluded)")
	if r.Operation == "restore" {
		q = Items.WhereRaw("id IN (SELECT item_id FROM supplier_changes WHERE run_id=? AND state='applied')", o.Restore)
	}
	if r.Operation != "import" && r.Operation != "reconcile" && r.Operation != "restore" {
		q = q.WhereRaw("id IN (SELECT item_id FROM supplier_links WHERE primary_source)")
	}
	q = q.WhereRaw("id NOT IN (SELECT item_id FROM supplier_changes WHERE run_id=?)", r.ID)
	n := 50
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
	summary := r.Message
	if (r.Operation == "stock" || r.Operation == "prices" || r.Operation == "import" && slices.Contains(r.Options.V.Fields, "stock")) && len(states) > 0 {
		stats, e := Changes.WhereEq("run_id", r.ID).SelectRaw(`count(*) AS total,
 count(*) FILTER(WHERE message='Nessuno SKU aggiornabile') AS unmatched,
 coalesce(sum((SELECT count(*) FROM jsonb_each(before_data->'Variants') AS v WHERE (v.value->>'Stock')::int>0)),0) AS positive,
 coalesce(sum((SELECT count(*) FROM jsonb_each(before_data->'Variants') AS v WHERE (v.value->>'Stock')::int>0 AND (after_data->'Variants'->v.key->>'Stock')::int=0)),0) AS cleared`).First[struct{ Total, Unmatched, Positive, Cleared int64 }](ctx)
		if e != nil {
			return e
		}
		summary += fmt.Sprintf(" · %d prodotti senza corrispondenze · %d azzeramenti", stats.Unmatched, stats.Cleared)
		if stats.Unmatched == stats.Total {
			return r.progress(ctx, "failed", 0, 0, summary)
		}
		if stats.Cleared*5 > stats.Positive || stats.Unmatched*5 > stats.Total {
			issues++
			summary += " · controllo manuale richiesto"
		}
	}
	state := "review"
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
		if ch.Applied == nil || !reflect.DeepEqual(before, ch.Applied.V) {
			return problem("Modificato dopo il lotto")
		}
		if ch.Before.V.ID == 0 || len(ch.Before.V.Variants) != len(before.Variants) {
			return problem("Nuovi articoli o varianti da verificare manualmente")
		}
		return ch.Before.V, "ready", "Ripristino", nil
	}
	b, err := Brands.WhereEq("supplier", r.Supplier).WhereEq("code", item.Brand).First[Brand](ctx)
	if err != nil {
		return before, "", "", err
	}
	if item.Missing || item.Excluded || p.Excluded != "" {
		return problem("Articolo escluso o non disponibile")
	}
	if b.BrandID == nil || b.Excluded {
		return problem("Associa prima il marchio")
	}
	link, err := Links.WhereEq("item_id", item.ID).First[Link](ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return before, "", "", err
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
	if p.Problem != "" && r.Operation == "import" {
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
		next.Category = b.CategoryID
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
	if fresh || field("description") && (o.Force || before.Description == baseline.Description && before.Rich == baseline.Rich) {
		next.Description = p.Description
		next.Rich = false
	}
	if fresh || field("packs") && (o.Force || before.Packs == baseline.Packs) {
		next.Packs = int(p.Packs)
	}
	if next.Packs < 1 || !catalog.ValidText(next.Name, 120, true, false) || !catalog.ValidText(next.Description, 16000, false, true) {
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
	type offer struct {
		SKU        string `json:"sku"`
		Net, Stock *int64
		StockRun   *int64 `json:"stock_run" db:"stock_run"`
		PriceRun   *int64 `json:"price_run" db:"price_run"`
	}
	// Only the originating preview can use an unconfirmed file. A later
	// import must never apply values from a cancelled or incomplete batch.
	offers, err := db.Table("supplier_values").SelectRaw(`sku,stock_run,price_run,
 CASE WHEN stock_run=? OR EXISTS(SELECT FROM supplier_runs WHERE id=stock_run AND state='completed') THEN stock END AS stock,
 CASE WHEN price_run=? OR EXISTS(SELECT FROM supplier_runs WHERE id=price_run AND state='completed') THEN net END AS net`, r.ID, r.ID).WhereEq("supplier", r.Supplier).WhereIn("sku", skus).Get[offer](ctx)
	if err != nil {
		return before, "", "", err
	}
	index := map[string]offer{}
	for _, x := range offers {
		index[x.SKU] = x
	}
	warning := ""
	matched := 0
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
		if x.Stock != nil && field("stock") && next.Managed && (r.Operation != "stock" || x.StockRun != nil && *x.StockRun == r.ID) {
			if *x.Stock > catalog.MaxQuantity {
				return problem("Disponibilità fuori limite")
			}
			a.Stock = int(*x.Stock)
			matched++
		}
		if !exists || field("prices") && (r.Operation != "prices" || x.PriceRun != nil && *x.PriceRun == r.ID) {
			if x.PriceRun != nil && x.Net == nil {
				if !exists {
					return problem("Listino non confermato per " + v.SKU)
				}
				next.Variants[v.SKU] = a
				continue
			}
			net := v.Net
			if x.Net != nil {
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
	if r.Operation == "stock" || r.Operation == "prices" {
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
	if reflect.DeepEqual(next, before) {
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
