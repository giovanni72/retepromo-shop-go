package shopmodules

import (
	"bytes"
	"image/jpeg"
	"strings"
	"unicode"
	"unicode/utf8"
)

const CategoryWorkerVersion = "1.5.0"
const PrintWorkerVersion = "1.7.0"

// CategoryPrompt is returned by an authenticated catalogue to its coordinator.
// Database identifiers stay on the node. Only the ordered options go to oMLX.
type CategoryPrompt struct {
	Model   string        `json:"model"`
	IDs     []int64       `json:"ids"`
	Input   CategoryInput `json:"input"`
	Partial bool          `json:"partial"`
}

type CategoryInput struct {
	Printing    bool             `json:"printing,omitempty"`
	Categories  string           `json:"categories,omitempty"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Attributes  string           `json:"attributes"`
	Options     []CategoryOption `json:"options"`
	Photos      [][]byte         `json:"photos,omitempty"`
}

type CategoryOption struct {
	Number   int      `json:"number"`
	Path     string   `json:"path"`
	Examples []string `json:"examples,omitempty"`
}

const (
	MaxCategoryOptions = 512
	MaxCategoryText    = 48 << 10
)

func (in CategoryInput) Valid() bool {
	if len(in.Categories) > 4096 || (!in.Printing && in.Categories != "") || strings.TrimSpace(in.Name) == "" || len(in.Name) > 600 || len(in.Description) > 16384 || len(in.Attributes) > 8192 || len(in.Options) == 0 || len(in.Options) > MaxCategoryOptions || len(in.Photos) > 2 {
		return false
	}
	total := 0
	for i, opt := range in.Options {
		if opt.Number != i+1 || strings.TrimSpace(opt.Path) == "" || len(opt.Examples) > 2 {
			return false
		}
		total += len(opt.Path)
		for _, ex := range opt.Examples {
			total += len(ex)
		}
	}
	if total > MaxCategoryText {
		return false
	}
	return validPhotos(in.Photos)
}

func validPhotos(photos [][]byte) bool {
	for _, data := range photos {
		if len(data) > 192<<10 {
			return false
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 512 || cfg.Height > 512 {
			return false
		}
	}
	return true
}

type CategoryPrediction struct {
	Choice   int    `json:"choice"`
	Certain  bool   `json:"certain"`
	Evidence string `json:"evidence"`
}

func (in CategoryInput) Accepts(p CategoryPrediction) bool {
	return p.Choice >= 0 && p.Choice <= len(in.Options) && (p.Choice != 0 || !p.Certain) && strings.TrimSpace(p.Evidence) != "" && utf8.RuneCountInString(p.Evidence) <= 280 && !strings.ContainsAny(p.Evidence, "<>") && !strings.ContainsFunc(p.Evidence, unicode.IsControl)
}
