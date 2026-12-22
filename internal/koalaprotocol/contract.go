package koalaprotocol

import (
	"context"
	"errors"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

const PageSize = 20
const VariantLimit = 2000

var ErrUnavailable = errors.New("Sorgente Koala non disponibile. Verifica database, credenziali e TLS.")
var ErrLanguages = errors.New("Lingua sorgente assente o ambigua. Controlla i codici IT ed EN nella tabella ko_language.")
var ErrBrandLimit = errors.New("La sorgente supera il limite di 1000 marchi.")

var (
	ErrFTPRead         = errors.New("Impossibile leggere le immagini dalla sorgente FTP Koala.")
	ErrFTPFileMissing  = errors.New("File assente nella sorgente FTP Koala.")
	ErrFTPImageInvalid = errors.New("Immagine Koala non valida o superiore a 8 MB.")
)

var ErrCategoryLimit = errors.New("La sorgente supera il limite di 1000 categorie.")

const ColorLimit = 20000

var ErrColorLimit = errors.New("La sorgente supera il limite di 20000 colori dei marchi.")

var ErrNotConfigured = errors.New("configura il database Koala")

const MaxImageBytes = 8 << 20

type Database struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Database   string `json:"database"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	TLSMode    string `json:"tls_mode"`
	LanguageID int64  `json:"language_id"`
}

type FileServer struct {
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	RootDirectory  string `json:"root_directory"`
	TLSMode        string `json:"tls_mode"`
	Passive        bool   `json:"passive"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

type Connector interface {
	BrandRows(context.Context, Database, bool) ([]Brand, error)
	Page(context.Context, Database, int64, int64, bool) (ProductPage, error)
	Categories(context.Context, Database) ([]Category, error)
	BrandColors(context.Context, Database) ([]BrandColor, error)
	Download(context.Context, FileServer, string) ([]byte, error)
}

type ProductPage struct {
	Rows       []Product
	NextCursor int64
	HasMore    bool
}

type Brand struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Logo string `json:"logo"`
}

// BrandColor is a raw ko_manufacturer_color row: Hex is the JSON array exactly as Koala stores it.
type BrandColor struct {
	BrandID int64  `json:"brand_id"`
	Name    string `json:"name"`
	Code    string `json:"code"`
	Hex     string `json:"hex"`
}

type Translation struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Product struct {
	ID       int64       `json:"id"`
	Model    string      `json:"model"`
	Kind     string      `json:"kind"`
	Price    string      `json:"price"`
	Stock    int         `json:"stock"`
	Minimum  int         `json:"minimum"`
	Packs    int         `json:"packs"`
	Italian  Translation `json:"italian"`
	English  Translation `json:"english"`
	Variants []Variant   `json:"variants"`
	Image    string      `json:"image"`
	Gallery  []string    `json:"gallery"`
}

type Variant struct {
	SKU    string `json:"sku"`
	Color  string `json:"color"`
	Size   string `json:"size"`
	Price  string `json:"price"`
	Stock  int    `json:"stock"`
	Active bool   `json:"active"`
	Image  string `json:"image"`
}

type Category struct {
	ID           int64       `json:"id"`
	ParentID     *int64      `json:"parent_id"`
	SortOrder    int         `json:"sort_order"`
	Active       bool        `json:"active"`
	Italian      Translation `json:"italian"`
	English      Translation `json:"english"`
	SelectedName string      `json:"selected_name"`
}

func ValidImagePath(value string) bool {
	if !ValidPath(value) {
		return false
	}
	switch strings.ToLower(path.Ext(value)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return true
	default:
		return false
	}
}

func ValidPath(value string) bool {
	if value == "" || len(value) > 512 || !utf8.ValidString(value) || strings.ContainsAny(value, "\\%") || strings.ContainsFunc(value, unicode.IsControl) {
		return false
	}
	for part := range strings.SplitSeq(value, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.TrimSpace(part) != part || utf8.RuneCountInString(part) > 120 {
			return false
		}
	}
	return true
}

type Language struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
}
type ProductText struct {
	ID int64
	Translation
}
type TextConnector interface {
	Languages(context.Context, Database) ([]Language, error)
	Texts(context.Context, Database, int64, int64) ([]ProductText, error)
}
