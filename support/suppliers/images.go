package suppliers

import (
	"app/internal/supplierconnectors/camac"
	"app/internal/supplierconnectors/gor"
	"app/internal/supplierconnectors/koala"
	"app/support/media"
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"
	"io"
	"path"
	"slices"
)

func (r Run) attach(ctx context.Context, item Item, next *State) error {
	var failure error
	seen := map[string]*int64{}
	get := func(src string) *int64 {
		if src == "" {
			return nil
		}
		if existing, ok := seen[src]; ok {
			return existing
		}
		seen[src] = nil
		id, err := r.image(ctx, src)
		if err != nil {
			failure = err
			return nil
		}
		seen[src] = &id
		return &id
	}
	p := item.Data.V
	replace := r.direct() && r.Operation == "images"
	if replace && len(p.Images) > 0 {
		next.Media = nil
		next.Key = nil
		next.Gallery = []string{}
	}
	for i, src := range p.Images {
		if i == 0 {
			if next.Media == nil && next.Key == nil {
				next.Media = get(src)
			}
			continue
		}
		if len(next.Gallery) >= 12 {
			break
		}
		if id := get(src); id != nil {
			key := fmt.Sprintf("media:%d", *id)
			if !slices.Contains(next.Gallery, key) && (next.Media == nil || *id != *next.Media) {
				next.Gallery = append(next.Gallery, key)
			}
		}
	}
	for _, v := range p.Variants {
		if a, ok := next.Variants[v.SKU]; ok && v.Image != "" && (replace || a.Media == nil && a.Key == nil) {
			a.Key = nil
			a.Media = get(v.Image)
			next.Variants[v.SKU] = a
		}
	}
	return failure
}
func (r Run) image(ctx context.Context, src string) (int64, error) {
	receipts := db.Table("supplier_images")
	id, err := receipts.WhereEq("supplier", r.Supplier).WhereEq("path", src).WhereIn("media_id", media.Files.WhereNull("trashed_at").Select("id")).Value[int64](ctx, "media_id")
	if !errors.Is(err, sql.ErrNoRows) && (err != nil || !r.direct() || r.Operation != "images") {
		return id, err
	}
	var data []byte
	folderName := "Camac"
	if srcInfo, ok := koala.Sources[r.Supplier]; ok {
		folderName = srcInfo.Name
		data, err = SupplierImage(ctx, r.Supplier, src)
	} else if gor.Supported(r.Supplier) {
		folderName = gor.Lookup(r.Supplier).Brand
		data, err = GorFile(ctx, r.Supplier, src)
	} else if r.Supplier == "innova" {
		folderName = "Innova"
		data, err = InnovaFile(ctx, "image", src)
	} else {
		data, err = r.fetch(ctx, camac.Request{Operation: "image", Path: src})
	}
	if err != nil {
		return 0, err
	}
	if id > 0 {
		original, e := media.Files.Find[media.File](ctx, id)
		if e != nil {
			return 0, e
		}
		stream, e := storage.Use(media.Disk).ReadStream(ctx, original.Original())
		if e == nil {
			stored, e := io.ReadAll(io.LimitReader(stream, int64(len(data))+1))
			stream.Close()
			if e == nil && bytes.Equal(stored, data) {
				return id, nil
			}
		}
	}
	file, copies, err := media.InspectImage(ctx, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return 0, err
	}
	err = db.Transaction(ctx, func(tx context.Context) error {
		if _, err := media.Folders.InsertOrIgnore(tx, db.Values{"parent_id": media.RootFolder, "name": folderName}); err != nil {
			return err
		}
		folder, err := media.Folders.WhereEq("parent_id", media.RootFolder).WhereRaw("lower(name)=lower(?)", folderName).Value[int64](tx, "id")
		if err != nil {
			return err
		}
		file.Name, file.FolderID, file.StorageKey, file.CreatedAt = path.Base(src), folder, rand.Text(), date.Now(tx)
		if err = file.Register(tx, bytes.NewReader(data), copies); err != nil {
			return err
		}
		_, err = receipts.Upsert(tx, []db.Values{{"supplier": r.Supplier, "path": src, "media_id": file.ID}}, []string{"supplier", "path"}, []string{"media_id"})
		return err
	})
	if err != nil {
		return 0, errors.Join(err, file.RemoveUnregistered(ctx))
	}
	return file.ID, nil
}
