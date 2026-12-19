package migrations

import (
	"context"

	"go.laravel.com/db"
)

func orderMockups(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE TABLE order_mockups (
			order_id bigint NOT NULL REFERENCES shop_orders ON DELETE CASCADE, revision bigint NOT NULL,
			version bigint NOT NULL DEFAULT 0,
			state text NOT NULL CHECK(state IN ('none','to_prepare','awaiting_confirmation','revision','confirmed')),
			digest text UNIQUE, expires_at timestamptz, notes text NOT NULL DEFAULT '',
			history jsonb NOT NULL DEFAULT '[]', PRIMARY KEY(order_id,revision),
			CHECK ((state='awaiting_confirmation') = (digest IS NOT NULL AND expires_at IS NOT NULL)))`,
		`CREATE TABLE order_mockup_files (
			id bigserial PRIMARY KEY, order_id bigint NOT NULL, revision bigint NOT NULL,
			filename text NOT NULL, content bytea NOT NULL, caption text NOT NULL,
			FOREIGN KEY(order_id,revision) REFERENCES order_mockups ON DELETE CASCADE)`,
		`CREATE INDEX mockup_files_order ON order_mockup_files(order_id,revision)`,
		`CREATE FUNCTION initial_mockup_state(data jsonb) RETURNS text LANGUAGE sql IMMUTABLE AS $$
			SELECT CASE WHEN EXISTS (
				SELECT 1 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(data->'lines')='array'
					THEN data->'lines' ELSE '[]'::jsonb END) AS line
				WHERE jsonb_typeof(line->'prints')='array' AND line->'prints' <> '[]'::jsonb
			) THEN 'to_prepare' ELSE 'none' END $$`,
		`CREATE FUNCTION create_order_mockup() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF TG_OP='INSERT' OR NEW.commercial_revision <> OLD.commercial_revision THEN
					INSERT INTO order_mockups(order_id,revision,state) VALUES(NEW.id,NEW.commercial_revision,initial_mockup_state(NEW.snapshot));
				END IF;
				RETURN NEW;
			END; $$`,
		`CREATE TRIGGER create_order_mockup AFTER INSERT OR UPDATE OF commercial_revision ON shop_orders
			FOR EACH ROW EXECUTE FUNCTION create_order_mockup()`,
		`INSERT INTO order_mockups(order_id,revision,state)
			SELECT id,commercial_revision,initial_mockup_state(snapshot) FROM shop_orders`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
