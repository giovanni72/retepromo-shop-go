package migrations

import (
	"context"

	"go.laravel.com/db"
)

func homeRevisions(ctx context.Context) error {
	_, err := db.Exec(ctx, `
ALTER TABLE store_home_editor ADD COLUMN public_revision bigint NOT NULL DEFAULT 0;
UPDATE store_home_editor SET public_revision=revision;
ALTER TABLE store_home_versions ADD COLUMN author_id bigint, ADD COLUMN superseded boolean NOT NULL DEFAULT false;
UPDATE store_home_versions v SET author_id=e.administrator_id FROM operation_events e
 WHERE e.resource='store_home_versions' AND e.action='INSERT' AND e.resource_key=v.revision::text;
CREATE INDEX home_drafts_by_author ON store_home_versions(author_id,revision DESC) WHERE mode='draft';
CREATE INDEX home_campaign_windows ON store_home_versions(starts_at,ends_at) WHERE mode='scheduled' AND NOT superseded;

-- Local selections are bound once. Shared designs travel by slug between databases.
WITH choices AS (
 SELECT v.revision, block.pos, selection.kind, val.slug, val.idx
 FROM store_home_versions v
 CROSS JOIN LATERAL jsonb_array_elements(v.sections) WITH ORDINALITY AS block(section,pos)
 CROSS JOIN (VALUES ('products'),('categories'),('brands')) selection(kind)
 CROSS JOIN LATERAL jsonb_array_elements_text(NULLIF(block.section->selection.kind,'null'::jsonb)) WITH ORDINALITY AS val(slug,idx)
 WHERE v.mode <> 'template'
), targets AS (
 SELECT c.revision,c.pos,c.kind,COALESCE('@'||COALESCE(p.id,k.id,b.id,h.target)::text,'!'||c.slug) AS ref,min(c.idx) AS idx
 FROM choices c
 LEFT JOIN catalog_products p ON c.kind='products' AND p.slug=c.slug
 LEFT JOIN catalog_categories k ON c.kind='categories' AND k.slug=c.slug
 LEFT JOIN catalog_brands b ON c.kind='brands' AND b.slug=c.slug
 LEFT JOIN store_slug_history h ON h.kind=CASE WHEN c.kind='categories' THEN 'catalog' ELSE c.kind END AND h.slug=c.slug
 GROUP BY c.revision,c.pos,c.kind,ref
), resolved AS (
 SELECT revision,pos,kind,jsonb_agg(ref ORDER BY idx) AS list FROM targets GROUP BY revision,pos,kind
), bound AS (
 SELECT revision,pos,jsonb_object_agg(kind,list) AS refs FROM resolved GROUP BY revision,pos
), layouts AS (
 SELECT v.revision,jsonb_agg(s.block || COALESCE(b.refs,'{}'::jsonb)
   || jsonb_build_object('fallback',COALESCE(original.locale,shop.primary_locale,'it')) ORDER BY s.pos) AS sections
 FROM store_home_versions v CROSS JOIN LATERAL jsonb_array_elements(v.sections) WITH ORDINALITY AS s(block,pos)
 LEFT JOIN store_identity shop ON shop.id=1
 LEFT JOIN LATERAL (
   SELECT copy.key AS locale FROM jsonb_array_elements(
     COALESCE(NULLIF(s.block->'tiles','null'::jsonb),'[]') || jsonb_build_array(s.block)
   ) t(item) CROSS JOIN LATERAL jsonb_each(NULLIF(t.item->'copy','null'::jsonb)) copy
   WHERE btrim(concat(copy.value->>'title',copy.value->>'text',copy.value->>'button',copy.value->>'alt'))<>''
   GROUP BY copy.key ORDER BY (copy.key=shop.primary_locale) DESC, (copy.key='it') DESC, count(*) DESC, copy.key LIMIT 1
 ) original ON true
 LEFT JOIN bound b ON b.revision=v.revision AND b.pos=s.pos
 WHERE v.mode<>'template'
 GROUP BY v.revision
)
UPDATE store_home_versions v SET sections=l.sections FROM layouts l WHERE v.revision=l.revision;
`)
	return err
}
