package products

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/operationlog"
)

type CategoryMatches struct{}

type categoryChoice struct {
	Product  int64 `json:"product"`
	Override int64 `json:"override"`
}

type categoryApproval struct {
	Token    string           `json:"token"`
	Confirm  bool             `json:"confirm"`
	Selected []categoryChoice `json:"selected"`
}

type categoryProposal struct {
	ID         int64   `json:"id"`
	Revision   int64   `json:"revision"`
	Categories []int64 `json:"categories"`
}

type categoryReview struct {
	categoryProposal
	Name   string `json:"name"`
	Model  string `json:"model"`
	Reason string `json:"reason"`
}

type categoryBatch struct {
	Remaining string
	Products  []categoryProposal
	Leaves    []catalog.CategoryLeaf
	Thread    string
	Question  string
}

const reviewLifetime = 30 * time.Minute

var errReviewChanged = errors.New("category review expired or changed")

func reviewKey(r *web.Request, token string, undo bool) string {
	return "remo:categories:" + adminaccess.SessionBinding(r, models.CurrentUser(r)) + ":" + strconv.FormatBool(undo) + ":" + token
}

func (CategoryMatches) Store(r *web.Request) *web.Response {
	s, err := preferences(r)
	if err != nil {
		return web.Fail(err)
	}
	if !s.Enabled {
		return web.Abort(403)
	}
	input, err := r.Bind[struct {
		After    int64  `json:"after"`
		Thread   string `json:"thread"`
		Question string `json:"question"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if input.After < 0 || !(shopmodules.AdminPrompt{Question: input.Question}).Valid() {
		return web.Abort(422)
	}
	if input.Thread != "" {
		ok, err := db.Table("admin_remo_messages").WhereEq("user_id", models.CurrentUser(r).ID).WhereEq("thread", input.Thread).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !ok {
			return web.Abort(404)
		}
	} else {
		input.Thread = rand.Text()
	}
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	if err = f.applyPlan(r, shopmodules.ProductPlan{}); err != nil || !f.parseComparisons() || f.PrintCodeID != 0 && !services.From(r).ConfiguratorReady(r) {
		return web.Abort(422)
	}
	f.MissingCategory = true
	query, err := filteredProducts(r, f)
	if err != nil {
		return web.Fail(err)
	}
	leaves, err := catalog.ActiveCategoryLeaves(r)
	if err != nil {
		return web.Fail(err)
	}
	review, next, err := categoryReviewRows(r, query, input.After, leaves)
	if err != nil {
		return web.Fail(err)
	}
	batch := categoryBatch{Leaves: leaves, Thread: input.Thread, Question: input.Question}
	for _, row := range review {
		batch.Products = append(batch.Products, row.categoryProposal)
	}
	token := ""
	if len(review) > 0 && len(leaves) > 0 {
		token = rand.Text()
		if err := cache.Put(r, reviewKey(r, token, false), batch, reviewLifetime); err != nil {
			return web.Fail(err)
		}
	}
	return web.JSON(map[string]any{"token": token, "rows": review, "leaves": leaves, "next": next})
}

func categoryReviewRows(ctx context.Context, query *db.Query, after int64, leaves []catalog.CategoryLeaf) ([]categoryReview, int64, error) {
	rows, err := categorySources(ctx, query.WhereGt("p.id", after).OrderBy("p.id").Limit(catalog.ProductBatchLimit+1))
	if err != nil {
		return nil, 0, err
	}
	var next int64
	if len(rows) > catalog.ProductBatchLimit {
		rows = rows[:catalog.ProductBatchLimit]
		next = rows[len(rows)-1].ID
	}
	matcher := catalog.NewCategoryMatcher(leaves)
	if err := loadLocalExamples(ctx, matcher, leaves, rows); err != nil {
		return nil, 0, err
	}
	review := make([]categoryReview, 0, len(rows))
	for _, row := range rows {
		ids, reason := matcher.Match(row.Name, row.details())
		review = append(review, categoryReview{categoryProposal{ID: row.ID, Revision: row.Revision, Categories: ids}, row.Name, row.Model, reason})
	}
	return review, next, nil
}

type categorySource struct {
	ID, Revision                    int64
	Name, Model, Description, Specs string
	DescriptionRich                 bool `db:"description_rich"`
}

func categorySources(ctx context.Context, query *db.Query) ([]categorySource, error) {
	return query.Select("p.id", "p.revision", "p.name", "p.model", "p.description_rich").
		SelectRaw("left(p.description,4096) AS description").
		SelectRaw(`coalesce((SELECT left(string_agg(a.name || ' ' || v.value,' ' ORDER BY a.id),2048)
 FROM catalog_product_attributes v JOIN catalog_attributes a ON a.id=v.attribute_id WHERE v.product_id=p.id),'') AS specs`).Get[categorySource](ctx)
}

func (row categorySource) details() string {
	description := row.Description
	if row.DescriptionRich {
		description = descriptionText(description)
	}
	return description + " " + row.Specs
}

func loadLocalExamples(ctx context.Context, matcher catalog.CategoryMatcher, leaves []catalog.CategoryLeaf, rows []categorySource) error {
	if len(rows) == 0 || len(leaves) == 0 {
		return nil
	}
	groups := make(map[string]bool, len(rows))
	for _, row := range rows {
		groups[catalog.ExampleGroup(row.Name)] = true
	}
	ids := make([]int64, len(leaves))
	for i, leaf := range leaves {
		ids[i] = leaf.ID
	}
	// The category/product index bounds the sample per leaf. Read full
	// details only for comparable names, never for the whole catalogue.
	type example struct {
		ID, Category int64
		Name         string
	}
	examples, err := db.Select[example](ctx, `SELECT p.id,p.name,c.id AS category
 FROM unnest(?::bigint[]) AS c(id)
 CROSS JOIN LATERAL (
    SELECT product_id FROM catalog_product_categories WHERE category_id=c.id ORDER BY product_id DESC LIMIT 64
 ) e JOIN catalog_products p ON p.id=e.product_id
 WHERE NOT EXISTS (SELECT 1 FROM catalog_product_categories other WHERE other.product_id=p.id AND other.category_id<>c.id)`, ids)
	if err != nil {
		return err
	}
	categories := make(map[int64]int64)
	var products []int64
	for _, ex := range examples {
		if !groups[catalog.ExampleGroup(ex.Name)] {
			continue
		}
		categories[ex.ID] = ex.Category
		products = append(products, ex.ID)
	}
	for len(products) > 0 {
		n := min(len(products), catalog.ProductBatchLimit)
		sources, err := categorySources(ctx, db.Table("catalog_products AS p").WhereIn("p.id", products[:n]))
		if err != nil {
			return err
		}
		for _, source := range sources {
			matcher.Learn(source.Name, source.details(), categories[source.ID])
		}
		products = products[n:]
	}
	return nil
}

func (CategoryMatches) Update(r *web.Request) *web.Response  { return commitReview(r, false) }
func (CategoryMatches) Destroy(r *web.Request) *web.Response { return commitReview(r, true) }

func commitReview(r *web.Request, undo bool) *web.Response {
	input, err := r.Bind[categoryApproval]()
	if err != nil {
		return web.Fail(err)
	}
	if !input.Confirm || input.Token == "" || len(input.Token) > 64 || len(input.Selected) > catalog.ProductBatchLimit || undo != (len(input.Selected) == 0) {
		return web.Abort(422)
	}
	batch, found, err := cache.Pull[categoryBatch](r, reviewKey(r, input.Token, undo))
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(409)
	}
	if !undo && !batch.selectRows(input.Selected) {
		return web.Abort(422)
	}
	var reply message
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.ProductsBulk)
		if err != nil {
			return err
		}
		enabled, err := db.Table("admin_remo_settings").WhereEq("singleton", true).SharedLock().Value[bool](ctx, "enabled")
		if err != nil {
			return err
		}
		if !enabled || !role.Has(adminaccess.ProductsRead) {
			return auth.Allow(false)
		}
		if _, err := fiscal.Lock(ctx); err != nil {
			return err
		}
		if err := catalog.LockCategoryTree(ctx); err != nil {
			return err
		}
		leaves, err := catalog.ActiveCategoryLeaves(ctx)
		if err != nil {
			return err
		}
		if !slices.Equal(leaves, batch.Leaves) {
			return errReviewChanged
		}
		if err := batch.write(ctx, undo); err != nil {
			return err
		}
		reply = batch.result(undo)
		return reply.save(ctx, models.CurrentUser(r).ID)
	})
	if errors.Is(err, errReviewChanged) {
		return web.Abort(409)
	}
	if err != nil {
		return web.Fail(err)
	}
	undoToken := ""
	if !undo {
		code := rand.Text()
		// The write is committed. A cache outage must never report it as failed.
		if err := cache.Put(r, reviewKey(r, code, true), batch, reviewLifetime); err == nil {
			undoToken = code
		}
	}
	return web.JSON(map[string]any{"message": reply, "undo": undoToken, "count": len(batch.Products)})
}

func (b *categoryBatch) selectRows(requested []categoryChoice) bool {
	choices := make(map[int64]int64, len(requested))
	for _, choice := range requested {
		if _, exists := choices[choice.Product]; exists {
			return false
		}
		choices[choice.Product] = choice.Override
	}
	var remaining []string
	selected := make([]categoryProposal, 0, len(requested))
	for _, proposal := range b.Products {
		override, ok := choices[proposal.ID]
		if !ok {
			remaining = append(remaining, strconv.FormatInt(proposal.ID, 10))
			continue
		}
		if override != 0 {
			if !slices.ContainsFunc(b.Leaves, func(leaf catalog.CategoryLeaf) bool { return leaf.ID == override }) {
				return false
			}
			proposal.Categories = []int64{override}
		}
		if len(proposal.Categories) == 0 {
			return false
		}
		selected = append(selected, proposal)
	}
	b.Remaining = strings.Join(remaining, ",")
	b.Products = selected
	return len(selected) == len(requested)
}

func (b *categoryBatch) write(ctx context.Context, undo bool) error {
	ids := make([]int64, len(b.Products))
	for i, p := range b.Products {
		ids[i] = p.ID
	}
	products := db.Table("catalog_products")
	rows, err := products.WhereIn("id", ids).OrderBy("id").LockForUpdate().Get[models.CatalogProduct](ctx)
	if err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return errReviewChanged
	}
	for i, row := range rows {
		proposal := &b.Products[i]
		if row.ID != proposal.ID || row.Revision != proposal.Revision {
			return errReviewChanged
		}
		current, err := catalog.CategoryIDs(ctx, row.ID)
		if err != nil {
			return err
		}
		var expected []int64
		target := proposal.Categories
		if undo {
			expected, target = target, nil
		}
		if !slices.Equal(current, expected) {
			return errReviewChanged
		}
		if err := catalog.ValidateBatchProduct(ctx, row, row.Status, target); err != nil {
			return err
		}
		proposal.Revision++
		if _, err := products.WhereEq("id", row.ID).Update(ctx, db.Values{"revision": proposal.Revision, "updated_at": date.Now(ctx)}); err != nil {
			return err
		}
		if err := catalog.ReplaceCategoryIDs(ctx, row.ID, target); err != nil {
			return err
		}
	}
	return nil
}

func (b categoryBatch) result(undo bool) message {
	ids := make([]string, len(b.Products))
	for i, p := range b.Products {
		ids[i] = strconv.FormatInt(p.ID, 10)
	}
	m := message{Thread: b.Thread, Question: b.Question, Answer: fmt.Sprintf("Prodotti abbinati alle categorie · %d", len(ids))}
	if undo {
		m.Question = "Annulla abbinamento"
		m.Answer = fmt.Sprintf("Abbinamento annullato per %d prodotti.", len(ids))
	}
	if !undo && b.Remaining != "" {
		m.Remaining = b.Remaining
		m.Answer += fmt.Sprintf("\nNon selezionati nel lotto · %d", strings.Count(b.Remaining, ",")+1)
	}
	m.Filters = filters{Selection: strings.Join(ids, ",")}.link()
	return m
}
