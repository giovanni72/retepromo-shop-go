package suppliers

import (
	sc "app/internal/supplierconnectors"
	"app/internal/supplierconnectors/gor"
	"app/services"
	"context"
	"errors"
	"fmt"
	"go.laravel.com/db"
)

type gorClient interface {
	Gor(context.Context, sc.GorRequest) ([]byte, error)
}

func GorFile(ctx context.Context, id, image string) ([]byte, error) {
	svc := services.From(ctx)
	client, ok := svc.Suppliers.(gorClient)
	bad := errors.New("Verifica connessione e credenziali Roly o Stamina")
	if !ok || !Enabled(ctx) || !gor.Supported(id) {
		return nil, bad
	}
	card, e := Sources.WhereEq("id", id).WhereEq("active", true).SelectRaw("connections, vault").First[struct {
		Connections db.JSON[sc.Config]
		Vault       db.JSON[map[string]string]
	}](ctx)
	if e != nil {
		return nil, bad
	}
	p := sc.Probe{Supplier: id, Channel: "api", Endpoint: card.Connections.V.API, Credentials: map[string]string{}}
	if image == "" {
		if p.Endpoint != gor.Lookup(id).Endpoint || svc.SupplierKey == nil {
			return nil, bad
		}
		for _, k := range []string{"api_user", "api_password"} {
			v, e := svc.SupplierKey.DecryptString(card.Vault.V[k])
			if e != nil || v == "" {
				return nil, bad
			}
			p.Credentials[k] = v
		}
	} else if !gor.ImageURL(image) {
		return nil, bad
	}
	return client.Gor(ctx, sc.GorRequest{Access: p, Image: image})
}
func (r Run) gorCatalog(ctx context.Context) error {
	src, e := r.input(ctx)
	if e != nil {
		return e
	}
	c, e := gor.List(r.Supplier, src)
	if e != nil {
		return e
	}
	brand := gor.Lookup(r.Supplier).Brand
	brands := map[string]string{}
	for code := range c.Products {
		brands[code] = brand
	}
	return r.storeCatalog(ctx, brand, brands, c.Products, fmt.Sprintf(" · %d righe outlet escluse", c.Outlet))
}
