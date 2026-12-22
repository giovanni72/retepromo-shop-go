package rules

import (
	p "app/internal/configprotocol"
	"strings"
	"testing"
)

func TestNativeLanguage(t *testing.T) {
	v := nativeView{NativePage: p.NativePage{Locale: "en", Phrases: map[string]string{"Supply": "Fourniture"}}}
	if v.Text("Fornitura", "Supply") != "Fourniture" || v.Text("File", "Artwork") != "Artwork" {
		t.Fatal("dictionary or fallback")
	}
	v.Phrases["Instant quote"] = "<b>Devis</b>"
	for _, s := range renderNative(v.NativePage) {
		if strings.Contains(s, "<b>Devis</b>") {
			t.Fatal("unescaped translation")
		}
	}
}
