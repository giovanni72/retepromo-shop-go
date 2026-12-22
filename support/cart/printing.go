package cart

import (
	texts "app/resources/translations"
	"app/support/customization"
	"context"

	protocol "app/internal/configprotocol"
	"app/support/catalog"
	"app/support/coupons"
	"app/support/fiscal"
)

type PrintChoice = protocol.PrintChoice
type PrintLine struct {
	BaseTechnique, BasePosition string `json:"-"`
	SetupGross                  *int64 `json:"setup_gross,string,omitempty"`
	Filename                    string `json:"filename,omitempty"`
	PrintChoice
	Position  string `json:"position"`
	Technique string `json:"technique"`
	Gross     int64  `json:"gross,string"`
}

type printCharge struct {
	PrintLine
	setup  *int64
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

func selectedCharges(choices []PrintChoice, selection protocol.Selection) []printCharge {
	selected := selection.Offers
	if !selection.Valid || len(selected) != len(choices) {
		return nil
	}
	charges := make([]printCharge, 0, len(selected))
	for i, offer := range selected {
		choice := choices[i]
		if offer.ID != choice.CombinationID {
			return nil
		}
		amount := offer.TotalCents
		if choice.Format == "A3" {
			if offer.A3TotalCents == nil {
				return nil
			}
			amount = *offer.A3TotalCents
		}
		charges = append(charges, printCharge{PrintLine: PrintLine{PrintChoice: choice, Position: offer.Position, Technique: offer.Technique}, setup: &offer.SetupCents, amount: amount})
	}
	return charges
}

type printRun struct {
	indices []int
	tariff  fiscal.Tariff
	request protocol.Run
	charges []printCharge
}

// pricePrinting resolves each print run at its combined quantity, before splitting the cost across SKUs.
func pricePrinting(ctx context.Context, lines []Line, rates map[int64]fiscal.Tariff, previous map[string][]Line, plan PrintPlan) error {
	batches := map[string][]int{}
	for i, line := range lines {
		if !line.ConfigurationLocked && line.PrintChoices != nil && len(line.PrintChoices.V) > 0 {
			batches[line.ConfigurationID] = append(batches[line.ConfigurationID], i)
		}
	}
	runs := make([]*printRun, 0, len(batches))
	var pending []*printRun
	for _, indices := range batches {
		first := lines[indices[0]]

		total := 0
		for _, index := range indices {
			total += lines[index].Quantity
		}
		var tariff fiscal.Tariff
		for _, index := range indices {
			if line := lines[index]; line.Totals != nil {
				tariff = rates[line.TaxClassID]
				break
			}
		}
		run := &printRun{indices: indices, tariff: tariff, request: protocol.Run{Quantity: total, Choices: first.PrintChoices.V}, charges: retainedPrinting(previous[first.ConfigurationID], total, tariff.PriceMode)}
		runs = append(runs, run)
		if run.charges == nil && total <= catalog.MaxQuantity {
			pending = append(pending, run)
		}
	}
	if len(pending) > 0 {
		if err := plan.verify(ctx, lines, pending); err != nil {
			return err
		}
	}
	for _, run := range runs {
		indices, charges, tariff, total := run.indices, run.charges, run.tariff, run.request.Quantity
		quantities := make([]int64, len(indices))
		for i, index := range indices {
			quantities[i] = int64(lines[index].Quantity)
		}
		if charges == nil {
			for _, index := range indices {
				if lines[index].Issue == "" {
					lines[index].Issue = texts.Get(ctx, "Printing is unavailable for this configuration. Check quantities and print options.")
				}
			}
			continue
		}
		for _, charge := range charges {
			fee := tariff.Line(charge.amount, 1)
			nets := coupons.Allocate(quantities, int64(total), fee.Net)
			taxes := coupons.Allocate(quantities, int64(total), fee.Tax)
			var setups []int64
			if charge.setup != nil {
				grossShares := make([]int64, len(indices))
				for j := range indices {
					grossShares[j] = nets[j] + taxes[j]
				}
				setups = coupons.Allocate(grossShares, fee.Gross, tariff.Line(*charge.setup, 1).Gross)
			}
			for j, index := range indices {
				line := &lines[index]
				gross := nets[j] + taxes[j]
				print := charge.PrintLine
				print.Gross = gross
				if setups != nil {
					print.SetupGross = new(min(gross, setups[j]))
				} else if len(previous[line.ConfigurationID]) > 0 {
					print.SetupGross = nil
				}
				line.Prints = append(line.Prints, print)
				line.printFee.Net += nets[j]
				line.printFee.Tax += taxes[j]
				line.printFee.Gross += gross
			}
		}
	}
	var ids []int64
	for _, line := range lines {
		if len(previous[line.ConfigurationID]) == 0 {
			for _, v := range line.Prints {
				ids = append(ids, v.CombinationID)
			}
		}
	}
	labels, err := customization.Labels(ctx, ids)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if len(previous[line.ConfigurationID]) > 0 {
			continue
		}
		for j := range line.Prints {
			v := &line.Prints[j]
			if l, ok := labels[v.CombinationID]; ok {
				v.BaseTechnique, v.BasePosition = v.Technique, v.Position
				v.Technique, v.Position = l.Technique, l.Position
			}
		}
	}
	return nil
}
