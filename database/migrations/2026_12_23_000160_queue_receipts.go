package migrations

import (
	"cmp"
	"context"

	"go.laravel.com/config"
	"go.laravel.com/db"
)

func queueReceipts(ctx context.Context) error {
	table := cmp.Or(config.From(ctx).Queue.Connections["database"].Table, "jobs")
	_, err := db.Exec(ctx, `CREATE TABLE queue_publications (
 queue text NOT NULL, job_id text NOT NULL, published_at timestamptz NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(queue,job_id,published_at)
 );
 CREATE INDEX queue_publications_age ON queue_publications(recorded_at);
 CREATE FUNCTION record_queue_publication() RETURNS trigger LANGUAGE plpgsql AS $$
 DECLARE operation text;
 BEGIN
   operation := NEW.payload::json ->> 'id';
   IF operation IS NULL OR operation = '' THEN RETURN NEW; END IF;
   INSERT INTO queue_publications(queue,job_id,published_at)
     VALUES(NEW.queue,operation,NEW.created_at) ON CONFLICT DO NOTHING;
   IF NOT FOUND THEN RETURN NULL; END IF;
   RETURN NEW;
 END $$;
 CREATE TRIGGER record_publication BEFORE INSERT ON `+db.Postgres.Quote(table)+`
 FOR EACH ROW EXECUTE FUNCTION record_queue_publication();`)
	return err
}
