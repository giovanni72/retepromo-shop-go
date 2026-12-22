package configprotocol

type Offer struct {
	PositionImage      string `json:"position_image"`
	ID                 int64  `json:"combination_id"`
	TypeID             int64  `json:"type_id"`
	Technique          string `json:"technique"`
	PositionID         int64  `json:"position_id"`
	Position           string `json:"position"`
	PositionCode       string `json:"position_code"`
	AllowsUpload       bool   `json:"allows_upload"`
	TierMinimum        int    `json:"tier_minimum"`
	UnitCents          int64  `json:"tier_unit_cents"`
	SetupCents         int64  `json:"setup_cents"`
	GuaranteedQuantity int    `json:"guaranteed_quantity"`
	GuaranteedCents    int64  `json:"guaranteed_cents"`
	GuaranteedApplied  bool   `json:"guaranteed_applied" db:"-"`
	PrintCents         int64  `json:"print_cents" db:"-"`
	TotalCents         int64  `json:"total_cents" db:"-"`
	A3PercentBP        *int64 `json:"a3_percent_bp" db:"a3_percent_bp"`
	A3TotalCents       *int64 `json:"a3_total_cents" db:"-"`
}

type PrintChoice struct {
	CombinationID int64  `json:"combination_id"`
	Format        string `json:"format,omitempty"`
}
type Entry struct {
	Image          *string `json:"image,omitempty"`
	ID             int64   `json:"id"`
	Revision       int64   `json:"revision"`
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	Minimum        int     `json:"minimum"`
	SortOrder      int     `json:"sort_order"`
	SupportsFormat bool    `json:"supports_format"`
	AllowsUpload   bool    `json:"allows_upload"`
	A3PercentBP    *int    `json:"a3_percent_bp" db:"a3_percent_bp"`
	Active         bool    `json:"active"`
}

type RateInput struct {
	TierID int64  `json:"tier_id"`
	Unit   string `json:"unit"`
	Setup  string `json:"setup"`
}
type MatrixInput struct {
	Revision           int64        `json:"revision"`
	CodeID             int64        `json:"code_id"`
	PositionID         int64        `json:"position_id"`
	TypeID             int64        `json:"type_id"`
	Active             bool         `json:"active"`
	Currency           string       `json:"currency"`
	PriceMode          string       `json:"price_mode"`
	GuaranteedQuantity int          `json:"guaranteed_quantity"`
	Guaranteed         string       `json:"guaranteed"`
	Rates              *[]RateInput `json:"rates"`
}

type Price struct {
	CombinationID int64 `json:"combination_id"`
	TierID        int64 `json:"tier_id"`
	UnitCents     int64 `json:"unit_cents"`
	SetupCents    int64 `json:"setup_cents"`
}

const Version = 1

type Tier struct {
	ID, Revision int64
	Minimum      int
	Active       bool
}
type Combination struct {
	Offer                                                        Offer
	Active, TypeActive, PositionActive, Excluded, SupportsFormat bool
	Revision, TypeRevision, PositionRevision                     int64
	Prices                                                       []Price
}
type Catalog struct {
	ProductID, Revision, CodeID, CodeRevision            int64
	HasOptions, HasVariants, CodeActive, ArtworkRequired bool
	Minimum                                              int
	Tiers                                                []Tier
	Combinations                                         []Combination
}
type Variant struct {
	ID, Revision, UnitCents int64
	SKU                     string
	Stock, InCart, Quantity int
	Available               bool
}
type Run struct {
	Quantity int
	Choices  []PrintChoice
}
type Assignment struct {
	CodeID   *int64  `json:"code_id"`
	Minimum  int     `json:"minimum"`
	Revision *int64  `json:"revision"`
	Excluded []int64 `json:"excluded"`
}
type NativeVariant struct {
	Locked                    bool
	Group, Size, Photo, Color string
	Index, Minimum, Packs     int
	ID                        int64
	Label                     string
	Limit, Quantity           int
}
type NativeOption struct {
	Net, A3Net                 int64
	ID, PositionID             int64
	Position, Technique, Image string
	Gross                      int64
	A3                         *int64
	Upload                     bool
}
type NativeExample struct {
	NeutralNet, PrintedNet int64
	Quantity               int
	Neutral                int64
	Printed                *int64
}
type NativePage struct {
	Phrases                                                                map[string]string `json:",omitempty"`
	PriceDisplay                                                           string
	GoodsNet                                                               int64
	Step, Layout, Model, Image, AssetURL                                   string
	Examples                                                               []NativeExample
	Locale, Product, ProductURL, Action, CartURL, Token, Country, Currency string
	ProductID, Goods                                                       int64
	Minimum, Packs, PrintMinimum, Quantity                                 int
	Printable, Required                                                    bool
	Mode, Revision, Error                                                  string
	Variants                                                               []NativeVariant
	Options                                                                []NativeOption
	Choices                                                                []string
}
type Request struct {
	Native              *NativePage `json:",omitempty"`
	Operation           string
	Catalog             Catalog
	Variants            []Variant
	Existing            int64
	Minimum, Packs      int
	ManageStock         bool
	Currency, PriceMode string
	DiscountBP          int64
	Runs                []Run
	Matrix              *MatrixInput
	Entry               *Entry
	Assignment          *Assignment
}
type Example struct {
	Quantity int
	Cheapest *Offer
}
type Selection struct {
	Valid  bool
	Offers []Offer
}
type Issue struct {
	Field, Message, English, SKU string
}
type GoodsLine struct {
	VariantID, UnitCents int64
	Quantity, Available  int
}
type MockupPolicy struct {
	Editable, Reopenable       []string
	MinimumNotes, MaximumNotes int
}

type Result struct {
	Mockup              *MockupPolicy     `json:",omitempty"`
	NativeSupported     bool              `json:"-"`
	HTML                map[string]string `json:",omitempty"`
	Goods               []GoodsLine
	Version             int
	Minimum             *int
	Quantity            int
	MerchandiseQuantity int64
	Offers              []Offer
	Selections          []Selection
	SampleSKU           string
	Examples            []Example
	Guaranteed          int64
	Prices              []Price
	Entry               *Entry
	Issue               *Issue
}
