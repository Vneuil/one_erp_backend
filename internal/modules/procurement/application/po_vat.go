package application

import financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"

// purchaseOrderVAT is the PPN on a purchase order, computed the way the purchase
// invoice computes it so both documents bill the same amount: the statutory 12%
// rate applies to the "nilai lain" base (11/12), other rates to the full base.
// A rate of 0 means the order carries no PPN.
func purchaseOrderVAT(taxBase, rate float64) (float64, error) {
	if rate == 0 {
		return 0, nil
	}
	res, err := financeApp.ComputeVAT(taxBase, financeApp.VATInput{Apply: true, Rate: rate, OtherValueBase: rate == financeApp.StatutoryVATRate})
	if err != nil {
		return 0, err
	}
	return res.Amount, nil
}
