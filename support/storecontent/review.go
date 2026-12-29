package storecontent

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"

	"go.laravel.com/db"
)

// Only fingerprints are needed to detect changes. Keep the approved copy in the page itself.
type PageData map[string]string

func fingerprints(it, en Variables) PageData {
	data := PageData{}
	for _, key := range VariableNames {
		data[key] = fmt.Sprintf("%x", sha256.Sum256([]byte(it[key]+"\x00"+en[key])))
	}
	return data
}

func CurrentData(ctx context.Context, store Identity) (PageData, error) {
	it, en, err := loadVariables(ctx, store)
	if err != nil {
		return nil, err
	}
	return fingerprints(it, en), nil
}

// Existing pages may have been written by hand or use an older central template.
func (p Page) InitialData(data PageData) PageData {
	if p.TemplateVersion == 1 {
		for _, t := range BaseTemplates() {
			if t.Kind == p.TemplateKind {
				return data.forTemplate(t)
			}
		}
	}
	return data
}

func (data PageData) forTemplate(t Template) PageData {
	selected := PageData{}
	for key, value := range data {
		token := "{{" + key + "}}"
		if strings.Contains(t.Body, token) || strings.Contains(t.BodyEN, token) {
			selected[key] = value
		}
	}
	return selected
}

func (p Page) Changed(data PageData) []string {
	var keys []string
	for _, key := range VariableNames {
		if old, tracked := p.ReviewData.V[key]; tracked && old != data[key] {
			keys = append(keys, key)
		}
	}
	return keys
}

type PageReview struct {
	Changes          []string
	Token            string
	Data             PageData
	Italian, English Variables
}

func (p Page) Review(ctx context.Context) (PageReview, error) {
	store, err := LoadIdentity(ctx)
	if err != nil {
		return PageReview{}, err
	}
	it, en, err := loadVariables(ctx, store)
	if err != nil {
		return PageReview{}, err
	}
	data := fingerprints(it, en)
	review := PageReview{Italian: it, English: en, Changes: p.Changed(data)}
	if len(review.Changes) > 0 {
		review.Data = PageData{}
		for key := range p.ReviewData.V {
			review.Data[key] = data[key]
		}
		review.Token = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(review.Data))))
	}
	return review, nil
}

func (p Page) StartReview(ctx context.Context) error {
	if p.TemplateKind != "" || len(p.ReviewData.V) > 0 {
		return nil
	}
	store, err := LoadIdentity(ctx)
	if err != nil {
		return err
	}
	data, err := CurrentData(ctx, store)
	if err != nil {
		return err
	}
	_, err = Pages.WhereEq("id", p.ID).Update(ctx, db.Values{"review_data": db.NewJSON(data)})
	return err
}
