package gor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGorStock(t *testing.T) {
	const header = "PRODUCTCODE;DESCRIPTION;STOCK;BRAND\n"
	if items, err := Stock("roly", strings.NewReader(header+`X;64" BLANCO;2;roly`)); err != nil || items["ROL-X"] != 2 {
		t.Fatal(items, err)
	}
	for _, bad := range []string{`X;test;2";roly`, `X;test;2;rol"y`, `X;test;2;3;roly`, "X;\"test\nmore\";2;roly"} {
		if _, err := Stock("roly", strings.NewReader(header+"Y;test;1;roly\n"+bad)); err == nil {
			t.Fatal(bad)
		}
	}
	raw := "\ufeffPRODUCTCODE;STOCK;BRAND\nX;1;roly\nX;0;stamina\nY;-2;stamina\n"
	s, e := Stock("stamina", strings.NewReader(raw))
	if e != nil || len(s) != 2 || s["STA-X"] != 0 || s["STA-Y"] != 0 {
		t.Fatal(s, e)
	}
	for _, tail := range []string{"Z;?;roly", "X;2;roly", ";1;roly"} {
		if _, e := Stock("roly", strings.NewReader(raw+tail)); e == nil {
			t.Fatal(tail)
		}
	}
	if _, e := Stock("roly", strings.NewReader("PRODUCTCODE;STOCK;BRAND\nX;3;stamina")); e == nil {
		t.Fatal("marchio errato")
	}
}
func TestGorFiles(t *testing.T) {
	dir := os.Getenv("GOR_TEST_DIR")
	if dir == "" {
		t.Skip("Fixture locali Koala")
	}
	for _, id := range []string{"roly", "stamina"} {
		t.Run(id, func(t *testing.T) {
			open := func(n string) *os.File {
				f, e := os.Open(filepath.Join(dir, n+".csv"))
				if e != nil {
					t.Fatal(e)
				}
				t.Cleanup(func() { f.Close() })
				return f
			}
			c, e := List(id, open(id))
			if e != nil {
				t.Fatal(e)
			}
			s, e := Stock(id, open(id+"-stock"))
			if e != nil {
				t.Fatal(e)
			}
			if _, err := os.Stat(filepath.Join(dir, id+"-live.csv")); err == nil {
				live, err := Stock(id, open(id+"-live"))
				if err != nil {
					t.Fatal(err)
				}
				t.Log("live", len(live))
			}
			matched, zero, issues := 0, 0, 0
			for _, p := range c.Products {
				if p.Problem != "" {
					issues++
				}
				for _, v := range p.Variants {
					if q, ok := s[v.SKU]; ok {
						matched++
						if q == 0 {
							zero++
						}
					}
				}
			}
			t.Log(len(c.Products), len(c.Prices), c.Outlet, len(s), matched, zero, issues)
			if matched == 0 || zero == 0 {
				t.Fatal("nessun riscontro")
			}
		})
	}
}

func TestGorMaster(t *testing.T) {
	const base = "PRODUCTCODE;MODELCODE;MODELNAME;DESCRIPTION;COMPOSITION;OBSERVATION;MEASURES;SIZE;COLOR;COLORCODE;PRODUCTIMAGE;MODELIMAGE;ISOUTLET;MIN_ORDER_QTY;STEP_ORDER_QTY;EANCODE;"
	const url = "https://static.gorfactory.es/images/models/123/model/large/a.jpg"
	const row = ";AB123;Test;Descrizione;Cotone;;;UNICO;BLU;01;" + url + ";" + url + ";0;250;1;123;"
	const sta = base + "PRICE < 500 UNITS;PRICE FROM 500 TO 1999 UNITS;PRICE FROM 2000 TO 4999 UNITS;PRICE >= 5000 UNITS\n"
	const line = "AB123A" + row + "7.5789;7;6;5\n"
	c, e := List("stamina", strings.NewReader(sta+line+"AB123B"+strings.Replace(row, ";0;250;", ";1;250;", 1)+"7;7;7;7\n"))
	if e != nil || len(c.Prices) != 1 || c.Outlet != 1 {
		t.Fatal(e, c)
	}
	p := c.Products["AB123"]
	v := p.Variants[0]
	if p.Minimum != 250 || p.Packs != 1 || v.Net != 75789 || v.NetTiers[500] != 70000 || v.NetTiers[2000] != 60000 || v.NetTiers[5000] != 50000 || v.Size != "" {
		t.Fatal(p, v)
	}
	for _, bad := range []string{sta + line + line, sta + strings.Replace(line, url, "https://images.invalid/a.jpg", 1), sta + strings.Replace(line, "7.5789", "0", 1), sta + strings.Replace(line, ";0;250;", ";1;250;", 1)} {
		if _, e = List("stamina", strings.NewReader(bad)); e == nil {
			t.Fatal("file non valido accettato")
		}
	}
	if _, e = List("roly", strings.NewReader(sta+line)); e == nil {
		t.Fatal("catalogo errato")
	}
	const rol = base + "GENDER;UNITSPACK;UNITSBOX;PRICE UNIT;PRICE PACK;PRICE BOX\n"
	const r = "AB123A" + row + "U;10;50;7.930125;7;6\n"
	c, e = List("roly", strings.NewReader(rol+r+strings.NewReplacer("AB123A", "AB123B", ";01;", ";01166;").Replace(r)))
	if e != nil {
		t.Fatal(e)
	}
	p = c.Products["AB123"]
	v = p.Variants[0]
	if p.Problem != "" || v.Net != 79301 || v.NetTiers[10] != 70000 || v.NetTiers[50] != 60000 || v.Color == p.Variants[1].Color {
		t.Fatal(p, v)
	}
}
