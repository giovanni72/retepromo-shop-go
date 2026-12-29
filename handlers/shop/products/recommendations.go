package products

import (
	"cmp"
	"context"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/web"

	protocol "app/internal/configprotocol"
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/customergroups"
	"app/support/customization"
	"app/support/fiscal"
	"app/support/shoplocale"
	"app/support/storefront"
)

type AssistantRecommendations struct{}

type recommendationRequest struct {
	Conversation shopmodules.ConversationInput `json:"conversation"`
	Families     string                        `json:"families"`
	Brand        string                        `json:"brand"`
	Color        string                        `json:"color"`
	Size         string                        `json:"size"`
	Country      string                        `json:"country"`
	Omit         []string                      `json:"omit"`
}

type estimate struct {
	Family      string `json:"family"`
	SKU         string `json:"sku"`
	VariantID   int64  `json:"variant_id"`
	Variant     string `json:"variant,omitempty"`
	Quantity    int    `json:"quantity"`
	Example     bool   `json:"example"`
	Managed     bool   `json:"managed"`
	Net         int64  `json:"net"`
	Gross       int64  `json:"gross"`
	PrintNet    int64  `json:"print_net"`
	PrintGross  int64  `json:"print_gross"`
	Technique   string `json:"technique,omitempty"`
	Position    string `json:"position,omitempty"`
	Combination int64  `json:"combination,omitempty"`
}

type recommendation struct {
	storefront.Card
	Estimate estimate `json:"estimate"`
}

// Some supplier headings name the parent category even for a spare part
// or holder. Check the actual item after that heading and in the description.
var drinkAccessory = regexp.MustCompile(`^(?:lanyard|porta[ -]?(?:bicchier[ei]|borracc[ei]|bottigli[ae])|tappo di ricambio|custodia per (?:borracc[ei]|bottigli[ae]))\b`)

func accessoryOnly(family string, card storefront.Card) bool {
	switch strings.ToLower(family) {
	case "borracce", "tazze", "bicchieri", "bottiglie":
		_, title, headed := strings.Cut(card.Name, " - ")
		if !headed {
			title = card.Name
		}
		return drinkAccessory.MatchString(strings.TrimSpace(strings.ToLower(title))) || drinkAccessory.MatchString(strings.TrimSpace(strings.ToLower(card.Summary)))
	}
	return false
}

func availableCandidates(b shoppingBrief) *db.Query {
	scope := catalog.PublicProducts.WhereRaw(catalog.AvailabilityExpression)
	if b.Printed {
		scope = scope.WhereRaw("EXISTS (SELECT FROM product_print_codes a JOIN print_codes c ON c.id=a.code_id WHERE c.active AND a.product_id=catalog_products.id AND (?=0 OR a.minimum<=?))", b.Quantity, b.Quantity)
	}
	if b.Quantity > 0 {
		scope = scope.WhereRaw("minimum_quantity<=? AND mod(?,packs)=0 AND (NOT manage_stock OR EXISTS (SELECT FROM catalog_variants v WHERE v.product_id=catalog_products.id AND v.active AND v.stock>=?) OR (stock>=? AND NOT EXISTS (SELECT FROM catalog_product_options po WHERE po.product_id=catalog_products.id)))", b.Quantity, b.Quantity, b.Quantity, b.Quantity)
	}
	return scope
}

func familyNames(ctx context.Context, scope *db.Query, b shoppingBrief) ([]string, error) {
	visible := scope.Select("id")
	relevant := db.Table("catalog_product_categories").WhereIn("product_id", visible).Select("category_id")
	rows, err := catalog.ActiveCategories.WhereIn("id", relevant).Select("name").Distinct().OrderBy("name").Limit(512).Get[string](ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, name := range rows {
		if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 90 || strings.ContainsAny(name, "|<>") || strings.ContainsFunc(name, unicode.IsControl) {
			continue
		}
		if slices.ContainsFunc(b.Excluded, func(word string) bool { return len(word) > 2 && strings.Contains(strings.ToLower(name), word) }) {
			continue
		}
		names = append(names, name)
	}
	return names, nil
}

func shoppingFamilies(ctx context.Context, in shopmodules.ConversationInput, b shoppingBrief) ([]string, error) {
	published, err := familyNames(ctx, catalog.PublicProducts, b)
	if err != nil {
		return nil, err
	}
	// A named family stays identifiable even if an exact quantity is
	// impossible. The shop can then explain the pack rules for that family.
	if explicit := requestedFamilies(in, published); len(explicit) > 0 {
		return explicit[:min(128, len(explicit))], nil
	}
	names, err := familyNames(ctx, availableCandidates(b), b)
	return names[:min(len(names), 128)], err
}

// Resolve explicit nouns against the store taxonomy, even if pack or stock
// constraints removed the requested family from the suggestions given to the AI.
func requestedFamilies(in shopmodules.ConversationInput, names []string) []string {
	messages := []string{in.Message}
	for i := len(in.History) - 1; i >= 0; i-- {
		messages = append(messages, in.History[i].Customer)
	}
	for _, message := range messages {
		phrase := normalizedPhrase(excludedProduct.ReplaceAllString(strings.ToLower(message), " "))
		words := strings.Fields(phrase)
		var match, exact []string
		for _, name := range names {
			fields := strings.Fields(normalizedPhrase(name))
			if len(fields) == 0 {
				continue
			}
			noun := fields[0]
			if strings.HasPrefix(strings.ToLower(name), "t-shirt") {
				noun = "magliette"
			}
			if len(noun) < 4 || slices.Contains([]string{"accessori", "articoli", "gadget", "regali", "prodotti", "omaggi"}, noun) {
				continue
			}
			if len(fields) > 1 && strings.Contains(phrase, normalizedPhrase(name)) {
				exact = append(exact, name)
			}
			noun = strings.TrimRight(noun, "aeio")
			if slices.ContainsFunc(words, func(word string) bool { return strings.TrimRight(word, "aeio") == noun }) {
				match = append(match, name)
			}
		}
		if len(exact) > 0 {
			return exact
		}
		if len(match) > 0 {
			return match
		}
		if strings.Contains(strings.ToLower(message), "nuovo progetto") || strings.Contains(strings.ToLower(message), "ricominciamo") {
			break
		}
	}
	return nil
}

func familyScope(scope *db.Query, names []string) *db.Query {
	cats := catalog.ActiveCategories.WhereIn("name", names).Select("id")
	return scope.WhereIn("id", db.Table("catalog_product_categories").WhereIn("category_id", cats).Select("product_id"))
}

// For open event briefs only, try practical giveaways if every suggested
// family exceeded the budget. Reuse the shop's eligible, non-excluded names.
func eventAlternatives(names []string, tried string) []string {
	possible := []string{}
	previous := strings.Split(tried, "|")
	for _, kind := range []string{"penne", "matite", "blocchi", "taccuini", "supporti per smartphone", "portachiavi", "shopper"} {
		for _, name := range names {
			if strings.HasPrefix(normalizedPhrase(name), " "+kind+" ") && !slices.Contains(previous, name) {
				possible = append(possible, name)
				break
			}
		}
		if len(possible) == 4 {
			break
		}
	}
	return possible
}

func nextPack(ctx context.Context, b shoppingBrief, names []string) (int, error) {
	if b.Quantity < 1 || len(names) == 0 || b.Shipping {
		return 0, nil
	}
	qty := b.Quantity
	b.Quantity = 0
	rows, err := familyScope(availableCandidates(b), names).Select("minimum_quantity", "packs").Distinct().Limit(100).Get[struct{ MinimumQuantity, Packs int }](ctx)
	if err != nil {
		return 0, err
	}
	next := 0
	for _, row := range rows {
		number := catalog.FirstQuantity(max(qty, row.MinimumQuantity), row.Packs)
		if number == qty {
			return 0, nil
		}
		if number <= catalog.MaxQuantity && (next == 0 || number < next) {
			next = number
		}
	}
	return next, nil
}

func (AssistantRecommendations) Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.CommercialAssistant && shops.CurrentCatalogOperator(r) == nil {
		return web.Abort(404)
	}
	in, err := r.Bind[recommendationRequest]()
	if err != nil {
		return web.Fail(err)
	}
	if len(in.Conversation.Catalogue) > 0 || !in.Conversation.Valid() || !shoplocale.Known(in.Conversation.Locale) || len(in.Families) > 1500 || len(strings.Split(in.Families, "|")) > 4 || len(in.Brand) > 150 || len(in.Size) > 32 || in.Color != "" && !slices.Contains(storefront.ColorFamilies, in.Color) || in.Country != "" && !fiscal.ValidCountry(in.Country) {
		return web.Abort(422)
	}
	if len(in.Omit) > 18 || slices.ContainsFunc(in.Omit, func(slug string) bool { return !catalog.ValidSlug(slug) }) {
		return web.Abort(422)
	}
	if !svc.ConfiguratorReady(r) {
		return web.Abort(503)
	}
	ctx, cancel := context.WithTimeout(r, 8*time.Second)
	defer cancel()
	b := shoppingNeeds(in.Conversation)
	if b.Color != "" {
		in.Color = b.Color
	}
	if b.Size != "" {
		in.Size = b.Size
	}
	names, err := familyNames(ctx, catalog.PublicProducts, b)
	if err != nil {
		return web.Fail(err)
	}
	explicit := requestedFamilies(in.Conversation, names)
	if len(explicit) > 0 {
		selected := []string{}
		for _, name := range strings.Split(in.Families, "|") {
			if slices.Contains(explicit, name) {
				selected = append(selected, name)
			}
		}
		if len(selected) == 0 {
			selected = explicit[:min(4, len(explicit))]
		}
		in.Families = strings.Join(selected, "|")
	}
	result, err := recommend(ctx, in, b, cart.RequestOwner(r), svc.Configurator.Active())
	if err != nil {
		return web.Fail(err)
	}
	if len(result) == 0 && len(explicit) == 0 && b.Occasion == "event" && b.Gifts && b.budget() && b.Quantity > 0 && !b.Shipping && in.Families != "" {
		available, err := familyNames(ctx, availableCandidates(b), b)
		if err != nil {
			return web.Fail(err)
		}
		if alternatives := eventAlternatives(available, in.Families); len(alternatives) > 0 {
			in.Families = strings.Join(alternatives, "|")
			result, err = recommend(ctx, in, b, cart.RequestOwner(r), svc.Configurator.Active())
			if err != nil {
				return web.Fail(err)
			}
		}
	}
	next := 0
	if len(result) == 0 && len(in.Omit) == 0 {
		next, err = nextPack(ctx, b, explicit)
		if err != nil {
			return web.Fail(err)
		}
	}
	limits := map[string]int64{}
	if b.HasUnit {
		limits["unit"] = b.Unit
	}
	if b.HasTotal {
		limits["total"] = b.Total
	}
	return web.JSON(map[string]any{
		"items": result, "total": len(result), "page": 1, "last": 1,
		"quantity": b.Quantity, "next_pack": next, "explicit": len(explicit) > 0,
		"printed": b.Printed, "shipping": b.Shipping, "occasion": b.Occasion,
		"net_budget": b.Net, "budget": b.budget(), "limits": limits,
	}).WithHeader("Cache-Control", "private, no-store")
}

type offerVariant struct {
	ID, ProductID, Revision, PriceCents int64
	SKU, Image                          string
	Stock                               int
}

func variantChoices(ctx context.Context, ids []int64, in recommendationRequest) (map[int64][]offerVariant, error) {
	q := db.Table("catalog_variants").WhereIn("product_id", ids).WhereEq("active", true).WhereRaw("price_cents>0")
	if in.Color != "" {
		q = q.WhereRaw("EXISTS (SELECT FROM catalog_product_colors pc WHERE pc.product_id=catalog_variants.product_id AND pc.families @> ARRAY[?]::text[] AND value_ids::jsonb @> jsonb_build_array(pc.value_id))", in.Color)
	}
	if in.Size != "" {
		q = q.WhereRaw("EXISTS (SELECT FROM catalog_option_values ov JOIN catalog_options o ON o.id=ov.option_id WHERE o.kind<>'color' AND (lower(ov.name)=lower(?) OR lower(ov.name_en)=lower(?)) AND value_ids::jsonb @> jsonb_build_array(ov.id))", in.Size, in.Size)
	}
	rows, err := q.Select("id", "product_id", "stock", "price_cents", "sku", "revision").SelectRaw(storefront.ImageColumn).OrderBy("id").Get[offerVariant](ctx)
	choices := map[int64][]offerVariant{}
	for _, v := range rows {
		choices[v.ProductID] = append(choices[v.ProductID], v)
	}
	return choices, err
}

func recommend(ctx context.Context, in recommendationRequest, b shoppingBrief, owner cart.Owner, engine customization.Engine) ([]recommendation, error) {
	result := []recommendation{}
	if b.Shipping || b.Quantity == 0 && b.budget() {
		return result, nil
	}
	scope := availableCandidates(b)
	if len(in.Omit) > 0 {
		scope = scope.WhereNotIn("catalog_products.slug", in.Omit)
	}
	if in.Brand != "" {
		scope = scope.WhereIn("brand_id", catalog.ActiveBrands.WhereEq("slug", in.Brand).Select("id"))
	}
	if in.Color != "" {
		scope = scope.WhereRaw("EXISTS (SELECT FROM catalog_product_colors pc WHERE pc.product_id=catalog_products.id AND pc.families @> ARRAY[?]::text[])", in.Color)
	}
	var pool []recommendation
	var ids []int64
	for _, name := range strings.Split(in.Families, "|") {
		if name == "" || slices.ContainsFunc(b.Excluded, func(word string) bool { return len(word) > 2 && strings.Contains(strings.ToLower(name), word) }) {
			continue
		}
		selected := familyScope(scope, []string{name})
		cards, err := storefront.Cards(ctx, selected).OrderByRaw("price_cents ASC, catalog_products.id ASC").Limit(12).Get[storefront.Card](ctx)
		if err != nil {
			return nil, err
		}
		for _, c := range cards {
			if slices.Contains(ids, c.ID) || !c.Available || accessoryOnly(name, c) || !c.Configured && (b.Printed || in.Color != "" || in.Size != "") {
				continue
			}
			ids = append(ids, c.ID)
			pool = append(pool, recommendation{Card: c, Estimate: estimate{Family: name}})
		}
	}
	if len(ids) == 0 {
		return result, nil
	}
	variants, err := variantChoices(ctx, ids, in)
	if err != nil {
		return nil, err
	}
	promotions, err := catalog.ActivePromotions(ctx, ids)
	if err != nil {
		return nil, err
	}
	group, err := owner.QuantitySchedule(ctx)
	if err != nil {
		return nil, err
	}
	rates := map[int64]fiscal.Tariff{}
	viable := []recommendation{}
	for _, row := range pool {
		tariff, ok := rates[row.TaxClassID]
		if !ok {
			tariff, err = fiscal.Resolve(ctx, row.TaxClassID, in.Country)
			if err != nil {
				return nil, err
			}
			rates[row.TaxClassID] = tariff
		}
		if tariff.Currency != "EUR" && b.budget() {
			continue
		}
		choices := variants[row.ID]
		if !row.Configured {
			choices = []offerVariant{{PriceCents: row.PriceCents, Stock: row.Stock, SKU: row.Model}}
		}
		ok, err := row.price(ctx, b, owner, engine, group, promotions[row.ID], tariff, choices)
		if err != nil {
			return nil, err
		}
		if ok {
			viable = append(viable, row)
		}
	}
	// Keep one alternative per family before filling spare places by total cost.
	slices.SortStableFunc(viable, func(a, c recommendation) int {
		if b.Net {
			return cmp.Compare(a.Estimate.Net, c.Estimate.Net)
		}
		return cmp.Compare(a.Estimate.Gross, c.Estimate.Gross)
	})
	seen := map[string]bool{}
	for _, distinct := range []bool{true, false} {
		for _, row := range viable {
			if len(result) == 3 {
				break
			}
			if distinct && seen[row.Estimate.Family] || slices.ContainsFunc(result, func(r recommendation) bool { return r.ID == row.ID }) {
				continue
			}
			result = append(result, row)
			seen[row.Estimate.Family] = true
		}
	}
	return result, describeVariants(ctx, result)
}

func describeVariants(ctx context.Context, result []recommendation) error {
	var ids []int64
	for _, row := range result {
		if row.Estimate.VariantID != 0 {
			ids = append(ids, row.Estimate.VariantID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	label := shoplocale.Column("catalog_option_values", "name", "CASE WHEN ? AND name_en <> '' THEN name_en ELSE name END", shoplocale.Current(ctx))
	rows, err := db.Table("catalog_variants AS v").WhereIn("v.id", ids).Select("v.id").
		SelectRaw(`COALESCE((SELECT string_agg(`+label+`, ' · ' ORDER BY po.position)
            FROM catalog_option_values JOIN catalog_product_options po
              ON po.product_id=v.product_id AND po.option_id=catalog_option_values.option_id
            WHERE v.value_ids::jsonb @> jsonb_build_array(catalog_option_values.id)), '') AS variant`, shoplocale.Current(ctx) == "en").
		Get[struct {
		ID      int64
		Variant string
	}](ctx)
	if err != nil {
		return err
	}
	for i := range result {
		for _, row := range rows {
			if row.ID == result[i].Estimate.VariantID {
				result[i].Estimate.Variant = row.Variant
			}
		}
	}
	return nil
}

func (row *recommendation) price(ctx context.Context, b shoppingBrief, owner cart.Owner, engine customization.Engine, group customergroups.Group, promo catalog.Promotion, tariff fiscal.Tariff, variants []offerVariant) (bool, error) {
	remaining, inCart, err := owner.ConfigurationCapacity(ctx, row.ID)
	if err != nil {
		return false, err
	}
	if remaining < 1 || len(variants) == 0 {
		return false, nil
	}
	var existing int64
	for _, qty := range inCart {
		existing += int64(qty)
	}
	var snapshot protocol.Catalog
	if b.Printed {
		snapshot, err = customization.Snapshot(ctx, row.ID)
		if err != nil {
			return false, err
		}
		if !snapshot.CodeActive {
			return false, nil
		}
	}
	qty := b.Quantity
	if qty == 0 {
		qty = catalog.FirstQuantity(max(row.Minimum, snapshot.Minimum), row.Packs)
		// A single item carries the whole setup charge. Prefer a representative
		// batch for illustrations, without changing any customer quantity.
		sample := catalog.FirstQuantity(max(100, qty), row.Packs)
		if sample <= catalog.MaxQuantity && (!row.ManageStock || slices.ContainsFunc(variants, func(v offerVariant) bool {
			return catalog.QuantityLimit(v.Stock, inCart[v.ID], row.Minimum, row.Packs) >= sample
		})) {
			qty = sample
		}
	}
	if qty < catalog.FirstQuantity(row.Minimum, row.Packs) || qty > catalog.MaxQuantity || qty%row.Packs != 0 {
		return false, nil
	}
	tier := group.TierFor(existing + int64(qty))
	var best protocol.Variant
	var image string
	for _, v := range variants {
		stock := v.Stock
		if !row.ManageStock {
			stock = catalog.MaxQuantity
		}
		if catalog.QuantityLimit(stock, inCart[v.ID], row.Minimum, row.Packs) < qty {
			continue
		}
		unit, ok := promo.Unit(v.PriceCents, v.ID, tier)
		if !ok || unit <= 0 || best.UnitCents != 0 && unit >= best.UnitCents {
			continue
		}
		best = protocol.Variant{ID: v.ID, SKU: v.SKU, UnitCents: unit, Revision: v.Revision, Quantity: qty, Stock: v.Stock, InCart: inCart[v.ID]}
		image = v.Image
	}
	if best.UnitCents == 0 {
		return false, nil
	}
	goods, ok := tariff.CheckedLine(best.UnitCents, qty)
	if !ok || !b.accepts(goods.Net, goods.Gross, qty) {
		return false, nil
	}
	e := &row.Estimate
	if image != "" {
		row.Image = image
	}
	e.SKU, e.VariantID, e.Quantity, e.Managed, e.Example = best.SKU, best.ID, qty, row.ManageStock, b.Quantity == 0
	if b.Printed {
		request := protocol.Request{Operation: "quote", Catalog: snapshot, Variants: []protocol.Variant{best}, Minimum: row.Minimum, Packs: row.Packs, ManageStock: row.ManageStock, Existing: existing, Currency: tariff.Currency, PriceMode: tariff.PriceMode, DiscountBP: tier.BasisPoints}
		output, err := engine.Evaluate(ctx, request)
		if err != nil {
			return false, err
		}
		if output.Issue != nil || len(output.Offers) == 0 {
			return false, nil
		}
		if len(output.Goods) != 1 || output.Goods[0].VariantID != best.ID || output.Goods[0].UnitCents != best.UnitCents || output.Goods[0].Quantity != qty || output.Quantity != qty || output.MerchandiseQuantity != existing+int64(qty) {
			return false, errors.New("invalid configurator response")
		}
		// Packaging and other ancillary services cannot carry the customer's logo.
		output.Offers = slices.DeleteFunc(output.Offers, func(o protocol.Offer) bool {
			return !o.AllowsUpload || !strings.Contains(strings.ToLower(o.Technique), b.Technique) || !strings.Contains(strings.ToLower(o.Position), b.Position)
		})
		if len(output.Offers) == 0 {
			return false, nil
		}
		if err := customization.Translate(ctx, &output); err != nil {
			return false, err
		}
		offer := slices.MinFunc(output.Offers, func(a, b protocol.Offer) int { return cmp.Compare(a.TotalCents, b.TotalCents) })
		printing, ok := tariff.CheckedLine(offer.TotalCents, 1)
		if !ok || offer.TotalCents < 0 || printing.Gross > math.MaxInt64-goods.Gross {
			return false, nil
		}
		e.PrintNet, e.PrintGross, e.Combination, e.Technique, e.Position = printing.Net, printing.Gross, offer.ID, offer.Technique, offer.Position
	}
	e.Net, e.Gross = goods.Net+e.PrintNet, goods.Gross+e.PrintGross
	row.NetCents, row.PriceCents = (e.Net+int64(qty)/2)/int64(qty), (e.Gross+int64(qty)/2)/int64(qty)
	return b.accepts(e.Net, e.Gross, qty), nil
}
