package innova

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInnova(t *testing.T) {
	c, e := List(strings.NewReader("Marca,Codice articolo,Codice variante,Descrizione articolo - variante,Colorazione,Scaglione,Prezzo\nGildan,GL10,10;7XXXL,Felpa Blue-XXXL,B,1,7.48\nGildan,GL10,10;7XXXL,Felpa,B,20,5.00"))
	if e != nil || c.Prices["INV-GL10-10-XXXL"] != 74800 {
		t.Fatal(e)
	}
	if e = c.Enrich(strings.NewReader("GL10,,Tessuto,Cotone\n"), strings.NewReader("COGI;Gildan;10;Blue\n")); e != nil || c.Products["GL10"].Name != "Felpa GL10" || c.Products["GL10"].Variants[0].Color != "Blue" {
		t.Fatal(e)
	}
	row := make([]string, 30)
	row[0], row[1], row[27], row[28] = "GL10", "10", "-4", "7XXXL"
	line := func() string { return `"` + strings.Join(row, `","`) + `"` + "\r\n" }
	b := line()
	row[28] = "2  S"
	row[27] = "13"
	b += line()
	row[28] = "4L"
	row[27] = "?"
	b += line()
	var invalid []string
	v, e := Stock(strings.NewReader(b), &invalid)
	if e != nil || len(v) != 2 || v["INV-GL10-10-S"] != 13 || len(invalid) != 1 {
		t.Fatal(e, v, invalid)
	}
	if q, ok := v["INV-GL10-10-XXXL"]; !ok || q != 0 {
		t.Fatal(v)
	}
}
func TestInnovaFiles(t *testing.T) {
	dir := os.Getenv("INNOVA_TEST_DIR")
	if dir == "" {
		t.Skip("Fixture locali facoltative")
	}
	open := func(name string) *os.File {
		f, e := os.Open(filepath.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	c, e := List(open("listino.csv"))
	if e != nil {
		t.Fatal(e)
	}
	if e = c.Enrich(open("CaratteristicheArticoliVarianti.csv"), open("CodiciMarcheColori.csv")); e != nil {
		t.Fatal(e)
	}
	var bad []string
	v, e := Stock(open("InnovaCSV.csv"), &bad)
	if e != nil {
		t.Fatal(e)
	}
	models, linked, zeros, missing := 0, 0, 0, 0
	for k, p := range c.Products {
		if c.Brands[k] == "Gildan" {
			models++
			for _, a := range p.Variants {
				if q, ok := v[a.SKU]; ok {
					linked++
					if q == 0 {
						zeros++
					}
				} else {
					missing++
				}
			}
		}
	}
	t.Log(len(c.Products), len(c.Prices), len(v), len(bad), models, linked, zeros, missing)
}
