package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"

	"go.laravel.com/storage"
	"go.laravel.com/web"
	"golang.org/x/image/draw"
)

const AdminAvatarMaxBytes = 2 << 20

func AvatarPNG(ctx context.Context, upload *web.Upload) ([]byte, error) {
	if upload == nil || upload.Size < 1 || upload.Size > AdminAvatarMaxBytes {
		return nil, errors.New("invalid avatar size")
	}
	file, err := upload.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return avatarPNG(ctx, file)
}

func AvatarFromFile(ctx context.Context, file File) ([]byte, error) {
	if file.ByteSize < 1 || file.ByteSize > AdminAvatarMaxBytes || file.Width > 4096 || file.Height > 4096 {
		return nil, errors.New("invalid avatar size")
	}
	original, err := storage.Use(Disk).ReadStream(ctx, file.Original())
	if err != nil {
		return nil, err
	}
	defer original.Close()
	if original.Size < 1 || original.Size > AdminAvatarMaxBytes {
		return nil, errors.New("invalid avatar size")
	}
	return avatarPNG(ctx, original)
}

func avatarPNG(ctx context.Context, file io.ReadSeeker) ([]byte, error) {
	select {
	case imageSlots <- struct{}{}:
		defer func() { <-imageSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	pixels, _, _, err := decodeImage(file, 4096)
	if err != nil {
		return nil, err
	}
	bounds := pixels.Bounds()
	edge := min(bounds.Dx(), bounds.Dy())
	x := bounds.Min.X + (bounds.Dx()-edge)/2
	y := bounds.Min.Y + (bounds.Dy()-edge)/2
	square := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	draw.ApproxBiLinear.Scale(square, square.Bounds(), pixels, image.Rect(x, y, x+edge, y+edge), draw.Src, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, square); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
