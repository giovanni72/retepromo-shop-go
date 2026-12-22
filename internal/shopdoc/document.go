// Package shopdoc lays out pre-priced commercial documents.
package shopdoc

import (
	"bytes"
	"codeberg.org/go-pdf/fpdf"
	"errors"
	"fmt"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"strings"
)

type Document struct {
	Labels                                                map[string]string `json:",omitempty"`
	Store, Contact, Title, Reference, Recipient, Currency string
	English                                               bool
	Logo                                                  []byte
	Rows                                                  []Row
	Notes                                                 []string
	Net, Tax, Gross                                       int64
}
type Row struct {
	Name, Detail, Quantity string
	JPEG                   []byte
	Gross                  int64
}

func (d Document) Text(it, en string) string {
	if s := d.Labels[strings.TrimSpace(en)]; s != "" {
		return s + strings.TrimPrefix(en, strings.TrimSpace(en))
	}
	if d.English {
		return en
	}
	return it
}
func (d Document) Amount(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d%s%02d", sign, cents/100, d.Text(",", "."), cents%100)
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r > 65535 {
			return '?'
		}
		return r
	}, strings.Join(strings.Fields(s), " "))
}

func (d Document) PDF() ([]byte, error) {
	var sum int64
	for _, row := range d.Rows {
		sum += row.Gross
	}
	if len(d.Rows) == 0 || d.Net+d.Tax != d.Gross || sum != d.Gross {
		return nil, errors.New("invalid document totals")
	}
	p := fpdf.New("P", "mm", "A4", "")
	p.SetAutoPageBreak(false, 0)
	p.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	p.AddUTF8FontFromBytes("Go", "B", gobold.TTF)
	p.SetMargins(16, 16, 16)
	p.SetCellMargin(0)
	p.AliasNbPages("")
	p.SetFooterFunc(func() {
		p.SetFont("Go", "", 8)
		p.SetTextColor(72, 87, 100)
		p.SetXY(16, 281)
		p.CellFormat(178, 5, fmt.Sprintf("%s   /   %d  ·  {nb}", clean(d.Title), p.PageNo()), "", 0, "R", false, 0, "")
	})
	image := func(id string, b []byte, x, y, size float64) {
		if len(b) == 0 {
			return
		}
		opt := fpdf.ImageOptions{ImageType: "JPG"}
		info := p.RegisterImageOptionsReader(id, opt, bytes.NewReader(b))
		if info == nil {
			return
		}
		w, h := info.Extent()
		scale := size / max(w, h)
		p.ImageOptions(id, x, y, w*scale, h*scale, false, opt, 0, "")
	}
	cell := func(x, y, w float64, s string, right bool) {
		a := "L"
		if right {
			a = "R"
		}
		p.SetXY(x, y)
		p.CellFormat(w, 5, clean(s), "", 0, a, false, 0, "")
	}
	var y float64
	page := func() {
		p.AddPage()
		p.SetFillColor(12, 104, 97)
		p.Rect(16, 12, 16, 1.3, "F")
		p.SetTextColor(19, 43, 60)
		p.SetFont("Go", "B", 16)
		cell(16, 21, 115, d.Title, false)
		p.SetFont("Go", "", 9)
		cell(16, 29, 150, d.Reference, false)
		image("logo", d.Logo, 172, 15, 20)
		y = 39
	}
	page()
	paragraph := func(s string, width float64) {
		for _, line := range p.SplitText(clean(s), width) {
			if y > 267 {
				page()
				p.SetFont("Go", "", 9)
			}
			cell(16, y, width, line, false)
			y += 5
		}
	}
	p.SetFont("Go", "B", 11)
	paragraph(d.Store, 178)
	p.SetFont("Go", "", 9)
	paragraph(d.Contact, 178)
	y += 3
	paragraph(d.Recipient, 178)
	y += 5
	header := func() {
		p.SetFillColor(228, 242, 239)
		p.Rect(16, y, 178, 10, "F")
		p.SetTextColor(15, 79, 77)
		p.SetFont("Go", "B", 9)
		cell(19, y+2.5, 100, d.Text("Descrizione", "Description"), false)
		cell(124, y+2.5, 19, d.Text("Qtà", "Qty"), true)
		cell(144, y+2.5, 47, d.Text("Lordo ", "Gross ")+d.Currency, true)
		y += 13
	}
	if y > 237 {
		page()
	}
	header()
	for i, row := range d.Rows {
		x := 19.0
		if len(row.JPEG) > 0 {
			x += 17
		}
		p.SetFont("Go", "B", 10)
		names := p.SplitText(clean(row.Name), 122-x)
		p.SetFont("Go", "", 9)
		details := p.SplitText(clean(row.Detail), 122-x)
		limit := 268.0
		if i == len(d.Rows)-1 {
			limit = 229
		}
		if y+max(17, 5*float64(len(names)+len(details))) > limit {
			page()
			header()
		}
		start := y
		image(fmt.Sprint(i), row.JPEG, 19, y, 14)
		p.SetTextColor(19, 43, 60)
		p.SetFont("Go", "B", 10)
		cell(124, y, 19, row.Quantity, true)
		cell(144, y, 47, d.Amount(row.Gross), true)
		for _, lines := range [][]string{names, details} {
			for _, line := range lines {
				if y > 268 {
					page()
					header()
					start = y
					p.SetFont("Go", "", 9)
				}
				cell(x, y, 122-x, line, false)
				y += 5
			}
			p.SetTextColor(72, 87, 100)
			p.SetFont("Go", "", 9)
		}
		y = max(start+15, y) + 2
		p.SetDrawColor(217, 226, 228)
		p.Line(16, y, 194, y)
		y += 3
	}
	if y > 234 {
		page()
	}
	p.SetTextColor(19, 43, 60)
	p.SetFont("Go", "", 10)
	for _, v := range []struct {
		label  string
		amount int64
	}{{d.Text("Imponibile", "Net"), d.Net}, {d.Text("IVA", "VAT"), d.Tax}} {
		cell(101, y, 40, v.label, false)
		cell(143, y, 48, d.Amount(v.amount), true)
		y += 7
	}
	p.SetFillColor(12, 104, 97)
	p.Rect(98, y, 96, 12, "F")
	p.SetFont("Go", "B", 11)
	p.SetTextColor(255, 255, 255)
	cell(101, y+3, 40, d.Text("Totale ", "Total ")+d.Currency, false)
	cell(142, y+3, 49, d.Amount(d.Gross), true)
	y += 18
	p.SetFont("Go", "", 9)
	p.SetTextColor(72, 87, 100)
	for _, n := range d.Notes {
		paragraph(n, 178)
	}
	var buf bytes.Buffer
	err := p.Output(&buf)
	return buf.Bytes(), err
}
