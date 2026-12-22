package checkout

import (
	"app/support/shoplocale"
	"testing"
)

func TestStatusAliasesAreSinglePass(t *testing.T) {
	got := statusReplacer("R1", "OK", " Eva  {order} ").Replace("{client}/{cliente} {ordine}/{order} {state}/{stato}")
	if got != "Eva {order}/Eva {order} R1/R1 OK/OK" {
		t.Fatal(got)
	}
}

func TestCustomerNotificationLanguage(t *testing.T) {
	for _, primary := range []string{"it", "en", "fr", "de", "es", "pt-br"} {
		ctx := shoplocale.Recorded(t.Context(), shoplocale.Languages{Primary: primary}, "it")
		want := "it"
		if primary == "it" {
			want = "en"
		}
		if got := customerNotificationLocale(ctx, "en"); got != want {
			t.Errorf("%s: %s", primary, got)
		}
	}
}
