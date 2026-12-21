package shops

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"strings"
	"testing"
)

func TestLandingEditor(t *testing.T) {
	c := LandingDefaults()
	c.Text["first"] = "<script>alert(1)</script>"
	c.Text["email"] = "demo+shop@retepromo.com"
	c.Sections[0], c.Sections[3] = c.Sections[3], c.Sections[0]
	c.Prices[1] = 300
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	c.Photo = base64.StdEncoding.EncodeToString(photo.Bytes())
	snapshot, err := c.render("https://retepromo.com/", false)
	if err != nil {
		t.Fatal(err)
	}
	html := string(snapshot.html)
	for _, part := range []string{"&lt;script&gt;", "365,00 €", `data-prices="[230,300,170,45,2000]"`, "mailto:demo&#43;shop@retepromo.com?", `src="/retepromo/cover.jpg"`, `property="og:image" content="https://retepromo.com/retepromo/cover.jpg"`} {
		if !strings.Contains(html, part) {
			t.Errorf("missing %s", part)
		}
	}
	if strings.Contains(html, "ZgotmplZ") || strings.Index(html, `id="faq"`) > strings.Index(html, `id="piattaforma"`) {
		t.Fatal("order or escaping")
	}
	c.Sections[1].Visible = false
	preview, err := c.render("https://retepromo.com/", true)
	if err != nil || !bytes.Contains(preview.html, []byte("data:image/jpeg;base64,")) || bytes.Contains(preview.html, []byte("#configuratore")) || bytes.Contains(preview.html, []byte("preventivo\"")) {
		t.Fatal("preview", err)
	}
	for _, change := range []func(*LandingContent){
		func(c *LandingContent) { c.Text["email"] = "a@b.it?cc=other" },
		func(c *LandingContent) { c.FAQ = nil },
		func(c *LandingContent) { c.Prices[0] = -1 },
		func(c *LandingContent) { c.Photo = "not a jpeg" },
		func(c *LandingContent) { c.Sections[2] = c.Sections[1] },
	} {
		invalid := LandingDefaults()
		change(&invalid)
		if _, err := invalid.render("https://retepromo.com/", true); err == nil {
			t.Fatal("invalid content accepted")
		}
	}
}
