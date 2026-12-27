package feature_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/media"
	"app/tests"
	"go.laravel.com/db"
	"go.laravel.com/factory"
)

func TestAdminRemoReadOnlyScopeAndPermissions(t *testing.T) {
	c := tests.NewAdmin(t)
	owner := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&owner)
	const messages = "/admin/remo/messages"
	const settings = "/admin/remo/settings"
	admin.Get(messages).AssertStatus(404)
	admin.Get("/admin/remo/overview").AssertStatus(404)
	services.From(admin.Context()).AISearch = true
	admin.NewBrowser().PostJSON(messages, map[string]any{}).AssertUnauthorized()
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore per Remo", "permissions": []string{"products.read"}}).AssertRedirect(roles)
	role := catalogID(t, admin, "admin_roles", "name", "Lettore per Remo")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) {
		u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &role
	}))
	other := admin.NewBrowser().ActingAs(&reader)
	other.Get("/admin/remo/orders").AssertForbidden()
	other.Get(notesPath).AssertForbidden()
	other.PutJSON(notesPath, map[string]any{}).AssertForbidden()
	admin.NewBrowser().GetJSON(notesPath).AssertUnauthorized()
	for _, path := range []string{"/interpret", "/check", "/simulation"} {
		other.PostJSON(notesPath+path, map[string]any{}).AssertForbidden()
		admin.NewBrowser().PostJSON(notesPath+path, map[string]any{}).AssertUnauthorized()
	}

	for _, path := range []string{"overview", "references", "count"} {
		admin.NewBrowser().GetJSON("/admin/remo/" + path).AssertUnauthorized()
	}
	other.GetJSON("/admin/remo/overview").AssertOK().AssertJSONPath("match_categories", false).AssertJSONPath("match_print", false).AssertJSONMissingPath("counts.unprinted")
	other.GetJSON("/admin/remo/references").AssertOK().AssertJSONMissingPath("printCodes").AssertJSONMissingPath("taxClasses")

	other.PostJSON("/admin/remo/category-analysis", map[string]any{}).AssertForbidden()
	other.PostJSON("/admin/remo/print-analysis", map[string]any{}).AssertForbidden()
	other.PostJSON("/admin/remo/category-vision", map[string]any{}).AssertForbidden()
	other.PostJSON("/admin/remo/print-vision", map[string]any{}).AssertForbidden()
	other.PostJSON(printEndpoint, map[string]any{}).AssertForbidden()
	other.PutJSON(printEndpoint, map[string]any{}).AssertForbidden()
	other.DeleteJSON(printEndpoint, map[string]any{}).AssertForbidden()
	other.PostJSON("/admin/remo/category-matches", map[string]any{"question": "Abbina categorie"}).AssertForbidden()
	other.PutJSON("/admin/remo/category-matches", map[string]any{}).AssertForbidden()
	other.DeleteJSON("/admin/remo/category-matches", map[string]any{}).AssertForbidden()
	for _, key := range []string{"penna", "penna-blu"} {
		item := catalogProductData(key, key)
		item["price"] = "1,20"
		item["stock"] = 500
		admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	}
	id := catalogID(t, admin, "catalog_products", "slug", "penna")
	input := map[string]any{"question": "Penne senza categoria con almeno 500 pezzi", "plan": map[string]any{"tool": "search_products", "missing_category": true, "q": "penn", "stock": "500", "stock_op": "gte", "price": "1.20", "price_op": "lte"}}
	answer := admin.PostJSON(fmt.Sprintf("%s?selection=%d", messages, id), input).AssertOK().JSON[map[string]string]()
	if !strings.Contains(answer["answer"], "· 1") || answer["thread"] == "" || !strings.Contains(answer["filters"], "missing_category=true") {
		t.Fatal(answer)
	}
	admin.Get(answer["filters"]).AssertProp("products.total", 1)
	admin.NewBrowser().ActingAs(&owner).Get(messages).AssertJSONPath("messages.0.thread", answer["thread"])
	input["thread"] = answer["thread"]
	other.PostJSON(messages, input).AssertStatus(404)
	admin.PostJSON(messages, input).AssertOK()
	other.PutJSON(settings, map[string]any{"enabled": false}).AssertForbidden()
	admin.PutJSON(settings, map[string]any{"model": "invalid"}).AssertUnprocessable()
	for _, plan := range []map[string]any{{"tool": "delete_products"}, {"tool": "search_products", "stock": "1", "stock_op": "invalid"}, {"tool": "search_products", "brand": "unknown"}} {
		input["plan"] = plan
		admin.PostJSON(messages, input).AssertUnprocessable()
	}
	admin.Get(productsPath + "?selection=abc").AssertStatus(400)
	admin.Get(productsPath).AssertProp("products.total", 2)
	admin.PutJSON(settings, map[string]any{"enabled": false}).AssertOK()
	admin.Get("/admin/remo/orders").AssertForbidden()
	for _, path := range []string{"overview", "references", "count"} {
		admin.GetJSON("/admin/remo/" + path).AssertForbidden()
	}
	other.Get(messages).AssertStatus(404)
	admin.PostJSON("/admin/remo/interpret", map[string]any{"question": "ciao"}).AssertForbidden()
	admin.PostJSON(messages, input).AssertForbidden()
}

func TestAdminRemoAnalysisRespectsSelectionAndOrderQueues(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	services.From(admin.Context()).AISearch = true
	const messages = "/admin/remo/messages"
	for _, name := range []string{"zaino", "borsa"} {
		item := catalogProductData(name, name)
		item["manage_stock"] = name == "borsa"
		admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	}
	id := catalogID(t, admin, "catalog_products", "slug", "zaino")
	input := map[string]any{"question": "Verifica selezione", "plan": map[string]any{"tool": "analyze_products"}}
	answer := admin.PostJSON(fmt.Sprintf("%s?selection=%d&status=draft", messages, id), input).AssertOK().JSON[map[string]string]()
	if !strings.HasPrefix(answer["answer"], "Schede verificate · 1\nSenza categoria · 1\nSenza immagine · 1\nEsauriti · 0") {
		t.Fatal(answer)
	}
	admin.Get(answer["filters"]).AssertProp("products.total", 1).AssertProp("products.data.0.id", id)
	answer = admin.PostJSON(messages, input).AssertOK().JSON[map[string]string]()
	if !strings.Contains(answer["answer"], "Esauriti · 1") {
		t.Fatal(answer)
	}
	admin.PostJSON(messages+"?selection=bad", input).AssertUnprocessable()
	for i, currency := range []string{"EUR", "USD"} {
		_, err := db.Table("shop_orders").InsertGetID(admin.Context(), db.Values{
			"created_at": time.Now(), "cart_id": i + 1, "cart_revision": 1, "gross_cents": 1200, "snapshot": db.NewJSON(map[string]string{"currency": currency}),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	admin.Get("/admin/remo/orders?work=shipment").AssertOK().AssertJSONPath("0.cents", "1200").AssertJSONPath("1.currency", "USD")
	admin.Get("/admin/remo/orders?work=unknown").AssertUnprocessable()
}

func TestAdminRemoCategoryReviewApprovalAndUndo(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	services.From(admin.Context()).AISearch = true
	const endpoint = "/admin/remo/category-matches"
	const refs = "/admin/catalog/references/categories"
	const links = "catalog_product_categories"
	admin.PostJSON(refs, map[string]any{"name": "Borracce"}).AssertRedirect("/admin/catalog/references")
	cat := catalogID(t, admin, "catalog_categories", "slug", "borracce")
	other := admin.NewBrowser().ActingAs(&owner)
	var ids []int64
	for _, slug := range []string{"borraccia", "altro", "esistente"} {
		item := catalogProductData(slug, slug)
		if slug == "esistente" {
			item["category_ids"] = []int64{cat}
		}
		admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
		ids = append(ids, catalogID(t, admin, "catalog_products", "slug", slug))
	}
	input := map[string]any{"question": "Abbina le categorie"}
	type result struct {
		Token string `json:"token"`
		Undo  string `json:"undo"`
	}
	preview := admin.PostJSON(endpoint, input).AssertOK().AssertJSONCount("rows", 2).AssertJSONPath("rows.0.id", ids[0]).AssertJSONPath("rows.0.categories.0", cat).JSON[result]()
	if preview.Token == "" {
		t.Fatal("missing review token")
	}
	admin.AssertDatabaseMissing(links, db.Values{"product_id": ids[0]})
	admin.PostJSON(fmt.Sprintf("%s?selection=%d", endpoint, ids[2]), input).AssertOK().AssertJSONCount("rows", 0)
	selected := []map[string]any{{"product": ids[0]}, {"product": ids[1], "override": cat}}
	approval := map[string]any{"token": preview.Token, "selected": selected}
	admin.PutJSON(endpoint, approval).AssertUnprocessable()
	approval["confirm"] = true
	other.PutJSON(endpoint, approval).AssertStatus(409)
	done := admin.PutJSON(endpoint, approval).AssertOK().AssertJSONPath("count", 2).JSON[result]()
	if done.Undo == "" {
		t.Fatal("missing undo receipt")
	}
	for _, id := range ids[:2] {
		admin.AssertDatabaseHas(links, db.Values{"product_id": id, "category_id": cat})
		admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "revision": 1})
	}
	admin.PutJSON(endpoint, approval).AssertStatus(409)
	revert := map[string]any{"token": done.Undo, "confirm": true}
	admin.DeleteJSON(endpoint, revert).AssertOK().AssertJSONPath("count", 2)
	admin.DeleteJSON(endpoint, revert).AssertStatus(409)
	for _, id := range ids[:2] {
		admin.AssertDatabaseMissing(links, db.Values{"product_id": id})
		admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "revision": 2})
	}
	admin.AssertDatabaseHas(links, db.Values{"product_id": ids[2], "category_id": cat})
	admin.Get("/admin/remo/messages").AssertJSONCount("messages", 2)
	approval["token"] = admin.PostJSON(endpoint, input).AssertOK().JSON[result]().Token
	admin.From(productsPath).PutJSON(productsPath+"/bulk", map[string]any{"products": []map[string]any{{"id": ids[1], "revision": 2}}, "category_ids": []int64{cat}, "confirm": true}).AssertRedirect(productsPath)
	admin.PutJSON(endpoint, approval).AssertStatus(409)
	admin.AssertDatabaseMissing(links, db.Values{"product_id": ids[0]})
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": ids[0], "revision": 2})
	approval["token"] = admin.PostJSON(endpoint, input).AssertOK().JSON[result]().Token
	approval["selected"] = selected[:1]
	admin.PutJSON(fmt.Sprintf("%s/%d", refs, cat), map[string]any{"name": "Accessori", "active": true}).AssertRedirect("/admin/catalog/references")
	admin.PutJSON(endpoint, approval).AssertStatus(409)
	admin.AssertDatabaseMissing(links, db.Values{"product_id": ids[0]})
	approval["token"] = admin.PostJSON(endpoint, input).AssertOK().JSON[result]().Token
	admin.PutJSON(endpoint, approval).AssertUnprocessable()
	admin.PutJSON("/admin/remo/settings", map[string]any{"enabled": false}).AssertOK()
	admin.PostJSON(endpoint, input).AssertForbidden()
}

func TestAdminRemoCategoryBatchesRespectTreeAndConcurrentChanges(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	const endpoint = "/admin/remo/category-matches"
	const refs = "/admin/catalog/references/categories"
	admin.PostJSON(refs, map[string]any{"name": "Scrittura"}).AssertRedirect("/admin/catalog/references")
	root := catalogID(t, admin, "catalog_categories", "slug", "scrittura")
	admin.PostJSON(refs, map[string]any{"name": "Penne", "parent_id": root}).AssertRedirect("/admin/catalog/references")
	leaf := catalogID(t, admin, "catalog_categories", "slug", "penne")
	tax := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products(name,model,slug,tax_class_id,price_cents,stock,status,created_at,updated_at)
 SELECT 'Penna blu','TEST-'||n,'prova-'||n,?,100,1,'published',now(),now() FROM generate_series(1,501) n`, tax); err != nil {
		t.Fatal(err)
	}
	type preview struct {
		Token string `json:"token"`
		Next  int64  `json:"next"`
		Rows  []struct {
			ID int64 `json:"id"`
		} `json:"rows"`
	}
	input := map[string]any{"question": "Abbina categorie"}
	first := admin.PostJSON(endpoint, input).AssertOK().AssertJSONCount("rows", 500).AssertJSONCount("leaves", 1).AssertJSONPath("leaves.0.id", leaf).JSON[preview]()
	if len(first.Rows) != 500 || first.Next != first.Rows[499].ID {
		t.Fatal("wrong cursor")
	}
	last := admin.PostJSON(endpoint, map[string]any{"question": "Abbina categorie", "after": first.Next}).AssertOK().AssertJSONCount("rows", 1).JSON[preview]()
	if len(last.Rows) != 1 || last.Next != 0 || last.Rows[0].ID <= first.Next {
		t.Fatal("overlapping batches")
	}
	admin.PutJSON(endpoint, map[string]any{"token": last.Token, "confirm": true, "selected": []map[string]any{{"product": last.Rows[0].ID, "override": root}}}).AssertUnprocessable()
	var selected []map[string]any
	for _, row := range first.Rows {
		selected = append(selected, map[string]any{"product": row.ID, "override": 0})
	}
	receipt := admin.PutJSON(endpoint, map[string]any{"token": first.Token, "confirm": true, "selected": selected}).AssertOK().AssertJSONPath("count", 500).JSON[struct {
		Undo string `json:"undo"`
	}]()
	admin.AssertDatabaseMissing("catalog_product_categories", db.Values{"product_id": last.Rows[0].ID})
	if _, err := db.Table("catalog_products").WhereEq("id", first.Next).Update(ctx, db.Values{"revision": 2}); err != nil {
		t.Fatal(err)
	}
	admin.DeleteJSON(endpoint, map[string]any{"token": receipt.Undo, "confirm": true}).AssertStatus(409)
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": first.Rows[0].ID, "category_id": leaf})
	admin.PutJSON(fmt.Sprintf("%s/%d", refs, root), map[string]any{"name": "Scrittura", "active": false}).AssertRedirect("/admin/catalog/references")
	admin.PostJSON(endpoint, input).AssertOK().AssertJSONCount("rows", 1).AssertJSONPath("token", "")
}

func TestAdminRemoCategoryReorderingAndMoves(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	services.From(admin.Context()).AISearch = true
	const endpoint = "/admin/remo/category-matches"
	const refs = "/admin/catalog/references/categories"
	create := func(name string, parent *int64) int64 {
		t.Helper()
		admin.PostJSON(refs, map[string]any{"name": name, "parent_id": parent}).AssertRedirect("/admin/catalog/references")
		return catalogID(t, admin, "catalog_categories", "name", name)
	}
	oldParent, newParent := create("Sport", nil), create("Viaggi", nil)
	bottles := create("Borracce", &oldParent)
	create("Zaini", &oldParent)
	update := func(parent int64) {
		t.Helper()
		admin.PutJSON(fmt.Sprintf("%s/%d", refs, bottles), map[string]any{
			"name": "Borracce", "parent_id": parent, "sort_order": 20, "active": true,
		}).AssertRedirect("/admin/catalog/references")
		admin.AssertDatabaseHas("catalog_categories", db.Values{"id": bottles, "parent_id": parent, "sort_order": 20})
	}
	var ids []int64
	for _, slug := range []string{"borraccia-rossa", "borraccia-blu"} {
		admin.WithoutRedirects().PostJSON(productsPath, catalogProductData(slug, slug)).AssertStatus(302)
		ids = append(ids, catalogID(t, admin, "catalog_products", "slug", slug))
	}
	review := func(id int64) map[string]any {
		t.Helper()
		r := admin.PostJSON(fmt.Sprintf("%s?selection=%d", endpoint, id), map[string]any{"question": "Abbina categorie"}).
			AssertOK().AssertJSONCount("rows", 1).AssertJSONPath("rows.0.categories.0", bottles).JSON[struct {
			Token string `json:"token"`
		}]()
		return map[string]any{"token": r.Token, "confirm": true, "selected": []map[string]any{{"product": id}}}
	}
	first, second := review(ids[0]), review(ids[1])
	update(oldParent)
	admin.PutJSON(endpoint, first).AssertOK()
	update(newParent)
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": ids[0], "category_id": bottles})
	admin.PutJSON(endpoint, second).AssertStatus(409)
	admin.AssertDatabaseMissing("catalog_product_categories", db.Values{"product_id": ids[1]})
	refreshed := review(ids[1])
	admin.PutJSON(fmt.Sprintf("%s/%d", refs, bottles), map[string]any{
		"name": "Linea Aurora", "parent_id": newParent, "active": true,
	}).AssertRedirect("/admin/catalog/references")
	admin.PutJSON(endpoint, refreshed).AssertStatus(409)
	admin.PostJSON(endpoint, map[string]any{"question": "Abbina categorie"}).AssertOK().
		AssertJSONPath("rows.0.reason", "Articolo simile già abbinato in questo catalogo")
	admin.PutJSON(endpoint, review(ids[1])).AssertOK()
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": ids[1], "category_id": bottles})
}

func TestAdminRemoCategoryAnalysisOnlyUsesAuthorizedProductPhotos(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	svc := services.From(ctx)
	svc.AISearch = true
	svc.SharedPhotos = media.SharedArchive{Root: t.TempDir()}
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 800, 400))); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(img.Bytes()))
	if err := svc.SharedPhotos.Receive(ctx, digest, img.Bytes()); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON("/admin/catalog/references/categories", map[string]any{"name": "Linea Orione"}).AssertRedirect("/admin/catalog/references")
	for _, name := range []string{"prova", "secondo"} {
		admin.WithoutRedirects().PostJSON(productsPath, catalogProductData(name, name)).AssertStatus(302)
	}
	id := catalogID(t, admin, "catalog_products", "slug", "prova")
	otherID := catalogID(t, admin, "catalog_products", "slug", "secondo")
	url := media.SharedPrefix + digest + "/original"
	if _, err := db.Exec(ctx, "UPDATE catalog_products SET image_key=?, description='Tessuto',description_rich=false", url); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO catalog_central_links(central_id,product_id,baseline) VALUES (10,?,'{}')", id); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("catalog_image_grants").Insert(ctx, db.Values{"product_id": id, "digest": digest}); err != nil {
		t.Fatal(err)
	}
	const path = "/admin/remo/category-analysis"
	preview := admin.PostJSON("/admin/remo/category-matches", map[string]any{"question": "Abbina categorie"}).AssertOK().JSON[struct {
		Token string `json:"token"`
	}]()
	ask := map[string]any{"token": preview.Token, "product": id}
	admin.NewBrowser().ActingAs(&owner).PostJSON(path, ask).AssertStatus(409)
	prompt := admin.PostJSON(path, ask).AssertOK().JSON[shopmodules.CategoryPrompt]()
	if !prompt.Input.Valid() || len(prompt.Input.Photos) != 1 || prompt.Input.Description != "Tessuto" || len(prompt.Input.Options) != 1 {
		t.Fatal("missing local data")
	}
	ask["product"] = otherID
	other := admin.PostJSON(path, ask).AssertOK().JSON[shopmodules.CategoryPrompt]()
	if len(other.Input.Photos) != 0 {
		t.Fatal("shared image grant crossed products")
	}
	ask["product"] = int64(987654321)
	admin.PostJSON(path, ask).AssertUnprocessable()
	ask["product"] = id
	if _, err := db.Exec(ctx, "UPDATE catalog_products SET revision=revision+1 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(path, ask).AssertStatus(409)
	admin.PutJSON("/admin/remo/settings", map[string]any{"enabled": false}).AssertOK()
	admin.PostJSON(path, ask).AssertForbidden()
}

func TestAdminRemoExplainsLocalCategoryDecisionsAndHistory(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	const messages = "/admin/remo/messages"
	const matches = "/admin/remo/category-matches"
	const cats = "/admin/catalog/references/categories"
	admin.PostJSON(cats, map[string]any{"name": "T-shirt uomo manica corta"}).AssertRedirectContains("/admin/catalog/references")
	cat := catalogID(t, admin, "catalog_categories", "slug", "t-shirt-uomo-manica-corta")
	brand, err := db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": "Russell", "slug": "russell"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for i, name := range []string{"Adults' classic tee manica corta", "T-shirt uomo", "T-shirt adulto", "T-shirt uomo fuori marca"} {
		slug := fmt.Sprintf("test-remo-%d", i)
		data := catalogProductData(slug, slug)
		data["name"] = name
		if i != 3 {
			data["brand_id"] = brand
		}
		if i == 2 {
			data["category_ids"] = []int64{cat}
		}
		admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
		ids = append(ids, catalogID(t, admin, "catalog_products", "slug", slug))
	}
	type answer struct {
		Thread     string `json:"thread"`
		Filters    string `json:"filters"`
		Answer     string `json:"answer"`
		Remaining  string `json:"remaining"`
		AIProducts string `json:"ai_products"`
	}
	ask := map[string]any{"question": "come mai alcuni prodotti russel sono rimasti senza categoria?", "plan": map[string]any{"tool": "search_products", "brand": "russel", "missing_category": true}}
	m := admin.PostJSON(messages, ask).AssertOK().JSON[answer]()
	if !strings.Contains(m.Answer, "«Russell»") || !strings.Contains(m.Answer, "2 su 3") || !strings.Contains(m.Answer, "lunghezza della manica · 1") || m.AIProducts != fmt.Sprint(ids[1]) {
		t.Fatal(m)
	}
	admin.Get(m.Filters).AssertProp("products.total", 2)
	admin.Get(messages).AssertJSONPath("messages.0.ai_products", m.AIProducts)
	admin.AssertDatabaseMissing("catalog_product_categories", db.Values{"product_id": ids[0]})
	preview := admin.PostJSON(fmt.Sprintf("%s?brand_id=%d", matches, brand), map[string]any{"thread": m.Thread, "question": "Abbina categorie"}).AssertOK().AssertJSONCount("rows", 2).JSON[struct {
		Token string `json:"token"`
	}]()
	receipt := admin.PutJSON(matches, map[string]any{"token": preview.Token, "confirm": true, "selected": []map[string]any{{"product": ids[0]}}}).AssertOK().JSON[struct {
		Message answer `json:"message"`
	}]()
	if receipt.Message.Remaining != fmt.Sprint(ids[1]) || receipt.Message.Thread != m.Thread {
		t.Fatal(receipt)
	}
	admin.NewBrowser().ActingAs(&owner).Get(messages).AssertJSONPath("messages.0.remaining", m.AIProducts)
	next := map[string]any{"thread": m.Thread, "question": "Perché questi non li hai abbinati?", "plan": map[string]any{"tool": "help"}}
	followup := admin.PostJSON(messages+"?selection="+receipt.Message.Remaining+"&missing_category=true", next).AssertOK().JSON[answer]()
	if followup.AIProducts != m.AIProducts || !strings.Contains(followup.Answer, "1 su 1") {
		t.Fatal(followup)
	}
	admin.Get(followup.Filters).AssertProp("products.total", 1).AssertProp("products.data.0.id", ids[1])
	delete(next, "thread")
	empty := admin.PostJSON(messages, next).AssertOK().JSON[answer]()
	if empty.Filters != "" || empty.AIProducts != "" || !strings.Contains(empty.Answer, "A quali prodotti") {
		t.Fatal(empty)
	}
	if err := db.Table("catalog_brands").Insert(ctx, db.Values{"name": "Russen", "slug": "russen"}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(messages, ask).AssertUnprocessable().AssertJSONPath("code", "brand_not_unique")
	ask["question"] = "come mai alcuni prodotti Russell sono rimasti senza categoria?"
	ask["plan"] = map[string]any{"tool": "explain_categories", "brand": "Russell"}
	admin.PostJSON(messages, ask).AssertOK().AssertJSONPath("ai_products", m.AIProducts)
}

func TestRemoGuidedCountersAndSearchKeepTheSameScope(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	services.From(admin.Context()).AISearch = true
	const overview = "/admin/remo/overview"
	for _, name := range []string{"uno", "due", "tre"} {
		item := catalogProductData(name, name)
		item["manage_stock"] = name != "due"
		item["description"] = "Felpa sportiva"
		if name == "tre" {
			item["stock"] = 12
		}
		admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	}
	one := catalogID(t, admin, "catalog_products", "slug", "uno")
	admin.GetJSON(overview).AssertOK().AssertJSONPath("counts.total", 3).AssertJSONPath("counts.depleted", 1).AssertJSONPath("counts.drafts", 3).AssertJSONPath("counts.unpictured", 3).AssertJSONPath("counts.uncategorized", 3)
	admin.GetJSON(overview + "?selection=bad").AssertUnprocessable()
	admin.GetJSON(overview + "?category_id=1&missing_category=true").AssertUnprocessable()
	admin.GetJSON(overview + "?print_code_id=-1").AssertUnprocessable()
	admin.GetJSON("/admin/remo/count?stock=-3").AssertUnprocessable()
	admin.GetJSON("/admin/remo/count?q=felpa").AssertOK().AssertJSONPath("total", 0)
	query := fmt.Sprintf("?selection=%d&status=draft&depleted=true&q=FELPA&include_description=true", one)
	admin.GetJSON("/admin/remo/count"+query).AssertOK().AssertJSONPath("total", 1)
	admin.GetJSON(overview+query).AssertOK().AssertJSONPath("counts.total", 1)
	admin.GetJSON(overview+query+"&model=due").AssertOK().AssertJSONPath("counts.total", 0)
	admin.AssertDatabaseCount("admin_remo_messages", 0)
	m := admin.PostJSON("/admin/remo/messages"+query, map[string]any{"question": "Cerca prodotti · Perché senza categoria?", "plan": map[string]string{"tool": "guided_search"}}).AssertOK().JSON[map[string]string]()
	if !strings.HasPrefix(m["answer"], "Prodotti trovati · 1") || !strings.Contains(m["filters"], "depleted=true") || !strings.Contains(m["filters"], "include_description=true") {
		t.Fatal(m)
	}
	admin.Get(m["filters"]).AssertProp("products.total", 1).AssertProp("products.data.0.id", one)
	admin.PostJSON("/admin/remo/category-matches"+query, map[string]string{"question": "Abbina categorie"}).AssertOK().AssertJSONCount("rows", 1).AssertJSONPath("rows.0.id", one)
	admin.AssertDatabaseCount("catalog_product_categories", 0)
}

func TestRemoProgressiveExamplesStayInConfirmedBatch(t *testing.T) {
	c := tests.NewAdmin(t)
	admin := c.ActingAs(new(c.Create(factories.User.State(factories.Admin))))
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	admin.PostJSON("/admin/catalog/references/categories", map[string]any{"name": "Serie speciale"}).AssertRedirectContains("/admin/catalog/references")
	cat := catalogID(t, admin, "catalog_categories", "slug", "serie-speciale")
	var ids []int64
	for i, name := range []string{"Aurora blu", "Aurora rosso", "Cosmo", "Escluso"} {
		slug := fmt.Sprintf("serie-%d", i)
		data := catalogProductData(slug, slug)
		data["name"] = name
		admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
		ids = append(ids, catalogID(t, admin, "catalog_products", "slug", slug))
	}
	if _, err := db.Exec(ctx, `WITH added AS (INSERT INTO catalog_products(name,model,slug)
 SELECT 'Altro '||n,'m'||n,'altro-'||n FROM generate_series(1,65) n RETURNING id)
 INSERT INTO catalog_product_categories(product_id,category_id) SELECT id,? FROM added`, cat); err != nil {
		t.Fatal(err)
	}
	const endpoint = "/admin/remo/category-matches?selection="
	req := map[string]any{"question": "Abbina categorie"}
	first := admin.PostJSON(fmt.Sprintf("%s%d,%d,%d", endpoint, ids[0], ids[1], ids[2]), req).AssertOK().JSON[printPreview]()
	receipt := admin.PutJSON("/admin/remo/category-matches", map[string]any{"token": first.Token, "confirm": true, "selected": []map[string]any{{"product": ids[0], "override": cat}}}).AssertOK().JSON[printPreview]()
	url := fmt.Sprintf("%s%d,%d", endpoint, ids[1], ids[2])
	admin.PostJSON(url, req).AssertOK().AssertJSONPath("rows.0.example", false)
	req["thread"] = receipt.Message.Thread
	req["previous"] = receipt.Undo
	admin.PostJSON(endpoint+fmt.Sprint(ids[3]), req).AssertStatus(422)
	req["standard_examples"] = true
	admin.PostJSON(url, req).AssertOK().AssertJSONPath("rows.0.example", false)
	delete(req, "standard_examples")
	second := admin.PostJSON(url, req).AssertOK().AssertJSONCount("rows", 2).AssertJSONPath("rows.0.example", true).AssertJSONPath("rows.0.categories.0", cat).JSON[printPreview]()
	admin.PostJSON("/admin/remo/category-analysis", map[string]any{"token": second.Token, "product": ids[2]}).AssertOK().AssertJSONPath("input.options.0.examples.0", "Aurora blu")
	admin.AssertDatabaseMissing("catalog_product_categories", db.Values{"product_id": ids[1]})
	admin.DeleteJSON("/admin/remo/category-matches", map[string]any{"token": receipt.Undo, "confirm": true}).AssertOK()
	admin.PostJSON(url, req).AssertStatus(409)
}
