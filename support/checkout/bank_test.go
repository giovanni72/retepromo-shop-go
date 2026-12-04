package checkout

import "testing"

func TestBankFormats(t *testing.T) {
	for _, iban := range []string{"it60 x054 2811 1010 0000 0123 456", "DE89370400440532013000", "GB82WEST12345698765432"} {
		if !ValidIBAN(NormalizeBankCode(iban)) {
			t.Errorf("rejected registered format %q", iban)
		}
	}
	for _, invalid := range []string{"ZZ8112345678901", "IT5812345678901", "IT88XA542811101000000123456", "IT61X0542811101000000123456", "GB82WEſT12345698765432"} {
		if ValidIBAN(NormalizeBankCode(invalid)) {
			t.Errorf("accepted invalid IBAN %q", invalid)
		}
	}
	for _, bic := range []string{"BCITITMM", "COBA DE FF XXX", "A1B2GB3C"} {
		if !ValidBIC(NormalizeBankCode(bic)) {
			t.Errorf("rejected BIC %q", bic)
		}
	}
	for _, invalid := range []string{"BCIT1TMM", "BCITITM", "BCITITMMXX", "BCITITMM-XX"} {
		if ValidBIC(NormalizeBankCode(invalid)) {
			t.Errorf("accepted invalid BIC %q", invalid)
		}
	}
}
