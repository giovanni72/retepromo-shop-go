package shopmodules

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const InstructionWorkerVersion = "1.9.0"

// An audience preference is relative to each garment's category pair.
// It cannot be compiled as an assignment to a single catalogue label.
var mensPreference = regexp.MustCompile(`^(?:(?:quando|se) sei indeciso|in caso di dubbio|nel dubbio) (?:per (?:un |gli |i )?(?:indument[oi]|cap[oi](?: di abbigliamento)?)(?: (?:sull |l )?appartenenza di sesso)? )?(?:tra|fra) (?:uomo e donna|donna e uomo) (?:assegna|preferisci|scegli) (?:a |all |la categoria )?uomo$`)

func PreferMenswear(line string) bool {
	words := strings.FieldsFunc(strings.ToLower(line), func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(",.!'’«»", r)
	})
	return mensPreference.MatchString(strings.Join(words, " "))
}

// Only the owner's notes enter the compiler. Catalogue IDs and session
// credentials never leave the catalogue node for inference.
type InstructionInput struct {
	Section string   `json:"section"`
	Lines   []string `json:"lines"`
}

func (in InstructionInput) Valid() bool {
	if in.Section != "general" && in.Section != "categories" && in.Section != "printing" || len(in.Lines) == 0 || len(in.Lines) > 20 {
		return false
	}
	total := 0
	for _, line := range in.Lines {
		if strings.TrimSpace(line) == "" || utf8.RuneCountInString(line) > 400 || strings.ContainsFunc(line, unicode.IsControl) {
			return false
		}
		total += utf8.RuneCountInString(line)
	}
	return total <= 4000
}

type InstructionRule struct {
	Line    int      `json:"line"`
	Area    string   `json:"area"`
	Action  string   `json:"action"`
	All     []string `json:"all"`
	Any     []string `json:"any"`
	None    []string `json:"none"`
	Targets []string `json:"targets"`
	Visual  string   `json:"visual"`
}
type InstructionPlan struct {
	Rules []InstructionRule `json:"rules"`
}

func (in InstructionInput) Accepts(plan InstructionPlan) bool {
	if len(plan.Rules) != len(in.Lines) {
		return false
	}
	for i, r := range plan.Rules {
		if r.Visual != "" && !ValidCondition(r.Visual) || r.Line != i+1 || len(r.Targets) > 2 || len(r.All)+len(r.Any)+len(r.None) > 24 {
			return false
		}
		for _, list := range [][]string{r.All, r.Any, r.None, r.Targets} {
			for _, term := range list {
				if strings.TrimSpace(term) == "" || len(term) > 600 || strings.ContainsFunc(term, unicode.IsControl) {
					return false
				}
			}
		}
	}
	return true
}

type InstructionPrompt struct {
	Model string           `json:"model"`
	Token string           `json:"token"`
	Key   string           `json:"key"`
	Input InstructionInput `json:"input"`
}
type InstructionResult struct {
	Token string          `json:"token"`
	Plan  InstructionPlan `json:"plan"`
	Proof string          `json:"proof"`
}

// The coordinator returns only the plan and proof through the browser.
// The short-lived key is unique to one owner, session and draft.
func (plan InstructionPlan) Proof(key string) string {
	data, _ := json.Marshal(plan)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil))
}
