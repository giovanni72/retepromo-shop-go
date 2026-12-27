package products

import (
	"slices"
	"testing"

	"app/internal/shopmodules"
	"app/support/catalog"
)

func TestRemoInstructionConflictsAndCatalogueBoundaries(t *testing.T) {
	targets := instructionTargets{Leaves: []catalog.CategoryLeaf{
		{ID: 10, Name: "Polo", Path: "Sport / Polo"},
		{ID: 20, Name: "Polo", Path: "Lavoro / Polo"},
	}, Codes: []printCode{{ID: 1, Code: "A1", Name: "Cotone"}, {ID: 2, Code: "A2", Name: "Tecnico"}}}
	category := shopmodules.InstructionRule{Line: 1, Area: "categories", Action: "assign", All: []string{"polo"}, Targets: []string{"Polo"}}
	for _, example := range []struct {
		line string
		rule shopmodules.InstructionRule
	}{
		{"Le polo in Polo", category},
		{"Per le polo usa A9", shopmodules.InstructionRule{Line: 1, Area: "printing", Action: "assign", All: []string{"polo"}, Targets: []string{"A9"}}},
		{"Per le polo usa A2", shopmodules.InstructionRule{Line: 1, Area: "printing", Action: "assign", All: []string{"polo"}, Targets: []string{"A1"}}},
		{"Per le polo usa A1", shopmodules.InstructionRule{Line: 1, Area: "printing", Action: "assign", All: []string{"felpa"}, Targets: []string{"A1"}}},
		{"Non assegnare mai A1 alle polo", shopmodules.InstructionRule{Line: 1, Area: "printing", Action: "assign", All: []string{"polo"}, Targets: []string{"A1"}}},
	} {
		_, issues := targets.bind(shopmodules.InstructionInput{Section: example.rule.Area, Lines: []string{example.line}}, shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{example.rule}})
		if len(issues) == 0 {
			t.Errorf("accepted %s", example.line)
		}
	}
	category.Targets = nil
	explicit, problems := targets.bind(shopmodules.InstructionInput{Section: "categories", Lines: []string{"Per le polo usa la categoria «Sport / Polo»."}}, shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{category}})
	if len(problems) > 0 || len(explicit) != 1 || !slices.Equal(explicit[0].IDs, []int64{10}) {
		t.Fatal(explicit, problems)
	}
	category.Targets = []string{"Sport / Polo", "Lavoro / Polo"}
	rules, issues := targets.bind(shopmodules.InstructionInput{Section: "categories", Lines: []string{"Per le polo usa Sport / Polo e Lavoro / Polo"}}, shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{category}})
	if len(issues) > 0 || len(rules) != 1 || !slices.Equal(rules[0].IDs, []int64{10, 20}) {
		t.Fatal(rules, issues)
	}
	in := shopmodules.InstructionInput{Section: "printing", Lines: []string{"Per le magliette usa A1", "Per le t-shirt usa A2"}}
	plan := shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{
		{Line: 1, Area: "printing", Action: "assign", All: []string{"magliette"}, Targets: []string{"A1"}},
		{Line: 2, Area: "printing", Action: "assign", Any: []string{"t-shirt"}, Targets: []string{"A2"}},
	}}
	if _, issues = targets.bind(in, plan); len(issues) != 1 {
		t.Fatal("contradictory rules not detected", issues)
	}
	in.Lines[1] = "Per le t-shirt tecniche senza cappuccio usa A2"
	plan.Rules[1].All = []string{"tecniche"}
	plan.Rules[1].None = []string{"cappuccio"}
	rules, issues = targets.bind(in, plan)
	if len(issues) > 0 {
		t.Fatal(issues)
	}
	matcher := instructionBook{printMatch: {Enabled: true, Rules: rules}}.matcher(printMatch, targets)
	row := matchReview{matchProposal: matchProposal{CodeID: 2}}
	matcher.apply(&row, categorySource{Name: "T-shirt tecnica"}, true)
	if !row.Manual || row.CodeID != 0 {
		t.Fatal("runtime conflict selected", row)
	}
	row = matchReview{}
	matcher.apply(&row, categorySource{Name: "T-shirt tecnica con cappuccio"}, true)
	if row.Manual || row.CodeID != 1 {
		t.Fatal("negative condition ignored", row)
	}
	row = matchReview{matchProposal: matchProposal{Blocked: true}}
	matcher.apply(&row, categorySource{Name: "T-shirt classica"}, true)
	if row.CodeID != 0 || !row.Blocked {
		t.Fatal("unprintable product selected")
	}
}

func TestRemoVisionCriteriaAndPriority(t *testing.T) {
	targets := instructionTargets{Codes: []printCode{{ID: 1, Code: "P1", Name: "Stampa"}, {ID: 2, Code: "P2", Name: "Altro"}}}
	raw := shopmodules.InstructionRule{Line: 1, Area: "printing", Action: "assign", Visual: "taschino", All: []string{"polo"}, Targets: []string{"P1"}}
	bind := func(line string, r shopmodules.InstructionRule) []instructionRule {
		rules, issues := targets.bind(shopmodules.InstructionInput{Section: "printing", Lines: []string{line}}, shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{r}})
		if len(issues) > 0 {
			return nil
		}
		return rules
	}
	for _, line := range []string{"Per le polo senza taschino usa P1", "Per le polo in foto con zip usa P1"} {
		if bind(line, raw) != nil {
			t.Fatal("unverified visual criterion", line)
		}
	}
	for _, feature := range []string{"", "cotone", "persona", "20 cm", "tecnica"} {
		invalid := raw
		invalid.Visual = feature
		if bind("Per le polo se la foto indica "+feature+" usa P1", invalid) != nil {
			t.Fatal("unsupported condition", feature)
		}
	}
	pure := raw
	pure.All = nil
	if len(bind("Se in foto c'è un taschino usa P1", pure)) != 1 || bind("Taschino P1", pure) != nil {
		t.Fatal("global condition must explicitly require photos")
	}
	rules := bind("Per le polo con taschino visibile in foto usa P1", raw)
	if len(rules) != 1 {
		t.Fatal("missing visual rule")
	}
	fallback := raw
	fallback.Visual = ""
	fallback.Targets = []string{"P2"}
	book := instructionBook{printMatch: {Enabled: true, Rules: rules}, generalMatch: {Enabled: true, Rules: bind("Per le polo usa P2", fallback)}}
	matcher := book.matcher(printMatch, targets)
	source := categorySource{Name: "Polo classica"}
	pending := matchReview{matchProposal: matchProposal{CodeID: 2}}
	matcher.apply(&pending, source, true)
	if !pending.Visual || pending.Manual || pending.CodeID != 0 || !slices.Equal(pending.Standard, []int64{2}) {
		t.Fatal(pending)
	}
	unrelated := matchReview{matchProposal: matchProposal{CodeID: 2}}
	matcher.apply(&unrelated, categorySource{Name: "Penna"}, true)
	if unrelated.Visual || unrelated.CodeID != 2 {
		t.Fatal("unrelated photos requested")
	}
	for verdict, want := range map[string]int64{"yes": 1, "no": 2, "unknown": 0} {
		row := matchReview{matchProposal: matchProposal{CodeID: 2}}
		missing := matcher.resolve(&row, source, true, map[string]shopmodules.Observation{"taschino": {Verdict: verdict}})
		if len(missing) > 0 || row.CodeID != want || row.Manual != (want == 0) {
			t.Fatal(verdict, row)
		}
	}
	stale := book.matcher(printMatch, instructionTargets{})
	row := matchReview{}
	stale.apply(&row, source, true)
	if !row.Manual || row.Visual {
		t.Fatal("obsolete target", row)
	}
	conflict := matcher
	conflict.specific = append(slices.Clone(matcher.specific), matcher.general...)
	row = matchReview{}
	conflict.resolve(&row, source, true, map[string]shopmodules.Observation{"taschino": {Verdict: "yes"}})
	if !row.Manual || row.CodeID != 0 {
		t.Fatal("visual conflict", row)
	}
}

func TestRemoVisionFingerprint(t *testing.T) {
	data := shopmodules.VisionInput{Photos: [][]byte{{1}, {2}}, Name: "Polo", Details: "Cotone"}
	original := visionFingerprint("store1", "model", data)
	data.Conditions = []string{"taschino"}
	if original != visionFingerprint("store1", "model", data) {
		t.Fatal("target changes should not expire independent features")
	}
	if original == visionFingerprint("store2", "model", data) || original == visionFingerprint("store1", "other", data) {
		t.Fatal("profile isolation")
	}
	data.Details = "Lana"
	if original == visionFingerprint("store1", "model", data) {
		t.Fatal("changed description")
	}
	data.Details = "Cotone"
	data.Photos[1][0] = 3
	if original == visionFingerprint("store1", "model", data) {
		t.Fatal("changed image")
	}
}
