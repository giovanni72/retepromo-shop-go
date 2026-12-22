package catalogimport

import (
	"app/support/shoplocale"
	"context"
	"encoding/json"
	"go.laravel.com/db"
	"slices"
)

// Related IDs never cross databases. Match only entities already associated with the product.
type RelatedTexts map[string]map[string]json.RawMessage
type linkedText struct {
	Kind, Identity string
	ID, Secondary  int64
	Content        db.JSON[map[string]json.RawMessage]
}

func linkedTexts(ctx context.Context, id int64) ([]linkedText, error) {
	return db.Select[linkedText](ctx, `
 WITH product AS (SELECT id,brand_id,category_id FROM catalog_products WHERE id=?),
 axes AS (SELECT o.* FROM catalog_options o JOIN catalog_product_options po ON o.id=po.option_id JOIN product p ON p.id=po.product_id),
 details AS (SELECT g.id gid,g.name grp,g.localized_text gl,a.id aid,a.name attr,a.localized_text al,v.* FROM catalog_product_attributes v JOIN product p ON p.id=v.product_id JOIN catalog_attributes a ON v.attribute_id=a.id JOIN catalog_attribute_groups g ON g.id=a.group_id),
 printing AS (SELECT c.id cid,c.code,c.localized_text cl,t.id tid,t.name,t.localized_text tl,s.id sid,s.code pos,s.localized_text sl,l.id lid,l.code list_code,l.localized_text ll FROM product p JOIN product_print_codes pc ON pc.product_id=p.id JOIN print_codes c ON pc.code_id=c.id JOIN print_combinations b ON b.code_id=c.id AND b.active JOIN print_types t ON t.id=b.type_id AND t.active JOIN print_positions s ON s.id=b.position_id AND s.active LEFT JOIN print_lists l ON l.id=b.list_id WHERE c.active AND NOT EXISTS(SELECT FROM product_print_exclusions x WHERE x.product_id=p.id AND x.combination_id=b.id))
 SELECT 'catalog_brands' AS kind,b.slug::text AS identity,b.id,0::bigint AS secondary,b.localized_text AS content FROM catalog_brands b JOIN product p ON p.brand_id=b.id AND b.active
 UNION SELECT 'catalog_categories',c.slug,c.id,0,c.localized_text FROM catalog_categories c JOIN product p ON c.id=p.category_id OR c.id IN (SELECT category_id FROM catalog_product_categories WHERE product_id=p.id) WHERE c.active
 UNION SELECT 'catalog_options',o.name,o.id,0,o.localized_text FROM axes o
 UNION SELECT 'catalog_option_values',jsonb_build_array(o.name,v.name)::text,v.id,0,v.localized_text FROM catalog_option_values v JOIN axes o ON o.id=v.option_id JOIN catalog_variant_values vv ON vv.value_id=v.id JOIN catalog_variants cv ON cv.id=vv.variant_id JOIN product p ON cv.product_id=p.id WHERE cv.active
 UNION SELECT 'catalog_attribute_groups',grp,gid,0,gl FROM details
 UNION SELECT 'catalog_attributes',jsonb_build_array(grp,attr)::text,aid,0,al FROM details
 UNION SELECT 'catalog_product_attributes',jsonb_build_array(grp,attr,value)::text,product_id,aid,localized_text FROM details
 UNION SELECT 'print_codes',code,cid,0,cl FROM printing
 UNION SELECT 'print_types',name,tid,0,tl FROM printing
 UNION SELECT 'print_positions',pos,sid,0,sl FROM printing
 UNION SELECT 'print_lists',list_code,lid,0,ll FROM printing WHERE lid IS NOT NULL
 ORDER BY 1,3,4`, id)
}
func exportRelated(ctx context.Context, id int64) (RelatedTexts, error) {
	rows, err := linkedTexts(ctx, id)
	if err != nil {
		return nil, err
	}
	out := RelatedTexts{}
	for _, r := range rows {
		if len(r.Content.V) > 0 {
			out[r.Kind+":"+r.Identity] = r.Content.V
		}
	}
	return out, nil
}
func syncRelated(ctx context.Context, id int64, previous *RelatedTexts, next RelatedTexts, opts SyncOptions) error {
	if len(next) == 0 {
		return nil
	}
	registry, err := shoplocale.Load(ctx)
	if err != nil {
		return err
	}
	rows, err := linkedTexts(ctx, id)
	if err != nil {
		return err
	}
	if *previous == nil {
		*previous = RelatedTexts{}
	}
	for _, r := range rows {
		key := r.Kind + ":" + r.Identity
		if r.Kind == "catalog_brands" && !opts.Brands || r.Kind == "catalog_categories" && !opts.Categories {
			continue
		}
		for code, value := range next[key] {
			if code == "it" || code == "en" || !registry.Available(code) || opts.TranslationLocale != "" && code != opts.TranslationLocale {
				continue
			}
			local, old := string(r.Content.V[code]), string((*previous)[key][code])
			if !opts.RestoreTranslations && local != old && local != string(value) {
				if opts.Conflicts != nil && !slices.Contains(*opts.Conflicts, code) {
					*opts.Conflicts = append(*opts.Conflicts, code)
				}
				continue
			}
			q := db.Table(r.Kind)
			if r.Secondary != 0 {
				q = q.WhereEq("product_id", id).WhereEq("attribute_id", r.Secondary)
			} else {
				q = q.WhereEq("id", r.ID)
			}
			n, err := q.WhereRaw("(localized_text->?::text) IS NOT DISTINCT FROM NULLIF(?::text,'')::jsonb", code, local).Update(ctx, db.Values{"localized_text": db.Raw("localized_text || jsonb_build_object(?::text,?::jsonb)", code, string(value))})
			if err != nil {
				return err
			}
			if n == 1 {
				if (*previous)[key] == nil {
					(*previous)[key] = map[string]json.RawMessage{}
				}
				(*previous)[key][code] = value
			}
		}
	}
	return nil
}
