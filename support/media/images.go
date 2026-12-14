package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/storage"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const MaxBytes = 8 << 20
const maxPixels = 16_000_000
const thumbnailSize = 320

var imageSlots = make(chan struct{}, 2)

func InspectImage(ctx context.Context, file io.ReadSeeker, size int64) (File, Copies, error) {
	if size < 1 || size > MaxBytes {
		return File{}, Copies{}, errors.New("invalid image size")
	}
	select {
	case imageSlots <- struct{}{}:
		defer func() { <-imageSlots }()
	case <-ctx.Done():
		return File{}, Copies{}, ctx.Err()
	}
	pixels, info, format, err := decodeImage(file, 0)
	if err != nil {
		return File{}, Copies{}, err
	}
	f := File{Width: info.Width, Height: info.Height, ByteSize: size, ContentType: "image/" + format, ResponsiveFormat: "png"}
	if alpha, ok := pixels.(interface{ Opaque() bool }); ok && alpha.Opaque() {
		f.ResponsiveFormat = "jpeg"
	}
	thumb, err := resize(pixels, thumbnailSize, "png")
	if err != nil {
		return File{}, Copies{}, err
	}
	copies := Copies{thumbnail: thumb, profiles: map[string][]byte{}}
	for _, profile := range responsiveProfiles {
		if err := ctx.Err(); err != nil {
			return File{}, Copies{}, err
		}
		if max(f.Width, f.Height) <= profile.edge {
			continue
		}
		copy, err := resize(pixels, profile.edge, f.ResponsiveFormat)
		if err != nil {
			return File{}, Copies{}, err
		}
		copies.profiles[profile.name] = copy
	}
	return f, copies, nil
}

func decodeImage(file io.ReadSeeker, maxEdge int) (image.Image, image.Config, string, error) {
	info, format, err := image.DecodeConfig(file)
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") ||
		info.Width < 1 || info.Height < 1 || info.Width > maxPixels/info.Height ||
		(maxEdge > 0 && max(info.Width, info.Height) > maxEdge) {
		return nil, image.Config{}, "", errors.New("invalid image format or dimensions")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, image.Config{}, "", err
	}
	pixels, _, err := image.Decode(file)
	return pixels, info, format, err
}

func resize(pixels image.Image, edge int, format string) ([]byte, error) {
	width, height := dimensions(pixels.Bounds().Dx(), pixels.Bounds().Dy(), edge)
	resized := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(resized, resized.Bounds(), pixels, pixels.Bounds(), draw.Src, nil)
	var data bytes.Buffer
	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&data, resized, &jpeg.Options{Quality: 82})
	} else {
		err = png.Encode(&data, resized)
	}
	return data.Bytes(), err
}

type Copies struct {
	thumbnail []byte
	profiles  map[string][]byte
}

func (copies Copies) ThumbnailBytes() []byte { return bytes.Clone(copies.thumbnail) }

func (f File) Original() string {
	return f.StorageKey + "/original"
}

func (f File) Thumbnail() string {
	return f.StorageKey + "/thumbnail.png"
}

func (f File) DeleteContent(ctx context.Context) error {
	return storage.Use(Disk).DeleteDirectory(ctx, f.StorageKey)
}

func (f File) RemoveUnregistered(ctx context.Context) error {
	if f.StorageKey == "" {
		return nil
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return db.Transaction(db.Writer(cleanup), func(ctx context.Context) error {
		if err := lockStorageKey(ctx, f.StorageKey); err != nil {
			return err
		}
		registered, err := allFiles.WhereEq("storage_key", f.StorageKey).Exists(ctx)
		if err != nil || registered {
			return err
		}
		return f.DeleteContent(ctx)
	})
}

func (f *File) Register(ctx context.Context, original io.Reader, copies Copies) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := lockStorageKey(ctx, f.StorageKey); err != nil {
			return err
		}
		registered, err := allFiles.WhereEq("storage_key", f.StorageKey).Exists(ctx)
		if err != nil {
			return err
		}
		if registered {
			return errors.New("chiave dello storage media già registrata")
		}
		if err := copies.write(ctx, *f); err != nil {
			return err
		}
		if err := storage.Use(Disk).WriteStream(ctx, f.Original(), original); err != nil {
			return err
		}
		f.ID, err = allFiles.InsertGetID(ctx, db.Values{
			"folder_id": f.FolderID, "name": f.Name, "storage_key": f.StorageKey,
			"width": f.Width, "height": f.Height, "byte_size": f.ByteSize,
			"content_type": f.ContentType, "created_at": f.CreatedAt,
			"responsive_format": f.ResponsiveFormat,
		})
		return err
	})
}

func (copies Copies) write(ctx context.Context, file File) error {
	disk := storage.Use(Disk)
	if copies.thumbnail != nil {
		if err := disk.Put(ctx, file.Thumbnail(), copies.thumbnail); err != nil {
			return err
		}
	}
	for profile, data := range copies.profiles {
		if err := disk.Put(ctx, file.responsivePath(profile), data); err != nil {
			return err
		}
	}
	return nil
}
