package storecontent

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"

	"app/support/media"
	"app/support/shoplocale"
)

var IdentityTable = db.Table("store_identity")

type Identity struct {
	Presentation
	shoplocale.Languages
	Name               string `json:"name"`
	VATNumber          string `json:"vat_number" db:"vat_number"`
	RequireInformation bool   `json:"-"`
	LegalName          string `json:"legal_name"`
	ContactEmail       string `json:"contact_email"`
	Phone              string `json:"phone"`
	Address            string `json:"address"`
	PostalCode         string `json:"postal_code"`
	City               string `json:"city"`
	Region             string `json:"region"`
	Country            string `json:"country"`
	LogoMediaID        *int64 `json:"logo_media_id" db:"logo_media_id"`
	FaviconMediaID     *int64 `json:"favicon_media_id" db:"favicon_media_id"`
	IndexingEnabled    *bool  `json:"indexing_enabled" db:"indexing_enabled"`
	MaintenanceEnabled *bool  `json:"maintenance_enabled" db:"maintenance_enabled"`
	Revision           *int64 `json:"revision"`
}

func LoadIdentity(ctx context.Context) (Identity, error) {
	return IdentityTable.Find[Identity](ctx, 1)
}

func LanguageChanges(languages shoplocale.Languages, revision int64) db.Values {
	published := []string{}
	for _, code := range languages.Ordered() {
		if code != languages.Primary && code != "it" && code != "en" {
			published = append(published, code)
		}
	}
	return db.Values{
		"language_order":      strings.Join(languages.Ordered(), ","),
		"published_languages": db.Raw("array_to_string(ARRAY(SELECT DISTINCT x FROM unnest(string_to_array(concat_ws(',',published_languages,?::text),',')) AS x WHERE x <> '' ORDER BY x),',')", strings.Join(published, ",")),
		"primary_locale":      languages.Primary, "italian_enabled": languages.Italian, "english_enabled": languages.English,
		"italian_prefix_published": db.Raw("italian_prefix_published OR ?", languages.Italian && languages.Primary != "it"),
		"english_prefix_published": db.Raw("english_prefix_published OR ?", languages.English && languages.Primary != "en"),
		"locale_revision":          revision,
	}
}

type Branding struct {
	Logo      string              `json:"logo"`
	Favicon   string              `json:"favicon"`
	LogoPhoto *media.Presentation `json:"logo_photo,omitempty"`
}

func (store Identity) Branding(ctx context.Context) (Branding, error) {
	var branding Branding
	if store.LogoMediaID != nil {
		branding.Logo = fmt.Sprintf("/catalog-media/%d/original", *store.LogoMediaID)
	}
	if store.FaviconMediaID != nil {
		branding.Favicon = fmt.Sprintf("/catalog-media/%d/thumbnail", *store.FaviconMediaID)
	}
	photos, err := media.Presentations(ctx, []string{branding.Logo})
	if err != nil {
		return Branding{}, err
	}
	if photo, ok := photos[branding.Logo]; ok {
		branding.LogoPhoto = &photo
	}
	return branding, nil
}
