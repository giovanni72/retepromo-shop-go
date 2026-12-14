package sharedcatalog

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var sorts = map[string]string{"": "original_id", "id": "original_id", "name": "title", "type": "variants", "variants": "variants", "price": "cost", "stock": "qty", "status": "status", "brand": "brand", "category": "category", "image": "image", "model": "model", "updated_at": "modified"}
var operators = map[string]string{"": "=", "gt": ">", "lt": "<"}

func ValidFilters(a map[string]string) bool {
	for k, v := range a {
		switch k {
		case "per_page":
			if v != "25" && v != "50" && v != "100" && v != "500" {
				return false
			}
		case "price":
			if !amount.MatchString(strings.Replace(v, ",", ".", 1)) {
				return false
			}
		case "stock", "product":
			if _, err := strconv.ParseUint(v, 10, 63); err != nil {
				return false
			}
		case "modified_date":
			if _, err := time.Parse(time.DateOnly, v); err != nil {
				return false
			}
		case "sort":
			if sorts[v] == "" {
				return false
			}
		case "direction":
			if v != "asc" && v != "desc" {
				return false
			}
		case "type":
			if v != "simple" && v != "variable" {
				return false
			}
		case "status":
			if v != "draft" && v != "published" {
				return false
			}
		case "price_op", "stock_op":
			if operators[v] == "" {
				return false
			}
		case "model":
		default:
			return false
		}
	}
	return true
}
func (c *Catalog) list(ctx context.Context, f *Filters, out Results) (Results, error) {
	a := f.Advanced
	if !ValidFilters(a) {
		return out, ErrCorrection
	}
	size, _ := strconv.Atoi(a["per_page"])
	if size == 0 {
		size = 25
	}
	order := sorts[a["sort"]]
	if a["direction"] == "desc" {
		order += " DESC"
	}
	query := `WITH products AS (SELECT e.original_id,body->'Product' p,body,
(SELECT min(created_at) FROM catalog_entries h JOIN catalog_events USING(revision) WHERE h.object_digest=e.object_digest AND h.original_id=e.original_id AND supplier=$12) modified
FROM catalog_entries e JOIN catalog_objects ON digest=object_digest WHERE e.revision=$1),
rows AS (SELECT original_id,modified,p->>'image' image,p->>'model' model,coalesce(nullif(p#>>'{italian,name}',''),p#>>'{english,name}') title,
body#>>'{Brand,name}' brand,body->>'Category' category,coalesce(body->>'Status','published') status,
(p->>'price')::numeric cost,coalesce(jsonb_array_length(nullif(p->'variants','null')),0) variants,
case when p->>'kind'='simple' then (p->>'stock')::bigint else coalesce((select sum((v->>'stock')::bigint) from jsonb_array_elements(nullif(p->'variants','null')) v where v->>'active'='true'),0) end qty
FROM products WHERE ($2::bigint=0 OR (body#>>'{Brand,id}')::bigint=$2) AND ($3::text='' OR body->>'Category'=$3)
AND strpos(lower(concat_ws(' ',p->>'model',p#>>'{italian,name}',p#>>'{english,name}',p->>'variants',body#>>'{Editorial,Slug}')),lower($4))>0)
SELECT original_id,modified,count(*) over() FROM rows WHERE ($5='' OR original_id=nullif($5,'')::bigint) AND strpos(lower(model),lower($6))>0 AND ($7='' OR status=$7) AND ($8='' OR (variants>0)=($8='variable')) AND ($9='' OR cost ` + operators[a["price_op"]] + ` nullif($9,'')::numeric) AND ($10='' OR qty ` + operators[a["stock_op"]] + ` nullif($10,'')::bigint) AND ($11='' OR (modified AT TIME ZONE 'Europe/Rome')::date=nullif($11,'')::date) ORDER BY ` + order + `,original_id LIMIT $13 OFFSET $14`
	rows, err := c.conn.Pool().QueryContext(ctx, query, out.Revision, f.Brand, f.Category, f.Search, a["product"], a["model"], a["status"], a["type"], strings.Replace(a["price"], ",", ".", 1), a["stock"], a["modified_date"], f.Supplier, size, (f.Page-1)*size)
	if err != nil {
		return out, fmt.Errorf("lista: %w", err)
	}
	defer rows.Close()
	out.Modified = map[int64]string{}
	for rows.Next() {
		var row Summary
		var modified time.Time
		if err := rows.Scan(&row.ID, &modified, &out.Total); err != nil {
			return out, err
		}
		out.Modified[row.ID] = modified.Format(time.RFC3339)
		out.Items = append(out.Items, row)
	}
	out.More = out.Total > size*f.Page
	return out, rows.Err()
}
