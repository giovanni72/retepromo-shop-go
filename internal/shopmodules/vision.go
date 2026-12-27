package shopmodules

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The catalogue runs in a separate process. The node replaces this header
// before dispatch and consumes every intermediate (202) response.
const VisionHeader = "X-Remo-Observation"

type VisionExchange struct {
	DefaultModel string        `json:"model"`
	Profile      string        `json:"profile"`
	Ticket       string        `json:"ticket,omitempty"`
	Answer       *VisionResult `json:"answer,omitempty"`
}

func (v VisionExchange) Encode() string {
	data, _ := json.Marshal(v)
	return base64.RawStdEncoding.EncodeToString(data)
}
func (v *VisionExchange) Decode(encoded string) bool {
	if len(encoded) > 24000 {
		return false
	}
	data, err := base64.RawStdEncoding.DecodeString(encoded)
	return err == nil && json.Unmarshal(data, v) == nil && v.Profile != "" && len(v.Profile) < 256 && len(v.Ticket) <= 64
}

type VisionPrompt struct {
	Model  string      `json:"model"`
	Ticket string      `json:"ticket"`
	Input  VisionInput `json:"input"`
}

type VisionInput struct {
	Conditions []string `json:"conditions"`
	Name       string   `json:"name"`
	Details    string   `json:"details"`
	Photos     [][]byte `json:"photos,omitempty"`
}
type Observation struct {
	Number   int    `json:"number"`
	Verdict  string `json:"verdict"`
	Evidence string `json:"evidence"`
}
type VisionResult struct {
	Observations []Observation `json:"observations"`
}

func ValidCondition(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 160 && !strings.ContainsAny(s, "<>") && !strings.ContainsFunc(s, unicode.IsControl)
}
func (v VisionInput) Valid() bool {
	if strings.TrimSpace(v.Name) == "" || len(v.Name) > 600 || len(v.Details) > 26000 || len(v.Conditions) < 1 || len(v.Conditions) > 12 || len(v.Photos) == 0 || len(v.Photos) > 2 || !validPhotos(v.Photos) {
		return false
	}
	for _, q := range v.Conditions {
		if !ValidCondition(q) {
			return false
		}
	}
	return true
}
func (v VisionInput) Accepts(result VisionResult) bool {
	if len(result.Observations) != len(v.Conditions) {
		return false
	}
	for i, o := range result.Observations {
		if o.Number != i+1 || o.Verdict != "yes" && o.Verdict != "no" && o.Verdict != "unknown" || !ValidCondition(o.Evidence) {
			return false
		}
	}
	return true
}
