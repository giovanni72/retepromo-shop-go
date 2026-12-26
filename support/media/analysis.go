package media

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"

	"go.laravel.com/db"
	"go.laravel.com/storage"
	"golang.org/x/image/draw"
)

// AnalysisPhoto never resolves a user-provided URL. Shared photos require
// a grant on this exact product in the current shop.
func AnalysisPhoto(ctx context.Context, ref Reference, archive SharedArchive, productID int64) []byte {
	select {
	case imageSlots <- struct{}{}:
		defer func() { <-imageSlots }()
	case <-ctx.Done():
		return nil
	}
	if ref.MediaID != nil {
		f, err := Images.WhereNull("trashed_at").WhereEq("purging", false).Find[File](ctx, *ref.MediaID)
		if err != nil || !f.IsImage() {
			return nil
		}
		stream, err := storage.Use(Disk).ReadStream(ctx, f.Original())
		if err != nil {
			return nil
		}
		defer stream.Close()
		return photoJPEG(stream, stream.Size)
	}
	hash := SharedHash(ref.Value())
	if archive.Root == "" || hash == "" {
		return nil
	}
	granted, err := db.Table("catalog_image_grants").WhereEq("product_id", productID).WhereEq("digest", hash).Exists(ctx)
	if err != nil || !granted {
		return nil
	}
	root, err := os.OpenRoot(archive.Root)
	if err != nil {
		return nil
	}
	defer root.Close()
	file, err := root.Open(filepath.Join("v1", hash[:2], hash, "original"))
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	return photoJPEG(file, info.Size())
}

func photoJPEG(file io.ReadSeeker, size int64) []byte {
	if size < 1 || size > MaxBytes {
		return nil
	}
	src, cfg, _, err := decodeImage(file, 0)
	if err != nil {
		return nil
	}
	w, h := dimensions(cfg.Width, cfg.Height, 512)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(out, out.Bounds(), src, src.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	for _, quality := range []int{84, 62} {
		buf.Reset()
		if jpeg.Encode(&buf, out, &jpeg.Options{Quality: quality}) == nil && buf.Len() <= 192<<10 {
			return buf.Bytes()
		}
	}
	return nil
}
