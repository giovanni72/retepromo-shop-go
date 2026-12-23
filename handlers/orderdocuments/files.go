package orderdocuments

import (
	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/documents"
	"app/support/media"
	"app/support/operationlog"
	"bytes"
	"context"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"
	"io"
	"path"
	"strings"
)

var files = db.Table("shop_order_documents")

type File struct {
	ID       int64  `json:"id"`
	Revision int64  `json:"revision"`
	Kind     string `json:"kind"`
	Filename string `json:"filename"`
	Shared   bool   `json:"shared"`
	Author   string `json:"author,omitempty"`
}

func (a access) visible(order checkout.Order) *db.Query {
	q := files.WhereEq("order_id", order.ID)
	if a != Admin {
		q = q.WhereEq("shared", true).WhereEq("revision", order.CommercialRevision)
	}
	return q
}
func (a access) List(ctx context.Context, order checkout.Order) ([]File, error) {
	columns := []string{"id", "revision", "kind", "filename", "shared"}
	if a == Admin {
		columns = append(columns, "author")
	}
	return a.visible(order).Select(columns...).OrderByDesc("id").Get[File](ctx)
}
func (a access) Show(r *web.Request) *web.Response {
	order, err := a.order(r)
	if err != nil {
		return web.Fail(err)
	}
	if order.ID == 0 {
		return web.Abort(404)
	}
	id, err := r.PathInt("document")
	if err != nil {
		return web.Fail(err)
	}
	file, err := a.visible(order).Select("filename", "content").Find[struct {
		Filename string
		Content  []byte
	}](r, id)
	if err != nil {
		return web.Fail(err)
	}
	return documents.Attachment(file.Filename, file.Content)
}

func Store(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[struct {
		Revision *int64      `json:"revision"`
		Kind     string      `json:"kind"`
		Shared   bool        `json:"shared"`
		File     *web.Upload `json:"file"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Revision == nil || (form.Kind != "invoice" && form.Kind != "delivery" && form.Kind != "other") {
		return web.Invalid("file", lang.Get(r, "Check the document type and revision."))
	}
	file := form.File
	invalid := func() *web.Response { return web.Invalid("file", lang.Get(r, "Select a valid PDF up to 10 MB.")) }
	if file == nil || file.Size < 1 || file.Size > media.MaxDocumentBytes || !strings.EqualFold(path.Ext(file.Name), ".pdf") || media.CheckFileName(r, file.Name) != nil {
		return invalid()
	}
	src, err := file.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, media.MaxDocumentBytes+1))
	if err != nil {
		return web.Fail(err)
	}
	if int64(len(data)) != file.Size || !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")) {
		return invalid()
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.OrdersWrite); err != nil {
			return err
		}
		order, err := checkout.Orders.LockForUpdate().Find[checkout.Order](ctx, id)
		if err != nil {
			return err
		}
		if order.CommercialRevision != *form.Revision {
			return catalog.Invalid("file", lang.Get(r, "Order changed. Reload the page."))
		}
		return files.Insert(ctx, db.Values{"order_id": id, "revision": *form.Revision, "kind": form.Kind, "shared": form.Shared, "filename": file.Name, "content": data, "author": models.CurrentUser(r).Name})
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("orders.show", "order", id)
}

func Destroy(r *web.Request) *web.Response {
	order, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	id, err := r.PathInt("document")
	if err != nil {
		return web.Fail(err)
	}
	count, err := operationlog.DeleteOne(r, files.WhereEq("id", id).WhereEq("order_id", order))
	if err != nil {
		return web.Fail(err)
	}
	if count == 0 {
		return web.Abort(404)
	}
	return web.RedirectRoute("orders.show", "order", order)
}
