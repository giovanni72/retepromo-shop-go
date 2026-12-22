package products

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/media"
)

type editorInput struct {
	ProductForm
	Native        bool   `json:"native"`
	Section       string `json:"section"`
	Action        string `json:"editor_action"`
	RelatedSearch string `json:"related_search"`
	ImageSearch   string `json:"image_search"`
}

type editorDraft struct {
	props   inertia.Props
	invalid bool
}

func newProduct(settings fiscal.Settings) models.CatalogProduct {
	return models.CatalogProduct{PromotionMode: "fixed", PromotionBadge: true, TaxClassID: settings.DefaultClassID, Status: models.CatalogDraft, ManageStock: true, MinimumQuantity: 1, Packs: 1}
}

func (input *editorInput) normalize() {
	if input.BestSeller == nil {
		input.BestSeller = new(false)
	}
	if input.Promo == nil {
		input.Promo = new(false)
	}
	if input.DescriptionRich == nil {
		input.DescriptionRich = new(false)
	}
	if input.English != nil && input.English.DescriptionRich == nil {
		input.English.DescriptionRich = new(false)
	}

	if input.SecondaryCategoryIDs == nil {
		input.SecondaryCategoryIDs = new([]int64{})
	}
	*input.SecondaryCategoryIDs = slices.DeleteFunc(*input.SecondaryCategoryIDs, func(id int64) bool {
		return id == 0 || (input.CategoryID != nil && id == *input.CategoryID)
	})
	if input.OptionIDs != nil {
		*input.OptionIDs = slices.DeleteFunc(*input.OptionIDs, func(id int64) bool { return id == 0 })
	}
	if input.RelatedIDs == nil {
		input.RelatedIDs = new([]int64{})
	}
	if input.Attributes == nil {
		input.Attributes = new([]catalog.AttributeValue{})
	}
	if input.Gallery == nil {
		input.Gallery = new([]string{})
	}
	input.RelatedSearch = strings.TrimSpace(input.RelatedSearch)
	input.ImageSearch = strings.TrimSpace(input.ImageSearch)
}

func previewEditor(r *web.Request, id int64, input editorInput, issues validation.Errors) *web.Response {
	ctx := db.Writer(r)
	settings, err := fiscal.Load(ctx)
	if err != nil {
		return web.Fail(err)
	}
	product := newProduct(settings)
	if id != 0 {
		product, err = products.Find[models.CatalogProduct](ctx, id)
		if err != nil {
			return web.Fail(err)
		}
	}
	if len(*input.Attributes) > catalog.MaxProductAttributes || len(*input.Gallery) > 12 || len(*input.RelatedIDs) > 12 || len(*input.SecondaryCategoryIDs) > 50 {
		return web.Invalid("editor", lang.Get(r, "Reduce the number of items and try again."))
	}
	stale := (id != 0 && (input.Revision == nil || *input.Revision != product.Revision)) ||
		input.Currency != settings.Currency || input.PriceMode != settings.PriceMode
	if stale && len(issues) == 0 {
		issues.Add("revision", "Il prodotto o le impostazioni fiscali sono cambiati. Riapri la scheda prima di continuare.")
	}
	props := inertia.Props{
		"section": editorSection(input.Section), "stale": stale,
		"relatedSearch": input.RelatedSearch, "imageSearch": input.ImageSearch,
	}
	if !stale && input.Action != "" {
		if err := input.applyAction(r, id, props); err != nil {
			var invalid *web.InputError
			if !errors.As(err, &invalid) {
				return web.Fail(err)
			}
			issues = invalid.Fields
		}
	}
	props["editorIssues"] = issues
	choices, err := relatedInOrder(r, *input.RelatedIDs)
	if err != nil {
		return web.Fail(err)
	}
	props["editorInput"], props["editorRelated"] = input.ProductForm, choices
	return renderEditor(r, product, &editorDraft{props: props, invalid: stale || len(issues) > 0})
}

func (input *editorInput) applyAction(r *web.Request, id int64, props inertia.Props) error {
	action, value, _ := strings.Cut(input.Action, ":")
	index, _ := strconv.Atoi(value)
	switch action {
	case "attribute-add":
		if len(*input.Attributes) < catalog.MaxProductAttributes {
			position := 0
			for _, value := range *input.Attributes {
				if value.SortOrder != nil {
					position = max(position, *value.SortOrder)
				}
			}
			*input.Attributes = append(*input.Attributes, catalog.AttributeValue{SortOrder: new(min(position, catalog.MaxQuantity-1) + 1)})
		}
		props["section"] = "attributes"
	case "attribute-remove":
		if validIndex(value, index, len(*input.Attributes)) {
			*input.Attributes = slices.Delete(*input.Attributes, index, index+1)
		}
		props["section"] = "attributes"
	case "related-search", "related-add", "related-remove", "related-before", "related-after":
		props["section"] = "related"
		return input.relatedAction(r, id, props, action, value, index)
	case "image-search", "image-main", "gallery-add", "image-clear", "gallery-remove", "gallery-promote", "gallery-before", "gallery-after":
		props["section"] = "image"
		return input.imageAction(r, props, action, value, index)
	default:
		return catalog.Invalid("editor", lang.Get(r, "Choose a valid action."))
	}
	return nil
}

func (input *editorInput) relatedAction(r *web.Request, id int64, props inertia.Props, action, value string, index int) error {
	candidates := []catalog.ProductChoice{}
	if input.RelatedSearch != "" && len([]rune(input.RelatedSearch)) <= 120 && !strings.ContainsRune(input.RelatedSearch, 0) {
		var err error
		candidates, err = catalog.RelatedCandidates(r, id, input.RelatedSearch)
		if err != nil {
			return err
		}
	}
	props["relatedCandidates"] = candidates
	ids := *input.RelatedIDs
	switch action {
	case "related-add":
		candidate, err := strconv.ParseInt(value, 10, 64)
		if err != nil || !slices.ContainsFunc(candidates, func(row catalog.ProductChoice) bool { return row.ID == candidate }) {
			return catalog.Invalid("related_ids", lang.Get(r, "Look again for the product to be connected."))
		}
		if len(ids) < 12 && !slices.Contains(ids, candidate) {
			*input.RelatedIDs = append(ids, candidate)
		}
	case "related-remove":
		if validIndex(value, index, len(ids)) {
			*input.RelatedIDs = slices.Delete(ids, index, index+1)
		}
	case "related-before", "related-after":
		if validIndex(value, index, len(ids)) {
			moveEditorRow(ids, index, action == "related-after")
		}
	}
	return nil
}

func (input *editorInput) imageAction(r *web.Request, props inertia.Props, action, value string, index int) error {
	images := []media.ImageChoice{}
	if action == "image-search" || action == "image-main" || action == "gallery-add" {
		if err := adminaccess.Require(r, adminaccess.MediaRead); err != nil {
			return err
		}
		var err error
		images, err = media.ImageChoices(r, input.ImageSearch)
		if err != nil {
			return err
		}
	}
	if images != nil && (input.ImageSearch != "" || action == "image-search" || action == "image-main" || action == "gallery-add") {
		props["imageCandidates"] = images
	}
	gallery := *input.Gallery
	switch action {
	case "image-main", "gallery-add":
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || !slices.ContainsFunc(images, func(row media.ImageChoice) bool { return row.ID == id }) {
			return catalog.Invalid("image_key", lang.Get(r, "Look for the image again in the library."))
		}
		key := fmt.Sprintf("media:%d", id)
		if slices.Contains(gallery, key) || (input.ImageKey.Value != nil && *input.ImageKey.Value == key) {
			return nil
		}
		if action == "image-main" {
			input.ImageKey = validation.Sometimes[*string]{Value: &key, Present: true}
		} else if len(gallery) < 12 {
			*input.Gallery = append(gallery, key)
		}
	case "image-clear":
		input.ImageKey = validation.Sometimes[*string]{Present: true}
	case "gallery-promote":
		if validIndex(value, index, len(gallery)) {
			image := gallery[index]
			if input.ImageKey.Value != nil && *input.ImageKey.Value != "" {
				gallery[index] = *input.ImageKey.Value
			} else {
				*input.Gallery = slices.Delete(gallery, index, index+1)
			}
			input.ImageKey = validation.Sometimes[*string]{Value: &image, Present: true}
		}
	case "gallery-remove":
		if validIndex(value, index, len(gallery)) {
			*input.Gallery = slices.Delete(gallery, index, index+1)
		}
	case "gallery-before", "gallery-after":
		if validIndex(value, index, len(gallery)) {
			moveEditorRow(gallery, index, action == "gallery-after")
		}
	}
	return nil
}

func relatedInOrder(r *web.Request, ids []int64) ([]catalog.ProductChoice, error) {
	choices := make([]catalog.ProductChoice, len(ids))
	if len(ids) == 0 {
		return choices, nil
	}
	rows, err := products.WhereIn("id", ids).Select("id", "name", "model").Get[catalog.ProductChoice](r)
	if err != nil {
		return nil, err
	}
	found := make(map[int64]catalog.ProductChoice, len(rows))
	for _, row := range rows {
		found[row.ID] = row
	}
	for i, id := range ids {
		choices[i] = found[id]
		if choices[i].ID == 0 {
			choices[i] = catalog.ProductChoice{ID: id, Name: fmt.Sprintf("Prodotto #%d", id)}
		}
	}
	return choices, nil
}

func validIndex(value string, index, length int) bool {
	return value == strconv.Itoa(index) && index >= 0 && index < length
}

func moveEditorRow[T any](rows []T, index int, after bool) {
	next := index - 1
	if after {
		next = index + 1
	}
	if next >= 0 && next < len(rows) {
		rows[index], rows[next] = rows[next], rows[index]
	}
}

func editorSection(section string) string {
	switch section {
	case "general", "commerce", "organization", "image", "options", "variants", "attributes", "related", "english":
		return section
	default:
		return "general"
	}
}
