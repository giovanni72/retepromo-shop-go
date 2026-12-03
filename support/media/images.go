package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"

	"go.laravel.com/storage"
	"go.laravel.com/web"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const MaxBytes = 8 << 20
const maxPixels = 16_000_000
const thumbnailSize = 320

var imageSlots = make(chan struct{}, 2)

func Inspect(ctx context.Context, upload *web.Upload) (File, []byte, error) {
	file, err := upload.Open()
	if err != nil {
		return File{}, nil, err
	}
	defer file.Close()

	select {
	case imageSlots <- struct{}{}:
		defer func() { <-imageSlots }()
	case <-ctx.Done():
		return File{}, nil, ctx.Err()
	}
	info, format, err := image.DecodeConfig(file)
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") || info.Width < 1 || info.Height < 1 || info.Width > maxPixels/info.Height {
		return File{}, nil, errors.New("invalid image format or dimensions")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return File{}, nil, err
	}
	pixels, _, err := image.Decode(file)
	if err != nil {
		return File{}, nil, err
	}
	width, height := info.Width, info.Height
	if longest := max(width, height); longest > thumbnailSize {
		width = max(1, width*thumbnailSize/longest)
		height = max(1, height*thumbnailSize/longest)
	}
	thumbnail := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(thumbnail, thumbnail.Bounds(), pixels, pixels.Bounds(), draw.Src, nil)
	var data bytes.Buffer
	if err := png.Encode(&data, thumbnail); err != nil {
		return File{}, nil, err
	}
	return File{Width: info.Width, Height: info.Height, ByteSize: upload.Size, ContentType: "image/" + format}, data.Bytes(), nil
}

func (f File) Original() string {
	return f.StorageKey + "/original"
}

func (f File) Thumbnail() string {
	return f.StorageKey + "/thumbnail.png"
}

func (f File) DeleteContent(ctx context.Context) error {
	return storage.Use(Disk).DeleteDirectory(ctx, f.StorageKey)
}
