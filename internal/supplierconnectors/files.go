package supplierconnectors

import (
	"app/internal/supplierconnectors/koala"
	"bytes"
	"context"
	"errors"
	"golang.org/x/image/bmp"
	"image/png"
	"net/http"
	"strings"
)

type FileRequest struct {
	Brand           string
	Page            int
	Supplier, Image string
	Access          Probe
	Catalog         bool
}

func SupplierFile(ctx context.Context, in FileRequest) ([]byte, error) {
	if in.Image == "" && in.Supplier == in.Access.Supplier {
		return remoteFeed(ctx, in)
	}
	if !koala.ImageURL(in.Supplier, in.Image) {
		return nil, errors.New("Immagine fornitore non valida")
	}
	if in.Supplier == "socim" {
		return socimImage(ctx, in)
	}
	if in.Supplier == "imaco" && strings.HasSuffix(strings.ToLower(in.Image), ".bmp") {
		b, e := downloadSupplierHTTPS(ctx, in.Image, false)
		if e != nil {
			return nil, e
		}
		switch http.DetectContentType(b) {
		case "image/jpeg", "image/png", "image/webp":
			return b, nil
		}
		cfg, e := bmp.DecodeConfig(bytes.NewReader(b))
		if e != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Height > 8192 || cfg.Width > 8192 || cfg.Width*cfg.Height > 16000000 {
			return nil, errors.New("Dimensioni BMP non valide")
		}
		img, e := bmp.Decode(bytes.NewReader(b))
		if e != nil {
			return nil, e
		}
		var out bytes.Buffer
		if e = png.Encode(&out, img); e != nil {
			return nil, e
		}
		return out.Bytes(), nil
	}
	return downloadSupplierHTTPS(ctx, in.Image, true)
}
