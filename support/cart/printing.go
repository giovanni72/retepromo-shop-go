package cart

import (
	"context"

	"app/services"
	"app/support/catalog"
	"app/support/coupons"
	"app/support/customization"
	"app/support/fiscal"
	"app/support/shoplocale"
)

type PrintChoice struct {
	CombinationID int64  `json:"combination_id"`
	Format        string `json:"format,omitempty"`
}
type PrintLine struct {
	Filename string `json:"filename,omitempty"`
	PrintChoice
	Position  string `json:"position"`
	Technique string `json:"technique"`
	Gross     int64  `json:"gross,string"`
}

type printCharge struct {
	PrintLine
	amount int64
}

// The snapshot stores each print fee split across SKUs. Recover the price of the whole run before applying destination tax.
func retainedPrinting(prior []Line, quantity int, mode string) []printCharge {
	var pieces int
	charges := []printCharge{}
	byChoice := map[PrintChoice]int{}
	for _, line := range prior {
		pieces += line.Quantity
		for _, print := range line.Prints {
			i, exists := byChoice[print.PrintChoice]
			if !exists {
				i = len(charges)
				byChoice[print.PrintChoice] = i
				charges = append(charges, printCharge{PrintLine: print})
			}
			charges[i].amount += print.Gross
		}
	}
	if pieces != quantity || len(charges) == 0 {
		return nil
	}
	if mode == fiscal.Exclusive {
		original := fiscal.Tariff{PriceMode: fiscal.Inclusive, BasisPoints: prior[0].BasisPoints}
		for i := range charges {
			charges[i].amount = original.Line(charges[i].amount, 1).Net
		}
	}
	return charges
}

func currentPrinting(ctx context.Context, item Item, total int) ([]printCharge, error) {
	engine := services.From(ctx).Configurator.Active()
	if engine == nil || total > catalog.MaxQuantity {
		return nil, nil
	}
	offers, err := engine.Offers(ctx, item.ProductID, total)
	if err != nil {
		return nil, err
	}
	selected, ok := selectedOffers(item.PrintChoices.V, offers)
	if !ok {
		return nil, nil
	}
	charges := make([]printCharge, 0, len(selected))
	for i, offer := range selected {
		choice := item.PrintChoices.V[i]
		amount := offer.TotalCents
		if choice.Format == "A3" {
			amount = *offer.A3TotalCents
		}
		charges = append(charges, printCharge{PrintLine: PrintLine{PrintChoice: choice, Position: offer.Position, Technique: offer.Technique}, amount: amount})
	}
	return charges, nil
}

// pricePrinting resolves each print run at its combined quantity, before splitting the cost across SKUs.
func pricePrinting(ctx context.Context, lines []Line, rates map[int64]fiscal.Tariff, previous map[string][]Line) error {
	batches := map[string][]int{}
	for i, line := range lines {
		if !line.ConfigurationLocked && line.PrintChoices != nil && len(line.PrintChoices.V) > 0 {
			batches[line.ConfigurationID] = append(batches[line.ConfigurationID], i)
		}
	}
	for _, indices := range batches {
		first := lines[indices[0]]
		quantities := make([]int64, len(indices))
		total := 0
		for i, index := range indices {
			quantities[i] = int64(lines[index].Quantity)
			total += lines[index].Quantity
		}
		var tariff fiscal.Tariff
		for _, index := range indices {
			if line := lines[index]; line.Totals != nil {
				tariff = rates[line.TaxClassID]
				break
			}
		}
		charges := retainedPrinting(previous[first.ConfigurationID], total, tariff.PriceMode)
		if charges == nil {
			var err error
			charges, err = currentPrinting(ctx, first.Item, total)
			if err != nil {
				return err
			}
		}
		if charges == nil {
			for _, index := range indices {
				if lines[index].Issue == "" {
					lines[index].Issue = shoplocale.Text(ctx, "Stampa non disponibile per questa configurazione. Controlla quantità e lavorazioni.", "Printing is unavailable for this configuration. Check quantities and print options.")
				}
			}
			continue
		}
		for _, charge := range charges {
			fee := tariff.Line(charge.amount, 1)
			nets := coupons.Allocate(quantities, int64(total), fee.Net)
			taxes := coupons.Allocate(quantities, int64(total), fee.Tax)
			for j, index := range indices {
				line := &lines[index]
				gross := nets[j] + taxes[j]
				print := charge.PrintLine
				print.Gross = gross
				line.Prints = append(line.Prints, print)
				line.printFee.Net += nets[j]
				line.printFee.Tax += taxes[j]
				line.printFee.Gross += gross
			}
		}
	}
	return nil
}

func selectedOffers(choices []PrintChoice, offers []customization.Offer) ([]customization.Offer, bool) {
	if len(choices) > len(offers) {
		return nil, false
	}
	byID := map[int64]customization.Offer{}
	for _, offer := range offers {
		byID[offer.ID] = offer
	}
	selected := make([]customization.Offer, 0, len(choices))
	positions := map[int64]bool{}
	for _, choice := range choices {
		offer, ok := byID[choice.CombinationID]
		if !ok || positions[offer.PositionID] {
			return nil, false
		}
		if offer.A3TotalCents == nil && choice.Format != "" || offer.A3TotalCents != nil && choice.Format != "A4" && choice.Format != "A3" {
			return nil, false
		}
		selected = append(selected, offer)
		positions[offer.PositionID] = true
	}
	return selected, true
}
