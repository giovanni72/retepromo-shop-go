package routes

import (
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/admin/catalogattributes"
	"app/handlers/admin/catalogcolors"
	"app/handlers/admin/catalogimportjobs"
	"app/handlers/admin/catalogoptions"
	"app/handlers/admin/catalogoptionvalues"
	"app/handlers/admin/catalogreferences"
	"app/handlers/admin/centralimports"
	"app/handlers/admin/checkoutmethods"
	"app/handlers/admin/coupons"
	"app/handlers/admin/customeraccess"
	"app/handlers/admin/customerdirectory"
	"app/handlers/admin/customergroups"
	"app/handlers/admin/customizations"
	"app/handlers/admin/koalaimports"
	"app/handlers/admin/koalataxonomy"
	"app/handlers/admin/productattributes"
	"app/handlers/admin/productbatches"
	"app/handlers/admin/productcolumns"
	"app/handlers/admin/products"
	"app/handlers/admin/productvariants"
	"app/handlers/admin/taxes"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
)

func adminCatalog(route *routing.Router) {
	route.Prefix("/remo").Middleware(adminaccess.RequireAny(adminaccess.ProductsRead), web.MiddlewareFunc(products.RequireRemo)).Group(func(route *routing.Router) {
		route.Get("/messages", products.Remo{}.Index)
		route.Get("/count", products.RemoOverview{CountOnly: true}.Index).Middleware(middleware.ThrottlePerMinute(120).WithBucket("remo-count"))
		route.Get("/overview", products.RemoOverview{}.Index).Middleware(middleware.ThrottlePerMinute(90).WithBucket("remo-overview"))
		route.Get("/references", products.RemoReferences{}.Index).Middleware(middleware.ThrottlePerMinute(30).WithBucket("remo-references"))
		route.Post("/color-analysis", catalogcolors.ColorAnalysis{}.Store).Middleware(adminaccess.RequireAny(adminaccess.ProductsBulk), adminaccess.RequireAny(adminaccess.ProductsWrite), middleware.ThrottlePerMinute(90).WithBucket("remo-color-analysis")).Limits(web.Limits{Body: 512})
		route.Prefix("/color-matches").Middleware(adminaccess.RequireAny(adminaccess.ProductsBulk), adminaccess.RequireAny(adminaccess.ProductsWrite), middleware.ThrottlePerMinute(90).WithBucket("remo-color-matches")).Group(func(route *routing.Router) {
			route.Post("/", catalogcolors.Matches{}.Store).Limits(web.Limits{Body: 2048})
			route.Put("/", catalogcolors.Matches{}.Update).Limits(web.Limits{Body: 16384, Fields: 512})
		})
		route.Prefix("/category-matches").Middleware(adminaccess.RequireAny(adminaccess.ProductsBulk), middleware.ThrottlePerMinute(20).WithBucket("remo-category-matches")).Group(func(route *routing.Router) {
			route.Post("/", products.CategoryMatches{}.Store).Limits(web.Limits{Body: 4096})
			route.Put("/", products.CategoryMatches{}.Update).Limits(web.Limits{Body: 65536, Fields: 4*catalog.ProductBatchLimit + 10})
			route.Delete("/", products.CategoryMatches{}.Destroy).Limits(web.Limits{Body: 512})
		})
		route.Prefix("/print-matches").Middleware(adminaccess.RequireAny(adminaccess.ProductsBulk), adminaccess.RequireAny(adminaccess.ProductsWrite), web.MiddlewareFunc(requireConfigurator), middleware.ThrottlePerMinute(20).WithBucket("remo-print-matches")).Group(func(route *routing.Router) {
			route.Post("/", products.PrintMatches{}.Store).Limits(web.Limits{Body: 4096})
			route.Put("/", products.PrintMatches{}.Update).Limits(web.Limits{Body: 65536, Fields: 4*catalog.ProductBatchLimit + 10})
			route.Delete("/", products.PrintMatches{}.Destroy).Limits(web.Limits{Body: 512})
		})
		route.Post("/print-analysis", products.PrintAnalysis{}.Store).Middleware(adminaccess.RequireAny(adminaccess.ProductsBulk), adminaccess.RequireAny(adminaccess.ProductsWrite), web.MiddlewareFunc(requireConfigurator), middleware.ThrottlePerMinute(90).WithBucket("remo-print-analysis")).Limits(web.Limits{Body: 512})
		route.Post("/print-vision", products.PrintVision{}.Store).Middleware(adminaccess.RequireAny(adminaccess.ProductsBulk), adminaccess.RequireAny(adminaccess.ProductsWrite), web.MiddlewareFunc(requireConfigurator), middleware.ThrottlePerMinute(600).WithBucket("remo-print-vision")).Limits(web.Limits{Body: 512})
		route.Get("/orders", products.RemoOrders{}.Index).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead), middleware.ThrottlePerMinute(30).WithBucket("remo-orders"))
		route.Post("/category-analysis", products.CategoryAnalysis{}.Store).Middleware(adminaccess.RequireAny(adminaccess.ProductsBulk), middleware.ThrottlePerMinute(90).WithBucket("remo-category-analysis")).Limits(web.Limits{Body: 512})
		route.Post("/category-vision", products.CategoryVision{}.Store).Middleware(adminaccess.RequireAny(adminaccess.ProductsBulk), middleware.ThrottlePerMinute(600).WithBucket("remo-category-vision")).Limits(web.Limits{Body: 512})
		route.Post("/interpret", products.Interpretation{}.Store).Middleware(middleware.ThrottlePerMinute(15).WithBucket("remo-interpret")).Limits(web.Limits{Body: 2048})
		route.Post("/messages", products.Remo{}.Store).Middleware(middleware.ThrottlePerMinute(30).WithBucket("remo-messages")).Limits(web.Limits{Body: 8192})
		route.Prefix("/instructions").Middleware(web.MiddlewareFunc(adminaccess.RequireOwner)).Group(func(route *routing.Router) {
			route.Get("/", products.RemoInstructions{}.Index)
			route.Post("/interpret", products.InstructionInterpretation{}.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("remo-instructions")).Limits(web.Limits{Body: 32768})
			route.Post("/check", products.InstructionCheck{}.Store).Limits(web.Limits{Body: 65536, Fields: 1024})
			route.Post("/simulation", products.InstructionSimulation{}.Store).Middleware(middleware.ThrottlePerMinute(25).WithBucket("remo-simulation")).Limits(web.Limits{Body: 2048})
			route.Post("/vision", products.InstructionVision{}.Store).Middleware(middleware.ThrottlePerMinute(90).WithBucket("remo-vision")).Limits(web.Limits{Body: 2048})
			route.Put("/", products.RemoInstructions{}.Update).Limits(web.Limits{Body: 512})
		})
		route.Put("/settings", products.RemoSettings{}.Update).Middleware(web.MiddlewareFunc(adminaccess.RequireOwner)).Limits(web.Limits{Body: 512})
	})
	checkoutRead := adminaccess.RequireAny(adminaccess.SettingsRead)
	checkoutWrite := adminaccess.RequireAny(adminaccess.SettingsWrite)
	route.Get("/settings/coupons", coupons.Index).Middleware(adminaccess.RequireAny(adminaccess.PromotionsRead))
	route.Get("/settings/coupons/new", coupons.Create).Middleware(adminaccess.RequireAny(adminaccess.PromotionsWrite))
	route.Post("/settings/coupons/new", coupons.StoreFromEditor).Precognitive().Middleware(adminaccess.RequireAny(adminaccess.PromotionsWrite))
	route.Get("/settings/coupons/{coupon}", coupons.Edit).Middleware(adminaccess.RequireAny(adminaccess.PromotionsRead))
	route.Put("/settings/coupons/{coupon}", coupons.UpdateFromEditor).Precognitive().Middleware(adminaccess.RequireAny(adminaccess.PromotionsWrite))
	route.Get("/settings/countries", checkoutmethods.Countries).Middleware(checkoutRead)
	route.Put("/settings/countries", checkoutmethods.SaveCountries).Middleware(checkoutWrite)
	for _, family := range []checkoutmethods.Family{checkoutmethods.Shipping, checkoutmethods.Payments} {
		checkoutRead := adminaccess.RequireAny(family.ReadPermission())
		checkoutWrite := adminaccess.RequireAny(family.WritePermission())
		path := "/settings/" + string(family)
		route.Get(path, family.Index).Middleware(checkoutRead)
		route.Get(path+"/new", family.Create).Middleware(checkoutWrite)
		route.Post(path+"/new", family.Store).Middleware(checkoutWrite)
		route.Get(path+"/{method}", family.Edit).Middleware(checkoutRead)
		route.Put(path+"/{method}", family.Update).Middleware(checkoutWrite)
		route.Delete(path+"/{method}", family.Destroy).Middleware(checkoutWrite)
	}
	taxRead := adminaccess.RequireAny(adminaccess.TaxesRead)
	taxWrite := adminaccess.RequireAny(adminaccess.TaxesWrite)
	route.Get("/settings/taxes", taxes.Preferences).Middleware(taxRead)
	route.Put("/settings/taxes", taxes.SavePreferences).Middleware(taxWrite)
	route.Put("/settings/taxes/charge-classes", taxes.SaveChargeClasses).Middleware(taxWrite)
	route.Get("/settings/taxes/preview", taxes.Preview).Middleware(taxRead)
	route.Get("/settings/taxes/coverage", taxes.Coverage).Middleware(taxRead)
	for _, directory := range []taxes.Directory{taxes.Rates, taxes.Classes, taxes.Zones} {
		path := "/settings/taxes/" + string(directory)
		route.Get(path, directory.Index).Middleware(taxRead)
		route.Get(path+"/new", directory.Create).Middleware(taxWrite)
		route.Post(path+"/new", directory.Store).Middleware(taxWrite)
		route.Get(path+"/{entry}", directory.Edit).Middleware(taxRead)
		route.Put(path+"/{entry}", directory.Update).Middleware(taxWrite)
		route.Delete(path+"/{entry}", directory.Destroy).Middleware(taxWrite)
	}
	route.Prefix("/catalog").Group(func(route *routing.Router) {
		route.Get("/products", products.Index).Middleware(adminaccess.RequireAny(adminaccess.ProductsRead)).Name("catalog.products")
		route.Get("/products/new", products.Create).Middleware(adminaccess.RequireAny(adminaccess.ProductsCreate))
		route.Get("/central", centralimports.Index).Middleware(adminaccess.RequireAny(adminaccess.ProductsImport))
		route.Get("/central/{product}/thumbnail", centralimports.Show).Middleware(adminaccess.RequireAny(adminaccess.ProductsImport))
		// Each selected product is a separate POST. Allow one full page per administrator.
		route.Post("/central", centralimports.Store).Middleware(adminaccess.RequireAny(adminaccess.ProductsImport), middleware.ThrottlePerMinute(services.MaxCentralPageSize).WithBucket("central-catalog")).Limits(web.Limits{Body: 4096})
		route.Get("/products/import", products.ImportPage).Middleware(adminaccess.RequireAny(adminaccess.ProductsImport))
		route.Post("/products/import/preview", products.ImportPreview).Middleware(adminaccess.RequireAny(adminaccess.ProductsImport)).Limits(web.Limits{Body: 8 * products.ImportLimit})
		route.Post("/products/import", products.ImportStore).Middleware(adminaccess.RequireAny(adminaccess.ProductsImport)).Limits(web.Limits{Body: 8 * products.ImportLimit})
		route.Get("/products/import/koala", koalaimports.Create).Middleware(web.MiddlewareFunc(requireKoala), adminaccess.RequireAny(adminaccess.ProductsImport))
		route.Get("/products/import/koala/languages", koalaimports.Texts{}.Index).Middleware(web.MiddlewareFunc(requireKoala), adminaccess.RequireAny(adminaccess.ProductsImport))
		route.Post("/products/import/koala/texts", koalaimports.Texts{}.Store).Middleware(web.MiddlewareFunc(requireKoala), adminaccess.RequireAny(adminaccess.ProductsImport))
		route.Post("/products/import/koala/brands", koalaimports.Brands).
			Middleware(web.MiddlewareFunc(requireKoala), adminaccess.RequireAny(adminaccess.ProductsImport), middleware.ThrottlePerMinute(8).WithBucket("koala-source-brands"))
		route.Post("/products/import/koala", koalaimports.Store).
			Middleware(web.MiddlewareFunc(requireKoala), adminaccess.RequireAny(adminaccess.ProductsImport), middleware.ThrottlePerMinute(6).WithBucket("koala-source-import"))
		importAccess := adminaccess.RequireAny(adminaccess.ProductsImport, adminaccess.CategoriesWrite, adminaccess.BrandsWrite)
		route.Get("/import/koala", koalaimports.Index).Middleware(web.MiddlewareFunc(requireKoala), importAccess).Name("catalog.koala.imports")
		route.Get("/products/import/jobs", catalogimportjobs.Index).Middleware(importAccess).Name("catalog.import.jobs")
		route.Get("/products/import/jobs/{job}", catalogimportjobs.Show).Middleware(importAccess).Name("catalog.import.jobs.show")
		route.Put("/products/import/jobs/{job}", catalogimportjobs.Update).Middleware(importAccess)
		route.Get("/products/related-candidates", products.Related).Middleware(adminaccess.RequireAny(adminaccess.ProductsRead))
		route.Post("/products", products.Store).Precognitive().Middleware(adminaccess.RequireAny(adminaccess.ProductsCreate))
		batchAccess := adminaccess.RequireAny(adminaccess.ProductsBulk)
		route.Post("/products/bulk", productbatches.Store).Middleware(batchAccess).Limits(web.Limits{Fields: productbatches.FieldLimit})
		route.Get("/products/bulk", productbatches.Show).Middleware(batchAccess)
		route.Put("/products/bulk", productbatches.Update).Middleware(batchAccess).Limits(web.Limits{Fields: productbatches.FieldLimit})
		route.Put("/products/columns", productcolumns.Update).Middleware(adminaccess.RequireAny(adminaccess.ProductsRead))
		route.Get("/products/{product}", products.Edit).Middleware(adminaccess.RequireAny(adminaccess.ProductsRead)).Name("catalog.products.edit")
		route.Put("/products/{product}", products.Update).Precognitive().Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Delete("/products/{product}", products.Destroy).Middleware(adminaccess.RequireAny(adminaccess.ProductsDelete))
		route.Get("/products/{product}/variants", productvariants.Index).Middleware(adminaccess.RequireAny(adminaccess.ProductsRead)).Name("catalog.variants")
		route.Get("/products/{product}/variants/new", productvariants.Create).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite), adminaccess.RequireAny(adminaccess.VariantsCreate))
		route.Get("/products/{product}/variants/{variant}", productvariants.Edit).Middleware(adminaccess.RequireAny(adminaccess.ProductsRead))
		route.Post("/products/{product}/variants", productvariants.Store).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite), adminaccess.RequireAny(adminaccess.VariantsCreate))
		route.Put("/products/{product}/variants/{variant}", productvariants.Update).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Delete("/products/{product}/variants/{variant}", productvariants.Destroy).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite), adminaccess.RequireAny(adminaccess.VariantsDelete))
		attributeRead := adminaccess.RequireAny(adminaccess.ProductsRead)
		attributeWrite := adminaccess.RequireAny(adminaccess.ProductsWrite)
		route.Get("/customizations", customizations.Redirect).Middleware(attributeRead, web.MiddlewareFunc(requireConfigurator))
		route.Get("/customizations/lists", customizations.Lists).Middleware(attributeRead, web.MiddlewareFunc(requireConfigurator))
		route.Post("/customizations/merges", customizations.MergeLists).Middleware(attributeWrite, web.MiddlewareFunc(requireConfigurator))
		route.Post("/customizations/assignments", customizations.Assign).Middleware(attributeWrite, web.MiddlewareFunc(requireConfigurator))
		route.Post("/customizations/lists", customizations.StoreList).Middleware(attributeWrite, web.MiddlewareFunc(requireConfigurator))
		route.Put("/customizations/lists/{list}", customizations.UpdateList).Middleware(attributeWrite, web.MiddlewareFunc(requireConfigurator))
		route.Get("/customizations/matrix", customizations.Index).Middleware(attributeRead, web.MiddlewareFunc(requireConfigurator))
		for _, d := range []customizations.Directory{customizations.Types, customizations.Positions, customizations.Codes, customizations.Tiers} {
			path := "/customizations/" + string(d)
			route.Get(path, d.Index).Middleware(attributeRead, web.MiddlewareFunc(requireConfigurator))
			route.Post(path, d.Store).Middleware(attributeWrite, web.MiddlewareFunc(requireConfigurator))
			route.Put(path+"/{entry}", d.Update).Middleware(attributeWrite, web.MiddlewareFunc(requireConfigurator))
		}
		route.Post("/customizations/combinations", customizations.StoreCombination).Middleware(attributeWrite, web.MiddlewareFunc(requireConfigurator))
		route.Put("/customizations/combinations/{combination}", customizations.UpdateCombination).Middleware(attributeWrite, web.MiddlewareFunc(requireConfigurator))
		route.Get("/products/{product}/customizations", customizations.EditProduct).Middleware(attributeRead, web.MiddlewareFunc(requireConfigurator))
		route.Put("/products/{product}/customizations", customizations.UpdateProduct).Middleware(attributeWrite, web.MiddlewareFunc(requireConfigurator))
		route.Get("/attributes", catalogattributes.Items.Index).Middleware(attributeRead).Name("catalog.attributes")
		route.Get("/attribute-groups", catalogattributes.Groups.Index).Middleware(attributeRead)
		for _, resource := range []struct {
			path      string
			directory catalogattributes.Directory
		}{{"/attributes", catalogattributes.Items}, {"/attribute-groups", catalogattributes.Groups}} {
			route.Get(resource.path+"/new", resource.directory.Create).Middleware(attributeWrite)
			route.Post(resource.path+"/new", resource.directory.Store).Middleware(attributeWrite)
			route.Get(resource.path+"/{entry}", resource.directory.Edit).Middleware(attributeRead)
			route.Put(resource.path+"/{entry}", resource.directory.Update).Middleware(attributeWrite)
			route.Delete(resource.path+"/{entry}", resource.directory.Destroy).Middleware(attributeWrite)
		}
		route.Get("/products/{product}/attributes/new", productattributes.Create).Middleware(attributeWrite)
		route.Post("/products/{product}/attributes/new", productattributes.Store).Middleware(attributeWrite)
		route.Get("/products/{product}/attributes/{attribute}", productattributes.Edit).Middleware(attributeRead)
		route.Put("/products/{product}/attributes/{attribute}", productattributes.Update).Middleware(attributeWrite)
		route.Delete("/products/{product}/attributes/{attribute}", productattributes.Destroy).Middleware(attributeWrite)
		route.Post("/attributes/{kind}", catalogattributes.Store).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Put("/attributes/{kind}/{entry}", catalogattributes.Update).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Delete("/attributes/{kind}/{entry}", catalogattributes.Destroy).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Get("/options", catalogoptions.Index).Middleware(adminaccess.RequireAny(adminaccess.ProductsRead)).Name("catalog.options")
		route.Post("/options", catalogoptions.Store).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Get("/options/{option}", catalogoptions.Edit).Middleware(adminaccess.RequireAny(adminaccess.ProductsRead))
		route.Put("/options/{option}", catalogoptions.Update).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Delete("/options/{option}", catalogoptions.Destroy).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Post("/options/{option}/values", catalogoptionvalues.Store).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Put("/options/{option}/values/{value}", catalogoptionvalues.Update).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Delete("/options/{option}/values/{value}", catalogoptionvalues.Destroy).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Get("/colors", catalogcolors.Index).Middleware(adminaccess.RequireAny(adminaccess.ProductsRead)).Name("catalog.colors")
		route.Put("/colors/{value}", catalogcolors.Update).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Delete("/colors/{value}", catalogcolors.Destroy).Middleware(adminaccess.RequireAny(adminaccess.ProductsWrite))
		route.Get("/references", catalogreferences.Index).Middleware(adminaccess.RequireAny(adminaccess.CategoriesRead, adminaccess.BrandsRead)).Name("catalog.references")
		taxonomyAccess := adminaccess.RequireAny(adminaccess.CategoriesWrite, adminaccess.BrandsWrite)
		route.Get("/references/import/koala", koalataxonomy.Create).Middleware(web.MiddlewareFunc(requireKoala), taxonomyAccess)
		route.Post("/references/import/koala", koalataxonomy.Store).
			Middleware(web.MiddlewareFunc(requireKoala), taxonomyAccess, middleware.ThrottlePerMinute(6).WithBucket("koala-taxonomy"))
		route.Post("/references/{kind}", catalogreferences.Store)
		route.Put("/references/{kind}/{reference}", catalogreferences.Update)
		route.Delete("/references/{kind}/{reference}", catalogreferences.Destroy)
		route.Get("/menu", catalogreferences.StoreMenu{}.Edit).Middleware(adminaccess.RequireAny(adminaccess.CategoriesWrite))
		route.Put("/menu", catalogreferences.StoreMenu{}.Update).Middleware(adminaccess.RequireAny(adminaccess.CategoriesWrite))
		route.Post("/references/import/central-categories", catalogreferences.CategoryTemplate{}.Store).Middleware(adminaccess.RequireAny(adminaccess.CategoriesWrite), middleware.ThrottlePerMinute(6).WithBucket("category-template"))
		for _, directory := range []catalogreferences.Directory{catalogreferences.Categories, catalogreferences.Brands} {
			path := "/" + string(directory)
			route.Get(path, directory.Index)
			route.Get(path+"/new", directory.Create)
			route.Post(path+"/new", directory.Store)
			route.Get(path+"/{reference}", directory.Edit)
			route.Post(path+"/{reference}", directory.Update)
			route.Delete(path+"/{reference}", directory.Destroy)
		}
		route.Get("/customers", customerdirectory.Index).Middleware(adminaccess.RequireAny(adminaccess.CustomersRead)).Name("catalog.customers")
		route.Get("/customers/new", customerdirectory.Create).Middleware(adminaccess.RequireAny(adminaccess.CustomersCreate))
		route.Post("/customers", customerdirectory.Store).Precognitive().Middleware(adminaccess.RequireAny(adminaccess.CustomersCreate))
		route.Get("/customers/{customer}", customerdirectory.Edit).Middleware(adminaccess.RequireAny(adminaccess.CustomersRead)).Name("catalog.customers.edit")
		route.Put("/customers/{customer}", customerdirectory.Update).Precognitive().Middleware(adminaccess.RequireAny(adminaccess.CustomersWrite))
		route.Get("/customers/{customer}/addresses/new", customerdirectory.Address).Middleware(adminaccess.RequireAny(adminaccess.CustomersWrite))
		route.Get("/customers/{customer}/addresses/{address}", customerdirectory.Address).Middleware(adminaccess.RequireAny(adminaccess.CustomersRead))
		route.Post("/customers/{customer}/addresses", customerdirectory.StoreAddress).Precognitive().Middleware(adminaccess.RequireAny(adminaccess.CustomersWrite))
		route.Put("/customers/{customer}/addresses/{address}", customerdirectory.UpdateAddress).Precognitive().Middleware(adminaccess.RequireAny(adminaccess.CustomersWrite))
		route.Delete("/customers/{customer}/addresses/{address}", customerdirectory.DeleteAddress).Middleware(adminaccess.RequireAny(adminaccess.CustomersWrite))
		route.Put("/customers/{customer}/billing", customerdirectory.UpdateBilling).Middleware(adminaccess.RequireAny(adminaccess.CustomersWrite))
		route.Delete("/customers/{customer}/billing", customerdirectory.DeleteBilling).Middleware(adminaccess.RequireAny(adminaccess.CustomersWrite))
		route.Post("/customers/{customer}/impersonate", customeraccess.Store).Middleware(adminaccess.RequireAny(adminaccess.CustomersActAs))
		route.Post("/customers/{customer}/access", customerdirectory.Revoke).Middleware(adminaccess.RequireAny(adminaccess.CustomersRecovery))
		route.Get("/customers/{customer}/recovery", customerdirectory.CreateRecovery).
			Middleware(adminaccess.RequireAny(adminaccess.CustomersRecovery))
		route.Post("/customers/{customer}/recovery", customerdirectory.StoreRecovery).
			Middleware(adminaccess.RequireAny(adminaccess.CustomersRecovery))
		route.Get("/customer-groups", customergroups.Index).Middleware(adminaccess.RequireAny(adminaccess.GroupsRead)).Name("catalog.customer-groups")
		route.Get("/customer-groups/new", customergroups.Create).Middleware(adminaccess.RequireAny(adminaccess.GroupsWrite))
		route.Post("/customer-groups/new", customergroups.StoreFromEditor).Middleware(adminaccess.RequireAny(adminaccess.GroupsWrite))
		route.Post("/customer-groups", customergroups.Store).Middleware(adminaccess.RequireAny(adminaccess.GroupsWrite))
		route.Get("/customer-groups/{group}", customergroups.Edit).Middleware(adminaccess.RequireAny(adminaccess.GroupsRead))
		route.Post("/customer-groups/{group}", customergroups.UpdateFromEditor).Middleware(adminaccess.RequireAny(adminaccess.GroupsWrite))
		route.Post("/customer-groups/{group}/delete", customergroups.Destroy).Middleware(adminaccess.RequireAny(adminaccess.GroupsWrite))
		route.Put("/customer-groups/{group}", customergroups.Update).Middleware(adminaccess.RequireAny(adminaccess.GroupsWrite))
		route.Get("/coupons", coupons.Index).Middleware(adminaccess.RequireAny(adminaccess.PromotionsRead)).Name("catalog.coupons")
		route.Post("/coupons", coupons.Store).Middleware(adminaccess.RequireAny(adminaccess.PromotionsWrite))
		route.Put("/coupons/{coupon}", coupons.Update).Middleware(adminaccess.RequireAny(adminaccess.PromotionsWrite))
		route.Get("/checkout-methods", checkoutmethods.Index).Middleware(adminaccess.RequireAny(adminaccess.SettingsRead), adminaccess.RequireAny(adminaccess.ShippingRead), adminaccess.RequireAny(adminaccess.PaymentMethodsRead)).Name("catalog.checkout-methods")
		route.Post("/checkout-methods", checkoutmethods.Store).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite), adminaccess.RequireAny(adminaccess.ShippingWrite), adminaccess.RequireAny(adminaccess.PaymentMethodsWrite))
		route.Put("/checkout-methods/settings", checkoutmethods.UpdateSettings).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite))
		route.Put("/checkout-methods/{method}", checkoutmethods.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite), adminaccess.RequireAny(adminaccess.ShippingWrite), adminaccess.RequireAny(adminaccess.PaymentMethodsWrite))
		route.Delete("/checkout-methods/{method}", checkoutmethods.Destroy).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite), adminaccess.RequireAny(adminaccess.ShippingWrite), adminaccess.RequireAny(adminaccess.PaymentMethodsWrite))
		route.Prefix("/taxes").Group(func(route *routing.Router) {
			route.Get("/", taxes.Index).Middleware(adminaccess.RequireAny(adminaccess.TaxesRead)).Name("catalog.taxes")
			route.Put("/settings", taxes.UpdateSettings).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Put("/charge-classes", taxes.UpdateChargeClasses).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Post("/rates", taxes.StoreRate).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Put("/rates/{rate}", taxes.UpdateRate).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Delete("/rates/{rate}", taxes.DestroyRate).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Post("/classes", taxes.StoreClass).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Put("/classes/{class}", taxes.UpdateClass).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Delete("/classes/{class}", taxes.DestroyClass).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Post("/rules", taxes.StoreRule).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Delete("/rules/{rule}", taxes.DestroyRule).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Post("/zones", taxes.StoreZone).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Put("/zones/{zone}", taxes.UpdateZone).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
			route.Delete("/zones/{zone}", taxes.DestroyZone).Middleware(adminaccess.RequireAny(adminaccess.TaxesWrite))
		})

	})
}
