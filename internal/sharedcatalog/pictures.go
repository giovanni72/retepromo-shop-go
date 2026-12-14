package sharedcatalog

import (
	k "app/internal/koalaprotocol"
	"crypto/sha256"
	"fmt"
	"path"
	"slices"
)

func galleryKey(name string) string { return fmt.Sprintf("gallery:%x", sha256.Sum256([]byte(name))) }

func (item Item) Pictures() []Photo {
	var result []Photo
	seen := map[string]bool{}
	for _, p := range photos(k.Brand{}, item.Product) {
		if p.Group == "gallery" {
			p.Key = galleryKey(p.Path)
		}
		if seen[p.Key] || item.Assets[p.Path].Digest == "" {
			continue
		}
		seen[p.Key] = true
		a := item.Assets[p.Path]
		p.Path = path.Base(p.Path)
		p.Thumbnail = a.Thumbnail
		result = append(result, p)
	}
	return result
}

func (item *Item) HidePictures(hidden []string) {
	if len(hidden) == 0 {
		return
	}
	p := &item.Product
	if slices.Contains(hidden, "cover") {
		p.Image = ""
	}
	var gallery []string
	for _, name := range p.Gallery {
		if !slices.Contains(hidden, galleryKey(name)) {
			gallery = append(gallery, name)
		}
	}
	p.Gallery = gallery
	p.Variants = slices.Clone(p.Variants)
	for i, v := range p.Variants {
		if slices.Contains(hidden, fmt.Sprint("variant:", v.ID)) {
			p.Variants[i].Image = ""
		}
	}
}

func (item Item) ShowsPicture(digest string) bool {
	for _, pic := range photos(k.Brand{}, item.Product) {
		a := item.Assets[pic.Path]
		if a.Digest == digest || a.Thumbnail == digest {
			return true
		}
	}
	return false
}

func (item Item) ShowsThumbnail(digest string) bool {
	for _, pic := range item.Pictures() {
		if pic.Thumbnail == digest && digest != "" {
			return true
		}
	}
	return false
}
