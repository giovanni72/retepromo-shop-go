package documents

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/internal/shopdoc"
	"app/support/media"
	"app/support/storecontent"
)

// Limit concurrent font subsetting and page buffers per shop process.
var renders = make(chan struct{}, 1)

// A document uses the issuing store's identity. Never fetch arbitrary product URLs.
func Download(r *web.Request, doc shopdoc.Document, filename string) *web.Response {
	store, err := storecontent.LoadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}
	identify(&doc, store)
	if doc.Store == "" {
		doc.Store = config.From(r).App.Name
	}
	if store.LogoMediaID != nil {
		doc.Logo = thumbnail(r, *store.LogoMediaID)
	}
	if doc.Reference == "" {
		doc.Reference = time.Now().Format("02/01/2006")
	}
	select {
	case renders <- struct{}{}:
		defer func() { <-renders }()
	case <-r.Done():
		return web.Abort(503)
	}
	data, err := doc.PDF()
	if err != nil {
		return web.Fail(err)
	}
	return Attachment(filename, data)
}

func Attachment(filename string, data []byte) *web.Response {
	return web.Attachment(filename, bytes.NewReader(data)).WithHeader("Cache-Control", "private, no-store").WithHeader("X-Content-Type-Options", "nosniff")
}

func identify(doc *shopdoc.Document, s storecontent.Identity) {
	doc.Store = s.Name
	parts := []string{}
	for _, v := range []string{s.LegalName, s.Address, strings.TrimSpace(s.PostalCode + " " + s.City), s.Region, s.Country, s.ContactEmail, s.Phone} {
		if v != "" && v != s.Name {
			parts = append(parts, v)
		}
	}
	doc.Contact = strings.Join(parts, "  ·  ")
}

func ProductImage(ctx context.Context, path string) []byte {
	var id int64
	if _, err := fmt.Sscanf(path, "/catalog-media/%d/original", &id); err != nil || id < 1 || path != fmt.Sprintf("/catalog-media/%d/original", id) {
		return nil
	}
	return thumbnail(ctx, id)
}

func thumbnail(ctx context.Context, id int64) []byte {
	f, err := media.Images.WhereNull("trashed_at").WhereEq("purging", false).Find[media.File](ctx, id)
	if err != nil {
		return nil
	}
	s, err := storage.Use(media.Disk).ReadStream(ctx, f.Thumbnail())
	if err != nil {
		return nil
	}
	defer s.Close()
	return flatten(s)
}

func flatten(src io.Reader) []byte {
	img, err := png.Decode(io.LimitReader(src, 1<<20))
	if err != nil {
		return nil
	}
	canvas := image.NewRGBA(img.Bounds())
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(canvas, canvas.Bounds(), img, image.Point{}, draw.Over)
	var buf bytes.Buffer
	if jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: 90}) != nil {
		return nil
	}
	return buf.Bytes()
}
