package products

import (
	"context"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	p "app/internal/configprotocol"
	"app/services"
	"app/support/catalog"
)

type printCode struct {
	ID        int64  `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Signature string `json:"signature"`
}

// Only combinations that can actually be quoted by the configurator count.
// Include their revisions and prices so a changed list invalidates a preview.
func printCodes(ctx context.Context) ([]printCode, error) {
	return db.Select[printCode](ctx, `WITH available AS (
 SELECT b.code_id,b.id,b.revision,b.guaranteed_quantity,b.guaranteed_cents,b.type_id,b.position_id,t.revision AS technique,pos.revision AS placement,
   string_agg(concat_ws(':',r.id,r.minimum,r.revision,v.unit_cents,v.setup_cents),',' ORDER BY r.id) AS prices
 FROM print_combinations b JOIN print_types t ON t.id=b.type_id AND t.active
 JOIN print_positions pos ON pos.id=b.position_id AND pos.active
 JOIN print_prices v ON v.combination_id=b.id JOIN print_tiers r ON r.id=v.tier_id AND r.active
 WHERE b.active
 GROUP BY b.id,t.revision,pos.revision
 HAVING count(*)=(SELECT count(*) FROM print_tiers WHERE active) AND min(r.minimum)=1
 )
 SELECT c.id,c.code,c.name,encode(sha256(convert_to(c.revision::text || string_agg(a::text,';' ORDER BY a.id),'UTF8')),'hex') AS signature
 FROM print_codes c JOIN available a ON a.code_id=c.id WHERE c.active GROUP BY c.id ORDER BY c.code,c.id`)
}

const printable = hasOptions + " AND EXISTS (SELECT FROM catalog_variants v WHERE v.product_id=p.id AND v.active)"
const productCategoryNames = `coalesce((SELECT left(string_agg(c.name,' ' ORDER BY c.id),1024)
 FROM catalog_product_categories l JOIN catalog_categories c ON c.id=l.category_id
 WHERE l.product_id=p.id AND c.active),'')`

func printReviewRows(ctx context.Context, query *db.Query, after int64, codes []printCode, book instructionBook) ([]matchReview, int64, error) {
	rows, err := sourceQuery(query.WhereGt("p.id", after).OrderBy("p.id").Limit(catalog.ProductBatchLimit + 1)).
		SelectRaw(productCategoryNames + " AS categories").SelectRaw("(" + printable + ") AS printable").Get[categorySource](ctx)
	if err != nil {
		return nil, 0, err
	}
	var next int64
	if len(rows) > catalog.ProductBatchLimit {
		rows = rows[:catalog.ProductBatchLimit]
		next = rows[len(rows)-1].ID
	}
	labels := make(map[int64]string, len(codes))
	for _, c := range codes {
		labels[c.ID] = c.Name
	}
	matcher := catalog.NewPrintMatcher(labels)
	if len(rows) > 0 && len(codes) > 0 {
		if err := learnPrintCodes(ctx, matcher, codes); err != nil {
			return nil, 0, err
		}
	}
	custom := book.matcher(printMatch, instructionTargets{Codes: codes})
	review := make([]matchReview, 0, len(rows))
	for _, row := range rows {
		proposal := matchProposal{ID: row.ID, Revision: row.Revision, Blocked: !row.Printable}
		reason := "Servono opzioni e almeno una variante attiva"
		if row.Printable {
			proposal.CodeID, reason = matcher.Match(catalog.PrintItem{Name: row.Name, Details: row.details(), Categories: row.Categories})
		}
		item := matchReview{Example: reason == "Articoli simili già abbinati in questo catalogo", matchProposal: proposal, Name: row.Name, Model: row.Model, Reason: reason}
		custom.apply(&item, row, true)
		review = append(review, item)
	}
	return review, next, nil
}

func learnPrintCodes(ctx context.Context, m catalog.PrintMatcher, codes []printCode) error {
	ids := make([]int64, len(codes))
	for i, c := range codes {
		ids[i] = c.ID
	}
	examples, err := db.Select[struct {
		Name, Description, Categories string
		DescriptionRich               bool  `db:"description_rich"`
		CodeID                        int64 `db:"code_id"`
	}](ctx, `SELECT a.code_id,p.name,left(p.description,1024) AS description,p.description_rich,`+productCategoryNames+` AS categories
 FROM (SELECT code_id,product_id,row_number() OVER (PARTITION BY code_id ORDER BY product_id DESC) AS n
 FROM product_print_codes WHERE code_id=ANY(?::bigint[])) a JOIN catalog_products p ON p.id=a.product_id
 WHERE a.n<=64 AND NOT EXISTS (SELECT FROM product_print_exclusions e WHERE e.product_id=p.id)
 ORDER BY a.n,a.code_id LIMIT 2048`, ids)
	if err != nil {
		return err
	}
	for _, ex := range examples {
		if ex.DescriptionRich {
			ex.Description = descriptionText(ex.Description)
		}
		m.Learn(catalog.PrintItem{Name: ex.Name, Details: ex.Description, Categories: ex.Categories}, ex.CodeID)
	}
	return nil
}

// Validate each distinct assignment once, before taking any database locks.
func (b matchBatch) validatePrinting(r *web.Request, undo bool) *web.Response {
	seen := map[int64]bool{}
	for _, row := range b.Products {
		code := row.CodeID
		if undo {
			code = 0
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		decision, err := services.From(r).Configurator.Active().Evaluate(r, p.Request{Operation: "assignment", Assignment: &p.Assignment{CodeID: &code, Minimum: 1}})
		if err != nil {
			return web.Abort(503)
		}
		if decision.Issue != nil {
			return web.Abort(422)
		}
	}
	return nil
}

func (b *matchBatch) writePrinting(ctx context.Context, undo bool) error {
	if !undo {
		if _, err := db.Exec(ctx, "LOCK TABLE print_codes,print_combinations,print_types,print_positions,print_tiers,print_prices IN SHARE MODE"); err != nil {
			return err
		}
		codes, err := printCodes(ctx)
		if err != nil {
			return err
		}
		if !slices.Equal(codes, b.Codes) {
			return errReviewChanged
		}
	}
	ids := make([]int64, len(b.Products))
	for i, p := range b.Products {
		ids[i] = p.ID
	}
	rows, err := db.Table("catalog_products AS p").WhereIn("p.id", ids).Select("p.id", "p.revision").
		SelectRaw("(" + printable + ") AS printable").OrderBy("p.id").LockForUpdate().Get[struct {
		ID, Revision int64
		Printable    bool
	}](ctx)
	if err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return errReviewChanged
	}
	assignments := db.Table("product_print_codes").WhereIn("product_id", ids)
	current, err := assignments.OrderBy("product_id").LockForUpdate().Get[struct {
		ProductID, CodeID int64
		Minimum           int
	}](ctx)
	if err != nil {
		return err
	}
	if undo {
		if len(current) != len(rows) {
			return errReviewChanged
		}
		excluded, err := db.Table("product_print_exclusions").WhereIn("product_id", ids).Exists(ctx)
		if err != nil {
			return err
		}
		if excluded {
			return errReviewChanged
		}
	} else if len(current) > 0 {
		return errReviewChanged
	}
	values := make([]db.Values, 0, len(ids))
	for i, row := range rows {
		choice := &b.Products[i]
		if row.ID != choice.ID || row.Revision != choice.Revision || !undo && !row.Printable {
			return errReviewChanged
		}
		if undo {
			if current[i].ProductID != row.ID || current[i].CodeID != choice.CodeID || current[i].Minimum != 1 {
				return errReviewChanged
			}
		} else {
			values = append(values, db.Values{"product_id": row.ID, "code_id": choice.CodeID, "minimum": 1})
		}
		choice.Revision++
	}
	// Insert only. SaveAssignment replaces the existing assignment and cascades its exclusions.
	if undo {
		if _, err := assignments.Delete(ctx); err != nil {
			return err
		}
	} else if err := db.Table("product_print_codes").Insert(ctx, values...); err != nil {
		if db.IsUniqueViolation(err) || db.FailureOf(err) == db.ForeignKeyViolation {
			return errReviewChanged
		}
		return err
	}
	_, err = db.Table("catalog_products").WhereIn("id", ids).Update(ctx, db.Values{"revision": db.Raw("revision + 1"), "updated_at": date.Now(ctx)})
	return err
}
