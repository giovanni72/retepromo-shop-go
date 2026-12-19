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
