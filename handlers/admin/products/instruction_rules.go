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
	PreferMenswear bool   `json:"prefer_menswear,omitempty"`
	Visual         string `json:"visual,omitempty"`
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
	if r.PreferMenswear {
		return r.Area == categoryMatch && shopmodules.PreferMenswear(r.Source) && len(r.IDs) == 0
	}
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
		if raw.Action == "prefer_menswear" {
			if input.Section == "printing" || area != categoryMatch || !shopmodules.PreferMenswear(line) {
				issues = append(issues, fmt.Sprintf("Riga %d · Specifica la preferenza tra Uomo e Donna nelle istruzioni generali o nelle categorie.", i+1))
				continue
			}
			rules = append(rules, instructionRule{Area: categoryMatch, Source: line, PreferMenswear: true})
			continue
		}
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
		if raw.Visual != "" && len(raw.All)+len(raw.Any)+len(raw.None) == 0 && photoCue.MatchString(line) {
			ok = true
		}
		if !groundVisual(line, raw, criteria) {
			issues = append(issues, fmt.Sprintf("Riga %d · Indica il dettaglio osservabile in foto, separandolo dai criteri testuali. Evita misure, materiali o dati personali dedotti dalle immagini.", i+1))
			continue
		}
		if !ok || raw.Action == "assign" && rejectsAssignment(line) || (input.Section != "general" && raw.Area != input.Section) ||
			(area != categoryMatch && area != printMatch && !(raw.Area == "both" && raw.Action == "review")) ||
			!(raw.Action == "review" && len(raw.Targets) == 0 || raw.Action == "assign" && len(raw.Targets) > 0 && (area == categoryMatch || len(raw.Targets) == 1)) {
			issues = append(issues, fmt.Sprintf("Riga %d · Indica un criterio chiaro e una destinazione esatta oppure chiedi una verifica manuale.", i+1))
			continue
		}
		rule := instructionRule{Visual: labelKey(raw.Visual), InstructionCriteria: criteria, Source: line, Area: area, Targets: raw.Targets}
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
			if (other.Area == area || other.Area == "both" || area == "both") && rule.Visual == other.Visual && slices.Equal(rule.All, other.All) && slices.Equal(rule.Any, other.Any) && slices.Equal(rule.None, other.None) && !sameDestinations(rule.IDs, other.IDs) {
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
	menswear          string
}

func (book instructionBook) matcher(kind matchKind, t instructionTargets) instructionMatcher {
	var matcher instructionMatcher
	load := func(section matchKind) []activeRule {
		var rules []activeRule
		if doc := book[section]; doc.Enabled {
			for _, r := range doc.Rules {
				if r.PreferMenswear {
					if kind == categoryMatch && matcher.menswear == "" && t.valid(r) {
						matcher.menswear = r.Source
					}
					continue
				}
				if r.Area == kind || r.Area == "both" {
					rules = append(rules, activeRule{r, !t.valid(r)})
				}
			}
		}
		return rules
	}
	matcher.specific = load(kind)
	matcher.general = load(generalMatch)
	return matcher
}

func (m instructionMatcher) apply(row *matchReview, source categorySource, printing bool) {
	if row.Blocked || len(m.general)+len(m.specific) == 0 {
		return
	}
	m.resolve(row, source, printing, nil)
}

func (m instructionMatcher) resolve(row *matchReview, source categorySource, printing bool, facts map[string]shopmodules.Observation) []string {
	words := catalog.InstructionTerms(strings.Join([]string{source.Name, source.Model, source.Brand, source.details(), source.Categories}, " "))
	for _, group := range [][]activeRule{m.specific, m.general} {
		var selected *activeRule
		var problem string
		var missing []string
		var uncertain *activeRule
		for i := range group {
			rule := &group[i]
			if !rule.Matches(words) {
				continue
			}
			if rule.Visual != "" && !rule.stale {
				o, exists := facts[rule.Visual]
				if !exists {
					if !slices.Contains(missing, rule.Visual) {
						missing = append(missing, rule.Visual)
					}
					if len(missing) == 1 {
						row.Instruction = rule.Source
					}
					continue
				}
				if o.Verdict == "no" {
					continue
				}
				if o.Verdict != "yes" {
					uncertain = rule
					continue
				}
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
		if problem == "" && len(missing) > 0 {
			row.Standard = row.destinations()
			row.Baseline = row.Standard
			row.CodeID, row.Categories, row.Example = 0, nil, false
			row.Visual = true
			row.Reason = "Istruzione del negozio · Verifica fotografica richiesta"
			return missing
		}
		if problem == "" && uncertain != nil {
			problem = "Dettaglio visivo non verificabile · " + uncertain.Source
			selected = uncertain
		}
		if selected == nil {
			continue
		}
		row.Standard = row.destinations()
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
		return nil
	}
	return nil
}

func (r matchProposal) destinations() []int64 {
	if r.CodeID > 0 {
		return []int64{r.CodeID}
	}
	return slices.Clone(r.Categories)
}

var photoCue = regexp.MustCompile(`(?i)\b(foto(grafi[ae])?|immagin[ei]|visibil[ei]|visivamente|in foto|photo[s]?|image[s]?|bild|fotos)\b`)
var unsafePhoto = regexp.MustCompile(`(?i)\b(coton[ei]|poliestere|pelle|peso|misur[ae]|composizione|material[ei]|cm|mm|grammi|person[ae]|sesso|età|genere|etnia|stampabile|compatibil[ei]|serigrafia|ricam[oi]|tecnica|bambin[ioa]|donn[ae]|uomo|ignor[aie]|assegna|codice|categoria)\b|%`)

func groundVisual(line string, raw shopmodules.InstructionRule, c catalog.InstructionCriteria) bool {
	condition := labelKey(raw.Visual)
	clause := labelKey(line)
	for _, dest := range raw.Targets {
		if d := labelKey(dest); d != "" {
			if i := strings.LastIndex(clause, d); i >= 0 {
				clause = clause[:i] + " " + clause[i+len(d):]
			}
		}
	}
	if condition == "" {
		return !photoCue.MatchString(clause)
	}
	if len(strings.Fields(instructionWords(condition))) == 0 || !shopmodules.ValidCondition(condition) || !strings.Contains(clause, condition) || !strings.Contains(instructionWords(clause), instructionWords(condition)) || unsafePhoto.MatchString(condition) {
		return false
	}
	for _, prefix := range []string{"senza ", "non ", "privo di ", "priva di "} {
		if strings.Contains(instructionWords(clause), " "+prefix+strings.TrimSpace(instructionWords(condition))+" ") {
			return false
		}
	}
	for _, terms := range [][]string{c.All, c.Any, c.None} {
		for _, term := range terms {
			if strings.Contains(" "+catalog.InstructionTerms(condition)+" ", " "+term+" ") {
				return false
			}
		}
	}
	return true
}
