package shops

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"app/internal/shopmodules"
)

// Only published catalogue fields belong on the public page.
type publicPlan struct {
	Name, Description, Trial, Action   string
	Recommended, Catalog, Configurator bool
	Monthly, Annual                    publicRate
	Resources, Modules                 []publicFeature
	Support                            string
}

type publicRate struct {
	Price, Unit, Savings, Link string
}

type publicFeature struct {
	Label, Value string
	Included     bool
}

func publicNumber(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

func publicMoney(cents int64) string {
	price := publicNumber(cents / 100)
	if cents%100 != 0 {
		price += fmt.Sprintf(",%02d", cents%100)
	}
	return price + " €"
}

func publicRateFor(t PlanTerms, period string) publicRate {
	r := t.Rates[period]
	unit, cycle := "mese", "mensile"
	if period == Annual {
		unit, cycle = "anno", "annuale"
	}
	var out publicRate
	switch r.Mode {
	case "fixed":
		out.Price = publicMoney(r.Cents)
		out.Unit = "/ " + unit
	case "quote":
		out.Price = "Su preventivo"
	case "free":
		out.Price = "Gratuito"
	default:
		return out
	}
	subject := "Informazioni"
	if t.TrialDays > 0 {
		subject = "Richiesta di prova gratuita"
	}
	subject += " · RetePromo " + t.Name + " · " + cycle
	out.Link = "mailto:" + landingEmail + "?subject=" + strings.ReplaceAll(url.QueryEscape(subject), "+", "%20")
	if m := t.Rates[Monthly]; period == Annual && m.Mode == "fixed" && r.Mode == "fixed" && m.Cents*12 > r.Cents {
		out.Savings = publicMoney(m.Cents*12 - r.Cents)
	}
	return out
}

func landingOffer(code string, t PlanTerms) publicPlan {
	p := publicPlan{Name: t.Name, Description: t.Description, Recommended: code == "pro", Support: t.Support,
		Monthly: publicRateFor(t, Monthly), Annual: publicRateFor(t, Annual),
		Action: "Richiedi informazioni", Trial: "—"}
	if t.TrialDays > 0 {
		p.Trial = fmt.Sprintf("%d giorni", t.TrialDays)
		if t.TrialDays == 1 {
			p.Trial = "1 giorno"
		}
		p.Action = "Prova gratis per " + p.Trial
	}
	for _, item := range []struct{ id, label string }{{"products", "Prodotti"}, {"admins", "Amministratori"}, {"mediaMiB", "Spazio privato"}} {
		l := t.Limits[item.id]
		v := "Illimitati"
		if item.id == "mediaMiB" {
			v = "Illimitato"
		}
		if l.Value != nil {
			v = publicNumber(*l.Value)
			if item.id == "mediaMiB" {
				if *l.Value%1024 == 0 {
					v = publicNumber(*l.Value/1024) + " GiB"
				} else {
					v += " MiB"
				}
			}
			if !l.Blocking {
				v += " indicativi"
			}
		}
		p.Resources = append(p.Resources, publicFeature{Label: item.label, Value: v})
	}
	modules := shopmodules.ShopModules()
	slices.SortStableFunc(modules, func(a, b shopmodules.Definition) int {
		if payment := a.Capability == shopmodules.PaymentGateway; payment != (b.Capability == shopmodules.PaymentGateway) {
			if payment {
				return -1
			}
			return 1
		}
		return 0
	})
	for _, m := range modules {
		f := publicFeature{Label: m.Label, Value: "—"}
		if m.Capability == shopmodules.PaymentGateway {
			f.Label = "Pagamenti con " + m.Label
		}
		switch t.Modules[m.ID].Mode {
		case "included":
			f.Included = true
			f.Value = "Incluso"
		case "extra":
			f.Value = "Extra"
		}
		switch m.ID {
		case shopmodules.Configurator:
			p.Configurator = f.Included
		case shopmodules.CentralCatalog:
			p.Catalog = f.Included
		}
		p.Modules = append(p.Modules, f)
		if m.ID == shopmodules.Configurator {
			for _, label := range []string{"Listini di stampa e ricamo", "Mockup con approvazione del cliente"} {
				f.Label = label
				p.Modules = append(p.Modules, f)
			}
		}
	}
	if p.Description == "" {
		switch {
		case p.Catalog:
			p.Description = "Importa i prodotti dei principali distributori dal catalogo centrale."
		case p.Configurator:
			p.Description = "Fai scegliere ai clienti come personalizzare i prodotti."
		default:
			p.Description = "Vendi dal tuo catalogo e gestisci gli ordini online."
		}
	}
	return p
}
