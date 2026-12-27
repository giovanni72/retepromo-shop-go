package shops

import (
	"testing"

	"app/internal/shopmodules"
)

func TestRemoGarmentPreferenceMixedDraft(t *testing.T) {
	const line = "quando sei indeciso per un indumento appartenenza di sesso tra uomo e donna, assegna a uomo"
	in := shopmodules.InstructionInput{Section: "general", Lines: []string{line}}
	generate := func(other shopmodules.InstructionInput) (*shopmodules.InstructionPlan, error) {
		if len(other.Lines) != 1 || other.Lines[0] != "Verifica le polo" || other.Section != "general" {
			t.Fatal(other)
		}
		return &shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{{Line: 1, Area: "categories", Action: "review", All: []string{"polo"}}}}, nil
	}
	plan, err := compileInstructions(in, generate)
	if err != nil || !in.Accepts(*plan) || plan.Rules[0].Action != "prefer_menswear" {
		t.Fatal(plan, err)
	}
	in.Lines = append(in.Lines, "Verifica le polo")
	plan, err = compileInstructions(in, generate)
	if err != nil || !in.Accepts(*plan) || plan.Rules[1].Action != "review" {
		t.Fatal(plan, err)
	}
	for _, bad := range []string{"non " + line, line + " solo per pantaloni", "Nel dubbio tra uomo e donna non assegnare a uomo"} {
		if shopmodules.PreferMenswear(bad) {
			t.Fatal(bad)
		}
	}
}
