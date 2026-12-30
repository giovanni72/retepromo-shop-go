package catalogcolors

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"

	"app/support/media"
)

type suggestion struct {
	matchTarget
	HexCodes   []string `json:"hex_codes"`
	PhotoID    int64    `json:"photo_id"`
	Source     string   `json:"source"`
	Example    string   `json:"example"`
	ReviewOnly bool     `json:"review_only"`
}

type sample struct {
	Name     string
	HexCodes db.JSON[[]string] `db:"hex_codes"`
	Specific bool
}

func suggest(ctx context.Context, brand int64, targets []matchTarget, withImages bool) ([]suggestion, error) {
	palette, err := readPalette(ctx, brand, targets)
	if err != nil {
		return nil, err
	}
	rows := make([]suggestion, len(targets))
	for i, target := range targets {
		rows[i] = byName(target, palette)
	}
	if withImages {
		if err := attachPhotos(ctx, brand, rows); err != nil {
			return nil, err
		}
	}
	for i, row := range rows {
		rows[i].ReviewOnly = needsReview(row, palette)
	}
	return rows, nil
}

var (
	descriptive   = regexp.MustCompile(`\p{L}{3}`)
	unclear       = regexp.MustCompile(`(?i)\b(assortit[oi]|assorted|multicolou?re?|mist[oi]|mixed|trasparent[ei]|transparent|non specificat[oa]|unspecified|nessuno|unknown|vari[ioe]|senza colore)\b`)
	supplierLabel = regexp.MustCompile(`^[A-Z0-9]{1,5}\s*\(([^()]+)\)$`)
	separators    = regexp.MustCompile(`[[:space:]/_.+-]+`)
	pattern       = regexp.MustCompile(`(?i)\b(camo|camouflage|mimetic[oa]|fantasi[ae]|texture|pattern|animalier|leopard|leopardat[oa]|geometric[oa]|multicolou?red|rainbow|arcobaleno|pois|floreale|floral|tartan|maculat[oa]|stampa|print)\b`)
)

func needsReview(row suggestion, palette map[string]sample) bool {
	if row.Source == "pattern" || row.Source == "photo" {
		return true
	}
	named := false
	var known string
	for _, name := range []string{row.Name, row.NameEN} {
		parts := words(name)
		key := strings.Join(parts, "")
		if key == "" {
			continue
		}
		if unclear.MatchString(name) {
			return true
		}
		if hue := hues[key]; hue != "" {
			if known != "" && known != hue {
				return true
			}
			known = hue
		}
		if s, found := palette[key]; found && (len(s.HexCodes.V) == 0 || len(row.HexCodes) > 0 && !slices.EqualFunc(s.HexCodes.V, row.HexCodes, strings.EqualFold)) {
			return true
		}
		named = named || slices.ContainsFunc(parts, descriptive.MatchString)
	}
	return !named
}

func words(name string) []string {
	name = strings.TrimSpace(name)
	if parts := supplierLabel.FindStringSubmatch(name); parts != nil {
		name = parts[1]
	}
	name = strings.TrimSuffix(strings.ToLower(name), "-out")
	return strings.Fields(separators.ReplaceAllString(name, " "))
}

// Only look up complete names and their components in this palette. For example,
// "Blu rosso" can reuse "Blu/Rosso", or the two individual samples.
func readPalette(ctx context.Context, brand int64, targets []matchTarget) (map[string]sample, error) {
	keys := []string{}
	for _, target := range targets {
		for _, name := range []string{target.Name, target.NameEN} {
			parts := words(name)
			if len(parts) != 0 {
				keys = append(keys, strings.Join(parts, ""))
				keys = append(keys, parts...)
			}
		}
	}
	samples, err := db.Select[sample](ctx, `SELECT v.name, c.hex_codes, c.brand_id IS NOT NULL AS specific
		FROM catalog_brand_colors c JOIN catalog_option_values v ON v.id=c.value_id
		JOIN catalog_options o ON o.id=v.option_id
		WHERE o.kind='color' AND c.active AND c.hex_codes <> '[]'::jsonb AND (c.brand_id IS NULL OR c.brand_id=?)
			AND regexp_replace(lower(v.name),'[[:space:]/_.+-]+','','g') = ANY(?::text[])
		ORDER BY c.brand_id NULLS FIRST, c.id`, brand, keys)
	if err != nil {
		return nil, err
	}
	palette := make(map[string]sample)
	for _, s := range samples {
		key := separators.ReplaceAllString(strings.ToLower(s.Name), "")
		// Different swatches with the same spelling are not a safe match.
		if previous, ok := palette[key]; ok && previous.Specific == s.Specific && !slices.Equal(previous.HexCodes.V, s.HexCodes.V) {
			palette[key] = sample{Specific: s.Specific}
			continue
		}
		palette[key] = s
	}
	return palette, nil
}

// These are approximate display colours, never manufacturer specifications.
var hues = map[string]string{
	"nero": "#000000", "black": "#000000", "bianco": "#ffffff", "white": "#ffffff",
	"rosso": "#ff0000", "red": "#ff0000", "blu": "#0000ff", "blue": "#0000ff",
	"navy": "#000080", "blusky": "#87ceeb", "skyblue": "#87ceeb", "azzurro": "#3399ff",
	"celeste": "#87ceeb", "acquamarina": "#7fffd4", "turquoise": "#40e0d0", "turchese": "#40e0d0",
	"verde": "#008000", "green": "#008000", "lime": "#00ff00", "basilico": "#50813b",
	"giallo": "#ffff00", "yellow": "#ffff00", "arancione": "#ff8000", "orange": "#ff8000",
	"rosa": "#ffc0cb", "pink": "#ffc0cb", "fucsia": "#ff00ff", "fuchsia": "#ff00ff",
	"viola": "#800080", "purple": "#800080", "bordeaux": "#800020", "peperoncino": "#c52b22",
	"grigio": "#808080", "grey": "#808080", "gray": "#808080", "antracite": "#383e42",
	"marrone": "#8b4513", "brown": "#8b4513", "cappuccino": "#c4a484", "sughero": "#c19a6b",
	"beige": "#f5f5dc", "ecru": "#c2b280", "ecrù": "#c2b280", "calendula": "#f6a600",
	"oro": "#ffd700", "gold": "#ffd700", "argento": "#c0c0c0", "silver": "#c0c0c0",
}

func byName(target matchTarget, palette map[string]sample) suggestion {
	row := suggestion{matchTarget: target, HexCodes: []string{}}
	if pattern.MatchString(target.Name) || pattern.MatchString(target.NameEN) {
		row.Source = "pattern"
		return row
	}
	for _, name := range []string{target.Name, target.NameEN} {
		parts := words(name)
		key := strings.Join(parts, "")
		if s := palette[key]; len(s.HexCodes.V) > 0 {
			row.HexCodes, row.Source, row.Example = s.HexCodes.V, "palette", s.Name
			return row
		}
		if hex := hues[key]; hex != "" {
			parts = []string{key}
		}
		if len(parts) == 2 && slices.Contains([]string{"opaco", "unito", "matte", "solid"}, parts[1]) {
			parts = parts[:1]
		}
		if len(parts) < 1 || len(parts) > 3 {
			continue
		}
		hex := []string{}
		for _, part := range parts {
			if s, ok := palette[part]; ok && len(s.HexCodes.V) == 1 {
				hex = append(hex, s.HexCodes.V[0])
			} else if h := hues[part]; h != "" {
				hex = append(hex, h)
			}
		}
		if len(hex) == len(parts) {
			row.HexCodes, row.Source = hex, "name"
			return row
		}
	}
	return row
}

func attachPhotos(ctx context.Context, brand int64, rows []suggestion) error {
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	photos, err := db.Select[struct {
		ID    int64
		Image string
	}](ctx, `SELECT DISTINCT ON (pc.value_id) pc.value_id AS id, pc.image
		FROM catalog_product_colors pc JOIN catalog_products p ON p.id=pc.product_id
		WHERE pc.value_id=ANY(?::bigint[]) AND pc.color_id IS NULL AND (?=0 OR p.brand_id=?)
			AND pc.image ~ '^/catalog-media/[0-9]+/original$'
		ORDER BY pc.value_id, pc.product_id`, ids, brand, brand)
	if err != nil {
		return err
	}
	byValue := map[int64]int64{}
	mediaIDs := []int64{}
	for _, photo := range photos {
		id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(photo.Image, "/catalog-media/"), "/original"), 10, 64)
		if err == nil && id > 0 {
			byValue[photo.ID] = id
			mediaIDs = append(mediaIDs, id)
		}
	}
	if len(mediaIDs) == 0 {
		return nil
	}
	files, err := media.Images.WhereIn("id", mediaIDs).WhereNull("trashed_at").WhereEq("purging", false).Get[media.File](ctx)
	if err != nil {
		return err
	}
	available := map[int64]media.File{}
	for _, file := range files {
		available[file.ID] = file
	}
	for i := range rows {
		row := &rows[i]
		photo := available[byValue[row.ID]]
		row.PhotoID = photo.ID
		if photo.ID != 0 && row.Source == "" {
			if hex := photo.DominantColor(ctx); hex != "" {
				row.HexCodes, row.Source = []string{hex}, "photo"
			}
		}
	}
	return nil
}
