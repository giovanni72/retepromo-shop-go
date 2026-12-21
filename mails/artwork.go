package mails

import (
	"bytes"
	"embed"
	"image"
	"image/draw"
	"image/png"
)

//go:embed artwork/*.png
var artwork embed.FS

func ValidArtStyle(style string) bool {
	switch style {
	case "classic", "line", "stationery", "seal":
		return true
	}
	return false
}

func illustration(style string, order bool, rgb uint64) []byte {
	if !ValidArtStyle(style) {
		style = "classic"
	}
	kind := "account"
	if order {
		kind = "order"
	}
	data, err := artwork.ReadFile("artwork/" + style + "-" + kind + ".png")
	if err != nil {
		return nil
	}
	if rgb == 0x0045e8 {
		return data
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}
	img := image.NewNRGBA(source.Bounds())
	draw.Draw(img, img.Bounds(), source, image.Point{}, draw.Src)
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+4]
		if p[2] <= p[0] || p[2] <= p[1] {
			continue
		}
		weight := min(1, float64(p[2]-p[0])/232)
		for j, v := range [3]byte{0, 69, 232} {
			target := byte(rgb >> (16 - 8*j))
			p[j] = byte(min(255, max(0, float64(p[j])+weight*(float64(target)-float64(v)))))
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return data
	}
	return buf.Bytes()
}
