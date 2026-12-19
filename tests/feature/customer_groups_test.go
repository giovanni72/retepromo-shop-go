package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/hash"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestCatalogShowsQuantityTiersAtPurchasablePackSizes(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	group, err := db.Table("customer_groups").InsertGetID(ctx, db.Values{
		"name_it": "Fasce confezioni", "name_en": "Pack tiers", "quantity_discounts_enabled": true, "quantity_markup": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for threshold, rate := range map[int]int{50: 1000, 90: 500, 120: 400, 201: 100} {
		if err := db.Table("customer_group_quantity_tiers").Insert(ctx, db.Values{
			"group_id": group, "minimum_quantity": threshold, "basis_points": rate,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Table("shop_checkout_settings").WhereEq("id", 1).Update(ctx, db.Values{"default_customer_group_id": group}); err != nil {
		t.Fatal(err)
	}
	product, err := db.Table("catalog_products").InsertGetID(ctx, db.Values{
		"name": "Confezioni di prova", "model": "PACKS", "slug": "confezioni-di-prova", "status": "published",
		"tax_class_id": catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT"),
		"price_cents":  1000, "minimum_quantity": 50, "packs": 100, "manage_stock": true, "stock": 250,
	})
	if err != nil {
		t.Fatal(err)
	}
	const listing = "/products?view=list"
	shop.Get(listing).AssertProp("products.data.0.price_cents", 1050).
		AssertProp("products.data.0.tiers.0.quantity", 100).AssertProp("products.data.0.tiers.0.price_cents", 1050).
		AssertProp("products.data.0.tiers.1.quantity", 200).AssertProp("products.data.0.tiers.1.price_cents", 1040).
		AssertPropMissing("products.data.0.tiers.2")
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(ctx, db.Values{"stock": 99}); err != nil {
		t.Fatal(err)
	}
	shop.Get(listing).AssertProp("products.data.0.available", false).AssertProp("products.data.0.price_cents", 1050).
		AssertPropMissing("products.data.0.tiers.0")
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(ctx, db.Values{"manage_stock": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get(listing).AssertProp("products.data.0.available", true).
		AssertProp("products.data.0.tiers.2.quantity", 300).AssertProp("products.data.0.tiers.2.price_cents", 1010)
}

func TestGroupDiscountsSumVariantQuantitiesBeforeCoupon(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const groups = "/admin/catalog/customer-groups"
	admin.Get(groups).AssertInertia("Admin/Customers/Groups")
	admin.PostJSON(groups, map[string]any{"name_it": "Rivenditori", "name_en": "Resellers", "tiers": []map[string]any{
		{"minimum_quantity": 4, "percentage": "10"},
		{"minimum_quantity": 6, "percentage": "20"},
	}}).AssertRedirect(groups)
	group := catalogID(t, admin, "customer_groups", "name_it", "Rivenditori")
	customer := createVerifiedCustomer(t, shop, "group@example.test", models.PrivateCustomer)
	admin.Get("/admin/catalog/customers?q=group%40example.test").AssertInertia("Admin/Customers/Index").AssertProp("customers.total", 1)
	admin.PutJSON(fmt.Sprintf("/admin/catalog/customers/%d", customer.ID), map[string]any{"group_id": group, "active": true, "revision": 0}).AssertRedirect("/admin/catalog/customers")
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Colore", "values": []string{"Giallo", "Blu"}}).AssertRedirect("/admin/catalog/options")
	option := catalogID(t, admin, "catalog_options", "name", "Colore")
	productData := catalogProductData("merce-gruppi", "MERCE-GRUPPI")
	productData["option_ids"] = []int64{option}
	productData["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, productData).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-gruppi")
	variants := fmt.Sprintf("%s/%d/variants", productsPath, product)
	for _, color := range []string{"Giallo", "Blu"} {
		id := catalogID(t, admin, "catalog_option_values", "name", color)
		input := map[string]any{"sku": "DEMO-" + color, "price": "10", "stock": 20, "active": true, "value_ids": []int64{id}}
		if color == "Blu" {
			input["special_price"] = "7,50"
		}
		admin.PostJSON(variants, input).AssertRedirect(variants)
	}
	productData["status"], productData["revision"] = "published", 2
	admin.PutJSON(fmt.Sprintf("%s/%d", productsPath, product), productData).AssertRedirect(fmt.Sprintf("%s/%d", productsPath, product))
	const detail = "/products/merce-gruppi"
	blueID := catalogID(t, admin, "catalog_variants", "sku", "DEMO-BLU")
	blueValue := catalogID(t, admin, "catalog_option_values", "name", "Blu")
	price := fmt.Sprintf("%s/price?variant_id=%d", detail, blueID)
	blueSelection := fmt.Sprintf("%s?value_1=%d", detail, blueValue)
	guest := shop.NewBrowser()
	guest.Get(price + "&quantity=4").AssertOK().AssertJSON(nil)

	user := shop.ActingAs(&customer)
	user.Get(detail+"?quantity=4").AssertProp("unitPreview", nil)
	user.Get(blueSelection+"&quantity=4").AssertHeader("Cache-Control", "private, no-store").
		AssertProp("unitPreview.totals.gross", 900).AssertProp("unitPreview.variant_id", blueID)
	nativePreview := fmt.Sprintf("/en%s/price?value_1=%d&country=IT", detail, blueValue)
	nativeSelection := fmt.Sprintf("/en%s?country=IT&quantity=4&value_1=%d", detail, blueValue)
	user.WithoutRedirects().Post(nativePreview, url.Values{"quantity": {"4"}}).
		AssertStatus(http.StatusSeeOther).AssertRedirect(nativeSelection)
	user.Get(nativeSelection).AssertProp("unitPreview.totals.gross", 900).AssertProp("unitPreview.variant_id", blueID)
	user.AssertDatabaseCount("shop_cart_items", 0)
	user.PostJSON(nativePreview, map[string]int{"quantity": 1000000}).AssertUnprocessable()
	user.Get(price + "&quantity=1000000").AssertStatus(400)
	user.Get(detail + "/price?variant_id=0&quantity=4").AssertNotFound()
	yellowID := catalogID(t, admin, "catalog_variants", "sku", "DEMO-GIALLO")
	user.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": yellowID, "quantity": 2}).AssertRedirect("/cart?country=IT")
	user.Get(price+"&quantity=2").AssertHeader("Cache-Control", "no-store").AssertJSONPath("gross", 900)
	user.Get("/en"+price+"&quantity=4&country=DE").AssertJSONPath("gross", 800)
	user.Get(blueSelection+"&quantity=2").AssertProp("unitPreview.totals.gross", 900)

	editor := fmt.Sprintf("%s/%d", groups, group)
	schedule := url.Values{
		"group[name_it]": {"Rivenditori"}, "group[name_en]": {"Resellers"}, "group[revision]": {"1"},
		"group[is_default]": {"true"}, "group[quantity_discounts_enabled]": {"true"},
		"group[tiers][0][minimum_quantity]": {"4"}, "group[tiers][0][percentage]": {"10"},
		"group[tiers][1][minimum_quantity]": {"6"}, "group[tiers][1][percentage]": {"20"},
	}
	admin.Post(editor, schedule).AssertRedirect(editor)
	guest.Get(price + "&quantity=2").AssertOK().AssertJSON(nil)
	guest.Get(price+"&quantity=4").AssertJSONPath("gross", 900)
	guest.AssertDatabaseMissing("shop_carts", db.Values{"customer_id": nil})

	user.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": blueID, "quantity": 2}).AssertRedirect("/cart?country=IT")
	initial := user.Get("/cart").AssertPropMissing("quote.changed_price_ids").AssertPropMissing("quote.group_name").AssertProp("quote.group_discount", "400").
		AssertProp("quote.lines.0.group_basis_points", 1000).AssertProp("quote.lines.1.group_basis_points", 1000).AssertProp("quote.totals.gross", "3600")
	admin.PostJSON("/admin/catalog/coupons", map[string]any{"code": "GRUPPI", "kind": "fixed", "value": "1", "active": true}).AssertRedirect("/admin/catalog/coupons")
	user.PutJSON("/cart/coupon", map[string]any{"code": "GRUPPI", "revision": 2}).AssertRedirect("/cart?country=IT")
	user.Get("/cart").AssertProp("quote.coupon.discount", "100").AssertProp("quote.totals.gross", "3500").
		AssertProp("quote.lines.0.discount", "50").AssertProp("quote.lines.1.discount", "50")

	setPromotion := func(mode string, amount int, stack bool) {
		t.Helper()
		if _, err := db.Table("catalog_products").WhereEq("id", product).Update(shop.Context(), db.Values{"promotion_mode": mode, "promotion_enabled": mode != "fixed" || amount > 0, "promotion_stack": stack, "promotion_value": amount}); err != nil {
			t.Fatal(err)
		}
	}
	setPromotion("variant", 0, false)
	user.Get(detail).AssertProp("product.totals.gross", 750).AssertProp("product.sale_bp", 2500)
	guest.Get("/products?q=merce-gruppi").AssertProp("products.data.0.price_cents", 750).AssertProp("products.data.0.original", 1000)
	user.Get("/cart").AssertProp("quote.totals.gross", "3200").AssertProp("quote.lines.0.discount", "100").AssertProp("quote.lines.1.discount", "0")
	setPromotion("variant", 0, true)
	user.Get(price+"&quantity=2").AssertJSONPath("gross", 600)
	user.Get("/cart").AssertProp("quote.totals.gross", "3050")
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}})).AssertRedirect(methods)
	setPromotion("fixed", 700, false)
	for _, locale := range []struct{ prefix, message string }{
		{"", "Il coupon non dà diritto a uno sconto su questi articoli."},
		{"/en", "This coupon does not apply to these items."},
	} {
		user.Get(locale.prefix+"/cart?country=IT").AssertProp("quote.coupon_error", locale.message).AssertProp("quote.totals.gross", "2800")
		user.Get(locale.prefix+"/cart?country=IT&view=minicart").AssertJSONPath("quote.coupon_error", locale.message).AssertJSONPath("canCheckout", false)
		user.Get(locale.prefix+"/checkout?country=IT").AssertProp("quote.issue", locale.message).AssertProp("quote.cart.totals.gross", "2800")
	}
	setPromotion("fixed", 950, false)
	user.Get("/cart").AssertProp("quote.totals.gross", "3500")
	setPromotion("fixed", 0, false)
	schedule.Set("group[revision]", "2")
	schedule.Del("group[quantity_discounts_enabled]")
	admin.Post(editor, schedule).AssertRedirect(editor)
	changed := []int64{initial.Prop[int64]("quote.lines.0.id"), initial.Prop[int64]("quote.lines.1.id")}
	user.Get("/checkout?country=IT").AssertProp("quote.cart.changed_price_ids", changed)
	user.Get("/cart").AssertProp("quote.changed_price_ids", changed).AssertProp("quote.group_discount", "0").AssertProp("quote.totals.gross", "3900")
	guest.Get(price + "&quantity=4").AssertOK().AssertJSON(nil)

	schedule.Set("group[revision]", "3")
	schedule.Set("group[quantity_discounts_enabled]", "true")
	admin.Post(editor, schedule).AssertRedirect(editor)
	user.Get("/cart").AssertProp("quote.group_discount", "400").AssertProp("quote.totals.gross", "3500")
	guest.Get(price+"&quantity=4").AssertJSONPath("gross", 900)

	schedule.Set("group[revision]", "4")
	schedule.Set("group[quantity_markup]", "true")
	admin.Post(editor, schedule).AssertRedirect(editor)
	admin.Get(editor).AssertProp("form.quantity_markup", true)
	guest.Get(price + "&quantity=3").AssertJSON(nil)
	guest.Get(price+"&quantity=4").AssertJSONPath("gross", 1100)
	guest.Get(price+"&quantity=6").AssertJSONPath("gross", 1200)
	guest.Get("/").AssertProp("featured.0.tiers.0.price_cents", 1100)
	guest.Get("/products?q=merce-gruppi").AssertProp("products.data.0.tiers.0.price_cents", 1100)
	user.Get("/cart").AssertPropMissing("quote.group_name").AssertPropMissing("quote.group_markup").
		AssertProp("quote.group_discount", "0").AssertProp("quote.totals.gross", "4300")
	setPromotion("variant", 0, false)
	guest.Get(price+"&quantity=4").AssertJSONPath("gross", 825)
	setPromotion("fixed", 0, false)
	schedule.Set("group[revision]", "5")
	schedule.Del("group[quantity_markup]")
	admin.Post(editor, schedule).AssertRedirect(editor)
	const password = "cart-group-test-password!"
	digest, err := hash.Make(admin.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("customers").WhereEq("id", customer.ID).Update(admin.Context(), db.Values{"password": digest}); err != nil {
		t.Fatal(err)
	}
	guest.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": yellowID, "quantity": 2}).AssertRedirect("/cart?country=IT")
	guest.Post("/login", credentials(customer.Email, password)).AssertRedirect("/account")
	guest.Get(price+"&quantity=1").AssertJSONPath("gross", 800)
	guest.AssertDatabaseHas("shop_carts", db.Values{"customer_id": nil})
	guest.Get("/cart").AssertProp("quote.lines.0.quantity", 4).AssertProp("quote.lines.1.quantity", 2).
		AssertProp("quote.lines.1.group_basis_points", 2000)
	guest.AssertDatabaseMissing("shop_carts", db.Values{"customer_id": nil})

	schedule.Set("group[revision]", "6")
	schedule.Set("group[tiers][1][percentage]", "100,01")
	admin.Post(editor, schedule).AssertUnprocessable().AssertProp("issues.tiers.0", "Inserisci percentuali da 0,01% a 100%.")
	schedule.Set("group[quantity_markup]", "true")
	schedule.Set("group[tiers][0][percentage]", "500")
	schedule.Set("group[tiers][1][percentage]", "1000,50")
	admin.Post(editor, schedule).AssertRedirect(editor)
	admin.Get(editor).AssertProp("form.tiers.1.percentage", "1000,50")
	anonymous := shop.NewBrowser()
	anonymous.Get(price+"&quantity=4").AssertJSONPath("gross", 6000)
	anonymous.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": yellowID, "quantity": 6}).AssertRedirect("/cart?country=IT")
	saved := anonymous.Get("/cart").AssertPropMissing("quote.changed_price_ids").AssertPropMissing("quote.group_markup").
		AssertPropMissing("quote.group_markup_net").AssertProp("quote.totals.gross", "66030")
	schedule.Set("group[revision]", "7")
	schedule.Set("group[tiers][1][percentage]", "9999999999")
	admin.Post(editor, schedule).AssertRedirect(editor)
	id := saved.Prop[int64]("quote.lines.0.id")
	anonymous.Get("/cart").AssertProp("quote.totals.gross", "600000005940").AssertProp("quote.changed_price_ids", []int64{id})
	anonymous.Get("/cart?view=minicart").AssertJSONPath("quote.changed_price_ids", []int64{id})
	anonymous.PutJSON(fmt.Sprintf("/cart/items/%d", id), map[string]any{"revision": 1, "quantity": 6}).AssertRedirect("/cart?country=IT")
	anonymous.Get("/cart").AssertPropMissing("quote.changed_price_ids")
	schedule.Set("group[revision]", "8")
	// Two colours with 20 units each can reach 30 together, but never 42.
	schedule.Set("group[tiers][1][minimum_quantity]", "29")
	schedule.Set("group[tiers][2][minimum_quantity]", "42")
	schedule.Set("group[tiers][2][percentage]", "100")
	schedule.Set("group[tiers][0][minimum_quantity]", "1")
	schedule.Set("group[tiers][0][percentage]", "200")
	schedule.Set("group[tiers][1][percentage]", "150")
	admin.Post(editor, schedule).AssertRedirect(editor)
	fresh := shop.NewBrowser()
	fresh.Get(detail).AssertProp("product.totals.gross", 2500).AssertProp("product.from_quantity", 30).AssertProp("variants.0.totals.gross", 3000).AssertProp("product.original", 0)
	fresh.Get(blueSelection+"&quantity=1").AssertProp("unitPreview.totals.gross", 3000)
	fresh.Get("/products?q=merce-gruppi").AssertProp("products.data.0.price_cents", 3000)
	schedule.Set("group[revision]", "9")
	schedule.Set("group[tiers][1][minimum_quantity]", "6")
	schedule.Del("group[tiers][2][minimum_quantity]")
	schedule.Del("group[tiers][2][percentage]")
	schedule.Set("group[tiers][1][percentage]", "9999999999")
	admin.Post(editor, schedule).AssertRedirect(editor)
	if _, err := db.Table("catalog_variants").WhereEq("id", yellowID).Update(admin.Context(), db.Values{"price_cents": int64(20000000000)}); err != nil {
		t.Fatal(err)
	}
	anonymous.Get("/cart").AssertProp("quote.lines.0.issue", "Il totale della riga supera il limite supportato.")
}
