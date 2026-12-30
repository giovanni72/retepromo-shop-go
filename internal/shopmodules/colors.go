package shopmodules

import (
	"regexp"
	"strings"
)

const ColorWorkerVersion = "1.12.1"
const ColorBatchSize = 8

// Database IDs stay with the coordinator. The model sees only numbered names.
type ColorPrompt struct {
	Model string     `json:"model"`
	IDs   []int64    `json:"ids"`
	Input ColorInput `json:"input"`
}

type ColorInput struct {
	Brand string      `json:"brand,omitempty"`
	Rows  []ColorName `json:"rows"`
}

type ColorName struct {
	Number   int    `json:"number"`
	Name     string `json:"name"`
	NameEN   string `json:"name_en,omitempty"`
	PhotoHex string `json:"photo_hex,omitempty"`
}

type ColorPlan struct {
	Colors []ColorEstimate `json:"colors"`
}

type ColorEstimate struct {
	Number   int      `json:"number"`
	HexCodes []string `json:"hex_codes" ai:"max=3"`
}

var swatchHex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (in ColorInput) Valid() bool {
	if len(in.Rows) == 0 || len(in.Rows) > ColorBatchSize || len(in.Brand) > 1024 {
		return false
	}
	for i, row := range in.Rows {
		if row.Number != i+1 || strings.TrimSpace(row.Name) == "" || len(row.Name) > 1024 || len(row.NameEN) > 1024 ||
			(row.PhotoHex != "" && !swatchHex.MatchString(row.PhotoHex)) {
			return false
		}
	}
	return true
}

func (in ColorInput) Accepts(plan ColorPlan) bool {
	if len(plan.Colors) != len(in.Rows) {
		return false
	}
	for i, color := range plan.Colors {
		if color.Number != i+1 || !color.ValidCodes() {
			return false
		}
	}
	return true
}

func (color ColorEstimate) ValidCodes() bool {
	if color.HexCodes == nil || len(color.HexCodes) > 3 {
		return false
	}
	for _, hex := range color.HexCodes {
		if !swatchHex.MatchString(hex) {
			return false
		}
	}
	return true
}
