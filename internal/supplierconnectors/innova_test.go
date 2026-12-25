package supplierconnectors

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
)

func TestInnovaMapping(t *testing.T) {
	urls := photoIDs([]byte(`<a href="/product_photo_download?id=73">JPG</a><i data-fid1="42" data-color="X"></i>`))
	if urls["X"] != innovaSite+"/product_photo_download?id=73&color=42" {
		t.Fatal(urls)
	}
	var i Innova
	if _, e := i.Fetch(context.Background(), InnovaRequest{Resource: "image", Path: "../login"}); e == nil {
		t.Fatal("path")
	}
}
func TestInnovaLive(t *testing.T) {
	if os.Getenv("INNOVA_LIVE") != "1" {
		t.Skip("prova esplicita con credenziali su stdin")
	}
	var credentials map[string]string
	if json.NewDecoder(os.Stdin).Decode(&credentials) != nil {
		t.Fatal("input")
	}
	var i Innova
	for _, resource := range []string{"stock", "colors", "descriptions", "image"} {
		p := Probe{Supplier: "innova", Credentials: credentials, Endpoint: InnovaFTP, Channel: "transfer"}
		if resource == "image" {
			p.Channel = "portal"
			p.Endpoint = InnovaPortal
			if !portal(context.Background(), p) {
				t.Fatal("accesso portale")
			}
		}
		b, e := i.Fetch(context.Background(), InnovaRequest{Resource: resource, Path: "GL18000", Access: p})
		if e != nil {
			t.Errorf("%s: %v", resource, e)
		} else {
			t.Log(resource, len(b), http.DetectContentType(b))
		}
	}
}
