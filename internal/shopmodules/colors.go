package shopmodules

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
)

const ColorWorkerVersion = "1.13.0"
const ColorBatchSize = 8

// Database IDs stay with the coordinator. The model sees only numbered names.
type ColorPrompt struct {
	Key        string     `json:"key"`
	References [][]string `json:"references"`
	Model      string     `json:"model"`
	IDs        []int64    `json:"ids"`
	Input      ColorInput `json:"input"`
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
	Certain  bool     `json:"certain"`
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

// A proof binds a confident estimate to one preview, colour and ordered set of HEX codes.
func ColorProof(key string, id int64, codes []string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(strconv.FormatInt(id, 10) + ":" + strings.ToLower(strings.Join(codes, ","))))
	return hex.EncodeToString(mac.Sum(nil))
}

// A known hue is an independent check on the model. Leave substantial
// differences or a different number of tones for the operator.
func (color ColorEstimate) Reliable(reference []string) bool {
	if !color.Certain || !color.ValidCodes() || len(color.HexCodes) == 0 || len(reference) > 0 && len(reference) != len(color.HexCodes) {
		return false
	}
	seen := map[string]bool{}
	for i, code := range color.HexCodes {
		code = strings.ToLower(code)
		if seen[code] {
			return false
		}
		seen[code] = true
		if len(reference) == 0 {
			continue
		}
		if !swatchHex.MatchString(reference[i]) {
			return false
		}
		for j := 1; j < 7; j += 2 {
			a, _ := strconv.ParseInt(code[j:j+2], 16, 16)
			b, _ := strconv.ParseInt(reference[i][j:j+2], 16, 16)
			if a-b > 48 || b-a > 48 {
				return false
			}
		}
	}
	return true
}
