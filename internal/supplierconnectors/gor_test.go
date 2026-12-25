package supplierconnectors

import (
	"app/internal/supplierconnectors/gor"
	"context"
	"testing"
)

func TestGorDestinations(t *testing.T) {
	for _, id := range []string{"roly", "stamina"} {
		source := gor.Lookup(id)
		if !(Config{API: source.Endpoint}).Valid(id) || (Config{API: "https://other.invalid"}).Valid(id) {
			t.Fatal(id)
		}
		p := Probe{Supplier: id, Channel: "api", Endpoint: "https://other.invalid", Credentials: map[string]string{"api_user": "demo", "api_password": "secret"}}
		for _, target := range []string{"", "https://other.invalid", "https://static.gorfactory.es/images/models/../a.jpg", "https://static.gorfactory.es/images/models/a.jpg?x=1"} {
			if _, err := GorFetch(context.Background(), GorRequest{Access: p, Image: target}); err != gorUnavailable {
				t.Fatal(err)
			}
		}
	}
}
