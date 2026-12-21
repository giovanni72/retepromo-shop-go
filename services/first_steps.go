package services

import (
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
)

type FirstSteps struct {
	Assisted      bool  `json:"assisted"`
	Welcomed      bool  `json:"welcomed"`
	Hidden        bool  `json:"hidden"`
	LogoSkipped   bool  `json:"logoSkipped"`
	TaxesVerified bool  `json:"taxesVerified"`
	DemoThrough   int64 `json:"-"`
}

func OwnerSteps(r *web.Request) *db.Query {
	user := models.CurrentUser(r)
	_, support := adminaccess.CurrentSupport(r)
	if !From(r).Managed || support || !user.CanAccessAdmin() || *user.AdminRoleID != models.OwnerRoleID || !adminaccess.CurrentSession(r, user) {
		return nil
	}
	query := db.Table("shop_first_steps").WhereEq("owner_id", user.ID)
	// The initial assisted credentials have version zero until handover.
	if user.AdminAccessVersion == 0 {
		query = query.WhereEq("assisted", false)
	}
	return query
}

func LoadFirstSteps(r *web.Request) (*FirstSteps, error) {
	query := OwnerSteps(r)
	if query == nil {
		return nil, nil
	}
	state, err := query.First[FirstSteps](db.Writer(r))
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &state, nil
}
