package application

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	inventoryApp "github.com/divinecoid/one-backend/internal/modules/inventory/application"
	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/withholding"
	"github.com/google/uuid"
)

// PurchaseReturnSourcePrefix keys the debit-note entry of a purchase return.
const PurchaseReturnSourcePrefix = "purchase-return:"

func round2(v float64) float64 { return math.Round(v*100) / 100 }

type debitAllocation struct {
	Invoice *domain.PurchaseInvoice
	Amount  float64 // debited incl. PPN
	VAT     float64
}

// allocateDebit spreads the pre-PPN value of returned goods over the PO's
// invoices, oldest first, up to what each still carries; PPN is added at each
// invoice's own ratio. Value no invoice can absorb (goods returned before
// being billed) is not debited.
func allocateDebit(invoices []domain.PurchaseInvoice, value float64) []debitAllocation {
	var out []debitAllocation
	remaining := round2(value)
	for i := range invoices {
		inv := &invoices[i]
		if remaining <= 0 {
			break
		}
		room := round2(inv.TotalAmount - inv.CreditedAmount)
		if room <= 0 {
			continue
		}
		ratio := 0.0
		if inv.TaxBase > 0 {
			ratio = inv.VATAmount / inv.TaxBase
		}
		gross := round2(remaining * (1 + ratio))
		take := math.Min(gross, room)
		vat := 0.0
		if ratio > 0 {
			vat = round2(take * ratio / (1 + ratio))
		}
		out = append(out, debitAllocation{Invoice: inv, Amount: take, VAT: vat})
		remaining = round2(remaining - take/(1+ratio))
	}
	return out
}

// PurchaseReturnLedgerEntry is the debit note: Dr Accounts Payable / Cr
// Inventory, with the creditable PPN Masukan credited back separately. When
// PPh withholding applies on the return (S3-07), PPh Payable is debited back
// and AP is debited by the net amount so the entry stays balanced.
func PurchaseReturnLedgerEntry(r *domain.PurchaseReturn, creditableVAT float64) financeApp.LedgerEntry {
	apDebit := round2(r.CreditedAmount - r.PPhAmount)
	if apDebit < 0 {
		apDebit = 0
	}
	lines := []financeApp.LedgerLine{
		{AccountCode: financeApp.AccountPayable, Debit: apDebit, Description: r.SupplierName},
		{AccountCode: financeApp.AccountInventory, Credit: round2(r.CreditedAmount - creditableVAT), Description: r.ReturnNo},
	}
	if r.PPhAmount > 0 {
		lines = append(lines, financeApp.LedgerLine{
			AccountCode: withholding.AccountCode(r.PPhType),
			Debit:       r.PPhAmount,
			Description: withholding.Label(r.PPhType) + " retur " + r.ReturnNo,
		})
	}
	if creditableVAT > 0 {
		lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountInputVAT, Credit: creditableVAT, Description: "PPN Masukan retur " + r.ReturnNo})
	}
	return financeApp.LedgerEntry{
		SourceDoc: PurchaseReturnSourcePrefix + r.ID.String(),
		Memo:      "Purchase return " + r.ReturnNo + " - " + r.SupplierName,
		Lines:     lines,
	}
}

// CreatePurchaseReturn sends goods from a goods receipt back to the supplier:
// quantities are checked against what was received and not yet returned, the
// stock leaves the receiving warehouse, and the PO's invoices are debited
// (payables reduced, inventory and creditable PPN Masukan reversed).
func (uc *procurementUseCase) CreatePurchaseReturn(ctx context.Context, dto CreatePurchaseReturnDTO) (*PurchaseReturnResponseDTO, error) {
	if dto.GoodsReceiptID == uuid.Nil || len(dto.Lines) == 0 {
		return nil, apperrors.NewBadRequest("goodsReceiptId and at least one line are required")
	}
	gr, err := uc.repo.GetGoodsReceiptByID(ctx, dto.GoodsReceiptID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get goods receipt")
	}
	if gr == nil {
		return nil, apperrors.NewNotFound("Goods receipt not found")
	}
	grStatus := strings.ToLower(strings.TrimSpace(gr.Status))
	if grStatus == "draft" || grStatus == "cancelled" || grStatus == "rejected" {
		return nil, apperrors.NewBadRequest(fmt.Sprintf("Penerimaan barang berstatus %s tidak dapat diretur.", gr.Status))
	}
	po, err := uc.repo.GetPurchaseOrderByID(ctx, gr.PurchaseOrderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order for this goods receipt not found")
	}
	returnDate := dto.ReturnDate
	if returnDate == "" {
		returnDate = time.Now().Format("2006-01-02")
	}
	if pg, ok := uc.ledger.(financeApp.PeriodGuard); ok {
		if err := pg.EnsureOpen(ctx, returnDate); err != nil {
			return nil, err
		}
	}

	available := map[uuid.UUID]float64{}
	for _, l := range gr.Lines {
		available[l.ProductID] += l.QuantityReceived
	}
	prior, err := uc.repo.ListPurchaseReturnsByReceipt(ctx, gr.ID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load earlier returns")
	}
	for _, r := range prior {
		for _, l := range r.Lines {
			available[l.ProductID] -= l.Quantity
		}
	}
	prices := map[uuid.UUID]float64{}
	for _, l := range po.Lines {
		prices[l.ProductID] = l.UnitPrice
	}

	var total float64
	asked := map[uuid.UUID]float64{}
	lines := make([]domain.PurchaseReturnLine, len(dto.Lines))
	for i, l := range dto.Lines {
		if l.ProductID == uuid.Nil || l.Quantity <= 0 {
			return nil, apperrors.NewBadRequest("Each return line needs a productId and a positive quantity")
		}
		if l.UnitPrice < 0 {
			return nil, apperrors.NewBadRequest("Unit price cannot be negative")
		}
		asked[l.ProductID] += l.Quantity
		if asked[l.ProductID] > available[l.ProductID] {
			prodLabel := l.ProductID.String()
			if uc.productRepo != nil {
				if prod, perr := uc.productRepo.GetByID(ctx, l.ProductID); perr == nil && prod != nil && strings.TrimSpace(prod.Name) != "" {
					prodLabel = prod.Name
				}
			}
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Produk \"%s\": jumlah retur (%.0f) melebihi sisa yang dapat diretur (%.0f).", prodLabel, asked[l.ProductID], math.Max(available[l.ProductID], 0)))
		}
		price := l.UnitPrice
		if price == 0 {
			price = prices[l.ProductID]
		}
		subtotal := round2(l.Quantity * price)
		total += subtotal
		lines[i] = domain.PurchaseReturnLine{ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: price, Subtotal: subtotal}
	}
	total = round2(total)

	invoices, err := uc.repo.ListPurchaseInvoicesByOrder(ctx, po.ID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load the order's invoices")
	}
	allocs := allocateDebit(invoices, total)
	var debited, vat, creditableVAT float64
	for _, a := range allocs {
		debited += a.Amount
		vat += a.VAT
		if a.Invoice.VATCreditable {
			creditableVAT += a.VAT
		}
	}

	// Goods leave first: an insufficient-stock failure then leaves nothing behind.
	moved := 0
	stockOut := uc.inventoryUC != nil && gr.WarehouseID != nil
	if stockOut {
		for _, l := range lines {
			if _, err := uc.inventoryUC.AdjustStock(ctx, inventoryApp.AdjustStockDTO{
				ProductID: l.ProductID, WarehouseID: *gr.WarehouseID, Quantity: -int(l.Quantity),
				Reason: "Purchase Return", Reference: gr.ReceiptNo,
			}); err != nil {
				uc.restock(ctx, gr, lines[:moved])
				return nil, apperrors.NewBadRequest("Gagal memproses retur produk: " + apperrors.SafeMessage(err, "stok produk tidak mencukupi"))
			}
			moved++
		}
	}

	retNo, err := docseq.Next(ctx, uc.repo, "PRET", returnDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate purchase return number")
	}
	var pphType string
	var pphRate, pphBase, pphAmount float64
	if dto.ApplyPPh || strings.TrimSpace(dto.PPhType) != "" {
		pphType = withholding.NormalizeType(dto.PPhType)
		if pphType == "" && len(allocs) > 0 {
			pphType = withholding.NormalizeType(allocs[0].Invoice.PPhType)
		}
		if pphType == "" {
			pphType = withholding.TypePPh23
		}
		grossForPPh := round2(debited)
		if grossForPPh <= 0 {
			grossForPPh = total
		}
		taxBaseForPPh := round2(grossForPPh - vat)
		if dto.PPhAmount > 0 {
			pphBase = taxBaseForPPh
			pphRate = dto.PPhRate
			pphAmount = round2(dto.PPhAmount)
		} else {
			rate := dto.PPhRate
			if rate <= 0 && len(allocs) > 0 && allocs[0].Invoice.PPhType == pphType && allocs[0].Invoice.PPhRate > 0 {
				rate = allocs[0].Invoice.PPhRate
			}
			pphBase, pphRate, pphAmount = withholding.Calculate(pphType, grossForPPh, taxBaseForPPh, rate)
		}
		if debited > 0 && pphAmount > debited {
			return nil, apperrors.NewBadRequest("Potongan PPh retur tidak boleh melebihi nilai kredit retur")
		}
	}

	ret := &domain.PurchaseReturn{
		ReturnNo:            retNo,
		GoodsReceiptID:      dto.GoodsReceiptID,
		SupplierID:          po.SupplierID,
		SupplierName:        po.SupplierName,
		ReturnDate:          returnDate,
		Reason:              dto.Reason,
		Status:              "completed",
		TotalAmount:         total,
		CreditedAmount:      round2(debited),
		VATAmount:           round2(vat),
		CreditableVATAmount: round2(creditableVAT),
		PPhType:             pphType,
		PPhRate:             pphRate,
		PPhBase:             pphBase,
		PPhAmount:           pphAmount,
		Lines:               lines,
	}
	if err := uc.repo.CreatePurchaseReturn(ctx, ret); err != nil {
		if stockOut {
			uc.restock(ctx, gr, lines)
		}
		return nil, apperrors.NewInternal(err, "Failed to create purchase return")
	}
	if ret.CreditedAmount > 0 {
		e := PurchaseReturnLedgerEntry(ret, round2(creditableVAT))
		uc.postLedger(ctx, e.SourceDoc, e.Memo, e.Lines)
		for _, a := range allocs {
			inv := a.Invoice
			inv.CreditedAmount = round2(inv.CreditedAmount + a.Amount)
			inv.Status = purchaseInvoiceStatus(inv.TotalAmount-inv.PPhAmount-inv.CreditedAmount, inv.PaidAmount, inv.DueDate)
			if err := uc.repo.UpdatePurchaseInvoice(ctx, inv); err != nil {
				slog.Error("procurement: failed to apply debit to invoice", "invoice", inv.ID, "error", err)
				continue
			}
			uc.syncPayable(ctx, inv)
		}
	}
	return ToPurchaseReturnResponse(ret), nil
}

// restock puts returned lines back, undoing a partly completed return.
func (uc *procurementUseCase) restock(ctx context.Context, gr *domain.GoodsReceipt, lines []domain.PurchaseReturnLine) {
	for _, l := range lines {
		if _, err := uc.inventoryUC.AdjustStock(ctx, inventoryApp.AdjustStockDTO{
			ProductID: l.ProductID, WarehouseID: *gr.WarehouseID, Quantity: int(l.Quantity),
			Reason: "Purchase Return rollback", Reference: gr.ReceiptNo,
		}); err != nil {
			slog.Error("procurement: failed to undo stock removal", "product", l.ProductID, "error", err)
		}
	}
}
