package feature_test

import (
	"context"
	"fmt"
	neturl "net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/support/cart"
	"app/support/checkout"
	"app/support/media"
	"app/tests"
)

func TestAdminOrderDraftsConfirmAndReviseWithStockAndHistory(t *testing.T) {
	t.Run("regular", func(t *testing.T) { checkAdminOrderDraftsConfirmAndReviseWithStockAndHistory(t, tests.New(t)) })
	t.Run("delete_document_lost_commit", func(t *testing.T) {
		checkAdminOrderDraftsConfirmAndReviseWithStockAndHistory(t, commercialFixture(t, &lostReply{prefix: "commit-target", commitOn: "delete from shop_order_documents", everyCommit: true}))
	})
	t.Run("lost_commit", func(t *testing.T) {
		checkAdminOrderDraftsConfirmAndReviseWithStockAndHistory(t, commercialShop(t, "insert into shop_orders "))
	})
}

func checkAdminOrderDraftsConfirmAndReviseWithStockAndHistory(t *testing.T, shop *laraveltest.Client) {
	t.Helper()
	emails := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop, laraveltest.FakeDisk(media.Disk))
	owner := admin.Create(factories.User.State(factories.Admin))
	const drafts = "/admin/orders/drafts"
	admin.Get(drafts).AssertRedirect("/admin/login")
	admin.PostJSON(drafts, map[string]any{}).AssertUnauthorized()
	admin = admin.ActingAs(&owner)
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "order_receipt_enabled": true})).AssertRedirect(methods)
	const emailSettings = "/admin/settings/email"
	admin.PutJSON(emailSettings, map[string]any{"revision": admin.Get(emailSettings).Prop[int64]("settings.revision"), "locale": "it", "order_receipt_enabled": true,
		"order_staff_notice_enabled": true, "recipients": "staff@example.test\nsecond@example.test"}).AssertRedirect(emailSettings)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Corriere", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)
	bank := map[string]any{"name": "Bonifico", "kind": "bank_transfer", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0",
		"bank_beneficiary": "Negozio Demo", "bank_iban": "IT60X0542811101000000123456", "bank_bic": "BCITITMM"}
	admin.PostJSON(methods, withMethodRevisions(t, admin, bank)).AssertRedirect(methods)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Corriere")
	payment := catalogID(t, admin, "shop_checkout_methods", "name", "Bonifico")
	const couponsPath = "/admin/catalog/coupons"
	admin.PostJSON(couponsPath, map[string]any{"code": "EDITOR", "kind": "percent", "value": "10", "active": true, "usage_limit": 1}).AssertRedirect(couponsPath)
	coupon := catalogID(t, admin, "shop_coupons", "code", "EDITOR")
	productInput := catalogProductData("articolo-bozza", "EDIT-ITEM")
	productInput["status"], productInput["price"], productInput["stock"] = "published", "12,20", 6
	productInput["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, productInput).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "articolo-bozza")
	customer := createVerifiedCustomer(t, shop, "admin-order@example.test", models.PrivateCustomer)
	admin.GetJSON(drafts+"/items?q=EDIT").AssertJSONPath("0.product_id", product)
	admin.GetJSON(drafts+"/customers?q=admin-order").AssertJSONPath("0.id", customer.ID)
	admin.GetJSON(fmt.Sprintf("%s/customers/%d", drafts, customer.ID)).AssertJSONPath("contact.email", customer.Email)

	newDraft := func(orderID int64) string {
		t.Helper()
		return admin.WithoutRedirects().PostJSON(drafts, map[string]any{"order_id": orderID}).AssertStatus(302).Header.Get("Location")
	}
	draft := newDraft(0)
	admin.Get(draft).AssertInertia("Admin/Orders/Editor").AssertProp("draft.revision", 0).
		AssertProp("draft.details.customer.billing_same", true).AssertProp("draft.details.locale", "it")
	shop.AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("shop_order_receipts", 0).AssertDatabaseCount("shop_carts", 0)
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 6})
	admin.Get(drafts).AssertProp("drafts.total", 1)
	details := checkout.DraftDetails{CustomerID: &customer.ID, ShippingID: shipping, PaymentID: payment, CouponCode: "EDITOR",
		Lines: []checkout.DraftLine{{ItemKey: cart.ItemKey{ProductID: product}, Quantity: 2, Name: "Articolo", Code: "EDIT-ITEM"}},
		Customer: checkout.Details{Kind: models.PrivateCustomer, InvoiceRequested: true, BillingSame: true,
			Contact:  map[string]string{"email": customer.Email, "first_name": "Ada", "last_name": "Rossi"},
			Billing:  map[string]string{"tax_id": "RSSMRA80A01H501U", "billing_first_name": "Intestataria"},
			Shipping: map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"}}}
	details.Locale = "fr"
	admin.PutJSON(draft, map[string]any{"revision": 0, "details": details, "review": true}).AssertUnprocessable().
		AssertJSONPath("errors", map[string][]string{"details.locale": {"Scegli italiano o inglese per le email al cliente."}})
	details.Locale = ""
	admin.PutJSON(draft, map[string]any{"revision": 0, "details": details, "review": true}).AssertRedirect(draft + "?review=1")
	preview := func(link, gross string) string {
		t.Helper()
		return admin.Get(link+"?review=1").AssertInertia("Admin/Orders/Editor").AssertProp("review.snapshot.totals.gross", gross).
			Prop[string]("review.token")
	}
	publish := func(link, token string, email bool) map[string]any {
		t.Helper()
		payload := map[string]any{"token": token, "reason": "Richiesta telefonica", "confirm": true, "email": email}
		admin.WithoutRedirects().PostJSON(link+"/publication", payload).AssertStatus(302)
		return payload
	}
	stale := preview(draft, "2196")
	productInput["price"], productInput["revision"] = "13,20", 0
	admin.PutJSON(fmt.Sprintf("%s/%d", productsPath, product), productInput).AssertStatus(200)
	admin.PostJSON(draft+"/publication", map[string]any{"token": stale, "reason": "Richiesta", "confirm": true}).AssertUnprocessable()
	shop.AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("shop_coupon_uses", 0)
	stale = preview(draft, "2376")
	bank["sort_order"] = 5
	admin.PutJSON(fmt.Sprintf("%s/%d", methods, payment), withMethodRevisions(t, admin, bank)).AssertRedirect(methods)
	admin.PostJSON(draft+"/publication", map[string]any{"token": stale, "reason": "Richiesta", "confirm": true}).AssertUnprocessable()
	shop.AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("shop_coupon_uses", 0)
	token := preview(draft, "2376")
	payload := publish(draft, token, true)
	orderID := catalogID(t, admin, "shop_orders", "customer_id", customer.ID)
	order := fmt.Sprintf("/admin/orders/%d", orderID)
	docForm := neturl.Values{"revision": {"0"}, "kind": {"other"}, "shared": {"1"}}
	docFile := webtest.File{Field: "file", Name: "rev0.pdf", Content: []byte("%PDF-1.7\nDocumento\n%%EOF")}
	admin.Upload(order+"/documents", docForm, docFile).AssertRedirect(order)
	docID := admin.Get(order).Prop[int64]("documents.0.id")
	docPath := fmt.Sprintf("/account/orders/%d/documents/%d", orderID, docID)
	shop.ActingAs(&customer).Get(docPath).AssertDownload("rev0.pdf")
	admin.PostJSON(draft+"/publication", payload).AssertRedirect(order)
	originalLine := admin.Get(order+"/history/0").AssertProp("record.previous", nil).AssertProp("record.snapshot.totals.gross", "2376").
		AssertProp("record.snapshot.billing.billing_street", "Via Roma").AssertProp("record.snapshot.billing.billing_first_name", "Intestataria").
		Prop[int64]("afterLineIds.0")
	admin.Get(order).AssertProp("lineIds", []int64{originalLine}).AssertProp("stockMovements.data.0.line_id", originalLine)
	if err := db.Transaction(shop.Context(), func(ctx context.Context) error {
		_, err := db.Table("shop_order_lines").WhereEq("id", originalLine).Update(ctx, db.Values{"position": 2})
		return err
	}); err == nil || !strings.Contains(err.Error(), "order lines are immutable") {
		t.Fatalf("order line must reject updates: %v", err)
	}
	shop.AssertDatabaseCount("shop_orders", 1).AssertDatabaseCount("shop_coupon_uses", 1)
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 4})
	shop.AssertDatabaseCount("shop_order_stock_movements", 1).
		AssertDatabaseHas("shop_order_stock_movements", db.Values{"order_id": orderID, "revision": 0, "product_id": product,
			"kind": "debit", "quantity": 2, "source": "confirmation", "stock_after": 4})
	shop.AssertDatabaseHas("shop_order_receipts", db.Values{"order_id": orderID, "revision": 0, "kind": checkout.ReceiptKind, "sent_at": nil})
	leased := checkout.Receipts.WhereEq("order_id", orderID).WhereEq("kind", mails.StaffOrder).WhereEq("recipient_key", "staff@example.test")
	leaseID, err := leased.Value[int64](shop.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	now := date.Now(shop.Context())
	const leaseToken = "staff-order-in-flight"
	if _, err := leased.Update(shop.Context(), db.Values{"lease_token": leaseToken, "lease_until": now.Add(5 * time.Minute), "attempts": 1}); err != nil {
		t.Fatal(err)
	}
	if err := checkout.NotificationAttempts.Insert(shop.Context(), db.Values{"token": leaseToken, "notification_id": leaseID, "number": 1, "started_at": now}); err != nil {
		t.Fatal(err)
	}
	shop.ActingAs(&customer).Get(fmt.Sprintf("/account/orders/%d", orderID)).AssertProp("order.snapshot.totals.gross", "2376")

	revision := newDraft(orderID)
	concurrent := newDraft(orderID)
	bank["bank_iban"], bank["bank_bic"] = "DE89370400440532013000", "COBADEFFXXX"
	admin.PutJSON(fmt.Sprintf("%s/%d", methods, payment), withMethodRevisions(t, admin, bank)).AssertRedirect(methods)
	oldDetails := admin.Get(revision).AssertProp("draft.details.lines.0.price", "13,20").
		AssertProp("draft.details.locale", "it").Prop[checkout.DraftDetails]("draft.details")
	concurrentToken := preview(concurrent, "2376")
	if _, err := db.Table("shop_coupons").WhereEq("id", coupon).Update(shop.Context(), db.Values{"active": false, "value": 5000, "revision": 1}); err != nil {
		t.Fatal(err)
	}
	oldDetails.Lines[0].Quantity = 4
	oldDetails.Customer.Billing["billing_extra"] = ""
	oldDetails.CustomerID = &owner.ID
	oldDetails.CouponCode = ""
	oldDetails.Locale = "en"
	admin.PutJSON(revision, map[string]any{"revision": 0, "details": oldDetails, "review": true}).AssertRedirect(revision + "?review=1")
	admin.Get(revision+"?review=1").AssertProp("review.snapshot.locale", "en")
	payload = publish(revision, preview(revision, "4752"), true)
	admin.PostJSON(revision+"/publication", payload).AssertRedirect(order)
	admin.PostJSON(concurrent+"/publication", map[string]any{"token": concurrentToken, "reason": "Contemporanea", "confirm": true}).AssertUnprocessable()
	admin.Get(order).AssertProp("order.commercial_revision", 1).AssertProp("order.snapshot.locale", "en").AssertProp("history.total", 2)
	admin.Get(newDraft(orderID)).AssertProp("draft.details.locale", "en")
	shop.ActingAs(&customer).Get(docPath).AssertNotFound()
	document := fmt.Sprintf("%s/documents/%d", order, docID)
	admin.DeleteJSON(fmt.Sprintf("/admin/orders/%d/documents/%d", orderID+1, docID), nil).AssertNotFound()
	admin.DeleteJSON(document, nil).AssertRedirect(order)
	admin.DeleteJSON(document, nil).AssertNotFound()
	admin.WithHeader("Accept", "application/json").Upload(order+"/documents", docForm, docFile).AssertUnprocessable()
	checkDocument(t, "current", admin.Get(order+"/documents/pdf").AssertDownload("order.pdf").Body)
	checkDocument(t, "rev0", admin.Get(order+"/history/0/pdf").AssertDownload("order.pdf").Body)
	checkDocument(t, "rev1", admin.Get(order+"/history/1/pdf").AssertDownload("order.pdf").Body)
	admin.Get(order + "/history/99/pdf").AssertNotFound()
	revisedLine := admin.Get(order+"/history/1").AssertInertia("Admin/Orders/Revision").AssertProp("record.previous.totals.gross", "2376").
		AssertProp("record.snapshot.totals.gross", "4752").AssertProp("record.stock_changes.0.delta", -2).
		AssertProp("record.snapshot.payment.bank.bic", "BCITITMM").AssertProp("beforeLineIds", []int64{originalLine}).
		Prop[int64]("afterLineIds.0")
	if originalLine == revisedLine {
		t.Fatal("a revised line reused its historical ID")
	}
	shop.AssertDatabaseCount("shop_order_lines", 2)
	shop.AssertDatabaseHas("shop_orders", db.Values{"id": orderID, "customer_id": customer.ID})
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 2})
	shop.AssertDatabaseCount("shop_order_stock_movements", 3).
		AssertDatabaseHas("shop_order_stock_movements", db.Values{"order_id": orderID, "revision": 0, "kind": "credit",
			"quantity": 2, "source": "revision", "stock_after": 2}).
		AssertDatabaseHas("shop_order_stock_movements", db.Values{"order_id": orderID, "revision": 1, "kind": "debit",
			"quantity": 4, "source": "revision", "stock_after": 2})
	admin.Get(order+"?stock_page=1").AssertProp("lineIds", []int64{revisedLine}).
		AssertProp("stockMovements.total", 3).AssertProp("stockMovements.data.0.stock_after", 2).
		AssertProp("stockMovements.data.0.line_id", revisedLine).AssertProp("stockMovements.data.1.line_id", originalLine)
	shop.AssertDatabaseCount("shop_coupon_uses", 1)

	admin.PostJSON(order+"/receipt", map[string]any{}).AssertRedirect(order)
	if err := checkout.SendReceipts(shop.Context()); err != nil {
		t.Fatal(err)
	}
	if len(emails.Sent[mails.OrderReceipt]()) != 0 || len(emails.Sent[mails.OrderNotice]()) != 0 {
		t.Fatal("a stale staff message was sent or the current receipt bypassed its lease")
	}
	shop.Travel(6 * time.Minute)
	if err := checkout.SendReceipts(shop.Context()); err != nil {
		t.Fatal(err)
	}
	sent := emails.Sent[mails.OrderReceipt]()
	if len(sent) != 1 || sent[0].Mailable.GrossCents != 4752 || !sent[0].Email.HasTo(customer.Email) ||
		sent[0].Mailable.Locale != "en" || !strings.HasSuffix(sent[0].Mailable.CustomerAreaURL, "/en/account/orders/"+sent[0].Mailable.OrderReference) {
		t.Fatal("atteso solo il riepilogo aggiornato, in inglese e con il link all’ordine in inglese")
	}
	count, err := checkout.Receipts.WhereEq("order_id", orderID).WhereEq("kind", mails.StaffOrder).
		WhereNotNull("discarded_at").WhereNull("sent_at").Count(shop.Context())
	if err != nil || count != 2 || len(emails.Sent[mails.OrderNotice]()) != 0 {
		t.Fatalf("older staff messages must be discarded: count %d, error %v", count, err)
	}
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(shop.Context(), db.Values{"manage_stock": false}); err != nil {
		t.Fatal(err)
	}
	cancellation := map[string]any{"action": "cancel", "reason": "Richiesta cliente", "confirm": true, "commercial_revision": 0, "status_revision": 0}
	admin.PostJSON(order+"/events", cancellation).AssertUnprocessable().AssertInvalid("commercial_revision")
	shop.AssertDatabaseHas("shop_orders", db.Values{"id": orderID, "status": "placed", "commercial_revision": 1})
	shop.AssertDatabaseCount("shop_order_stock_movements", 3)
	cancellation["commercial_revision"] = 1
	admin.PostJSON(order+"/events", cancellation).AssertRedirect(order)
	admin.PostJSON(order+"/events", cancellation).AssertRedirect(order)
	admin.PostJSON(drafts, map[string]any{"order_id": orderID}).AssertUnprocessable()
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 6})
	shop.AssertDatabaseCount("shop_order_stock_movements", 4).
		AssertDatabaseHas("shop_order_stock_movements", db.Values{"order_id": orderID, "revision": 1, "kind": "credit",
			"quantity": 4, "source": "cancellation", "stock_after": 6})

	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Taglia", "values": []string{"L"}}).AssertRedirect("/admin/catalog/options")
	option := catalogID(t, admin, "catalog_options", "name", "Taglia")
	value := catalogID(t, admin, "catalog_option_values", "name", "L")
	mainPhoto := uploadLibraryImage(admin, "/admin/media", 0, "main.png").AssertStatus(201).JSON[media.File]()
	sizePhoto := uploadLibraryImage(admin, "/admin/media", 0, "size.png").AssertStatus(201).JSON[media.File]()
	thumbnail := func(id int64) string { return fmt.Sprintf("%s/images/%d", drafts, id) }
	admin.Get(thumbnail(sizePhoto.ID)).AssertNotFound()
	variable := catalogProductData("articolo-con-taglia", "EDIT-SIZE")
	variable["image_key"] = fmt.Sprintf("media:%d", mainPhoto.ID)
	variable["option_ids"] = []int64{option}
	admin.WithoutRedirects().PostJSON(productsPath, variable).AssertStatus(302)
	variableID := catalogID(t, admin, "catalog_products", "slug", "articolo-con-taglia")
	productEdit := fmt.Sprintf("%s/%d", productsPath, variableID)
	admin.PostJSON(productEdit+"/variants", map[string]any{"sku": "EDIT-SIZE-L", "image_key": fmt.Sprintf("media:%d", sizePhoto.ID), "price": "12,20", "stock": 5, "active": true,
		"value_ids": []int64{value}}).AssertRedirect(productEdit + "/variants")
	variantID := catalogID(t, admin, "catalog_variants", "sku", "EDIT-SIZE-L")
	variable["status"], variable["tax_class_id"], variable["revision"] = "published", productInput["tax_class_id"], 1
	admin.PutJSON(productEdit, variable).AssertRedirect(productEdit)
	admin.PutJSON(fmt.Sprintf("%s/%d", methods, shipping), withMethodRevisions(t, admin, map[string]any{"name": "Corriere", "kind": "courier", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}, "tax_class_id": productInput["tax_class_id"]})).AssertRedirect(methods)
	admin.GetJSON(drafts+"/items?q=EDIT-SIZE-L").AssertJSONPath("0.image", thumbnail(sizePhoto.ID))
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Solo bozze", "permissions": []string{"orders.write"}}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Solo bozze")
	operator := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) {
		u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &role
	}))
	editor := admin.NewBrowser().ActingAs(&operator)
	editor.Get("/admin/media").AssertForbidden()
	editor.Get(thumbnail(sizePhoto.ID)).AssertOK().AssertHeader("Content-Type", "image/png")
	guestDraft := newDraft(0)
	details.CustomerID, details.CouponCode, details.ShippingFee = nil, "", "2,44"
	details.Lines = []checkout.DraftLine{{ItemKey: cart.ItemKey{ProductID: variableID, VariantID: variantID},
		Quantity: 2, Price: "10,98", Name: "Articolo", Code: "EDIT-SIZE-L"}}
	admin.PutJSON(guestDraft, map[string]any{"revision": 0, "details": details, "review": true}).AssertRedirect(guestDraft + "?review=1")
	admin.Get(guestDraft).AssertPropCount("lineLooks", 2).AssertProp("lineLooks.1.variant_id", variantID).AssertProp("lineLooks.1.variant", "Taglia L").
		AssertProp("lineLooks.1.image", thumbnail(sizePhoto.ID))
	if _, err := db.Table("catalog_variants").WhereEq("id", variantID).Update(shop.Context(), db.Values{"media_id": nil, "image_key": ""}); err != nil {
		t.Fatal(err)
	}
	admin.GetJSON(drafts+"/items?q=EDIT-SIZE-L").AssertJSONPath("0.image", thumbnail(mainPhoto.ID))
	admin.Get(guestDraft).AssertProp("lineLooks.1.image", thumbnail(mainPhoto.ID))
	admin.Get(thumbnail(mainPhoto.ID)).AssertOK()
	admin.GetJSON(drafts+"/items?q=EDIT-SIZE").AssertJSONPath("0.variant", "Taglia L")
	admin.Get(guestDraft+"?review=1").AssertProp("review.cataloguePrices.1", 1220).AssertProp("review.snapshot.totals.tax", "440")
	publish(guestDraft, preview(guestDraft, "2440"), false)
	guestOrder, err := db.Table("shop_orders").WhereNull("customer_id").First[checkout.Order](shop.Context())
	if err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": variableID, "stock": 0})
	shop.AssertDatabaseHas("catalog_variants", db.Values{"id": variantID, "stock": 3})
	shop.AssertDatabaseHas("shop_order_stock_movements", db.Values{"order_id": guestOrder.ID, "product_id": variableID,
		"variant_id": variantID, "kind": "debit", "quantity": 2, "stock_after": 3})
	shop.AssertDatabaseMissing("shop_order_receipts", db.Values{"order_id": guestOrder.ID, "kind": checkout.ReceiptKind})
	shop.NewBrowser().Get(fmt.Sprintf("/checkout/receipt/%d", guestOrder.ID)).AssertNotFound()

	if _, err := db.Table("catalog_products").WhereEq("id", variableID).Update(shop.Context(), db.Values{"manage_stock": false}); err != nil {
		t.Fatal(err)
	}
	unmanagedDraft := newDraft(0)
	admin.PutJSON(unmanagedDraft, map[string]any{"revision": 0, "details": details, "review": true}).AssertRedirect(unmanagedDraft + "?review=1")
	publish(unmanagedDraft, preview(unmanagedDraft, "2440"), false)
	unmanagedOrder, err := db.Table("shop_orders").OrderByDesc("id").Value[int64](shop.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_products").WhereEq("id", variableID).Update(shop.Context(), db.Values{"manage_stock": true}); err != nil {
		t.Fatal(err)
	}
	unmanagedURL := fmt.Sprintf("/admin/orders/%d", unmanagedOrder)
	cancellation["commercial_revision"] = 0
	admin.PostJSON(unmanagedURL+"/events", cancellation).AssertRedirect(unmanagedURL)
	admin.Get(unmanagedURL).AssertProp("stockMovements.total", 0)
	shop.AssertDatabaseHas("catalog_variants", db.Values{"id": variantID, "stock": 3})
}
