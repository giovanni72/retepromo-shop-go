package documents

import (
	"app/internal/shopdoc"
	"app/support/storecontent"
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestIdentity(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 20, 10))); err != nil {
		t.Fatal(err)
	}
	logo := flatten(&buf)
	if len(logo) == 0 || flatten(strings.NewReader("missing")) != nil {
		t.Fatal("logo")
	}
	for _, en := range []bool{false, true} {
		d := shopdoc.Document{Title: "Order", English: en, Rows: []shopdoc.Row{{Name: "Caffè", JPEG: logo}}}
		name := "Torino"
		if en {
			name = "London"
			d.Logo = logo
		}
		identify(&d, storecontent.Identity{Name: name, ContactEmail: "info@example.test"})
		if d.Store != name || d.Contact != "info@example.test" {
			t.Fatal(d.Store, d.Contact)
		}
		if _, err := d.PDF(); err != nil {
			t.Fatal(err)
		}
	}
}
