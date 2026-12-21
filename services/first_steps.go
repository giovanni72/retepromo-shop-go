package services

import (
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
)

type FirstSteps struct {
	Operator      bool  `json:"operator" db:"-"`
	Assisted      bool  `json:"assisted"`
	Welcomed      bool  `json:"welcomed"`
	Hidden        bool  `json:"hidden"`
	LogoSkipped   bool  `json:"logoSkipped"`
	TaxesVerified bool  `json:"taxesVerified"`
	DemoThrough   int64 `json:"-"`
}

func LoadFirstSteps(r *web.Request) (*FirstSteps, error) {
	user := models.CurrentUser(r)
	_, support := adminaccess.CurrentSupport(r)
	if !From(r).Managed || !user.CanAccessAdmin() || *user.AdminRoleID != models.OwnerRoleID || !adminaccess.CurrentSession(r, user) {
		return nil, nil
	}
	query := db.Table("shop_first_steps").WhereEq("owner_id", user.ID)
	state, err := query.First[FirstSteps](db.Writer(r))
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	state.Operator = support || (state.Assisted && user.AdminAccessVersion == 0)
	if state.Operator {
		state.Hidden = false
	}
	return &state, nil
}
