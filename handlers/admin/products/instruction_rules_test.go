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
