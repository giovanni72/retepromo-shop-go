package storefront

import (
	"app/support/shoplocale"
	"context"
	"go.laravel.com/db"
)

type Edition struct {
	Slug, Locale, Alias string
	Excluded            bool
}
type Editions map[string]Edition

// IndexEditions is shared by the HTML head and the paginated XML maps.
func IndexEditions(ctx context.Context, kind string, slugs []string) (map[string]Editions, error) {
	out := map[string]Editions{}
	if len(slugs) == 0 {
		return out, nil
	}
	table := map[string]string{"products": "catalog_products", "brands": "catalog_brands", "catalog": "catalog_categories"}[kind]
	if table == "" {
		return out, nil
	}
	translated := "CASE WHEN s.locale='en' THEN EXISTS (SELECT FROM " + table + "_translations t WHERE t.entity_id=p.id AND t.locale=s.locale AND trim(t.name)<>'') ELSE coalesce(trim(p.localized_text->s.locale->>'name'),'')<>'' END"
	if kind == "products" {
		translated = "EXISTS(SELECT FROM catalog_products_translations t WHERE t.entity_id=p.id AND t.locale=s.locale AND trim(t.name)<>'')"
	}
	rows, err := db.Select[Edition](ctx, `SELECT p.slug,s.locale,s.local_slug AS alias,(s.exclude_missing AND NOT (`+translated+`)) AS excluded FROM `+table+` p JOIN store_seo s ON s.kind=? AND (s.target=p.id OR s.target=0) WHERE p.slug=ANY(?::text[]) AND (s.exclude_missing OR s.local_slug<>'')`, kind, slugs)
	if err != nil {
		return nil, err
	}
	l := shoplocale.For(ctx)
	for _, v := range rows {
		if out[v.Slug] == nil {
			out[v.Slug] = Editions{}
		}
		old := out[v.Slug][v.Locale]
		if v.Alias == "" {
			v.Alias = old.Alias
		}
		v.Excluded = (v.Excluded || old.Excluded) && v.Locale != "it" && v.Locale != l.Primary
		out[v.Slug][v.Locale] = v
	}
	return out, nil
}
func (e Editions) Path(code, local string) string {
	if alias := e[code].Alias; alias != "" {
		return "/products/" + alias
	}
	return local
}
