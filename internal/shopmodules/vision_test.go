package shopmodules

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"
)

func TestVisionStructuredContract(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	input := VisionInput{Conditions: []string{"taschino"}, Name: "Polo", Photos: [][]byte{buf.Bytes()}}
	in := AIInput{Vision: &input, Model: Qwen4}
	if !in.Valid() {
		t.Fatal("valid photo rejected")
	}
	in.Product = "penna"
	if in.Valid() {
		t.Fatal("mixed request")
	}
	input.Photos = nil
	if input.Valid() {
		t.Fatal("no photo")
	}
	for _, bad := range []Observation{{1, "yes", ""}, {1, "true", "taschino"}, {2, "no", "assente"}, {1, "yes", "<html>"}} {
		if input.Accepts(VisionResult{[]Observation{bad}}) {
			t.Fatal(bad)
		}
	}
	if input.Accepts(VisionResult{}) || !input.Accepts(VisionResult{[]Observation{{1, "unknown", "Foto posteriore"}}}) {
		t.Fatal("incomplete or uncertain result")
	}
}
