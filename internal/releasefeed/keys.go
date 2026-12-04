package releasefeed

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
)

func ReadPrivateKey(path string) (ed25519.PrivateKey, error) {
	block, err := keyBlock(path, "PRIVATE KEY", true)
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block)
	key, ok := parsed.(ed25519.PrivateKey)
	if err != nil || !ok {
		return nil, errors.New("Attesa una chiave privata Ed25519 PKCS#8.")
	}
	return key, nil
}

func ReadPublicKey(path string) (ed25519.PublicKey, error) {
	block, err := keyBlock(path, "PUBLIC KEY", false)
	if err != nil {
		return nil, err
	}
	return parsePublicKey(block)
}

func ParsePublicKey(data []byte) (ed25519.PublicKey, error) {
	data = bytes.TrimSpace(data)
	if len(data) > 4096 || !bytes.HasPrefix(data, []byte("-----BEGIN PUBLIC KEY-----")) {
		return nil, errors.New("Attesa una chiave pubblica Ed25519 in formato PEM.")
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("Formato PEM della chiave pubblica non valido.")
	}
	return parsePublicKey(block.Bytes)
}

func parsePublicKey(block []byte) (ed25519.PublicKey, error) {
	parsed, err := x509.ParsePKIXPublicKey(block)
	key, ok := parsed.(ed25519.PublicKey)
	if err != nil || !ok {
		return nil, errors.New("Attesa la chiave pubblica Ed25519 del firmatario.")
	}
	return key, nil
}

func keyBlock(path, kind string, private bool) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 || (private && info.Mode().Perm()&0o077 != 0) {
		return nil, errors.New("Il file della chiave è assente o ha permessi incompatibili.")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("Impossibile leggere la chiave.")
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != kind || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("Formato PEM della chiave non valido.")
	}
	return block.Bytes, nil
}
