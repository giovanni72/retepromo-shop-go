package adminaccess

import "go.laravel.com/db"

type RoleTemplate struct {
	Name        string       `json:"name"`
	Permissions []Permission `json:"permissions"`
}

func (role Role) Templates() ([]RoleTemplate, error) {
	available := []RoleTemplate{}
	if !role.Has(RolesWrite) {
		return available, nil
	}
	for _, template := range []RoleTemplate{
		{"Direttore", []Permission{OverviewRead, ProductsWrite, ProductsCreate, ProductsBulk, ProductsImport, CategoriesWrite, BrandsWrite, CustomersWrite, CustomersCreate, GroupsWrite, OrdersWrite, OrdersStatus, PaymentsRead, MediaWrite, PagesWrite, PromotionsWrite}},
		{"Commerciale", []Permission{OverviewRead, OrdersWrite, CustomersWrite, CustomersCreate, ProductsRead, GroupsRead}},
		{"Responsabile catalogo", []Permission{ProductsWrite, ProductsCreate, ProductsImport, ProductsBulk, ProductsDelete, CategoriesWrite, BrandsWrite, MediaWrite}},
		{"Operatore catalogo", []Permission{ProductsCreate, ProductsWrite, CategoriesRead, BrandsRead, MediaRead}},
		{"Magazziniere", []Permission{OrdersStatus, ProductsRead}},
		{"Marketing", []Permission{PromotionsWrite, PagesWrite, MediaWrite, ProductsRead}},
		{"Amministrazione", []Permission{OverviewRead, OrdersRead, PaymentsCollect, PaymentsManage, PaymentsRefund, CustomersRead, TaxesRead}},
		{"Assistenza clienti", []Permission{CustomersRead, OrdersRead}},
		{"Lettore", []Permission{OverviewRead, ProductsRead, CategoriesRead, BrandsRead}},
	} {
		keys, err := NormalizePermissions(template.Permissions)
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
