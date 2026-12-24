package shopmodules

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"io"
	"testing"
)

func TestVerifiedModuleRequiresTrustedSignatureAndExactExecutable(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	otherKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	executable := []byte("fixture executable")
	manifest := Manifest{Descriptor: Descriptor{ID: Koala, Version: "1.2.3", Protocol: Protocol, Capability: CatalogSource},
		OS: "linux", Arch: "arm64", Size: int64(len(executable)), SHA256: Digest(executable)}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	header := append([]byte(signedMagic), binary.BigEndian.AppendUint32(nil, uint32(len(raw)))...)
	signed := append(append(header, raw...), ed25519.Sign(private, signingMessage(raw))...)
	signed = append(signed, executable...)
	trusted := []ed25519.PublicKey{public}
	var extracted bytes.Buffer
	got, err := VerifySigned(bytes.NewReader(signed), &extracted, Digest(raw), trusted)
	if err != nil || got.Manifest != manifest || got.Signer != Digest(public) || !bytes.Equal(extracted.Bytes(), executable) {
		t.Fatalf("signed module did not round trip: %+v %v", got, err)
	}

	tamperedManifest := bytes.ReplaceAll(signed, []byte("1.2.3"), []byte("1.2.4"))
	tamperedBinary := bytes.Clone(signed)
	tamperedBinary[len(tamperedBinary)-1] ^= 0x40
	legacy := append(append(append([]byte(magic), binary.BigEndian.AppendUint32(nil, uint32(len(raw)))...), raw...), executable...)
	for _, test := range []struct {
		name    string
		bundle  []byte
		allowed []ed25519.PublicKey
	}{
		{"wrong publisher", signed, []ed25519.PublicKey{otherKey}},
		{"changed manifest", tamperedManifest, trusted},
		{"changed executable", tamperedBinary, trusted},
		{"truncated binary", signed[:len(signed)-1], trusted},
		{"trailing data", append(bytes.Clone(signed), 0), trusted},
		{"unsigned artifact", legacy, trusted},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := VerifySigned(bytes.NewReader(test.bundle), io.Discard, "", test.allowed); err == nil {
				t.Fatal("package was accepted")
			}
		})
	}
	if _, err := Verify(bytes.NewReader(legacy), io.Discard, Digest(raw)); err != nil {
		t.Fatalf("legacy CLI verification regressed: %v", err)
	}
}

func TestManagedModuleSelection(t *testing.T) {
	var all []string
	for id, label := range ShopLabels() {
		if label == "" || Capability(id) == "" {
			t.Fatal(id)
		}
		all = append(all, id)
	}
	if len(all) != len(Builtins())-2 || Shared(Suppliers) || ValidSelection([]string{Suppliers}, nil) || ShopLabels()[Suppliers] != "" || !ValidSelection(all, nil) || !ValidSelection(nil, nil) || Shared(Koala) || Shared(Stripe) || Shared("payment-test") {
		t.Fatal("assegnazioni")
	}
	for _, bad := range [][]string{{Stripe, Stripe}, {Koala, Koala}, {"payment-test"}, {"unknown"}} {
		if ValidSelection(bad, nil) || ValidSelection(nil, bad) {
			t.Fatal(bad)
		}
	}
	if ValidSelection([]string{Koala}, nil) || !ValidSelection(nil, []string{Koala}) || Labels()[Koala] == "" || ShopLabels()[Koala] != "" {
		t.Fatal("Koala deve restare nel solo inventario centrale")
	}
	if ValidSelection([]string{Stripe}, []string{Stripe}) {
		t.Fatal("modifica contraddittoria")
	}
}
