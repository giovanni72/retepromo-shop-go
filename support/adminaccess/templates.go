package adminaccess

import (
	"context"

	"go.laravel.com/db"

	"app/models"
)

type RoleTemplate struct {
	Name        string       `json:"name"`
	Permissions []Permission `json:"permissions"`
}

// InitializeShopRoles runs only on a newly provisioned shop, before its first administrator exists.
func InitializeShopRoles(ctx context.Context) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		owner, err := Roles.Find[Role](ctx, models.OwnerRoleID)
		if err != nil {
			return err
		}
		templates, err := owner.Templates(ctx)
		if err != nil {
			return err
		}
		for _, template := range templates {
			permissions := db.NewJSON(template.Permissions)
			// Migrations already provide the basic reader and graphic designer roles.
			if template.Name == "Grafico" {
				continue
			}
			if template.Name == "Lettore" {
				count, err := Roles.WhereEq("name", template.Name).Update(ctx, db.Values{"permissions": permissions, "revision": db.Raw("revision + 1")})
				if err != nil {
					return err
				}
				if count == 1 {
					continue
				}
			}
			if err := Roles.Insert(ctx, db.Values{"name": template.Name, "permissions": permissions}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (role Role) Templates(ctx context.Context) ([]RoleTemplate, error) {
	available := []RoleTemplate{}
	if !role.Has(RolesWrite) {
		return available, nil
	}
	for _, template := range []RoleTemplate{
		{"Direttore", []Permission{OverviewRead, ProductsWrite, ProductsCreate, ProductsPromotions, VariantsCreate, VariantsDelete, ProductsBulk, ProductsImport, CategoriesWrite, BrandsWrite, CustomersWrite, CustomersCreate, GroupsWrite, OrdersWrite, MockupsManage, MockupsApprove, OrdersStatus, PaymentsRead, MediaWrite, PagesWrite, PromotionsWrite}},
		{"Commerciale", []Permission{OverviewRead, OrdersWrite, MockupsManage, MockupsApprove, CustomersWrite, CustomersCreate, ProductsRead, GroupsRead}},
		{"Responsabile catalogo", []Permission{ProductsWrite, ProductsCreate, ProductsPromotions, VariantsCreate, VariantsDelete, ProductsImport, ProductsBulk, ProductsDelete, CategoriesWrite, BrandsWrite, MediaWrite}},
		{"Operatore catalogo", []Permission{ProductsCreate, ProductsWrite, VariantsCreate, CategoriesRead, BrandsRead, MediaRead}},
		{"Grafico", []Permission{MockupsManage}},
		{"Magazziniere", []Permission{OrdersStatus, ProductsRead}},
		{"Marketing", []Permission{PromotionsWrite, PagesWrite, MediaWrite, ProductsRead}},
		{"Amministrazione", []Permission{OverviewRead, OrdersRead, PaymentsCollect, PaymentsManage, PaymentsRefund, CustomersRead, TaxesRead}},
		{"Assistenza clienti", []Permission{CustomersRead, OrdersRead}},
		{"Lettore", []Permission{OverviewRead, ProductsRead, CategoriesRead, BrandsRead}},
	} {
		keys, err := NormalizePermissions(ctx, template.Permissions)
		if err != nil {
			return nil, err
		}
		if role.MayGrant(Role{Permissions: db.NewJSON(keys)}) {
			template.Permissions = keys
			available = append(available, template)
		}
	}
	return available, nil
}
