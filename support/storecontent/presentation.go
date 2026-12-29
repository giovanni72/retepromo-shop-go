package storecontent

import "go.laravel.com/db"

type Presentation struct {
	// Older clients can still submit a mode. Never read the former public chat setting.
	AssistantMode   string `json:"assistant_mode,omitempty" db:"-"`
	AssistantAvatar string `json:"assistant_avatar"`
	AssistantName   string `json:"assistant_name"`

	Localized            db.JSON[map[string]PageText] `json:"-" db:"localized_text"`
	ThemeID              string                       `json:"theme_id"`
	Palette              string                       `json:"palette"`
	Typography           string                       `json:"typography"`
	Density              string                       `json:"density"`
	ShowHero             bool                         `json:"show_hero"`
	ShowFeatured         bool                         `json:"show_featured"`
	Heading              string                       `json:"heading"`
	Introduction         string                       `json:"introduction"`
	SEOTitle             string                       `json:"seo_title"`
	SEODescription       string                       `json:"seo_description"`
	HeadingEN            string                       `json:"heading_en"`
	IntroductionEN       string                       `json:"introduction_en"`
	SEOTitleEN           string                       `json:"seo_title_en"`
	SEODescriptionEN     string                       `json:"seo_description_en"`
	PresentationRevision *int64                       `json:"presentation_revision"`
}

type HomeCopy struct {
	Heading        string `json:"heading"`
	Introduction   string `json:"introduction"`
	SEOTitle       string `json:"seo_title"`
	SEODescription string `json:"seo_description"`
}

type StoreStyle struct {
	AssistantMode   string `json:"assistant_mode"`
	AssistantAvatar string `json:"assistant_avatar"`
	AssistantName   string `json:"assistant_name"`

	ThemeID    string `json:"theme_id"`
	Palette    string `json:"palette"`
	Typography string `json:"typography"`
	Density    string `json:"density"`
}

func (p Presentation) Style() StoreStyle {
	return StoreStyle{AssistantMode: "search", AssistantAvatar: p.AssistantAvatar, AssistantName: p.AssistantName, ThemeID: p.ThemeID, Palette: p.Palette, Typography: p.Typography, Density: p.Density}
}

func (p Presentation) Copy(storeName, locale, primary string) HomeCopy {
	copy := HomeCopy{Heading: p.Heading, Introduction: p.Introduction, SEOTitle: p.SEOTitle, SEODescription: p.SEODescription}
	if locale == "en" {
		copy = HomeCopy{firstText(p.HeadingEN, p.Heading), firstText(p.IntroductionEN, p.Introduction),
			firstText(p.SEOTitleEN, p.SEOTitle), firstText(p.SEODescriptionEN, p.SEODescription)}
	} else if primary == "en" {
		copy = HomeCopy{firstText(p.Heading, p.HeadingEN), firstText(p.Introduction, p.IntroductionEN),
			firstText(p.SEOTitle, p.SEOTitleEN), firstText(p.SEODescription, p.SEODescriptionEN)}
	}
	if local, ok := p.Localized.V[locale]; ok {
		copy = HomeCopy{firstText(local.Name, copy.Heading), firstText(local.Body, copy.Introduction), firstText(local.SEOTitle, copy.SEOTitle), firstText(local.SEODescription, copy.SEODescription)}
	}
	copy.Heading = firstText(copy.Heading, storeName)
	copy.SEOTitle = firstText(copy.SEOTitle, storeName)
	copy.SEODescription = firstText(copy.SEODescription, copy.Introduction)
	return copy
}

func (p Presentation) Values() db.Values {
	values := db.Values{"theme_id": p.ThemeID, "palette": p.Palette, "typography": p.Typography, "density": p.Density,
		"show_hero": p.ShowHero, "show_featured": p.ShowFeatured, "heading": p.Heading, "introduction": p.Introduction,
		"seo_title": p.SEOTitle, "seo_description": p.SEODescription, "heading_en": p.HeadingEN, "introduction_en": p.IntroductionEN,
		"seo_title_en": p.SEOTitleEN, "seo_description_en": p.SEODescriptionEN, "presentation_revision": *p.PresentationRevision + 1}
	if p.AssistantAvatar != "" {
		values["assistant_avatar"] = p.AssistantAvatar
		values["assistant_name"] = p.AssistantName
	}
	return values
}

func firstText(preferred, fallback string) string {
	if preferred == "" {
		return fallback
	}
	return preferred
}
