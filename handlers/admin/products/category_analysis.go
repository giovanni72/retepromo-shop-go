package products

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/services"
	"app/support/catalog"
	"app/support/media"
)

// The node consumes this response before it reaches the browser. The browser
// supplies only the review token and an unresolved row, never a prompt or URL.
type CategoryAnalysis struct{}
type PrintAnalysis struct{}

func (CategoryAnalysis) Store(r *web.Request) *web.Response { return categoryMatch.analysis(r) }
func (PrintAnalysis) Store(r *web.Request) *web.Response    { return printMatch.analysis(r) }
func (kind matchKind) analysis(r *web.Request) *web.Response {
	settings, err := preferences(r)
	if err != nil {
		return web.Fail(err)
	}
	if !settings.Enabled {
		return web.Abort(403)
	}
	input, err := r.Bind[struct {
		Token   string `json:"token"`
		Product int64  `json:"product"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if len(input.Token) > 64 || input.Token == "" || input.Product < 1 {
		return web.Abort(422)
	}
	batch, found, err := cache.Get[matchBatch](r, kind.reviewKey(r, input.Token, false))
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(409)
	}
	revision, err := instructionRevision(r)
	if err != nil {
		return web.Fail(err)
	}
	if batch.Instructions != revision {
		return web.Abort(409)
	}
	index := slices.IndexFunc(batch.Products, func(p matchProposal) bool { return p.ID == input.Product })
	if index < 0 || batch.Products[index].Visual || batch.Products[index].Manual || batch.Products[index].Blocked || batch.Products[index].CodeID != 0 || len(batch.Products[index].Categories) > 0 {
		return web.Abort(422)
	}
	source, leaves, failure := kind.analysisSource(r, batch, batch.Products[index], false)
	if failure != nil {
		return failure
	}
	prompt := shopmodules.CategoryPrompt{Model: settings.Model, Input: shopmodules.CategoryInput{Name: source.Name, Description: source.Description, Attributes: source.Specs}}
	if kind == printMatch {
		prompt.Input.Printing = true
		prompt.Input.Categories = source.Categories
	}
	if err := categoryOptions(r, &prompt, leaves); err != nil {
		return web.Fail(err)
	}
	photos, err := categoryPhotos(r, input.Product)
	if err != nil {
		return web.Fail(err)
	}
	prompt.Input.Photos = photos
	if !prompt.Input.Valid() {
		return web.Abort(422)
	}
	return web.JSON(prompt)
}

// Keep all paths when possible. For very large trees rank by the product's
// words before taking a bounded shortlist and report the restriction.
func categoryOptions(ctx context.Context, p *shopmodules.CategoryPrompt, leaves []catalog.CategoryLeaf) error {
	total := 0
	for _, leaf := range leaves {
		total += len(leaf.Path)
	}
	if total > shopmodules.MaxCategoryText || len(leaves) > shopmodules.MaxCategoryOptions {
		p.Partial = true
		text := strings.ToLower(p.Input.Name + " " + p.Input.Description + " " + p.Input.Attributes + " " + p.Input.Categories)
		scores := map[int64]int{}
		for _, leaf := range leaves {
			for _, w := range strings.FieldsFunc(strings.ToLower(leaf.Path), func(r rune) bool { return !unicode.IsLetter(r) }) {
				if len(w) >= 4 && strings.Contains(text, strings.TrimSuffix(strings.TrimSuffix(w, "i"), "e")) {
					scores[leaf.ID]++
				}
			}
		}
		slices.SortStableFunc(leaves, func(a, b catalog.CategoryLeaf) int { return scores[b.ID] - scores[a.ID] })
	}
	remaining := shopmodules.MaxCategoryText
	for _, leaf := range leaves {
		if len(p.IDs) >= shopmodules.MaxCategoryOptions {
			break
		}
		if len(leaf.Path) > remaining {
			continue
		}
		remaining -= len(leaf.Path)
		p.IDs = append(p.IDs, leaf.ID)
		p.Input.Options = append(p.Input.Options, shopmodules.CategoryOption{Number: len(p.IDs), Path: leaf.Path})
	}
	if remaining < 8 || len(p.IDs) == 0 {
		return nil
	}
	type example struct {
		Category int64
		Name     string
	}
	statement := `SELECT c.id AS category, left(p.name,60) AS name FROM unnest(?::bigint[]) AS c(id)
 CROSS JOIN LATERAL (SELECT product_id FROM catalog_product_categories WHERE category_id=c.id ORDER BY product_id DESC LIMIT 2) ex
 JOIN catalog_products p ON p.id=ex.product_id
 WHERE NOT EXISTS (SELECT 1 FROM catalog_product_categories other WHERE other.product_id=p.id AND other.category_id<>c.id)`
	if p.Input.Printing {
		statement = `SELECT e.code_id AS category,left(p.name,60) AS name FROM (
 SELECT product_id,code_id,row_number() OVER (PARTITION BY code_id ORDER BY product_id DESC) AS n
 FROM product_print_codes WHERE code_id=ANY(?::bigint[])) e JOIN catalog_products p ON p.id=e.product_id WHERE e.n<=2
 AND NOT EXISTS (SELECT FROM product_print_exclusions x WHERE x.product_id=e.product_id) ORDER BY e.code_id,e.n`
	}
	examples, err := db.Select[example](ctx, statement, p.IDs)
	if err != nil {
		return err
	}
	perOption := remaining / len(p.IDs)
	for _, ex := range examples {
		i := slices.Index(p.IDs, ex.Category)
		if i < 0 {
			continue
		}
		opt := &p.Input.Options[i]
		if len(ex.Name)*(len(opt.Examples)+1) <= perOption && len(ex.Name) <= remaining {
			opt.Examples = append(opt.Examples, ex.Name)
			remaining -= len(ex.Name)
		}
	}
	return nil
}

func categoryPhotos(ctx context.Context, id int64) ([][]byte, error) {
	refs, err := db.Select[media.Reference](ctx, `SELECT media_id,image_key FROM (
 SELECT media_id,image_key,0 AS priority,0 AS position FROM catalog_products WHERE id=?
 UNION ALL SELECT media_id,image_key,1,position FROM catalog_product_images WHERE product_id=?
 UNION ALL SELECT media_id,image_key,2,id FROM catalog_variants WHERE product_id=? AND active
 ) photos WHERE media_id IS NOT NULL OR image_key IS NOT NULL ORDER BY priority,position,media_id,image_key LIMIT 8`, id, id, id)
	if err != nil {
		return nil, err
	}
	archive := services.From(ctx).SharedPhotos
	var photos [][]byte
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref.Value()] {
			continue
		}
		seen[ref.Value()] = true
		if data := media.AnalysisPhoto(ctx, ref, archive, id); len(data) > 0 {
			photos = append(photos, data)
			if len(photos) == 2 {
				break
			}
		}
	}
	return photos, nil
}

func (kind matchKind) analysisSource(r *web.Request, batch matchBatch, row matchProposal, simulation bool) (categorySource, []catalog.CategoryLeaf, *web.Response) {
	query := db.Table("catalog_products AS p").WhereEq("p.id", row.ID).WhereEq("p.revision", row.Revision)
	var leaves []catalog.CategoryLeaf
	var err error
	if kind == printMatch {
		codes, err := printCodes(r)
		if err != nil {
			return categorySource{}, nil, web.Fail(err)
		}
		if !services.From(r).ConfiguratorReady(r) || !simulation && (batch.Digest == "" || batch.Digest != r.Header.Get("X-Configurator-Version")) || !slices.Equal(codes, batch.Codes) {
			return categorySource{}, nil, web.Abort(409)
		}
		for _, code := range codes {
			leaves = append(leaves, catalog.CategoryLeaf{ID: code.ID, Path: code.Code + " · " + code.Name})
		}
		query = query.WhereRaw(printable).WhereNotIn("p.id", db.Table("product_print_codes").Select("product_id")).SelectRaw(productCategoryNames + " AS categories")
	} else {
		leaves, err = catalog.ActiveCategoryLeaves(r)
		if err != nil {
			return categorySource{}, nil, web.Fail(err)
		}
		if !slices.Equal(leaves, batch.Leaves) {
			return categorySource{}, nil, web.Abort(409)
		}
		query = query.WhereNotIn("p.id", catalog.ProductCategories.Select("product_id"))
	}
	rows, err := categorySources(r, query)
	if err != nil {
		return categorySource{}, nil, web.Fail(err)
	}
	if len(rows) != 1 {
		return categorySource{}, nil, web.Abort(409)
	}
	source := rows[0]
	if source.DescriptionRich {
		source.Description = descriptionText(source.Description)
		source.DescriptionRich = false
	}
	return source, leaves, nil
}
