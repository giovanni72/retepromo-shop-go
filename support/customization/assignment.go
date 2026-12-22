package customization

import (
	"app/support/adminaccess"
	"app/support/shoplocale"
	"context"
	"database/sql"
	"errors"

	p "app/internal/configprotocol"
	"go.laravel.com/db"
)

type printCode struct {
	ID     int64  `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

type printChoice struct {
	ID            int64  `json:"id"`
	CodeID        int64  `json:"code_id"`
	PositionID    int64  `json:"position_id"`
	Position      string `json:"position"`
	Technique     string `json:"technique"`
	MissingPrices bool   `json:"missing_prices"`
}

type PrintEditor struct {
	Codes      []printCode   `json:"codes"`
	Choices    []printChoice `json:"choices"`
	Assignment p.Assignment  `json:"assignment"`
}

func LoadPrintEditor(ctx context.Context, id int64) (PrintEditor, error) {
	var editor PrintEditor
	a, err := db.Table("product_print_codes").WhereEq("product_id", id).First[struct {
		CodeID  int64
		Minimum int
	}](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		a.Minimum = 1
	} else if err != nil {
		return editor, err
	}
	editor.Assignment = p.Assignment{CodeID: &a.CodeID, Minimum: a.Minimum, Excluded: []int64{}}
	if a.CodeID != 0 {
		editor.Assignment.Excluded, err = db.Table("product_print_exclusions").WhereEq("product_id", id).WhereEq("code_id", a.CodeID).Pluck[int64](ctx, "combination_id")
		if err != nil {
			return editor, err
		}
	}
	locale := adminaccess.Locale(ctx)
	editor.Codes, err = db.Select[printCode](ctx, `SELECT id,code,`+shoplocale.Column("print_codes", "name", "name", locale)+` AS name,active FROM print_codes WHERE active OR id=? ORDER BY code,id`, a.CodeID)
	if err != nil {
		return editor, err
	}
	editor.Choices, err = db.Select[printChoice](ctx, `SELECT b.id,b.code_id,b.position_id,`+shoplocale.Column("pos", "name", "pos.name", locale)+` AS position,`+shoplocale.Column("t", "name", "t.name", locale)+` AS technique,
 (NOT EXISTS (SELECT FROM print_tiers WHERE active) OR EXISTS (
   SELECT FROM print_tiers tier WHERE tier.active AND NOT EXISTS (
     SELECT FROM print_prices price WHERE price.combination_id=b.id AND price.tier_id=tier.id
   )
 )) AS missing_prices
 FROM print_combinations b JOIN print_types t ON t.id=b.type_id JOIN print_positions pos ON pos.id=b.position_id
 JOIN print_codes c ON c.id=b.code_id
 WHERE c.active AND b.active AND t.active AND pos.active
 ORDER BY b.code_id,pos.sort_order,pos.id,t.sort_order,t.id`)
	return editor, err
}

var ErrInvalidAssignment = errors.New("invalid print assignment")

func SaveAssignment(ctx context.Context, id int64, f p.Assignment) error {
	if *f.CodeID != 0 {
		rows, err := db.Select[struct{ Allowed bool }](ctx, `SELECT active OR EXISTS(
 SELECT FROM product_print_codes WHERE product_id=? AND code_id=c.id) AS allowed
 FROM print_codes c WHERE id=? FOR SHARE`, id, *f.CodeID)
		if err != nil {
			return err
		}
		if len(rows) == 0 || !rows[0].Allowed {
			return ErrInvalidAssignment
		}
	}
	if len(f.Excluded) > 0 {
		// A disabled combination can only be kept if it was already excluded for this product.
		count, err := db.Table("print_combinations AS b").
			Join("print_types AS t", "t.id", "=", "b.type_id").
			Join("print_positions AS pos", "pos.id", "=", "b.position_id").
			Join("print_codes AS c", "c.id", "=", "b.code_id").
			WhereEq("b.code_id", *f.CodeID).WhereIn("b.id", f.Excluded).
			WhereRaw(`((c.active AND b.active AND t.active AND pos.active) OR EXISTS (
 SELECT FROM product_print_exclusions e WHERE e.product_id=? AND e.combination_id=b.id))`, id).Count(ctx)
		if err != nil {
			return err
		}
		if count != len(f.Excluded) {
			return ErrInvalidAssignment
		}
	}
	if _, err := db.Table("product_print_codes").WhereEq("product_id", id).Delete(ctx); err != nil {
		return err
	}
	if *f.CodeID == 0 {
		return nil
	}
	if err := db.Table("product_print_codes").Insert(ctx, db.Values{"product_id": id, "code_id": *f.CodeID, "minimum": f.Minimum}); err != nil {
		return err
	}
	if len(f.Excluded) == 0 {
		return nil
	}
	rows := make([]db.Values, len(f.Excluded))
	for i, combo := range f.Excluded {
		rows[i] = db.Values{"product_id": id, "code_id": *f.CodeID, "combination_id": combo}
	}
	return db.Table("product_print_exclusions").Insert(ctx, rows...)
}
