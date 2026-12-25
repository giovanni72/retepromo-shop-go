package catalog

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/shoplocale"
)

var AttributeGroups = db.Table("catalog_attribute_groups")
var Attributes = db.Table("catalog_attributes")
var productAttributes = db.Table("catalog_product_attributes")
var relatedProducts = db.Table("catalog_related_products")

type AttributeGroup struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	NameEN    string `json:"name_en"`
	SortOrder int    `json:"sort_order"`
	Revision  int64  `json:"revision"`
}

type Attribute struct {
	AttributeGroup
	GroupID int64 `json:"group_id"`
}

type AttributeValue struct {
	AttributeID int64  `json:"attribute_id"`
	Value       string `json:"value"`
	ValueEN     string `json:"value_en"`
	SortOrder   *int   `json:"sort_order" db:"position"`
}

const MaxProductAttributes = 100

type Specification struct {
	AttributeValue
	Name        string `json:"name"`
	NameEN      string `json:"name_en"`
	GroupID     int64  `json:"group_id"`
	GroupName   string `json:"group_name"`
	GroupNameEN string `json:"group_name_en"`
}

type ProductChoice struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Model string `json:"model"`
}

func SpecificationValues(ctx context.Context, id int64) ([]AttributeValue, error) {
	return productAttributes.WhereEq("product_id", id).OrderBy("position").OrderBy("attribute_id").Get[AttributeValue](ctx)
}

func ProductAttributeValues(productID int64) *db.Query {
	return productAttributes.WhereEq("product_id", productID)
}

func CheckAttributeValue(ctx context.Context, issues *validation.Errors, prefix string, value AttributeValue) {
	CheckText(ctx, issues, prefix+"value", value.Value, 500, true, false)
	CheckText(ctx, issues, prefix+"value_en", value.ValueEN, 500, false, false)
	if value.SortOrder != nil && (*value.SortOrder < 0 || *value.SortOrder > MaxQuantity) {
		issues.Add(prefix+"sort_order", lang.Get(ctx, "Enter a position from 0 to 999999."))
	}
}

func Specifications(ctx context.Context, id int64) ([]Specification, error) {
	locale := shoplocale.Current(ctx)
	return db.Table("catalog_product_attributes AS v").
		Join("catalog_attributes AS a", "a.id", "=", "v.attribute_id").
		Join("catalog_attribute_groups AS g", "g.id", "=", "a.group_id").
		WhereEq("v.product_id", id).WhereIn("v.product_id", PublicProducts.Select("id")).
		Select("v.attribute_id", "v.value_en", "v.position", "a.name_en", "g.id AS group_id", "g.name_en AS group_name_en").
		SelectRaw(shoplocale.Column("v", "name", "v.value", locale) + " AS value," + shoplocale.Column("a", "name", "a.name", locale) + " AS name," + shoplocale.Column("g", "name", "g.name", locale) + " AS group_name").
		OrderBy("g.sort_order").OrderByRaw("lower(g.name)").OrderBy("g.id").OrderBy("v.position").
		OrderBy("a.sort_order").OrderByRaw("lower(a.name)").OrderBy("a.id").Get[Specification](ctx)
}

func RelatedChoices(ctx context.Context, id int64) ([]ProductChoice, error) {
	return db.Table("catalog_related_products AS r").Join("catalog_products AS p", "p.id", "=", "r.related_id").
		WhereEq("r.product_id", id).Select("p.id", "p.name", "p.model").OrderBy("r.position").Get[ProductChoice](ctx)
}

func RelatedCandidates(ctx context.Context, id int64, search string) ([]ProductChoice, error) {
	if search == "" {
		return []ProductChoice{}, nil
	}
	return db.Table("catalog_products").Where("id", "<>", id).
		WhereRaw("(strpos(lower(name), lower(?)) > 0 OR strpos(lower(model), lower(?)) > 0)", search, search).
		Select("id", "name", "model").OrderByRaw("lower(name)").OrderBy("id").Limit(25).Get[ProductChoice](ctx)
}

func PublicRelated(ctx context.Context, source models.CatalogProduct) (*db.Query, error) {
	manual := relatedProducts.WhereEq("product_id", source.ID)
	exists, err := manual.Exists(ctx)
	if err != nil {
		return nil, err
	}
	query := PublicProducts.Where("id", "<>", source.ID)
	if exists {
		return query.WhereIn("id", manual.Select("related_id")).
			OrderBySub(manual.WhereColumn("related_id", "=", "catalog_products.id").Select("position")).Limit(4), nil
	}
	useCategory := source.RelatedMode == "category" || source.RelatedMode == "either"
	useBrand := (source.RelatedMode == "brand" || source.RelatedMode == "either") && source.BrandID != nil
	assigned := ProductCategories.WhereEq("product_id", source.ID).Select("category_id")
	active := ActiveCategories.WhereIn("id", assigned).Select("id")
	shared := ProductCategories.WhereIn("category_id", active).Select("product_id")
	switch {
	case useCategory && useBrand:
		query = query.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("id", shared).OrWhere("brand_id", "=", *source.BrandID)
		})
	case useCategory:
		query = query.WhereIn("id", shared)
	case useBrand:
		query = query.WhereEq("brand_id", *source.BrandID)
	default:
		return nil, nil
	}
	return query.OrderByRaw("lower(name)").OrderBy("id").Limit(4), nil
}

func SaveProductDetails(ctx context.Context, id int64, attributes *[]AttributeValue, related *[]int64) error {
	if attributes != nil {
		if err := saveSpecifications(ctx, id, *attributes); err != nil {
			return err
		}
	}
	if related != nil {
		return saveRelated(ctx, id, *related)
	}
	return nil
}

func saveSpecifications(ctx context.Context, id int64, values []AttributeValue) error {
	if len(values) > MaxProductAttributes {
		return Invalid("attributes", lang.Get(ctx, "You can assign up to 100 attributes."))
	}
	ids := make([]int64, 0, len(values))
	for _, entry := range values {
		ids = append(ids, entry.AttributeID)
	}
	found, err := Attributes.WhereIn("id", ids).SharedLock().Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}
	available := map[int64]bool{}
	for _, attributeID := range found {
		available[attributeID] = true
	}
	var invalid validation.Errors
	rows := make([]db.Values, 0, len(values))
	for i, value := range values {
		field := fmt.Sprintf("attributes.%d", i)
		if !available[value.AttributeID] {
			invalid.Add(field+".attribute_id", lang.Get(ctx, "Choose an existing attribute that is not already used."))
		}
		delete(available, value.AttributeID)
		CheckAttributeValue(ctx, &invalid, field+".", value)
		position := i + 1
		if value.SortOrder != nil {
			position = *value.SortOrder
		}
		rows = append(rows, db.Values{"product_id": id, "attribute_id": value.AttributeID, "value": value.Value, "value_en": value.ValueEN, "position": position})
	}
	if len(invalid) > 0 {
		return &web.InputError{Fields: invalid}
	}
	if _, err := db.Exec(ctx, "DELETE FROM catalog_product_attributes WHERE product_id=? AND NOT (attribute_id=ANY(?::bigint[]))", id, ids); err != nil {
		return err
	}
	if len(rows) > 0 {
		_, err := productAttributes.Upsert(ctx, rows, []string{"product_id", "attribute_id"}, []string{"value", "value_en", "position"})
		return err
	}
	return nil
}

func saveRelated(ctx context.Context, id int64, targets []int64) error {
	if len(targets) > 12 {
		return Invalid("related_ids", lang.Get(ctx, "You can link up to 12 products."))
	}
	count, err := db.Table("catalog_products").Where("id", "<>", id).WhereIn("id", targets).Count(ctx)
	if err != nil {
		return err
	}
	if count != len(targets) {
		return Invalid("related_ids", lang.Get(ctx, "Choose existing, distinct products other than the current one."))
	}
	if _, err := relatedProducts.WhereEq("product_id", id).Delete(ctx); err != nil {
		return err
	}
	rows := make([]db.Values, len(targets))
	for i, target := range targets {
		rows[i] = db.Values{"product_id": id, "related_id": target, "position": i + 1}
	}
	if len(rows) > 0 {
		return relatedProducts.Insert(ctx, rows...)
	}
	return nil
}
