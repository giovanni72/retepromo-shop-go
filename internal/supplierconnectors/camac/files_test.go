package camac

import (
	"archive/zip"
	"bytes"
	"os"
	"testing"
)

func TestStock(t *testing.T) {
	for _, test := range []struct {
		body  string
		valid bool
	}{
		{`{"tabular":{"A":{"sku":"A","available":"1000+"},"B":{"sku":"B","available":0}}}`, true},
		{`{"tabular":{"A":{"sku":"B","available":0}}}`, false},
		{`{"tabular":{"A":{"sku":"A","available":-1}}}`, false},
		{`{"tabular":{"A":{"sku":"A","available":0},"A":{"sku":"A","available":2}}}`, false},
		{`{"tabular":{}}`, false}, {"<html>404</html>", false},
	} {
		var buf bytes.Buffer
		zipFile := zip.NewWriter(&buf)
		w, _ := zipFile.Create("export_stockall.json")
		w.Write([]byte(test.body))
		zipFile.Close()
		a, err := Stock(buf.Bytes())
		if (err == nil) != test.valid || test.valid && (len(a) != 2 || a["CMC-A"] != 1000) {
			t.Fatal(test.body, a, err)
		}
	}
}
func TestPrices(t *testing.T) {
	p, err := PriceList([]byte("\ufeffprezzo unità;sku\n4,996;X\n"))
	if err != nil || p["CMC-X"] != 49960 {
		t.Fatal(p, err)
	}
	for _, s := range []string{"", "0,X", "1,X\n2,X", "2,", "NaN,X"} {
		if _, err := PriceList([]byte("prezzo unita,sku\n" + s)); err == nil {
			t.Fatal(s)
		}
	}
}
func TestLocalFiles(t *testing.T) {
	for key, parse := range map[string]func([]byte) (map[string]int64, error){"CAMAC_STOCK_FILE": Stock, "CAMAC_PRICE_FILE": PriceList} {
		path := os.Getenv(key)
		if path == "" {
			continue
		}
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		rows, e := parse(b)
		t.Log(key, len(rows))
		if e != nil {
			t.Error(e)
		}
	}
}
