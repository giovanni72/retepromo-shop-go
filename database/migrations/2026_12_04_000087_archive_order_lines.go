package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func archiveOrderLines(ctx context.Context) error {
	if err := schema.Create(ctx, "shop_order_lines", func(t *schema.Blueprint) {
		t.ID()
		t.ForeignID("order_id").References("shop_orders", "id").RestrictOnDelete()
		t.BigInteger("revision")
		t.Integer("position")
		t.JSONB("details")
		t.Unique("order_id", "revision", "position")
		t.Check("shop_order_line_position", "revision >= 0 AND position > 0")
	}); err != nil {
		return err
	}
	for _, statement := range []string{
		`CREATE FUNCTION copy_shop_order_lines() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF TG_OP = 'UPDATE' THEN
				IF NEW.commercial_revision = OLD.commercial_revision AND
				   (NEW.snapshot->'lines') IS NOT DISTINCT FROM (OLD.snapshot->'lines') THEN
					RETURN NEW;
				END IF;
				IF NEW.commercial_revision <> OLD.commercial_revision + 1 THEN
					RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'order lines require a new commercial revision';
				END IF;
			END IF;
			INSERT INTO shop_order_lines (order_id, revision, position, details)
				SELECT NEW.id, NEW.commercial_revision, ordinality, line
				FROM jsonb_array_elements(CASE WHEN jsonb_typeof(NEW.snapshot->'lines') = 'array'
					THEN NEW.snapshot->'lines' ELSE '[]'::jsonb END) WITH ORDINALITY AS lines(line, ordinality);
			RETURN NEW;
		END; $$`,
		`CREATE TRIGGER copy_shop_order_lines AFTER INSERT OR UPDATE OF commercial_revision, snapshot ON shop_orders
			FOR EACH ROW EXECUTE FUNCTION copy_shop_order_lines()`,
		`WITH snapshots AS (
			SELECT id AS order_id, commercial_revision AS revision, snapshot, 1 AS priority FROM shop_orders
			UNION ALL
			SELECT order_id, revision, snapshot, 2 FROM shop_order_commercial_history
			UNION ALL
			SELECT order_id, revision - 1, previous, 3 FROM shop_order_commercial_history
				WHERE revision > 0 AND previous IS NOT NULL
		), revisions AS (
			SELECT DISTINCT ON (order_id, revision) order_id, revision, snapshot
				FROM snapshots ORDER BY order_id, revision, priority
		)
		INSERT INTO shop_order_lines (order_id, revision, position, details)
			SELECT order_id, revision, ordinality, line
			FROM revisions CROSS JOIN LATERAL
			jsonb_array_elements(CASE WHEN jsonb_typeof(snapshot->'lines') = 'array'
				THEN snapshot->'lines' ELSE '[]'::jsonb END) WITH ORDINALITY AS lines(line, ordinality)
			ORDER BY order_id, revision, ordinality`,
		`CREATE INDEX shop_order_lines_merchandise ON shop_order_lines
			(order_id, revision, (details->>'product_id'), (COALESCE(details->>'variant_id', '0')))`,
		`CREATE FUNCTION reject_shop_order_line_change() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'order lines are immutable';
		END; $$`,
		`CREATE TRIGGER shop_order_lines_immutable BEFORE UPDATE OR DELETE ON shop_order_lines
			FOR EACH ROW EXECUTE FUNCTION reject_shop_order_line_change()`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
