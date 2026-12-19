package shopdoc

import (
	"bytes"
	"fmt"
	"os"
	"testing"
)

func sample(n int) Document {
	d := Document{Store: "Officina Promozioni", Contact: "Via dell’Unità 17 · Milano", Title: "Preventivo", Reference: "19/12/2026", Currency: "EUR", Notes: []string{"Spedizione esclusa."}}
	for range n {
		d.Rows = append(d.Rows, Row{Name: "Tazza È · T01", Detail: "Blu / Rosso · Serigrafia fronte · IVA 22%", Quantity: "10", Gross: 14640})
		d.Net += 12000
		d.Tax += 2640
		d.Gross += 14640
	}
	return d
}
func TestPDF(t *testing.T) {
	for _, n := range []int{1, 60} {
		b, e := sample(n).PDF()
		if e != nil || !bytes.HasPrefix(b, []byte("%PDF-")) || !bytes.Contains(b, []byte("%%EOF")) {
			t.Fatal(e)
		}
		if dir := os.Getenv("SHOPDOC_SAMPLES"); dir != "" {
			if err := os.WriteFile(fmt.Sprintf("%s/%d.pdf", dir, n), b, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	d := sample(1)
	d.Rows[0].Gross++
	if _, err := d.PDF(); err == nil {
		t.Fatal("inconsistent row sum")
	}
	d.Rows[0].Gross--
	d.Gross++
	if _, e := d.PDF(); e == nil {
		t.Fatal("unbalanced")
	}
}
func BenchmarkPDF(b *testing.B) {
	for _, n := range []int{1, 60} {
		d := sample(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					data, err := d.PDF()
					if err != nil || len(data) == 0 {
						b.Error(err)
						return
					}
				}
			})
		})
	}
}
