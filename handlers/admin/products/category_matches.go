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
	Products []categoryProposal
	Leaves   []catalog.CategoryLeaf
	Thread   string
	Question string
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
	type source struct {
		ID, Revision                    int64
		Name, Model, Description, Specs string
		DescriptionRich                 bool `db:"description_rich"`
	}
	rows, err := query.WhereGt("p.id", input.After).OrderBy("p.id").Limit(catalog.ProductBatchLimit+1).
		Select("p.id", "p.revision", "p.name", "p.model", "p.description_rich").
		SelectRaw("left(p.description,4096) AS description").
		SelectRaw(`coalesce((SELECT left(string_agg(a.name || ' ' || v.value,' ' ORDER BY a.id),2048)
 FROM catalog_product_attributes v JOIN catalog_attributes a ON a.id=v.attribute_id WHERE v.product_id=p.id),'') AS specs`).Get[source](r)
	if err != nil {
		return web.Fail(err)
	}
	var next int64
	if len(rows) > catalog.ProductBatchLimit {
		rows = rows[:catalog.ProductBatchLimit]
		next = rows[len(rows)-1].ID
	}
	batch := categoryBatch{Leaves: leaves, Thread: input.Thread, Question: input.Question}
	matcher := catalog.NewCategoryMatcher(leaves)
	review := make([]categoryReview, 0, len(rows))
	for _, row := range rows {
		description := row.Description
		if row.DescriptionRich {
			description = descriptionText(description)
		}
		ids, reason := matcher.Match(row.Name, description+" "+row.Specs)
		item := categoryProposal{ID: row.ID, Revision: row.Revision, Categories: ids}
		batch.Products = append(batch.Products, item)
		review = append(review, categoryReview{item, row.Name, row.Model, reason})
	}
	token := ""
	if len(rows) > 0 && len(leaves) > 0 {
		token = rand.Text()
		if err := cache.Put(r, reviewKey(r, token, false), batch, reviewLifetime); err != nil {
			return web.Fail(err)
		}
	}
	return web.JSON(map[string]any{"token": token, "rows": review, "leaves": leaves, "next": next})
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
		_, err = db.Exec(ctx, "INSERT INTO admin_remo_messages(user_id,thread,question,answer,filters) VALUES(?,?,?,?,?)", models.CurrentUser(r).ID, reply.Thread, reply.Question, reply.Answer, reply.Filters)
		return err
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
	selected := make([]categoryProposal, 0, len(requested))
	for _, proposal := range b.Products {
		override, ok := choices[proposal.ID]
		if !ok {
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
	m.Filters = filters{Selection: strings.Join(ids, ",")}.link()
	return m
}
