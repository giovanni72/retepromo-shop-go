package migrations

import (
	"context"
	"go.laravel.com/db"
)

func accessHistory(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE operation_events ADD COLUMN support jsonb, ADD COLUMN role_change jsonb`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE OR REPLACE FUNCTION record_operation_event() RETURNS trigger LANGUAGE plpgsql AS $$
 DECLARE row_key text; change jsonb; prior jsonb; following jsonb;
 BEGIN
 IF TG_OP='UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN RETURN NULL; END IF;
 IF TG_OP='DELETE' THEN row_key:=to_jsonb(OLD)->>TG_ARGV[1]; ELSE row_key:=to_jsonb(NEW)->>TG_ARGV[1]; END IF;
 IF TG_TABLE_NAME='admin_roles' THEN
   prior:=coalesce(to_jsonb(OLD)->'permissions','[]'::jsonb);
   following:=coalesce(to_jsonb(NEW)->'permissions','[]'::jsonb);
   change:=jsonb_build_object(
    'name',coalesce(to_jsonb(NEW)->>'name',to_jsonb(OLD)->>'name'),
    'previous_name',to_jsonb(OLD)->>'name',
    'added',following - ARRAY(SELECT jsonb_array_elements_text(prior)),
    'removed',prior - ARRAY(SELECT jsonb_array_elements_text(following)),
    'assigned',(SELECT count(*) FROM users WHERE admin_role_id=row_key::bigint));
 ELSIF TG_TABLE_NAME='users' THEN IF (OLD.admin_role_id IS DISTINCT FROM NEW.admin_role_id OR OLD.admin_active IS DISTINCT FROM NEW.admin_active) THEN
   change:=jsonb_build_object('before',OLD.admin_role_id,'after',NEW.admin_role_id,'active',NEW.admin_active); END IF;
 END IF;
 INSERT INTO operation_events (created_at,area,resource,resource_key,action,administrator_id,support,role_change)
 VALUES(clock_timestamp(),TG_ARGV[0],TG_TABLE_NAME,row_key,TG_OP,
 nullif(current_setting('retepromo.administrator_id',true),'')::bigint,
 nullif(current_setting('retepromo.support',true),'')::jsonb,change);
 RETURN NULL;
 END; $$`)
	return err
}
