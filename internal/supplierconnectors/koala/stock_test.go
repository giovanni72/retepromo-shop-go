package koala

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKoalaSnapshots(t *testing.T) {
	dir := os.Getenv("KOALA_STOCK_DIR")
	if dir == "" {
		t.Skip("Archivi locali Koala")
	}
	for id, src := range Sources {
		if src.File == "" || id == "toptex" || id == "malfini" {
			continue
		}
		t.Run(id, func(t *testing.T) {
			f, e := os.Open(filepath.Join(dir, id, src.File))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			got, e := Stock(id, f)
			if id == "promit" || id == "silan" {
				if e != nil {
					t.Skip("archivio non utilizzabile", e)
					return
				}
			}
			if e != nil {
				t.Fatal(e)
			}
			t.Log(len(got))
			if root := os.Getenv("KOALA_EXPECTED"); root != "" {
				data, e := os.ReadFile(filepath.Join(root, strings.ReplaceAll(id, "_", "")+".json"))
				if e != nil {
					t.Fatal(e)
				}
				var want map[string]int64
				if json.Unmarshal(data, &want) != nil {
					t.Fatal("fixture non valida")
				}
				delete(want, "MKT-")
				delete(want, "PRT-Item")
				delete(want, "RTR-CODICE_Lotto1Codice")
				for k, v := range want {
					if q, ok := got[strings.ToUpper(k)]; !ok || q != max(0, v) {
						t.Fatalf("%s: %d (%v), Koala %d", k, q, ok, v)
					}
				}
				if len(want) != len(got) {
					t.Fatalf("attesi %d", len(want))
				}
			}
		})
	}
}

func TestKoalaCatalogs(t *testing.T) {
	dir := os.Getenv("KOALA_CATALOG_DIR")
	if dir == "" {
		t.Skip("Listini locali Koala")
	}
	for id := range CatalogFiles() {
		t.Run(id, func(t *testing.T) {
			f, e := os.Open(filepath.Join(dir, id))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			c, e := List(id, f, "0")
			if e != nil {
				t.Fatal(e)
			}
			issues, images := 0, 0
			for _, p := range c.Products {
				if p.Problem != "" {
					issues++
				}
				if len(p.Images) > 0 {
					images++
				}
			}
			t.Log(id, len(c.Products), len(c.Prices), issues, images)
			if len(c.Products) == 0 || issues == len(c.Products) || images == 0 && id != "socim" {
				t.Fatal("catalogo inutilizzabile")
			}
		})
	}
}

func TestFeedBoundaries(t *testing.T) {
	for _, x := range []struct {
		id, data, sku string
		q             int64
	}{
		{"socim", `<UiSmeup><Righe><Riga Fld="AB|S|10|10/01/2027|"/><Riga Fld="AB|M|3|P.C.|"/></Righe></UiSmeup>`, "SOC-AB_S", 0},
		{"silan", "\ufeffsku;qty\na;0\n", "SIL-A", 0},
		{"promit", `[{"codice":"X","arrivi":{"arrivo":[{"data":"2000-01-01","qta":12},{"data":"2999-01-01","qta":40}]}}]`, "PRM-X", 12},
		{"basic", `{"barcodes":[{"barcode":"001","qta":3},{"barcode":"001","qta":5}]}`, "BAS-001", 8},
		{"imaco", "Padre;SKU;a;b;c;d;Disponibilita\nx;A B;;;;;5\nx;A B;;;;;7", "IMA-A-B", 7},
	} {
		m, e := Stock(x.id, strings.NewReader(x.data))
		if q, ok := m[x.sku]; e != nil || !ok || q != x.q {
			t.Error(x.id, m, e)
		}
	}
	for id, bad := range map[string]string{"silan": "<html>404</html>", "promit": "IP non autorizzato", "stricker": `[{"Sku":"X","Quantity":5}]{}`, "torregrossa": `{"count":1,"data":[]}`, "socim": "<Righe>", "sipec": `[{"Sku":"X","Quantity":1}]`} {
		if _, e := Stock(id, strings.NewReader(bad)); e == nil {
			t.Error(id)
		}
	}
}

func TestFeedCommercialRules(t *testing.T) {
	stockSilan, err := Stock("silan", strings.NewReader("\ufeffsku;qty\n;0\na;8\nA;8\nb;0\n"))
	if err != nil || len(stockSilan) != 2 || stockSilan["SIL-A"] != 8 {
		t.Fatal(stockSilan, err)
	}
	for _, row := range []string{";4", "a;1"} {
		if _, e := Stock("silan", strings.NewReader("sku;qty\na;2\n"+row)); e == nil {
			t.Fatal("riga ambigua", row)
		}
	}
	const base = "codice a barre;art. raggrup.;taglia;articolo;descrizione;qta confezione;disponibilita;link immagine;listino;sconto;qta cartone;aliquota\n"
	const row = "123;OASI;38;OASI-38;Scarpa;2;2,95;;72;64;6;22\n"
	c, e := Logica(strings.NewReader(base + row + row))
	if e != nil || len(c.Stock) != 1 || c.Stock["LOG-OASI-38"] != 2 || c.Prices["LOG-OASI-38"] != 259200 {
		t.Fatal(e, c)
	}
	for _, bad := range []string{strings.Replace(row, "2,95", "3,10", 1), strings.Replace(row, ";64;", ";62;", 1), strings.Replace(row, ";;", ";https://example.org/a.jpg;", 1)} {
		if _, e := Logica(strings.NewReader(base + row + bad)); e == nil {
			t.Fatal("dati discordanti accettati")
		}
	}
	const port = "Item,Style Code,Col Fit,Size,Image,Product,Description,Colour,Price\n2202NARL,2202,NAR,L,,Tuta,Test,Blu navy,7.50\n2202NVRL,2202,NVR,L,,Tuta,Test,Blu navy,7.50"
	c, e = List("portwest", strings.NewReader(port), "")
	if e != nil || c.Products["2202"].Problem != "" || c.Products["2202"].Variants[1].Color != "Blu navy (NVR)" {
		t.Fatal(e)
	}
	const james = `[{"products":[{"active":true,"title":"Pile Abu Dhabi","variants":[{"active":true,"code":"981","name":"BLU","sizes":["M"],"price_unpacked":10,"price_single":0,"pieces_pack":4}]}]}]`
	if _, e = List("james_ross", strings.NewReader(james), ""); e == nil {
		t.Fatal("sconto non indicato")
	}
	c, e = List("james_ross", strings.NewReader(james), "30")
	if e != nil || c.Prices["SDS-981_M"] != 70000 || c.Products["ABU-DHABI"].Packs != 4 {
		t.Fatal(e, c)
	}
	const stock = `{"stock":[{"sku":"S","catalogReference":"X","warehouses":[{"id":"toptex","stock":0},{"id":"manufacturer","stock":100}]}]}`
	m, e := Stock("toptex", strings.NewReader(stock))
	if e != nil || len(m) != 1 || m["TTX-S"] != 0 {
		t.Fatal(e, m)
	}
	if _, e := Stock("toptex", strings.NewReader(strings.Replace(stock, "toptex", "else", 1))); e == nil {
		t.Fatal("magazzino mancante")
	}
}

func TestFeedSupplierColors(t *testing.T) {
	const silan = "type;name;sku;parent_sku;unit_price;taglia;colore;image;description;qty_increments;category_name\nsimple;Agenda;0177_S12;0177;1;UNICA;;;;1;Agende\nsimple;Agenda;0177_S55;0177;1;;;;;1;Agende\nsimple;Agenda;0177_S60;0177;1;;;;;1;Outlet"
	c, e := List("silan", strings.NewReader(silan), "")
	if e != nil {
		t.Fatal(e)
	}
	v := c.Products["0177"].Variants
	if len(v) != 2 || v[0].Color != "GRIGIO" || v[1].Color != "BORDEAUX" || v[0].Size != "" {
		t.Fatal(v)
	}
	const sipec = `[{"codice":"0018915","prodotto__codice":"00189","colore_nome_it":"Celeste","prezzo_listino_rivenditore":1},{"codice":"0018915N","prodotto__codice":"00189","colore_nome_it":"Celeste","colore_inchiostro":"N","prezzo_listino_rivenditore":1}]`
	c, e = List("sipec", strings.NewReader(sipec), "")
	if e != nil || c.Products["00189"].Problem != "" || c.Products["00189"].Variants[1].Color != "Celeste (inchiostro N)" {
		t.Fatal(e, c)
	}
}

func TestFeedTopTexGallery(t *testing.T) {
	var images []string
	if topImages(map[string]any{"FACE": "//cdn.toptex.com/main picture.jpg", "BACK": []any{"media.toptex.com/back.png", "https://example.org/a.jpg", "https://media.toptex.com/back.png"}}, &images) || len(images) != 2 || images[0] != "https://cdn.toptex.com/main%20picture.jpg" || images[1] != "https://media.toptex.com/back.png" {
		t.Fatal(images)
	}
	if !topImages([]any{map[string]any{"error": "unavailable"}}, &images) {
		t.Fatal("blocco mediateca ignorato")
	}
}

func TestFeedGPSpacedSKU(t *testing.T) {
	const raw = `{"products":{"A":{"details":{"model":"GP-A016 M","type":"configurable","complete":true,"variants":[{"sku":"GP-A016 M-0001","color":"Rosso","list_price":"3.00"}]}}}}`
	c, e := List("gpitalia", strings.NewReader(raw), "0")
	if e != nil || c.Prices["GP-A016-M-0001"] != 30000 {
		t.Fatal(e, c.Prices)
	}
}
