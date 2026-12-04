package supervisorbundle

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"testing"

	"app/internal/buildidentity"
)

func TestBundleVerifiesIndependentSignatureBeforeReadingPayload(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	binaryData := []byte("exact supervisor fixture")
	sum := sha256.Sum256(binaryData)
	manifest := Manifest{Format: 1, Protocol: Protocol, Version: "1.1.0", Size: int64(len(binaryData)), SHA256: hex.EncodeToString(sum[:]),
		Engine: buildidentity.Identity{Package: Implementation, Go: "go1.27.4", OS: "linux", Arch: "arm64"}}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	frame := append([]byte(magic), binary.BigEndian.AppendUint32(nil, uint32(len(raw)))...)
	frame = append(frame, raw...)
	frame = append(frame, ed25519.Sign(private, signable(raw))...)
	frame = append(frame, binaryData...)
	var output bytes.Buffer
	verified, err := Verify(bytes.NewReader(frame), public, &output)
	if err != nil || verified.Version != manifest.Version || !bytes.Equal(output.Bytes(), binaryData) {
		t.Fatalf("verification failed: %+v, %v", verified.Manifest, err)
	}
	other, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	output.Reset()
	if _, err := Verify(bytes.NewReader(frame), other, &output); err == nil || output.Len() > 0 {
		t.Fatal("an unrelated key allowed extraction of a supervisor")
	}
	if _, err := Verify(bytes.NewReader(append(bytes.Clone(frame), 'x')), public, io.Discard); err == nil {
		t.Fatal("accepted extra bytes after the signed supervisor")
	}
	tampered := bytes.Clone(frame)
	tampered[len(tampered)-1] ^= 1
	if _, err := Verify(bytes.NewReader(tampered), public, io.Discard); err == nil {
		t.Fatal("accepted a substituted supervisor binary")
	}
}
