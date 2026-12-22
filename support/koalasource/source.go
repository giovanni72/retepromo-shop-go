package koalasource

import (
	"context"
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"app/internal/koalaprotocol"
)

const VariantLimit = koalaprotocol.VariantLimit

var (
	ErrUnavailable     = koalaprotocol.ErrUnavailable
	ErrLanguages       = koalaprotocol.ErrLanguages
	ErrBrandLimit      = koalaprotocol.ErrBrandLimit
	ErrCategoryLimit   = koalaprotocol.ErrCategoryLimit
	ErrColorLimit      = koalaprotocol.ErrColorLimit
	ErrFTPRead         = koalaprotocol.ErrFTPRead
	ErrFTPFileMissing  = koalaprotocol.ErrFTPFileMissing
	ErrFTPImageInvalid = koalaprotocol.ErrFTPImageInvalid
)

type Brand struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Logo string `json:"-"`
}

type (
	Translation = koalaprotocol.Translation
	Product     = koalaprotocol.Product
	Variant     = koalaprotocol.Variant
	Category    = koalaprotocol.Category
	BrandColor  = koalaprotocol.BrandColor
)

type Source struct {
	Settings
	password  string
	connector koalaprotocol.Connector
}

func (s Source) database() koalaprotocol.Database {
	return koalaprotocol.Database{
		Host: s.Host, Port: s.Port, Database: s.Database, Username: s.Username,
		Password: s.password, TLSMode: s.TLSMode, LanguageID: s.LanguageID,
	}
}

func (s Source) Brands(ctx context.Context) ([]Brand, error) {
	brands, err := s.BrandRows(ctx, false)
	if err != nil {
		return nil, err
	}
	order := collate.New(language.Italian, collate.IgnoreCase)
	slices.SortStableFunc(brands, func(a, b Brand) int {
		return order.CompareString(strings.TrimSpace(a.Name), strings.TrimSpace(b.Name))
	})
	return brands, nil
}

func (s Source) BrandRows(ctx context.Context, withLogos bool) ([]Brand, error) {
	if s.connector == nil {
		return nil, ErrModuleDisabled
	}
	rows, err := s.connector.BrandRows(ctx, s.database(), withLogos)
	if err != nil {
		return nil, err
	}
	result := make([]Brand, len(rows))
	for i, row := range rows {
		result[i] = Brand(row)
	}
	return result, nil
}

func (s Source) BrandColors(ctx context.Context) ([]BrandColor, error) {
	if s.connector == nil {
		return nil, ErrModuleDisabled
	}
	return s.connector.BrandColors(ctx, s.database())
}

func (s Source) Page(ctx context.Context, brand, cursor int64, withImages bool) (koalaprotocol.ProductPage, error) {
	if s.connector == nil {
		return koalaprotocol.ProductPage{}, ErrModuleDisabled
	}
	return s.connector.Page(ctx, s.database(), brand, cursor, withImages)
}

func (s Source) Categories(ctx context.Context) ([]Category, error) {
	if s.connector == nil {
		return nil, ErrModuleDisabled
	}
	return s.connector.Categories(ctx, s.database())
}

func ValidImagePath(path string) bool { return koalaprotocol.ValidImagePath(path) }

func (f FTP) Download(ctx context.Context, sourcePath string) ([]byte, error) {
	if !ValidImagePath(sourcePath) {
		return nil, ErrFTPImageInvalid
	}
	if f.connector == nil {
		return nil, ErrFTPRead
	}
	return f.connector.Download(ctx, koalaprotocol.FileServer{
		Host: f.Host, Port: f.Port, Username: f.Username, Password: f.password,
		RootDirectory: f.RootDirectory, TLSMode: f.TLSMode, Passive: f.Passive,
		TimeoutSeconds: f.TimeoutSeconds,
	}, sourcePath)
}

func (s Source) Languages(ctx context.Context) ([]koalaprotocol.Language, error) {
	if c, ok := s.connector.(koalaprotocol.TextConnector); ok {
		return c.Languages(ctx, s.database())
	}
	return nil, ErrUnavailable
}
func (s Source) Texts(ctx context.Context, language, cursor int64) ([]koalaprotocol.ProductText, error) {
	if c, ok := s.connector.(koalaprotocol.TextConnector); ok {
		return c.Texts(ctx, s.database(), language, cursor)
	}
	return nil, ErrUnavailable
}
