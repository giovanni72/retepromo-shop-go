package migrations

import (
	"context"

	"go.laravel.com/db"
)

func configureStorefrontPresentation(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE store_identity
		ADD COLUMN presentation_revision bigint NOT NULL DEFAULT 0,
		ADD COLUMN theme_id varchar(12) NOT NULL DEFAULT 'default' CHECK (theme_id IN ('default','essential')),
		ADD COLUMN palette varchar(12) NOT NULL DEFAULT 'retepromo' CHECK (palette IN ('retepromo','forest','ocean','clay')),
		ADD COLUMN typography varchar(12) NOT NULL DEFAULT 'modern' CHECK (typography IN ('modern','editorial')),
		ADD COLUMN density varchar(12) NOT NULL DEFAULT 'comfortable' CHECK (density IN ('comfortable','compact')),
		ADD COLUMN show_hero boolean NOT NULL DEFAULT true,
		ADD COLUMN show_featured boolean NOT NULL DEFAULT true,
		ADD COLUMN heading varchar(120) NOT NULL DEFAULT '',
		ADD COLUMN introduction varchar(500) NOT NULL DEFAULT '',
		ADD COLUMN seo_title varchar(120) NOT NULL DEFAULT '',
		ADD COLUMN seo_description varchar(320) NOT NULL DEFAULT '',
		ADD COLUMN heading_en varchar(120) NOT NULL DEFAULT '',
		ADD COLUMN introduction_en varchar(500) NOT NULL DEFAULT '',
		ADD COLUMN seo_title_en varchar(120) NOT NULL DEFAULT '',
		ADD COLUMN seo_description_en varchar(320) NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `ALTER TABLE store_home_banners ADD COLUMN promotion boolean NOT NULL DEFAULT false,
		ADD CHECK (NOT promotion OR href <> '')`)
	return err
}
