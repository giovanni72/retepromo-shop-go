package products

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/db"

	"app/internal/shopmodules"
	"app/support/catalog"
)

const generalMatch matchKind = "general"

type instructionRule struct {
	catalog.InstructionCriteria
	Area    matchKind `json:"area"`
	Source  string    `json:"source"`
	Targets []string  `json:"targets"`
	IDs     []int64   `json:"ids"`
	Labels  []string  `json:"labels"`
}

type instructionDocument struct {
	Text    string            `json:"text"`
	Enabled bool              `json:"enabled"`
	Rules   []instructionRule `json:"rules"`
}
type instructionVersion struct {
	ID       int64     `json:"id"`
	Section  matchKind `json:"section"`
	Author   string    `json:"author"`
	Created  time.Time `json:"created" db:"created_at"`
	Document string    `json:"-"`
}
type instructionBook map[matchKind]instructionDocument

func currentInstructions(ctx context.Context) (instructionBook, int64, error) {
	versions, err := db.Select[instructionVersion](ctx, `SELECT DISTINCT ON(section) id,section,document FROM admin_remo_instructions ORDER BY section,id DESC`)
	if err != nil {
		return nil, 0, err
	}
	book := instructionBook{}
	var revision int64
	for _, v := range versions {
		var doc instructionDocument
		if err = json.Unmarshal([]byte(v.Document), &doc); err != nil {
			return nil, 0, err
		}
		book[v.Section] = doc
		revision = max(revision, v.ID)
	}
	return book, revision, nil
}

type instructionTargets struct {
	Leaves []catalog.CategoryLeaf `json:"categories"`
	Codes  []printCode            `json:"printing"`
}

func labelKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func (t instructionTargets) resolve(kind matchKind, target string) (int64, string) {
	key := labelKey(target)
	var id int64
	var label string
	if kind == printMatch {
		for _, c := range t.Codes {
			if labelKey(c.Code) == key || labelKey(c.Name) == key || labelKey(c.Code+" · "+c.Name) == key {
				if id != 0 {
					return 0, ""
				}
				id, label = c.ID, c.Code+" · "+c.Name
			}
		}
	} else {
		for _, leaf := range t.Leaves {
			if labelKey(leaf.Path) == key || labelKey(leaf.Name) == key {
				if id != 0 {
					return 0, ""
				}
				id, label = leaf.ID, leaf.Path
			}
		}
	}
	return id, label
}

func (t instructionTargets) valid(r instructionRule) bool {
	if len(r.Targets) != len(r.IDs) || len(r.Targets) != len(r.Labels) {
		return false
	}
	for i, target := range r.Targets {
		id, label := t.resolve(r.Area, target)
		if id == 0 || id != r.IDs[i] || label != r.Labels[i] {
			return false
		}
	}
	return true
}

func instructionWords(s string) string {
	return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ") + " "
}

func rejectsAssignment(line string) bool {
	words := instructionWords(line)
	for _, negation := range []string{" non assegn", " non abbin", " non usar", " non utilizz", " mai ", " evita ", " verifica manual", " da verificare ", " non assoc", " non classifica"} {
		if strings.Contains(words, negation) {
			return true
		}
	}
	return false
}

// The editor inserts quoted paths. Preserve an explicit final destination
// when the model extracts the criteria but omits or shortens that label.
var namedDestination = regexp.MustCompile(`(?i)\b(categoria|codice(?: stampa)?)\s+(?:«([^«»]+)»|“([^“”]+)”|"([^"]+)"|([\pL\pN_-]+))[.!]?$`)

func explicitDestination(line string, area matchKind) string {
	match := namedDestination.FindStringSubmatch(line)
	if len(match) == 0 || strings.EqualFold(match[1], "categoria") != (area == categoryMatch) {
		return ""
	}
	return strings.Join(match[2:], "")
}

func (t instructionTargets) bind(input shopmodules.InstructionInput, plan shopmodules.InstructionPlan) ([]instructionRule, []string) {
	rules := []instructionRule{}
	issues := []string{}
	for i, raw := range plan.Rules {
		line := input.Lines[i]
		area := matchKind(raw.Area)
		if raw.Action == "assign" && len(raw.Targets) <= 1 {
			if target := explicitDestination(line, area); target != "" {
				if len(raw.Targets) == 1 && labelKey(raw.Targets[0]) != labelKey(target) && !strings.HasSuffix(labelKey(target), " / "+labelKey(raw.Targets[0])) {
					issues = append(issues, fmt.Sprintf("Riga %d · Destinazione discordante con il testo.", i+1))
					continue
				}
				raw.Targets = []string{target}
			}
		}
		criteria, ok := catalog.GroundCriteria(line, raw.All, raw.Any, raw.None)
		if !ok || raw.Action == "assign" && rejectsAssignment(line) || (input.Section != "general" && raw.Area != input.Section) ||
			(area != categoryMatch && area != printMatch && !(raw.Area == "both" && raw.Action == "review")) ||
			!(raw.Action == "review" && len(raw.Targets) == 0 || raw.Action == "assign" && len(raw.Targets) > 0 && (area == categoryMatch || len(raw.Targets) == 1)) {
			issues = append(issues, fmt.Sprintf("Riga %d · Indica un criterio chiaro e una destinazione esatta oppure chiedi una verifica manuale.", i+1))
			continue
		}
		rule := instructionRule{InstructionCriteria: criteria, Source: line, Area: area, Targets: raw.Targets}
		for _, target := range rule.Targets {
			id, label := t.resolve(area, target)
			if id == 0 || slices.Contains(rule.IDs, id) || !strings.Contains(labelKey(line), labelKey(target)) || !strings.Contains(instructionWords(line), instructionWords(target)) {
				issues = append(issues, fmt.Sprintf("Riga %d · «%s» assente, ambiguo o non utilizzabile. Usa il percorso completo o la sigla esatta.", i+1, target))
				break
			}
			rule.IDs = append(rule.IDs, id)
			rule.Labels = append(rule.Labels, label)
		}
		if len(rule.IDs) != len(rule.Targets) {
			continue
		}
		for _, other := range rules {
			if (other.Area == area || other.Area == "both" || area == "both") && slices.Equal(rule.All, other.All) && slices.Equal(rule.Any, other.Any) && slices.Equal(rule.None, other.None) && !sameDestinations(rule.IDs, other.IDs) {
				issues = append(issues, fmt.Sprintf("Riga %d · Conflitto con «%s».", i+1, other.Source))
			}
		}
		rules = append(rules, rule)
	}
	return rules, issues
}

func sameDestinations(a, b []int64) bool {
	return slices.Equal(a, b) || len(a) == 2 && len(b) == 2 && a[0] == b[1] && a[1] == b[0]
}

type activeRule struct {
	instructionRule
	stale bool
}
type instructionMatcher struct {
	specific, general []activeRule
}

func (book instructionBook) matcher(kind matchKind, t instructionTargets) instructionMatcher {
	load := func(section matchKind) []activeRule {
		var rules []activeRule
		if doc := book[section]; doc.Enabled {
			for _, r := range doc.Rules {
				if r.Area == kind || r.Area == "both" {
					rules = append(rules, activeRule{r, !t.valid(r)})
				}
			}
		}
		return rules
	}
	return instructionMatcher{load(kind), load(generalMatch)}
}

func (m instructionMatcher) apply(row *matchReview, source categorySource, printing bool) {
	if row.Blocked || len(m.general)+len(m.specific) == 0 {
		return
	}
	words := catalog.InstructionTerms(strings.Join([]string{source.Name, source.Model, source.Brand, source.details(), source.Categories}, " "))
	for _, group := range [][]activeRule{m.specific, m.general} {
		var selected *activeRule
		var problem string
		for i := range group {
			rule := &group[i]
			if !rule.Matches(words) {
				continue
			}
			if selected != nil && (!sameDestinations(selected.IDs, rule.IDs) || selected.stale != rule.stale) {
				problem = "Istruzioni in conflitto · " + selected.Source + " / " + rule.Source
				break
			}
			if rule.stale {
				problem = "Destinazione cambiata o non disponibile · " + rule.Source
			}
			selected = rule
		}
		if selected == nil {
			continue
		}
		row.Standard = slices.Clone(row.Categories)
		if row.CodeID > 0 {
			row.Standard = []int64{row.CodeID}
		}
		row.CodeID, row.Categories = 0, nil
		row.Example = false
		row.Instruction = selected.Source
		row.Manual = problem != "" || len(selected.IDs) == 0
		switch {
		case problem != "":
			row.Reason = problem
		case row.Manual:
			row.Reason = "Verifica manuale richiesta dal negozio"
		case printing:
			row.CodeID = selected.IDs[0]
			row.Reason = "Codice indicato dal negozio"
		default:
			row.Categories = selected.IDs
			row.Reason = "Categoria indicata dal negozio"
		}
		return
	}
}
