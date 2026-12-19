package shops

import (
	"testing"
	"time"
)

func TestContractCalendar(t *testing.T) {
	c := Contract{Customer: "Demo", Contact: "owner@example.test", Plan: "Base", Starts: "2028-01-01", Ends: "2028-02-29", Version: 1}
	if !c.valid() {
		t.Fatal("contratto valido respinto")
	}
	for day, want := range map[string]string{"2027-12-31": "Programmato", "2028-01-29": "Attivo", "2028-01-30": "In scadenza", "2028-02-29": "In scadenza", "2028-03-01": "Scaduto"} {
		d, _ := time.Parse(time.DateOnly, day)
		if got := c.state(day, d.AddDate(0, 0, 30).Format(time.DateOnly)); got != want {
			t.Fatal(day, got)
		}
	}
	c.Ends = "2027-01-01"
	if c.valid() {
		t.Fatal("date invertite")
	}
	c.Ends = ""
	c.Trial = true
	if c.valid() {
		t.Fatal("prova senza scadenza")
	}
}
