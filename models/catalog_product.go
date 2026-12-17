package models

import (
	"time"

	"go.laravel.com/db"
)

const (
	CatalogDraft     = "draft"
	CatalogPublished = "published"
)

type CatalogProduct struct {
	PromotionMode    string  `json:"promotion_mode" db:",default"`
	PromotionEnabled bool    `json:"promotion_enabled"`
	PromotionValue   int64   `json:"promotion_value"`
	PromotionFrom    string  `json:"promotion_from"`
	PromotionTo      string  `json:"promotion_to"`
	PromotionStack   bool    `json:"promotion_stack"`
	PromotionBadge   bool    `json:"promotion_badge" db:",default"`
	EAN              string  `json:"ean" db:"ean"`
	Location         string  `json:"location"`
	Weight           *string `json:"weight"`
	SortOrder        int     `json:"sort_order"`
	BestSeller       bool    `json:"best_seller" db:"best_seller"`
	Promo            bool    `json:"promo"`

	DescriptionRich bool       `json:"description_rich" db:",default"`
	RelatedMode     string     `json:"related_mode" db:",default"`
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Model           string     `json:"model"`
	Slug            string     `json:"slug"`
	Description     string     `json:"description"`
	PriceCents      int64      `json:"price_cents"`
	Stock           int        `json:"stock"`
	ManageStock     bool       `json:"manage_stock"`
	Status          string     `json:"status"`
	CategoryID      *int64     `json:"category_id"`
	BrandID         *int64     `json:"brand_id"`
	TaxClassID      *int64     `json:"tax_class_id"`
	MediaID         *int64     `json:"media_id"`
	ImageKey        *string    `json:"image_key"`
	SEOTitle        string     `json:"seo_title"`
	SEODescription  string     `json:"seo_description"`
	MinimumQuantity int        `json:"minimum_quantity"`
	Packs           int        `json:"packs"`
	StockRevision   int64      `json:"stock_revision"`
	Revision        int64      `json:"revision"`
	CreatedAt       *time.Time `json:"created_at"`
	UpdatedAt       *time.Time `json:"updated_at"`
}

type CatalogVariant struct {
	SpecialCents  *int64           `json:"special_cents"`
	ID            int64            `json:"id"`
	ProductID     int64            `json:"product_id"`
	ValueIDs      db.JSON[[]int64] `json:"value_ids" db:"value_ids"`
	SKU           string           `json:"sku"`
	PriceCents    int64            `json:"price_cents"`
	Stock         int              `json:"stock"`
	Active        bool             `json:"active"`
	MediaID       *int64           `json:"media_id"`
	ImageKey      *string          `json:"image_key"`
	StockRevision int64            `json:"stock_revision"`
	Revision      int64            `json:"revision"`
	CreatedAt     *time.Time       `json:"created_at"`
	UpdatedAt     *time.Time       `json:"updated_at"`
}
