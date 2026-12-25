package innova

import (
	"app/internal/supplierconnectors/camac"
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

var errWorkbook = errors.New("Excel ordinario Innova non valido o incoerente con il CSV Gildan")

type priceGroup struct{ code, group string }

// Innova exports inline strings and numeric prices on the first sheet.
// Never evaluate formulas or follow workbook links.
func ordinaryPrices(data []byte) (map[priceGroup]int64, error) {
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return nil, errWorkbook
	}
	f, e := z.Open("xl/worksheets/sheet1.xml")
	if e != nil {
		return nil, errWorkbook
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 8<<20))
	if e != nil || len(b) >= 8<<20 {
		return nil, errWorkbook
	}
	var sheet struct {
		Rows []struct {
			Cells []struct {
				Ref     string  `xml:"r,attr"`
				Text    string  `xml:"is>t"`
				Value   string  `xml:"v"`
				Formula *string `xml:"f"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if xml.Unmarshal(b, &sheet) != nil {
		return nil, errWorkbook
	}
	prices := map[priceGroup]int64{}
	for _, row := range sheet.Rows {
		a := row.Cells
		if len(a) == 0 || a[0].Text != "Gildan" {
			continue
		}
		if len(a) < 6 {
			return nil, errWorkbook
		}
		for i, cell := range a[:6] {
			if cell.Formula != nil || len(cell.Ref) < 2 || cell.Ref[0] != "ABCDEF"[i] {
				return nil, errWorkbook
			}
		}
		if a[4].Value != "1" {
			continue
		}
		key := priceGroup{clean(a[1].Text), a[3].Text}
		price, e := camac.Net(a[5].Value)
		if e != nil || prices[key] != 0 {
			return nil, errWorkbook
		}
		prices[key] = price
	}
	if len(prices) == 0 {
		return nil, errWorkbook
	}
	return prices, nil
}

// Only recover audited colour families. An unknown FTP colour may belong to
// a more expensive group even when all other sizes have the same price.
func (c Catalog) CompleteGildan(workbook, ftp []byte) (int, int, error) {
	prices, e := ordinaryPrices(workbook)
	if e != nil {
		return 0, 0, e
	}
	var bad []string
	stock, e := Stock(bytes.NewReader(ftp), &bad)
	if e != nil {
		return 0, 0, e
	}
	for code, p := range c.Products {
		if c.Brands[code] != "Gildan" {
			continue
		}
		for _, v := range p.Variants {
			if prices[priceGroup{code, c.groups[v.SKU]}] != v.Net {
				return 0, 0, errWorkbook
			}
		}
	}
	added, missing := 0, 0
	scanner := bufio.NewScanner(bytes.NewReader(ftp))
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		row := strings.Split(strings.Trim(scanner.Text(), "\ufeff \t\r\x1a\""), `","`)
		if len(row) != 30 || row[21] != "GIL" {
			continue
		}
		code := clean(row[0])
		v := variant(code, row[1], row[28])
		if c.Prices[v.SKU] != 0 {
			continue
		}
		label := strings.TrimSpace(row[29])
		allowed := false
		switch v.Image {
		case "GL18500B:10F", "GL18500B:23F":
			name := "Fan Dark Green"
			if v.Color == "23F" {
				name = "Fan Charcoal Heather"
			}
			allowed = strings.HasPrefix(label, name+" "+v.Size+" ") && sizes[clean(row[28])] == v.Size && v.Size != "" && len(v.Size) <= 2
		case "GL65000L:51":
			allowed = v.Size == "XXL" && label == "Royal XXL"
		}
		_, valid := stock[v.SKU]
		price := prices[priceGroup{code, "Colorato"}]
		p := c.Products[code]
		matched := false
		if allowed && valid && price > 0 && c.Brands[code] == "Gildan" {
			for _, other := range p.Variants {
				if other.Size == v.Size && c.groups[other.SKU] == "Colorato" && other.Net == price {
					matched = true
					break
				}
			}
		}
		if !matched || len(c.tiers[v.SKU]) > 0 {
			missing++
			continue
		}
		v.Net = price
		v.PriceSource = "CSV + Excel Gildan"
		c.Prices[v.SKU] = price
		p.Variants = append(p.Variants, v)
		added++
	}
	return added, missing, scanner.Err()
}
