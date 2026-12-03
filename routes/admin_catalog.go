package routes

import (
	"go.laravel.com/routing"

	"app/handlers/admin/catalogoptions"
	"app/handlers/admin/catalogoptionvalues"
	"app/handlers/admin/catalogreferences"
	"app/handlers/admin/products"
	"app/handlers/admin/productvariants"
)

func adminCatalog(route *routing.Router) {
	route.Prefix("/catalog").Group(func(route *routing.Router) {
		route.Get("/products", products.Index).Name("catalog.products")
		route.Get("/products/new", products.Create)
		route.Post("/products", products.Store)
		route.Get("/products/{product}", products.Edit).Name("catalog.products.edit")
		route.Put("/products/{product}", products.Update)
		route.Delete("/products/{product}", products.Destroy)
		route.Get("/products/{product}/variants", productvariants.Index).Name("catalog.variants")
		route.Post("/products/{product}/variants", productvariants.Store)
		route.Put("/products/{product}/variants/{variant}", productvariants.Update)
		route.Delete("/products/{product}/variants/{variant}", productvariants.Destroy)
		route.Get("/options", catalogoptions.Index).Name("catalog.options")
		route.Post("/options", catalogoptions.Store)
		route.Post("/options/{option}/values", catalogoptionvalues.Store)
		route.Get("/references", catalogreferences.Index).Name("catalog.references")
		route.Post("/references/{kind}", catalogreferences.Store)
	})
}
