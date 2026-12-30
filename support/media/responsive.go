package media

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"go.laravel.com/storage"
)

var responsiveProfiles = [...]struct {
	name string
	edge int
}{
	{"small", 128},
	{"card", 512},
	{"detail", 1024},
	{"large", 2048},
}

func dimensions(width, height, edge int) (int, int) {
	if longest := max(width, height); longest > edge {
		return max(1, width*edge/longest), max(1, height*edge/longest)
	}
	return width, height
}

func (f File) responsivePath(profile string) string {
	return f.StorageKey + "/responsive-v1/" + profile + "." + f.ResponsiveFormat
}

func ValidProfile(profile string) bool {
	if profile == "original" || profile == "thumbnail" {
		return true
	}
	for _, entry := range responsiveProfiles {
		if profile == entry.name {
			return true
		}
	}
	return false
}

func (f File) Representation(ctx context.Context, profile string) (path, contentType, etag string, err error) {
	path, contentType = f.Original(), f.ContentType
	if profile == "thumbnail" {
		path, contentType = f.Thumbnail(), "image/png"
	} else if f.ResponsiveFormat != "" {
		for _, candidate := range responsiveProfiles {
			if candidate.name != profile || max(f.Width, f.Height) <= candidate.edge {
				continue
			}
			path, contentType = f.responsivePath(profile), "image/"+f.ResponsiveFormat
			info, err := storage.Use(Disk).Stat(ctx, path)
			if err == nil {
				return path, contentType, representationETag(path, info), nil
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return "", "", "", err
			}
			path, contentType = f.Original(), f.ContentType
			break
		}
	}
	info, err := storage.Use(Disk).Stat(ctx, path)
	if err != nil {
		return "", "", "", err
	}
	return path, contentType, representationETag(path, info), nil
}

func representationETag(path string, info storage.Metadata) string {
	key := fmt.Sprintf("%s:%d:%d", path, info.Size, info.LastModified.UnixNano())
	return fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(key)))
}

type Source struct {
	Profile string `json:"profile"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

type Presentation struct {
	Width   int      `json:"width"`
	Height  int      `json:"height"`
	Sources []Source `json:"sources,omitempty"`
}

func (f File) Presentation() Presentation {
	result := Presentation{Width: f.Width, Height: f.Height}
	if f.ResponsiveFormat == "" {
		return result
	}
	for _, profile := range responsiveProfiles {
		width, height := dimensions(f.Width, f.Height, profile.edge)
		result.Sources = append(result.Sources, Source{profile.name, width, height})
		if width == f.Width && height == f.Height {
			break
		}
		if profile.name == "small" && max(f.Width, f.Height) > thumbnailSize {
			width, height := dimensions(f.Width, f.Height, thumbnailSize)
			result.Sources = append(result.Sources, Source{"thumbnail", width, height})
		}
	}
	return result
}

func Presentations(ctx context.Context, urls []string) (map[string]Presentation, error) {
	result := map[string]Presentation{}
	byID := map[int64][]string{}
	var ids []int64
	for _, url := range urls {
		middle, ok := strings.CutPrefix(url, "/catalog-media/")
		if !ok {
			continue
		}
		number, profile, ok := strings.Cut(middle, "/")
		if !ok || (profile != "original" && profile != "thumbnail") {
			continue
		}
		id, err := strconv.ParseInt(number, 10, 64)
		if err != nil || id < 1 || strconv.FormatInt(id, 10) != number {
			continue
		}
		if len(byID[id]) == 0 {
			ids = append(ids, id)
		}
		byID[id] = append(byID[id], url)
	}
	if len(ids) == 0 {
		return result, nil
	}
	files, err := Images.WhereIn("id", ids).WhereNull("trashed_at").
		Select("id", "width", "height", "responsive_format").Get[File](ctx)
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		presentation := file.Presentation()
		for _, url := range byID[file.ID] {
			result[url] = presentation
		}
	}
	return result, nil
}
