package feature_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/catalog"
	"app/support/media"
	"app/tests"
)

const colorMatches = "/admin/remo/color-matches"

type colorReview struct {
	Token string `json:"token"`
	Next  int64  `json:"next"`
	Rows  []struct {
		ID       int64    `json:"id"`
		HexCodes []string `json:"hex_codes"`
		PhotoID  int64    `json:"photo_id"`
		Source   string   `json:"source"`
	} `json:"rows"`
}

func colorVariants(t *testing.T, admin *laraveltest.Client, names ...string) (int64, int64, map[string]int64) {
	t.Helper()
	ctx := admin.Context()
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Colore", "sort_order": 1, "values": names}).AssertRedirect("/admin/catalog/options")
	option := catalogID(t, admin, "catalog_options", "name", "Colore")
	brand, err := db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": "Example", "slug": "example"})
	if err != nil {
		t.Fatal(err)
	}
	now := date.Now(ctx)
	product, err := db.Table("catalog_products").InsertGetID(ctx, db.Values{"name": "Polo", "model": "PL", "slug": "polo", "brand_id": brand,
		"tax_class_id": catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT"), "created_at": now, "updated_at": now})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Table("catalog_product_options").Insert(ctx, db.Values{"product_id": product, "option_id": option, "position": 1}); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	variants := []db.Values{}
	for _, name := range names {
		id := catalogID(t, admin, "catalog_option_values", "name", name)
		ids[name] = id
		variants = append(variants, db.Values{"product_id": product, "sku": fmt.Sprintf("PL-%d", id), "price_cents": 500,
			"value_ids": db.NewJSON([]int64{id}), "created_at": now, "updated_at": now})
	}
	if err = db.Table("catalog_variants").Insert(ctx, variants...); err != nil {
		t.Fatal(err)
	}
	return brand, product, ids
}

func TestAdminRemoColorsUsesActualMissingSwatchesAndRespectsBrand(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	brand, product, ids := colorVariants(t, admin, "FU (fucsia)", "blu rosso", "Verde", "Nero", "NavY", "X99")
	if _, err := catalog.SaveBrandColors(ctx, nil, []catalog.BrandColor{
		{Name: "Fucsia", HexCodes: []string{"#ab3974"}}, {Name: "Blu/Rosso", HexCodes: []string{"#1111ac", "#fa0000"}},
		{Name: "Verde", HexCodes: []string{"#88bb11"}}, {Name: "Nero", HexCodes: []string{"#000000"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.SaveBrandColors(ctx, &brand, []catalog.BrandColor{
		{Name: "Fucsia", HexCodes: []string{"#dd1188"}}, {Name: "Navy", HexCodes: []string{"#000018"}},
	}); err != nil {
		t.Fatal(err)
	}
	admin.DeleteJSON(fmt.Sprintf("/admin/catalog/colors/%d", ids["Nero"]), nil).AssertRedirect("/admin/catalog/colors")
	admin.PostJSON(colorMatches, nil).AssertOK().AssertJSONCount("rows", 3).
		AssertJSONPath("rows.0.hex_codes.0", "#ab3974").AssertJSONPath("rows.1.hex_codes.1", "#fa0000").
		AssertJSONCount("rows.2.hex_codes", 0)
	admin.PostJSON(colorMatches+"?q=blu", nil).AssertOK().AssertJSONCount("rows", 1).AssertJSONPath("rows.0.id", ids["blu rosso"])
	admin.PostJSON(colorMatches+"?brand=999999", nil).AssertOK().AssertJSONCount("rows", 0)
	path := fmt.Sprintf("%s?brand=%d&q=fucsia", colorMatches, brand)
	batch := admin.PostJSON(path, nil).AssertOK().AssertJSONCount("rows", 1).AssertJSONPath("rows.0.hex_codes.0", "#dd1188").JSON[colorReview]()
	admin.AssertDatabaseMissing("catalog_brand_colors", db.Values{"value_id": ids["FU (fucsia)"]})
	approval := map[string]any{"token": batch.Token, "confirm": true, "selected": []db.Values{{"id": ids["FU (fucsia)"], "hex_codes": []string{"#DD1188"}}}}
	admin.NewBrowser().ActingAs(&owner).PutJSON(colorMatches, approval).AssertStatus(409)
	admin.PutJSON(colorMatches, approval).AssertOK().AssertJSONPath("count", 1)
	admin.PutJSON(colorMatches, approval).AssertStatus(409)
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": ids["FU (fucsia)"], "brand_id": brand, "active": true, "imported": false}).
		AssertDatabaseMissing("catalog_brand_colors", db.Values{"value_id": ids["FU (fucsia)"], "brand_id": nil}).
		AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": ids["Nero"], "active": false})
	if _, err := catalog.SaveBrandColors(ctx, &brand, []catalog.BrandColor{{Name: "FU (fucsia)", HexCodes: []string{"#ffffff"}}}); err != nil {
		t.Fatal(err)
	}
	swatches, err := catalog.ProductSwatches(ctx, product)
	if err != nil || swatches[ids["FU (fucsia)"]] == nil || swatches[ids["FU (fucsia)"]].HexCodes[0] != "#dd1188" {
		t.Fatalf("swatches %v, %v", swatches, err)
	}
	admin.PostJSON(path, nil).AssertOK().AssertJSONCount("rows", 0)
}

func TestAdminRemoColorsPhotoSuggestionAndOptionalImage(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": t.TempDir()}))
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	_, product, ids := colorVariants(t, admin, "LM+", "Verde Bianco Rosso", "Texture", "Blu rosso", "Blu/Rosso")
	img := image.NewRGBA(image.Rect(0, 0, 90, 90))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(20, 20, 70, 70), image.NewUniform(color.RGBA{31, 99, 150, 255}), image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	file := admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil, webtest.File{Field: "image", Name: "variante.png", Content: data.Bytes()}).AssertStatus(201).JSON[media.File]()
	if _, err := db.Table("catalog_variants").WhereIn("sku", []string{fmt.Sprintf("PL-%d", ids["LM+"]), fmt.Sprintf("PL-%d", ids["Texture"])}).Update(ctx, db.Values{"media_id": file.ID}); err != nil {
		t.Fatal(err)
	}
	admin.PutJSON(fmt.Sprintf("/admin/catalog/colors/%d", ids["Blu/Rosso"]), db.Values{
		"hex_codes": []string{"#1111ac", "#fa0000"}, "image": fmt.Sprintf("media:%d", file.ID), "active": true,
	}).AssertRedirect("/admin/catalog/colors")
	batch := admin.PostJSON(colorMatches, nil).AssertOK().AssertJSONPath("rows.0.source", "photo").AssertJSONPath("rows.0.review_only", true).AssertJSONPath("rows.0.photo_id", file.ID).
		AssertJSONPath("rows.0.hex_codes.0", "#1f6396").AssertJSONMissingPath("rows.0.media_id").
		AssertJSONCount("rows.1.hex_codes", 3).
		AssertJSONPath("rows.2.source", "pattern").AssertJSONCount("rows.2.hex_codes", 0).
		AssertJSONPath("rows.3.source", "palette").AssertJSONMissingPath("rows.3.media_id").JSON[colorReview]()
	admin.PostJSON(colorAnalysis, db.Values{"token": batch.Token}).AssertOK().
		AssertJSONPath("input.rows.0.photo_hex", "#1f6396").AssertJSONMissingPath("input.rows.0.photo_id").
		AssertJSONCount("input.rows", 2)
	admin.PutJSON(colorMatches, map[string]any{"token": batch.Token, "confirm": true, "selected": []db.Values{
		{"id": ids["LM+"], "hex_codes": []string{"#1f6396"}, "media_id": file.ID},
	}}).AssertUnprocessable()
	admin.PutJSON(colorMatches, map[string]any{"token": batch.Token, "confirm": true, "selected": []db.Values{
		{"id": ids["LM+"], "hex_codes": []string{"#1f6396"}},
		{"id": ids["Texture"], "use_image": true, "media_id": file.ID},
		{"id": ids["Blu rosso"], "hex_codes": batch.Rows[3].HexCodes},
	}}).AssertOK().AssertJSONPath("count", 3)
	swatches, err := catalog.ProductSwatches(ctx, product)
	if err != nil || len(swatches) != 4 || swatches[ids["LM+"]].Image != "" || swatches[ids["Blu rosso"]].Image != "" ||
		swatches[ids["Texture"]].Image != fmt.Sprintf("/catalog-media/%d/thumbnail", file.ID) || len(swatches[ids["Texture"]].HexCodes) != 0 {
		t.Fatalf("swatches %v, %v", swatches, err)
	}
	admin.AssertDatabaseHas("operation_events", db.Values{"resource": "catalog_brand_colors", "action": "INSERT"})
}

func TestAdminRemoColorsPaginatesMissingValues(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	services.From(admin.Context()).AISearch = true
	names := make([]string, 51)
	for i := range names {
		names[i] = fmt.Sprintf("Tinta %02d", i)
	}
	_, _, ids := colorVariants(t, admin, names...)
	first := admin.PostJSON(colorMatches, nil).AssertOK().AssertJSONCount("rows", 50).JSON[colorReview]()
	if first.Next != first.Rows[49].ID {
		t.Fatal("wrong cursor")
	}
	admin.PostJSON(colorMatches, db.Values{"after": first.Next}).AssertOK().AssertJSONCount("rows", 1).
		AssertJSONPath("rows.0.id", ids[names[50]]).AssertJSONPath("next", 0)
	items := make([]db.Values, len(first.Rows))
	for i, row := range first.Rows {
		items[i] = db.Values{"id": row.ID, "hex_codes": []string{"#112233", "#445566", "#778899"}}
	}
	admin.PutJSON(colorMatches, db.Values{"token": first.Token, "confirm": true, "selected": items}).AssertOK().AssertJSONPath("count", 50)
	admin.PostJSON(colorMatches, nil).AssertOK().AssertJSONCount("rows", 1).AssertJSONPath("rows.0.id", ids[names[50]])
}

func TestAdminRemoColorsRejectsInvalidOrStaleApprovalAtomically(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	services.From(admin.Context()).AISearch = true
	_, _, ids := colorVariants(t, admin, "Rosso", "Blu")
	red, blue := ids["Rosso"], ids["Blu"]
	admin.PostJSON(colorMatches+"?brand=-1", nil).AssertUnprocessable()
	admin.PostJSON(colorMatches, map[string]any{"after": -1}).AssertUnprocessable()
	batch := admin.PostJSON(colorMatches, nil).AssertOK().JSON[colorReview]()
	item := db.Values{"id": red, "hex_codes": []string{"#ff0000"}}
	admin.PutJSON(colorMatches, map[string]any{"token": batch.Token, "selected": []db.Values{item}}).AssertUnprocessable()
	for _, rows := range [][]db.Values{nil, {item, item}, {{"id": red}}, {{"id": red, "hex_codes": []string{"#fff"}}}, {{"id": red, "hex_codes": []string{"#111111", "#222222", "#333333", "#444444"}}}} {
		admin.PutJSON(colorMatches, map[string]any{"token": batch.Token, "confirm": true, "selected": rows}).AssertUnprocessable()
	}
	admin.PutJSON(colorMatches, map[string]any{"token": batch.Token, "confirm": true, "selected": []db.Values{{"id": red, "use_image": true, "media_id": 999999}}}).AssertStatus(409)
	restricted := admin.PostJSON(colorMatches+"?q=Blu", nil).AssertOK().JSON[colorReview]()
	admin.PutJSON(colorMatches, map[string]any{"token": restricted.Token, "confirm": true, "selected": []db.Values{item}}).AssertStatus(409)
	batch = admin.PostJSON(colorMatches, nil).AssertOK().JSON[colorReview]()
	admin.PutJSON(fmt.Sprintf("/admin/catalog/colors/%d", blue), db.Values{"hex_codes": []string{"#000001"}, "active": true}).AssertRedirect("/admin/catalog/colors")
	admin.PutJSON(colorMatches, map[string]any{"token": batch.Token, "confirm": true, "selected": []db.Values{item, {"id": blue, "hex_codes": []string{"#0000ff"}}}}).AssertStatus(409)
	admin.AssertDatabaseMissing("catalog_brand_colors", db.Values{"value_id": red}).
		AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": blue, "hex_codes": db.NewJSON([]string{"#000001"})})
}

func TestAdminRemoColorsPermissions(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	admin.PostJSON(colorMatches, nil).AssertNotFound()
	services.From(admin.Context()).AISearch = true
	admin.NewBrowser().PostJSON(colorMatches, nil).AssertUnauthorized()
	admin.NewBrowser().PutJSON(colorMatches, nil).AssertUnauthorized()
	_, _, ids := colorVariants(t, admin, "Verde")
	for _, permissions := range [][]string{{"products.read", "products.write"}, {"products.read", "products.bulk"}, {"products.read", "products.bulk", "products.write"}} {
		name := "Operatore " + permissions[1] + fmt.Sprint(len(permissions))
		const roles = "/admin/settings/roles"
		admin.PostJSON(roles, db.Values{"name": name, "permissions": permissions}).AssertRedirect(roles)
		role := catalogID(t, admin, "admin_roles", "name", name)
		user := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &role }))
		operator := admin.NewBrowser().ActingAs(&user)
		if len(permissions) == 2 {
			operator.PostJSON(colorMatches, nil).AssertForbidden()
			operator.PostJSON(colorAnalysis, nil).AssertForbidden()
			operator.PutJSON(colorMatches, nil).AssertForbidden()
			continue
		}
		batch := operator.PostJSON(colorMatches, nil).AssertOK().JSON[colorReview]()
		operator.PutJSON(colorMatches, map[string]any{"token": batch.Token, "confirm": true, "selected": []db.Values{{"id": ids["Verde"], "use_image": true, "media_id": 999999}}}).AssertForbidden()
	}
	batch := admin.PostJSON(colorMatches, nil).AssertOK().JSON[colorReview]()
	admin.PutJSON("/admin/remo/settings", map[string]any{"enabled": false}).AssertOK()
	admin.PostJSON(colorMatches, nil).AssertForbidden()
	admin.PutJSON(colorMatches, map[string]any{"token": batch.Token, "confirm": true, "selected": []db.Values{{"id": ids["Verde"], "hex_codes": []string{"#00aa00"}}}}).AssertForbidden()
}

const colorAnalysis = "/admin/remo/color-analysis"

func TestAdminRemoColorsAllIncludesUnusedAndRespectsScopeAtConfirmation(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	brand, _, ids := colorVariants(t, admin, "Verde salvia", "Rosa antico", "Inutilizzato", "Tartan")
	if _, err := db.Table("catalog_variants").WhereEq("sku", fmt.Sprintf("PL-%d", ids["Rosa antico"])).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_variants").WhereEq("sku", fmt.Sprintf("PL-%d", ids["Inutilizzato"])).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(colorMatches, db.Values{"scope": "other"}).AssertUnprocessable()
	admin.PostJSON(colorMatches, db.Values{"scope": "used"}).AssertOK().AssertJSONCount("rows", 2).AssertJSONPath("remaining", 2)
	all := db.Values{"scope": "all"}
	path := fmt.Sprintf("%s?brand=%d", colorMatches, brand)
	b := admin.PostJSON(path, all).AssertOK().AssertJSONCount("rows", 3).AssertJSONPath("ai_count", 2).JSON[colorReview]()
	admin.PostJSON(colorAnalysis, db.Values{"token": b.Token}).AssertOK().AssertJSONPath("input.brand", "Example").AssertJSONCount("input.rows", 2)
	admin.PostJSON(colorMatches+"?brand=999999", all).AssertOK().AssertJSONCount("rows", 0)
	admin.PostJSON(colorMatches+"?q=Inutilizzato", all).AssertOK().AssertJSONCount("rows", 1)
	batch := admin.PostJSON(colorMatches, all).AssertOK().AssertJSONCount("rows", 4).AssertJSONPath("remaining", 4).AssertJSONPath("ai_count", 3).JSON[colorReview]()
	admin.AssertDatabaseCount("catalog_brand_colors", 0)
	admin.PutJSON(colorMatches, db.Values{"token": batch.Token, "confirm": true, "selected": []db.Values{{"id": ids["Inutilizzato"], "hex_codes": []string{"#ABCDEF"}}}}).AssertOK()
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": ids["Inutilizzato"], "brand_id": nil, "hex_codes": db.NewJSON([]string{"#abcdef"}), "media_id": nil})
	admin.PostJSON(colorAnalysis, db.Values{"token": batch.Token}).AssertStatus(409)
	admin.PostJSON(colorMatches, all).AssertOK().AssertJSONCount("rows", 3)
}

func TestAdminRemoColorsAnalysisUsesOnlySessionRowsAndConfiguredModel(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	admin.PutJSON("/admin/remo/settings", db.Values{"enabled": true, "model": shopmodules.Qwen4}).AssertOK()
	names := []string{"FU (fucsia)", "Mimetico", "Sabbia", "Verde salvia", "Blu oltremare", "Cobalto", "Ocra", "Ametista", "Grafite", "Borgogna", "Ardesia", "camouflage blu", "rainbow"}
	_, _, ids := colorVariants(t, admin, names...)
	if _, err := catalog.SaveBrandColors(ctx, nil, []catalog.BrandColor{
		{Name: "Fucsia", HexCodes: []string{"#ee4491"}}, {Name: "Camouflage", HexCodes: []string{"#678252"}},
	}); err != nil {
		t.Fatal(err)
	}
	batch := admin.PostJSON(colorMatches, nil).AssertOK().AssertJSONPath("ai_count", 9).
		AssertJSONPath("rows.11.source", "pattern").AssertJSONCount("rows.11.hex_codes", 0).
		AssertJSONPath("rows.12.source", "pattern").JSON[colorReview]()
	request := db.Values{"token": batch.Token, "model": shopmodules.Mistral, "name": "altra richiesta"}
	admin.NewBrowser().PostJSON(colorAnalysis, request).AssertUnauthorized()
	admin.NewBrowser().ActingAs(&owner).PostJSON(colorAnalysis, request).AssertStatus(409)
	admin.PostJSON(colorAnalysis, request).AssertOK().AssertJSONPath("model", shopmodules.Qwen4).AssertJSONCount("input.rows", 8).AssertJSONPath("input.rows.0.name", "Sabbia").AssertJSONPath("input.rows.0.number", 1).AssertJSONPath("ids.0", ids["Sabbia"]).AssertJSONMissingPath("input.rows.0.id")
	request["offset"] = 8
	admin.PostJSON(colorAnalysis, request).AssertOK().AssertJSONCount("input.rows", 1).AssertJSONPath("input.rows.0.name", "Ardesia").AssertJSONPath("input.rows.0.number", 1)
	for _, offset := range []int{-1, 1, 16, 50} {
		admin.PostJSON(colorAnalysis, db.Values{"token": batch.Token, "offset": offset}).AssertUnprocessable()
	}
	admin.PutJSON("/admin/remo/settings", db.Values{"enabled": false}).AssertOK()
	admin.PostJSON(colorAnalysis, request).AssertForbidden()
	admin.AssertDatabaseMissing("catalog_brand_colors", db.Values{"value_id": ids["Ardesia"]})
}

func TestAdminRemoColorsAutomaticScopeAndApproval(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	_, _, ids := colorVariants(t, admin, "FU (fucsia)", "Verde salvia", "LM+", "Fantasia", "Non specificato")
	if _, err := catalog.SaveBrandColors(ctx, nil, []catalog.BrandColor{{Name: "Fucsia", HexCodes: []string{"#ab3974"}}}); err != nil {
		t.Fatal(err)
	}
	salvia, fucsia := ids["Verde salvia"], ids["FU (fucsia)"]
	admin.PostJSON(colorMatches+"?q=salvia", db.Values{"scope": "all", "snapshot": true}).AssertOK().AssertJSONCount("ids", 1).AssertJSONPath("ids.0", salvia).AssertJSONMissingPath("token")
	admin.PostJSON(colorMatches, db.Values{"snapshot": true}).AssertOK().AssertJSONCount("ids", 5)
	for _, body := range []db.Values{{"ids": []int64{}}, {"ids": []int64{-1}}, {"ids": make([]int64, 51)}, {"ids": []int64{salvia}, "after": 1}, {"ids": []int64{salvia}, "snapshot": true}} {
		admin.PostJSON(colorMatches, body).AssertUnprocessable()
	}
	admin.PostJSON(colorMatches+"?q=salvia", db.Values{"ids": []int64{salvia, fucsia}}).AssertOK().AssertJSONCount("rows", 1).AssertJSONPath("rows.0.id", salvia)
	getBatch := func() colorReview {
		return admin.PostJSON(colorMatches, db.Values{"ids": []int64{fucsia, salvia, ids["LM+"], ids["Fantasia"], ids["Non specificato"]}}).AssertOK().
			AssertJSONPath("rows.0.review_only", false).AssertJSONPath("rows.1.review_only", false).AssertJSONPath("rows.2.review_only", true).AssertJSONPath("rows.3.review_only", true).AssertJSONPath("rows.4.review_only", true).JSON[colorReview]()
	}
	proof := func(token string, id int64) string {
		// In the network integration test the coordinator alone sees this prompt.
		prompt := admin.PostJSON(colorAnalysis, db.Values{"token": token}).AssertOK().JSON[shopmodules.ColorPrompt]()
		return shopmodules.ColorProof(prompt.Key, id, []string{"#A3B18A"})
	}
	approve := func(token string, items ...db.Values) db.Values {
		return db.Values{"token": token, "confirm": true, "automatic": true, "selected": items}
	}
	palette := db.Values{"id": fucsia, "hex_codes": []string{"#ab3974"}}
	b := getBatch()
	admin.PutJSON(colorMatches, approve(b.Token, db.Values{"id": fucsia, "hex_codes": []string{"#ffeecc"}})).AssertUnprocessable()
	b = getBatch()
	admin.PutJSON(colorMatches, approve(b.Token, db.Values{"id": salvia, "use_image": true, "media_id": 1})).AssertUnprocessable()
	for _, id := range []int64{ids["LM+"], ids["Fantasia"], ids["Non specificato"]} {
		b = getBatch()
		admin.PutJSON(colorMatches, approve(b.Token, palette, db.Values{"id": id, "hex_codes": []string{"#a3b18a"}, "proof": proof(b.Token, id)})).AssertUnprocessable()
	}
	b = getBatch()
	estimate := db.Values{"id": salvia, "hex_codes": []string{"#ff0000"}, "proof": proof(b.Token, salvia)}
	admin.PutJSON(colorMatches, approve(b.Token, palette, estimate)).AssertUnprocessable()
	b = getBatch()
	estimate["hex_codes"] = []string{"#a3b18a"}
	admin.PutJSON(colorMatches, approve(b.Token, palette, estimate)).AssertUnprocessable()
	admin.AssertDatabaseMissing("catalog_brand_colors", db.Values{"value_id": fucsia})
	b = getBatch()
	estimate["proof"] = proof(b.Token, salvia)
	ok := approve(b.Token, palette, estimate)
	admin.PutJSON(colorMatches, ok).AssertOK().AssertJSONPath("count", 2)
	admin.PutJSON(colorMatches, ok).AssertStatus(409)
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": salvia, "media_id": nil, "active": true})
	admin.PostJSON(colorMatches, db.Values{"ids": []int64{fucsia, salvia, ids["LM+"]}}).AssertOK().AssertJSONCount("rows", 1).AssertJSONPath("rows.0.id", ids["LM+"])
	admin.PostJSON(colorMatches, db.Values{"snapshot": true}).AssertOK().AssertJSONCount("ids", 3)
	if _, err := db.Table("catalog_option_values").WhereEq("id", ids["LM+"]).Update(ctx, db.Values{"name": "Blu", "name_en": "Red"}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(colorMatches, db.Values{"scope": "all", "ids": []int64{ids["LM+"]}}).AssertOK().AssertJSONPath("rows.0.review_only", true)
}
