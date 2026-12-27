package products

// Keep the normal index-bounded sample. Only a confirmed pass can supply
// priority IDs. Re-read their current assignments and deduplicate the sample.
func categoryExamples(ids, preferred []int64, limit int) (string, []any) {
	sample := `SELECT product_id FROM catalog_product_categories WHERE category_id=c.id ORDER BY product_id DESC LIMIT ?`
	args := []any{ids, limit}
	order := ""
	if len(preferred) > 0 {
		sample = `SELECT product_id FROM ((` + sample + `)
 UNION SELECT product_id FROM catalog_product_categories WHERE category_id=c.id AND product_id=ANY(?::bigint[])) candidates
 ORDER BY array_position(?::bigint[], product_id) NULLS LAST, product_id DESC LIMIT ?`
		args = append(args, preferred, preferred, limit)
		// The join can reorder the sample before it reaches the AI prompt.
		if limit == 2 {
			order = " ORDER BY c.id, array_position(?::bigint[], p.id) NULLS LAST, p.id DESC"
			args = append(args, preferred)
		}
	}
	return `FROM unnest(?::bigint[]) AS c(id)
 CROSS JOIN LATERAL (` + sample + `) ex JOIN catalog_products p ON p.id=ex.product_id
 WHERE NOT EXISTS (SELECT 1 FROM catalog_product_categories other WHERE other.product_id=p.id AND other.category_id<>c.id)` + order, args
}

func printExamples(ids, preferred []int64, limit int) (string, []any) {
	order := "product_id DESC"
	sampleOrder := "a.n,a.code_id"
	if limit == 2 {
		sampleOrder = "a.code_id,a.n"
	}
	join := ""
	var args []any
	if len(preferred) > 0 {
		join = " LEFT JOIN unnest(?::bigint[]) WITH ORDINALITY AS priority(product_id,rank) USING(product_id)"
		order = "priority.rank NULLS LAST, product_id DESC"
		args = append(args, preferred)
	}
	return `FROM (SELECT code_id,product_id,row_number() OVER (PARTITION BY code_id ORDER BY ` + order + `) AS n
 FROM product_print_codes` + join + ` WHERE code_id=ANY(?::bigint[])) a JOIN catalog_products p ON p.id=a.product_id
 WHERE a.n<=? AND NOT EXISTS (SELECT FROM product_print_exclusions e WHERE e.product_id=p.id)
 ORDER BY ` + sampleOrder, append(args, ids, limit)
}
