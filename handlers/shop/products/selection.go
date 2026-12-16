package products

import (
	"crypto/sha256"
	"encoding/hex"

	"app/support/catalog"
	"app/support/fiscal"
)

type selectionQuery struct {
	Country  string `json:"country" transform:"uppercase"`
	Photo    string `json:"photo"`
	Value1   int64  `json:"value_1"`
	Value2   int64  `json:"value_2"`
	Value3   int64  `json:"value_3"`
	Quantity *int   `json:"quantity"`
}

type detailSelection struct {
	Values   []int64 `json:"values"`
	Photo    string  `json:"photo"`
	Quantity int     `json:"quantity"`
}

type unitPreview struct {
	VariantID int64         `json:"variant_id"`
	Country   string        `json:"country"`
	Quantity  int           `json:"quantity"`
	Totals    fiscal.Totals `json:"totals"`
}

func selectedValues(variants []variant, axes []publicAxis, requested [3]int64) ([]int64, *variant) {
	var values [3]int64
	count, last := 0, 0
	var selected *variant
	for _, axis := range axes {
		index := axis.Position - 1
		value := requested[index]
		if value == 0 {
			continue
		}
		matched := false
		for i := range variants {
			v := &variants[i]
			if len(v.ValueIDs.V) == len(axes) && v.ValueIDs.V[index] == value && matchesSelection(v.ValueIDs.V, values[:len(axes)]) {
				selected, matched = v, true
				break
			}
		}
		if !matched {
			break
		}
		values[index] = value
		count++
		last = max(last, index+1)
	}
	if count != len(axes) {
		selected = nil
	}
	return values[:last], selected
}

func matchesSelection(variant, selected []int64) bool {
	for i, id := range selected {
		if id != 0 && variant[i] != id {
			return false
		}
	}
	return true
}

func productPhotoKeys(urls []string) map[string]string {
	keys := make(map[string]string, len(urls))
	for _, url := range urls {
		if url != "" {
			key := sha256.Sum256([]byte(url))
			keys[url] = hex.EncodeToString(key[:16])
		}
	}
	return keys
}

func appendColorPhotos(photos []string, axes []publicAxis, variants []variant) []string {
	for i := range axes {
		axis := &axes[i]
		if axis.Kind != catalog.OptionColor {
			continue
		}
		index := axis.Position - 1
		axis.ColorPhotos = make(map[int64]string)
		for _, v := range variants {
			if v.Image == "" || index < 0 || index >= len(v.ValueIDs.V) {
				continue
			}
			id := v.ValueIDs.V[index]
			if axis.ColorPhotos[id] == "" {
				axis.ColorPhotos[id] = v.Image
			}
		}
		for _, value := range axis.Values {
			if url := axis.ColorPhotos[value.ID]; url != "" {
				photos = append(photos, url)
			}
		}
	}
	return photos
}

// Extra size-specific photos are only available for matching selections.
func allowedPhoto(key string, keys map[string]string, gallery []string, primary string, variants []variant, selected []int64) bool {
	if key == "" || key == keys[primary] {
		return true
	}
	for _, url := range gallery {
		if key == keys[url] {
			return true
		}
	}
	if len(selected) == 0 {
		return false
	}
	for _, v := range variants {
		if v.Image != "" && key == keys[v.Image] && matchesSelection(v.ValueIDs.V, selected) {
			return true
		}
	}
	return false
}
