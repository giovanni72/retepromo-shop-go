package innova

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInnova(t *testing.T) {
	c, e := List(strings.NewReader("Marca,Codice articolo,Codice variante,Descrizione articolo - variante,Colorazione,Scaglione,Prezzo\nGildan,GL10,10;7XXXL,Felpa Blue-XXXL,B,1,7.48\nGildan,GL10,10;7XXXL,Felpa,B,20,5.00"))
	if e != nil || c.Prices["INV-GL10-10-XXXL"] != 74800 || c.Products["GL10"].Variants[0].NetTiers[20] != 50000 {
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
	if book, err := os.ReadFile(filepath.Join(dir, "listino.xlsx")); err == nil {
		data, err := os.ReadFile(filepath.Join(dir, "InnovaCSV.csv"))
		if err != nil {
			t.Fatal(err)
		}
		added, unpriced, err := c.CompleteGildan(book, data)
		t.Log("Excel", added, unpriced)
		if err != nil {
			t.Fatal(err)
		}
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

func TestGildanOrdinaryPrice(t *testing.T) {
	var book bytes.Buffer
	writer := zip.NewWriter(&book)
	f, e := writer.Create("xl/worksheets/sheet1.xml")
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.Write([]byte(`<worksheet><sheetData><row><c r="A1"><is><t>Gildan</t></is></c><c r="B1"><is><t>GL65000L</t></is></c><c r="C1"/><c r="D1"><is><t>Colorato</t></is></c><c r="E1"><v>1</v></c><c r="F1"><v>2.80</v></c></row></sheetData></worksheet>`))
	if e != nil || writer.Close() != nil {
		t.Fatal("xlsx")
	}
	row := make([]string, 30)
	row[0], row[1], row[21], row[27], row[28], row[29] = "GL65000L", "51", "GIL", "0", "6XXL", "Royal XXL"
	line := func() string { return `"` + strings.Join(row, `","`) + `"` + "\n" }
	ftp := line()
	row[1] = "99"
	ftp += line()
	csv := "Marca,Codice articolo,Codice variante,Descrizione,Colorazione,Scaglione,Prezzo\nGildan,GL65000L,36;6XXL,Maglia,Colorato,1,"
	for _, price := range []string{"2.80", "2.20"} {
		c, e := List(strings.NewReader(csv + price))
		if e != nil {
			t.Fatal(e)
		}
		added, missing, e := c.CompleteGildan(book.Bytes(), []byte(ftp))
		if price == "2.20" {
			if e == nil || added != 0 {
				t.Fatal("Excel discordante accettato")
			}
		} else if e != nil || added != 1 || missing != 1 || c.Prices["INV-GL65000L-51-XXL"] != 28000 {
			t.Fatal(added, missing, e)
		}
	}
}

func TestGildanPortalLabelsKeepStockAndImageKeys(t *testing.T) {
	c, err := List(strings.NewReader("Marca,Codice articolo,Codice variante,Descrizione,Colorazione,Scaglione,Prezzo\n" +
		"Gildan,GL10,765;YXL5,Felpa Deep Royal-5XL,B,1,7.48\n" +
		"Gildan,GL10,10F;5XL,Felpa,B,1,7.48\n" +
		"Gildan,GL10,PFD;3M,Felpa,B,1,7.48\n" +
		"Fruit,FR1,765;YXL5,Maglia,B,1,2.50"))
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Enrich(strings.NewReader("GL10,,Tessuto,Cotone\n"), strings.NewReader("COGI;Gildan;765;Sport Royal\nCOFR;Fruit;765;Blue\n")); err != nil {
		t.Fatal(err)
	}
	v := c.Products["GL10"].Variants
	if v[0].Color != "Deep Royal" || v[0].Size != "5XL" || v[0].SKU != "INV-GL10-765-YXL5" || v[0].Image != "GL10:765" || c.Products["GL10"].Name != "Felpa GL10" || v[1].Color != "Fan Dark Green" || v[1].Size != "XL" || v[2].Color != "Prepared for Dye" {
		t.Fatal(v)
	}
	if other := c.Products["FR1"].Variants[0]; other.Color != "Blue" || other.Size != "YXL5" {
		t.Fatal(other)
	}
	row := make([]string, 30)
	row[0], row[1], row[27], row[28] = "GL10", "765", "0", "YXL5"
	var bad []string
	stock, err := Stock(strings.NewReader(`"`+strings.Join(row, `","`)+`"`), &bad)
	if q, ok := stock[v[0].SKU]; err != nil || !ok || q != 0 {
		t.Fatal(stock, err)
	}
}
