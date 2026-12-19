package migrations

import (
	"context"
	"go.laravel.com/db"
)

func printLists(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE TABLE print_lists (
 id bigserial PRIMARY KEY, code varchar(64) UNIQUE NOT NULL, name varchar(120) NOT NULL,
 revision bigint NOT NULL DEFAULT 0, guaranteed_quantity integer NOT NULL,
 guaranteed_cents bigint NOT NULL)`,
		`CREATE TABLE print_list_prices (
 list_id bigint NOT NULL REFERENCES print_lists, tier_id bigint NOT NULL REFERENCES print_tiers,
 unit_cents bigint NOT NULL CHECK(unit_cents BETWEEN 1 AND 99999999),
 setup_cents bigint NOT NULL CHECK(setup_cents BETWEEN 0 AND 99999999), PRIMARY KEY(list_id,tier_id))`,
		"ALTER TABLE print_combinations ADD COLUMN list_id bigint REFERENCES print_lists",
		"CREATE INDEX print_combinations_list ON print_combinations(list_id) WHERE list_id IS NOT NULL",
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
