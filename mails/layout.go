package mails

import (
	texts "app/resources/translations"
	"app/support/shoplocale"
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"go.laravel.com/lang"
	"html/template"
	"math"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/mail"
)

//go:embed layout.html
var layoutSource string

var layoutTemplate = template.Must(template.New("email").Funcs(template.FuncMap{
	"lines": func(value string) []string { return strings.Split(value, "\n") },
}).Parse(layoutSource))

func luminance(channel uint64) float64 {
	v := float64(channel) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

type link struct{ Label, URL string }
type product struct {
	Label, Price string
	Variants     []string
	Image        template.URL
}
type row struct {
	Label, Value string
	Total        bool
}

type content struct {
	Locale, Subject, Title, Text, Intro, Extra string
	Category, Greeting                         string
	Links                                      []link
	Summary                                    *OrderMailSummary
	Order                                      bool
	CopyURL                                    string
}

func (l Layout) render(ctx context.Context, c content) mail.Message {
	if l.Accent == "" {
		l.Design = DefaultDesign()
	}
	if l.OuterBackground == "" {
		l.OuterBackground = DefaultDesign().OuterBackground
	}
	msg := mail.Message{Subject: c.Subject, Text: c.Text, Inline: map[string]mail.Attachment{}}
	attach := func(id string, data []byte) template.URL {
		if len(data) == 0 {
			return ""
		}
		msg.Inline[id] = mail.AttachData(data, id+".png").WithMime("image/png")
		return template.URL("cid:" + id)
	}

	view := struct {
		Layout
		content
		LogoURL, ArtURL                                                                   template.URL
		Pale, Ink, ButtonText, HelpTitle, Contacts, PrivacyLabel, SummaryTitle, CopyLabel string
		Products                                                                          []product
		Rows                                                                              []row
		Networks                                                                          []link
		Year                                                                              int
	}{
		Layout: l, content: c, Year: time.Now().Year(), LogoURL: attach("logo", l.Logo),
		HelpTitle:    mailText(ctx, "Need help?"),
		PrivacyLabel: mailText(ctx, "Privacy policy"),
		SummaryTitle: mailText(ctx, "Order summary"),
		CopyLabel:    mailText(ctx, "If the button doesn’t open, copy this address into your browser."),
	}
	view.Locale = mailLocale(c.Locale)
	if view.Title == "" {
		view.Title = c.Subject
	}
	if view.Category == "" {
		view.Category = l.Name
	}
	rgb, _ := strconv.ParseUint(strings.TrimPrefix(l.Accent, "#"), 16, 32)
	r, g, b := rgb>>16, (rgb>>8)&255, rgb&255
	view.Pale = fmt.Sprintf("#%02x%02x%02x", 235+r*20/255, 235+g*20/255, 235+b*20/255)
	view.Ink, view.ButtonText = l.Accent, "#ffffff"
	brightness := 0.2126*luminance(r) + 0.7152*luminance(g) + 0.0722*luminance(b)
	if l.Art {
		// Preserve white details when the configured accent is close to white.
		if brightness > 0.6 {
			rgb = 0x17233a
		}
		view.ArtURL = attach("illustration", illustration(l.ArtStyle, c.Order, rgb))
	}
	if brightness > 0.14 {
		view.Ink = "#17233a"
	}
	if brightness > 0.18 {
		view.ButtonText = "#000000"
	}
	if s := c.Summary; s != nil {
		images := map[string]template.URL{}
		for i, item := range s.Items {
			if _, ok := images[item.Image]; !ok {
				images[item.Image] = attach("item"+strconv.Itoa(i), l.Products[item.Image])
			}
			p := product{Label: item.label(ctx, c.Locale, s.Currency), Variants: item.Variants, Image: images[item.Image]}
			if !item.AmountUnknown {
				p.Price = localMoney(item.GrossCents, s.Currency, c.Locale)
			}
			view.Products = append(view.Products, p)
		}
		view.Rows = s.rows(ctx, c.Locale)
	}
	if l.Help {
		view.Contacts = join(l.Contact, l.Phone)
	}
	if l.Social {
		for _, entry := range []link{{"Instagram", l.Instagram}, {"Facebook", l.Facebook}, {"LinkedIn", l.LinkedIn}} {
			if entry.URL != "" {
				view.Networks = append(view.Networks, entry)
			}
		}
	}
	if view.Contacts != "" {
		msg.Text += "\n" + view.HelpTitle + " " + view.Contacts + "\n"
	}
	for _, n := range view.Networks {
		msg.Text += "\n" + n.Label + ": " + n.URL + "\n"
	}
	if l.Footer {
		msg.Text += "\n" + join(l.Name, l.Legal, l.Privacy) + "\n"
	}
	var buf bytes.Buffer
	if err := layoutTemplate.Execute(&buf, view); err != nil {
		panic(err)
	}
	msg.HTML = buf.String()
	return msg
}

func (l Layout) Action(ctx context.Context, locale, subject, intro, label, url, extra string) mail.Message {
	text := strings.TrimSpace(intro+"\n\n"+url+"\n\n"+extra) + "\n"
	return l.render(l.localizedContext(ctx, locale), content{Locale: locale, Subject: subject, Intro: intro, Extra: extra, Text: text, Links: []link{{label, url}}, CopyURL: url})
}

func (l Layout) order(ctx context.Context, c content, reference, detail, tracking string) mail.Message {
	c.Order = true
	locale := c.Locale
	c.Category = mailText(ctx, "Order ") + reference
	intro := c.Intro
	if c.Summary != nil && c.Summary.Greeting != "" {
		c.Greeting = c.Summary.Greeting
		intro = c.Greeting + "\n\n" + intro
	}
	c.Text = appendOrderMailSummary(ctx, intro, locale, c.Summary)
	if c.Extra != "" {
		c.Text += "\n\n" + c.Extra
	}
	for _, a := range []link{{mailText(ctx, "Track your shipment"), tracking}, {mailText(ctx, "Order details"), detail}} {
		if a.URL != "" {
			c.Links = append(c.Links, a)
			c.Text += "\n\n" + a.Label + ": " + a.URL
		}
	}
	c.Text += "\n"
	return l.render(ctx, c)
}

func mailLocale(locale string) string {
	if shoplocale.Known(locale) {
		return locale
	}
	return "it"
}

func mailContext(ctx context.Context, locale string) context.Context {
	return lang.WithLocale(ctx, mailLocale(locale))
}

func (l Layout) localizedContext(ctx context.Context, locale string) context.Context {
	return texts.With(shoplocale.Recorded(ctx, l.languages, locale), l.phrases)
}

func mailText(ctx context.Context, key string) string {
	if v := texts.From(ctx)[shoplocale.Current(ctx)][key]; v != "" {
		return v
	}
	if v := texts.From(ctx)[lang.Locale(ctx)][key]; v != "" {
		return v
	}
	return lang.Get(ctx, key)
}
