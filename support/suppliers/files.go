package suppliers

import (
	sc "app/internal/supplierconnectors"
	"app/internal/supplierconnectors/koala"
	"app/services"
	"context"
	"errors"
	"go.laravel.com/db"
)

type fileClient interface {
	SupplierFile(context.Context, sc.FileRequest) ([]byte, error)
}

func SupplierImage(ctx context.Context, id, path string) ([]byte, error) {
	client, ok := services.From(ctx).Suppliers.(fileClient)
	if !ok || !Enabled(ctx) || !koala.ImageURL(id, path) {
		return nil, errors.New("Immagine non disponibile")
	}
	if id == "socim" {
		return remoteFile(ctx, id, sc.FileRequest{Image: path})
	}
	active, e := Sources.WhereEq("id", id).WhereEq("active", true).Exists(ctx)
	if e != nil || !active {
		return nil, errors.New("Fornitore non attivo")
	}
	return client.SupplierFile(ctx, sc.FileRequest{Supplier: id, Image: path})
}

func remoteFile(ctx context.Context, id string, request sc.FileRequest) ([]byte, error) {
	svc := services.From(ctx)
	client, ok := svc.Suppliers.(fileClient)
	remote, known := koala.Remotes[id]
	bad := errors.New("Verifica connessione e credenziali del fornitore")
	if !ok || !known || !Enabled(ctx) {
		return nil, bad
	}
	card, e := Sources.WhereEq("id", id).WhereEq("active", true).SelectRaw("connections, vault, catalog_secret").First[struct {
		Connections   db.JSON[sc.Config]
		Vault         db.JSON[map[string]string]
		CatalogSecret string
	}](ctx)
	channel := koala.Channel(id)
	if id == "promit" && request.Catalog {
		remote.Keys = []string{"prices"}
	}
	if id == "socim" && request.Image != "" {
		channel = "portal"
		remote.Endpoint = sc.SocimPortal
		remote.Keys = sc.Fields(id, channel)
	}
	if e != nil || card.Connections.V.Endpoint(channel) != remote.Endpoint {
		return nil, bad
	}
	p := sc.Probe{Supplier: id, Channel: channel, Endpoint: remote.Endpoint, Credentials: map[string]string{}}
	for _, k := range remote.Keys {
		enc := card.Vault.V[k]
		if k == "catalog" {
			enc = card.CatalogSecret
		}
		if enc == "" || svc.SupplierKey == nil {
			return nil, bad
		}
		v, e := svc.SupplierKey.DecryptString(enc)
		if e != nil || v == "" {
			return nil, bad
		}
		p.Credentials[k] = v
	}
	if id == "basic" && !request.Catalog {
		// Reserve the entire hour even when the remote API subsequently fails.
		n, e := Sources.WhereEq("id", id).WhereRaw("coalesce((checks->'availability'->>'at')::timestamptz,'epoch')<=now()-interval '60 minutes'").Update(ctx, db.Values{"checks": db.Raw(`checks||jsonb_build_object('availability',jsonb_build_object('at',now(),'status','reserved'))`)})
		if e != nil {
			return nil, e
		}
		if n != 1 {
			return nil, errors.New("Basic consente una richiesta di disponibilità ogni 60 minuti")
		}
	}
	request.Supplier, request.Access = id, p
	return client.SupplierFile(ctx, request)
}

func SiggiCSV(ctx context.Context) ([]byte, error) { return remoteFile(ctx, "siggi", sc.FileRequest{}) }

func TopTexPage(ctx context.Context, brand string, page int) ([]byte, error) {
	return remoteFile(ctx, "toptex", sc.FileRequest{Brand: brand, Page: page})
}
