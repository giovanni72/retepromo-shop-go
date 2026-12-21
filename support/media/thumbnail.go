package media

import (
	"context"
	"io"

	"go.laravel.com/storage"
)

const thumbnailLimit = 1 << 20

// ReadThumbnail returns the PNG rendition of a live image, or nil when it is unavailable.
func ReadThumbnail(ctx context.Context, id int64) []byte {
	file, err := Images.WhereNull("trashed_at").WhereEq("purging", false).Find[File](ctx, id)
	if err != nil {
		return nil
	}
	return file.readThumbnail(ctx)
}

func (file File) readThumbnail(ctx context.Context) []byte {
	stream, err := storage.Use(Disk).ReadStream(ctx, file.Thumbnail())
	if err != nil {
		return nil
	}
	defer stream.Close()
	data, err := io.ReadAll(io.LimitReader(stream, thumbnailLimit+1))
	if err != nil || len(data) > thumbnailLimit {
		return nil
	}
	return data
}

// ReadEmailLogo keeps up to three pixels per CSS pixel at the maximum logo width.
func ReadEmailLogo(ctx context.Context, id int64) []byte {
	file, err := Images.WhereNull("trashed_at").WhereEq("purging", false).Find[File](ctx, id)
	if err != nil {
		return nil
	}
	if data := file.emailLogo(ctx); data != nil {
		return data
	}
	return file.readThumbnail(ctx)
}

func (f File) emailLogo(ctx context.Context) []byte {
	select {
	case imageSlots <- struct{}{}:
		defer func() { <-imageSlots }()
	case <-ctx.Done():
		return nil
	}
	stream, err := storage.Use(Disk).ReadStream(ctx, f.Original())
	if err != nil {
		return nil
	}
	defer stream.Close()
	if stream.Size < 1 || stream.Size > MaxBytes {
		return nil
	}
	pixels, _, _, err := decodeImage(stream, 0)
	if err != nil {
		return nil
	}
	for _, edge := range []int{720, 480} {
		data, err := resize(pixels, edge, "png")
		if err == nil && len(data) <= thumbnailLimit {
			return data
		}
	}
	return nil
}
