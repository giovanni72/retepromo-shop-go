package offerpricing

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/sharedcatalog"
	"app/support/catalog"
	"app/support/fiscal"
)

var ruleTable = db.Table("shop_pricing_rules")
var settings = db.Table("shop_pricing_settings").WhereEq("id", 1)
var supplierTable = db.Table("shop_suppliers")

type StoredRule struct {
	Scope  string          `json:"scope"`
	Target string          `json:"target"`
	Method string          `json:"method"`
	Steps  db.JSON[[]Step] `json:"steps"`
}

func Rules(ctx context.Context) ([]Rule, error) {
	rows, err := ruleTable.OrderBy("scope").OrderBy("target").Get[StoredRule](ctx)
	if err != nil {
		return nil, err
	}
	result := make([]Rule, 0, len(rows))
	for _, r := range rows {
		result = append(result, Rule{r.Scope, r.Target, r.Method, r.Steps.V})
	}
	return result, nil
}
func Version(ctx context.Context) (int64, error) { return settings.Value[int64](ctx, "version") }

func Save(ctx context.Context, version int64, supplier string, automatic bool, rules []Rule) error {
	if !Managed(ctx) || len(rules) > 1000 || supplier == "" {
		return ErrRule
	}
	seen := map[[2]string]bool{}
	for _, r := range rules {
		k := [2]string{r.Scope, r.Target}
		if seen[k] || r.Validate() != nil {
			return ErrRule
		}
		if r.Scope != "store" && r.Scope != "supplier" {
			id, err := strconv.ParseInt(r.Target, 10, 64)
			if err != nil || id <= 0 || strconv.FormatInt(id, 10) != r.Target {
				return ErrRule
			}
		}
		seen[k] = true
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := settings.LockForUpdate().Value[int64](ctx, "version")
		if err != nil {
			return err
		}
		if current != version {
			return catalog.Invalid("rules", "Regole modificate. Ricarica la pagina.")
		}
		if _, err := supplierTable.InsertOrIgnore(ctx, db.Values{"supplier": supplier}); err != nil {
			return err
		}
		if _, err := supplierTable.WhereEq("supplier", supplier).Update(ctx, db.Values{"auto_prices": automatic}); err != nil {
			return err
		}
		if _, err := ruleTable.WhereRaw("true").Delete(ctx); err != nil {
			return err
		}
		for _, r := range rules {
			if err := ruleTable.Insert(ctx, db.Values{"scope": r.Scope, "target": r.Target, "method": r.Method, "steps": db.NewJSON(r.Steps)}); err != nil {
				return err
			}
		}
		// Rules may cover the whole store. Restart each supplier cursor so no
		// previously synchronized product remains on a superseded rule.
		if _, err := supplierTable.WhereRaw("true").Update(ctx, db.Values{"synced": 0, "cursor_id": 0, "version": db.Raw("version + 1")}); err != nil {
			return err
		}
		_, err = settings.Update(ctx, db.Values{"version": version + 1})
		return err
	})
}

type Proposal struct {
	Blocked   bool            `json:"blocked"`
	ProductID int64           `json:"product_id"`
	VariantID int64           `json:"variant_id"`
	Revision  int64           `json:"revision"`
	State     string          `json:"state"`
	RuleScope string          `json:"rule_scope"`
	Tiers     db.JSON[[]Tier] `json:"tiers"`
	Proposed  db.JSON[[]Tier] `json:"proposed"`
	Signature string          `json:"signature"`
}

func Proposals(ctx context.Context, ids []int64) ([]Proposal, error) {
	if len(ids) == 0 {
		return []Proposal{}, nil
	}
	return prices.WhereIn("product_id", ids).OrderBy("product_id").OrderBy("variant_id").Get[Proposal](ctx)
}
func (id Key) query() *db.Query {
	return prices.WhereEq("product_id", id.ProductID).WhereEq("variant_id", id.VariantID)
}
func (id Key) target() *db.Query {
	if id.VariantID == 0 {
		return db.Table("catalog_products").WhereEq("id", id.ProductID)
	}
	return db.Table("catalog_variants").WhereEq("id", id.VariantID).WhereEq("product_id", id.ProductID)
}

func Approve(ctx context.Context, id Key, signature string, below bool) error {
	if !Managed(ctx) || signature == "" {
		return ErrRule
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		cfg, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		version, err := settings.LockForUpdate().Value[int64](ctx, "version")
		if err != nil {
			return err
		}
		product, err := catalog.ProductForUpdate(ctx, id.ProductID)
		if err != nil {
			return err
		}
		offer, err := db.Table("shop_offers").WhereEq("product_id", id.ProductID).WhereEq("enabled", true).WhereEq("retired", false).Value[int64](ctx, "revision")
		if err != nil {
			return err
		}
		p, err := id.query().LockForUpdate().First[Proposal](ctx)
		if err != nil {
			return err
		}
		base, err := id.target().Value[int64](ctx, "price_cents")
		if err != nil {
			return err
		}
		if (p.State != "review" && p.State != "below") || p.Revision != offer || p.Signature != signature || len(p.Proposed.V) == 0 || signature != sign(p, version, cfg.Revision, base, product.CategoryID, product.BrandID, product.TaxClassID) {
			return catalog.Invalid("signature", "Anteprima scaduta. Ricalcola i prezzi.")
		}
		if p.State == "below" && !below {
			return catalog.Invalid("below", "Approva esplicitamente il prezzo sottocosto.")
		}
		if err = apply(ctx, id, p.Proposed.V); err != nil {
			return err
		}
		signature = sign(p, version, cfg.Revision, p.Proposed.V[0].Cents, product.CategoryID, product.BrandID, product.TaxClassID)
		_, err = id.query().Update(ctx, db.Values{"blocked": false, "tiers": p.Proposed, "state": "applied", "signature": signature})
		return err
	})
}

func apply(ctx context.Context, id Key, tiers []Tier) error {
	n, err := id.target().Update(ctx, db.Values{"price_cents": tiers[0].Cents, "revision": db.Raw("revision + 1"), "updated_at": date.Now(ctx)})
	if err != nil {
		return err
	}
	if n != 1 {
		return sql.ErrNoRows
	}
	return nil
}

func sign(p Proposal, version, fiscalVersion, base int64, category, brand, class *int64) string {
	data, _ := json.Marshal([]any{p.ProductID, p.VariantID, p.Revision, p.Proposed, p.RuleScope, version, fiscalVersion, base, category, brand, class})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func numericID(id *int64) string {
	if id == nil {
		return ""
	}
	return strconv.FormatInt(*id, 10)
}

// Tiers holds the live schedule even while a different proposal awaits review.
// A below-cost exception is valid only for the exact approval that granted it.
func (old Proposal) stillApproved(base int64, result Result, next Proposal) bool {
	if base <= 0 || len(result.Tiers) == 0 || base != result.Tiers[0].Cents || old.RuleScope == "legacy" || !slices.Equal(old.Tiers.V, result.Tiers) {
		return false
	}
	if !result.BelowCost {
		return true
	}
	return old.State == "applied" && old.Revision == next.Revision && old.Signature != "" && old.Signature == next.Signature
}

// Recalculate runs inside the offer transaction. It keeps generated prices
// private until automatic approval or a merchant decision.
func Recalculate(ctx context.Context, supplier string, rev int64, source sharedcatalog.Item, automatic bool, rules []Rule, version int64, cfg fiscal.Settings) (bool, error) {
	id, err := db.Table("shop_offers").WhereEq("supplier", supplier).WhereEq("original_id", source.Product.ID).Value[int64](ctx, "product_id")
	if err != nil {
		return false, err
	}
	product, err := catalog.ProductForUpdate(ctx, id)
	if err != nil {
		return false, err
	}
	item := Item{Supplier: supplier, Product: strconv.FormatInt(id, 10), Brand: numericID(product.BrandID), Category: numericID(product.CategoryID), Cost: source.Product.Price, List: source.List}
	rate := int64(0)
	ready := cfg.Currency == source.Currency
	if cfg.PriceMode == fiscal.Inclusive {
		if product.TaxClassID == nil {
			ready = false
		} else {
			tariff, err := fiscal.ResolveBase(ctx, *product.TaxClassID)
			if errors.Is(err, sql.ErrNoRows) {
				ready = false
			} else if err != nil {
				return false, err
			}
			rate = tariff.BasisPoints
		}
	}
	previous, err := Proposals(ctx, []int64{id})
	if err != nil {
		return false, err
	}
	oldPrices := make(map[int64]Proposal, len(previous))
	for _, price := range previous {
		oldPrices[price.VariantID] = price
	}
	reusable := true
	var writes []db.Values
	update := func(key Key, base int64) error {
		old := oldPrices[key.VariantID]
		p := Proposal{ProductID: id, VariantID: key.VariantID, Revision: rev, State: "pending", Proposed: db.NewJSON([]Tier{}), Tiers: old.Tiers}
		if p.Tiers.V == nil {
			p.Tiers = db.NewJSON([]Tier{})
		}
		result, err := resolve(item, rules, rate)
		if err != nil && !errors.Is(err, ErrPending) {
			return err
		}
		manual := base > 0 && (len(old.Tiers.V) == 0 || base != old.Tiers.V[0].Cents || old.RuleScope == "legacy")
		switch {
		case manual && result.Scope != "manual":
			p.State = "manual"
			p.RuleScope = "legacy"
			p.Tiers = db.NewJSON([]Tier{})
			if ready && unsafeSchedule(item.Cost, rate, []Tier{{Minimum: 1, Cents: base}}) {
				p.State = "below"
				p.RuleScope = "legacy"
				p.Proposed = db.NewJSON([]Tier{{Minimum: 1, Cents: base}})
				p.Signature = sign(p, version, cfg.Revision, base, product.CategoryID, product.BrandID, product.TaxClassID)
				if old.State == "applied" && old.Signature == p.Signature {
					p.State = "applied"
					p.Tiers = old.Tiers
				}
			}
		case err == nil && ready:
			p.RuleScope = result.Scope
			p.Proposed = db.NewJSON(result.Tiers)
			p.Signature = sign(p, version, cfg.Revision, base, product.CategoryID, product.BrandID, product.TaxClassID)
			switch {
			case old.stillApproved(base, result, p):
				p.State = "applied"
			case result.BelowCost:
				p.State = "below"
			case automatic:
				p.State = "applied"
				p.Tiers = p.Proposed
				if err := apply(ctx, key, result.Tiers); err != nil {
					return err
				}
			default:
				p.State = "review"
			}
		}
		// Do not continue selling at a previously safe price after a cost increase.
		if base > 0 && p.State != "applied" {
			live := old.Tiers.V
			if manual {
				live = []Tier{{Minimum: 1, Cents: base}}
			}
			p.Blocked = !ready || unsafeSchedule(item.Cost, rate, live)
			if p.Blocked {
				published := db.Table("catalog_products").WhereEq("id", id).WhereEq("status", "published")
				if key.VariantID != 0 {
					published = published.WhereIn("id", key.target().WhereEq("active", true).Select("product_id"))
				}
				if _, err := published.Update(ctx, db.Values{"status": "draft", "revision": db.Raw("revision + 1")}); err != nil {
					return err
				}
			}
		}
		if p.State != "applied" || p.Blocked || result.BelowCost || manual || !ready || p.RuleScope == "legacy" {
			reusable = false
		}
		writes = append(writes, db.Values{"product_id": id, "variant_id": key.VariantID, "blocked": p.Blocked, "revision": rev, "tiers": p.Tiers, "proposed": p.Proposed, "rule_scope": p.RuleScope, "signature": p.Signature, "state": p.State})
		return nil
	}
	if len(source.Product.Variants) == 0 {
		if err := update(Key{id, 0}, product.PriceCents); err != nil {
			return false, err
		}
	} else {
		type variantPrice struct{ OriginalID, VariantID, PriceCents int64 }
		rows, err := db.Select[variantPrice](ctx, `SELECT l.original_id,l.variant_id,v.price_cents FROM shop_offer_variants l JOIN catalog_variants v ON v.id=l.variant_id AND v.product_id=l.product_id WHERE l.product_id=?`, id)
		if err != nil {
			return false, err
		}
		ids := map[int64]variantPrice{}
		for _, row := range rows {
			ids[row.OriginalID] = row
		}
		for _, v := range source.Product.Variants {
			row := ids[v.ID]
			if row.VariantID == 0 {
				return false, errors.New("variante locale non associata")
			}
			item.Variant = strconv.FormatInt(row.VariantID, 10)
			item.Cost = v.Price
			item.List = source.VariantLists[v.ID]
			if err = update(Key{id, row.VariantID}, row.PriceCents); err != nil {
				return false, err
			}
		}
	}
	_, err = prices.Upsert(ctx, writes, []string{"product_id", "variant_id"}, []string{"blocked", "revision", "tiers", "proposed", "rule_scope", "signature", "state"})
	return reusable, err
}
