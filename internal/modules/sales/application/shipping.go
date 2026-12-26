package application

import (
	"context"
	"fmt"
	"strings"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// DeliveryCostSourcePrefix keys the journal entry for a delivery's shipping cost.
const DeliveryCostSourcePrefix = "delivery-cost:"

// DeliveryCostLedgerEntry posts separate expense accounts for EMKL (5310),
// export freight (5320), transport/trucking (5330), and general delivery (5300),
// converted to IDR when denominated in a foreign currency (S3-09).
func DeliveryCostLedgerEntry(d *domain.Delivery) financeApp.LedgerEntry {
	credit := financeApp.AccountPayable
	if d.ShippingPaid {
		credit = financeApp.AccountCash
	}
	curr := strings.ToUpper(strings.TrimSpace(d.Currency))
	if curr == "" {
		curr = "IDR"
	}
	rate := d.ExchangeRate
	if rate <= 0 || curr == "IDR" {
		rate = 1
	}
	conv := func(v float64) float64 {
		if rate == 1 {
			return round2(v)
		}
		return round2(v * rate)
	}

	label := "Delivery " + d.DeliveryNumber
	var lines []financeApp.LedgerLine
	itemized := round2(d.EMKLCost + d.FreightCost + d.TransportCost)
	if itemized > 0 {
		generalFC := round2(d.ShippingCost - itemized)
		if generalFC > 0 {
			lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountDeliveryExpense, Debit: conv(generalFC), Currency: curr, ExchangeRate: rate, DebitFC: generalFC, Description: label})
		}
		if d.EMKLCost > 0 {
			lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountEMKLExpense, Debit: conv(d.EMKLCost), Currency: curr, ExchangeRate: rate, DebitFC: d.EMKLCost, Description: "EMKL " + d.DeliveryNumber})
		}
		if d.FreightCost > 0 {
			lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountFreightExpense, Debit: conv(d.FreightCost), Currency: curr, ExchangeRate: rate, DebitFC: d.FreightCost, Description: "Freight " + d.DeliveryNumber})
		}
		if d.TransportCost > 0 {
			lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountTransportExpense, Debit: conv(d.TransportCost), Currency: curr, ExchangeRate: rate, DebitFC: d.TransportCost, Description: "Transport " + d.DeliveryNumber})
		}
	} else {
		lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountDeliveryExpense, Debit: conv(d.ShippingCost), Currency: curr, ExchangeRate: rate, DebitFC: d.ShippingCost, Description: label})
	}
	totalIDR := 0.0
	for _, l := range lines {
		totalIDR = round2(totalIDR + l.Debit)
	}
	lines = append(lines, financeApp.LedgerLine{AccountCode: credit, Credit: totalIDR, Currency: curr, ExchangeRate: rate, CreditFC: d.ShippingCost, Description: label})
	return financeApp.LedgerEntry{
		SourceDoc: DeliveryCostSourcePrefix + d.ID.String(),
		Memo:      "Shipping cost " + d.DeliveryNumber,
		Lines:     lines,
	}
}

// RecordShippingCost books the carrier's charge for a delivery. The cost can be
// recorded once; the carrier and tracking number can be filled in at any time.
func (uc *salesUseCase) RecordShippingCost(ctx context.Context, id uuid.UUID, dto ShippingCostDTO) (*DeliveryResponseDTO, error) {
	if dto.Amount < 0 || dto.EMKLCost < 0 || dto.FreightCost < 0 || dto.TransportCost < 0 {
		return nil, apperrors.NewBadRequest("biaya pengiriman tidak boleh negatif")
	}
	d, err := uc.repo.GetDeliveryByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get delivery")
	}
	if d == nil {
		return nil, apperrors.NewNotFound("Delivery not found")
	}
	itemized := round2(dto.EMKLCost + dto.FreightCost + dto.TransportCost)
	totalCost := round2(dto.Amount)
	if itemized > totalCost {
		totalCost = itemized
	}
	if totalCost > 0 && d.ShippingCost > 0 {
		return nil, apperrors.NewConflict(fmt.Sprintf("The shipping cost was already recorded (%.2f)", d.ShippingCost))
	}
	if c := strings.TrimSpace(dto.Carrier); c != "" {
		d.Carrier = c
	}
	if t := strings.TrimSpace(dto.TrackingNumber); t != "" {
		d.TrackingNumber = t
	}
	if totalCost > 0 {
		curr := strings.ToUpper(strings.TrimSpace(dto.Currency))
		if curr == "" {
			curr = "IDR"
		}
		rate := dto.ExchangeRate
		if curr == "IDR" || rate <= 0 {
			rate = 1
		}
		d.ShippingCost = totalCost
		d.EMKLCost = round2(dto.EMKLCost)
		d.FreightCost = round2(dto.FreightCost)
		d.TransportCost = round2(dto.TransportCost)
		d.Currency = curr
		d.ExchangeRate = rate
		d.ShippingPaid = dto.PaidNow
	}
	if err := uc.repo.UpdateDelivery(ctx, d); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to save the shipping details")
	}
	if totalCost > 0 {
		e := DeliveryCostLedgerEntry(d)
		uc.postLedger(ctx, e.SourceDoc, e.Memo, e.Lines)
	}
	return ToDeliveryResponse(d), nil
}
