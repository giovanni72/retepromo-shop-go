package migrations

import (
	"context"
	"go.laravel.com/db"
)

func customerProofs(ctx context.Context) error {
	_, err := db.Exec(ctx, `
CREATE TABLE order_proof_files (
 id bigint PRIMARY KEY, order_id bigint NOT NULL, revision bigint NOT NULL,
 filename text NOT NULL, caption text NOT NULL, content bytea NOT NULL,
 versions bigint[] NOT NULL,
 FOREIGN KEY(order_id,revision) REFERENCES order_mockups ON DELETE CASCADE);
CREATE INDEX order_proof_files_order ON order_proof_files(order_id,revision);
INSERT INTO order_proof_files
 SELECT f.id,f.order_id,f.revision,f.filename,f.caption,f.content,
 ARRAY[CASE WHEN m.state='revision' THEN m.version-1 ELSE m.version END]
 FROM order_mockup_files f JOIN order_mockups m USING(order_id,revision)
 WHERE m.state IN ('confirmed','awaiting_confirmation')
 OR (m.state='revision' AND m.history->-1->>'actor'='Cliente' AND m.history->-1->>'message' LIKE 'Revisione richiesta%');
CREATE FUNCTION publish_order_proof() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.state='awaiting_confirmation' OR (NEW.state='confirmed' AND OLD.state<>'awaiting_confirmation') THEN
 INSERT INTO order_proof_files
 SELECT f.id,f.order_id,f.revision,f.filename,f.caption,f.content,ARRAY[NEW.version]
 FROM order_mockup_files f WHERE f.order_id=NEW.order_id AND f.revision=NEW.revision
 ON CONFLICT(id) DO UPDATE SET versions=array_append(order_proof_files.versions,NEW.version);
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER publish_order_proof AFTER UPDATE OF state ON order_mockups
 FOR EACH ROW WHEN (NEW.version>OLD.version) EXECUTE FUNCTION publish_order_proof();`)
	return err
}
