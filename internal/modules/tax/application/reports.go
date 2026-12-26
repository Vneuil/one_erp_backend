package application

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/tax/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// invoiceTaxBase is the DPP of a sales invoice, falling back for invoices that
// predate the PPN columns.
func invoiceTaxBase(i domain.SalesInvoiceRef) float64 {
	switch {
	case i.TaxBase > 0:
		return i.TaxBase
	case i.Subtotal > 0:
		return round2(i.Subtotal - i.Discount + i.AdditionalCost)
	default:
		return round2(i.Total - i.Rounding)
	}
}

type SalesBookRow struct {
	InvoiceID      uuid.UUID  `json:"invoiceId"`
	Date           string     `json:"date"`
	InvoiceNumber  string     `json:"invoiceNumber"`
	SaleType       string     `json:"saleType"`
	Currency       string     `json:"currency"`
	ExchangeRate   float64    `json:"exchangeRate"`
	CustomerName   string     `json:"customerName"`
	CustomerNPWP   string     `json:"customerNpwp"`
	CustomerNIK    string     `json:"customerNik"`
	Gross          float64    `json:"gross"`
	Discount       float64    `json:"discount"`
	TaxBase        float64    `json:"taxBase"`
	VATAmount      float64    `json:"vatAmount"`
	Total          float64    `json:"total"`
	TaxInvoiceID   *uuid.UUID `json:"taxInvoiceId,omitempty"`
	TaxInvoiceNo   string     `json:"taxInvoiceNumber,omitempty"`
	TaxNumber      string     `json:"taxNumber,omitempty"`
	TaxInvoiceStat string     `json:"taxInvoiceStatus,omitempty"`
}

type SalesBookDTO struct {
	From  string         `json:"from"`
	To    string         `json:"to"`
	Rows  []SalesBookRow `json:"rows"`
	Count int            `json:"count"`
	// Totals over all rows.
	Gross     float64 `json:"gross"`
	Discount  float64 `json:"discount"`
	TaxBase   float64 `json:"taxBase"`
	VATAmount float64 `json:"vatAmount"`
	Total     float64 `json:"total"`
	// PendingFaktur counts invoices that carry PPN but have no issued Faktur Pajak yet.
	PendingFaktur int `json:"pendingFaktur"`
}

func monthStart(now time.Time) string {
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
}

// SalesBook (Laporan Buku Penjualan) lists every sales invoice in the range
// with its DPP, PPN and Faktur Pajak. Defaults to the current month.
func (uc *taxUseCase) SalesBook(ctx context.Context, from, to string, saleTypeOpt ...string) (*SalesBookDTO, error) {
	if err := checkRange(from, to); err != nil {
		return nil, err
	}
	saleTypeFilter := ""
	if len(saleTypeOpt) > 0 {
		st := strings.ToLower(strings.TrimSpace(saleTypeOpt[0]))
		if st == "local" || st == "export" {
			saleTypeFilter = st
		}
	}
	if from == "" && to == "" {
		from, to = monthStart(uc.now()), uc.today()
	}
	if from == "" {
		from = "0000-01-01"
	}
	if to == "" {
		to = "9999-12-31"
	}
	invoices, err := uc.src.SalesInvoicesBetween(ctx, from, to)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load sales invoices")
	}
	ids := make([]uuid.UUID, len(invoices))
	for i, inv := range invoices {
		ids[i] = inv.ID
	}
	fakturs, err := uc.repo.ListBySources(ctx, domain.SourceSalesInvoice, ids)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load Faktur Pajak")
	}
	bySource := map[uuid.UUID]domain.TaxInvoice{}
	for _, f := range fakturs {
		if cur, ok := bySource[f.SourceID]; !ok || (cur.Status != domain.StatusIssued && f.Status == domain.StatusIssued) {
			bySource[f.SourceID] = f
		}
	}
	customers, err := uc.src.CustomersByName(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load customers")
	}
	posSales, err := uc.src.POSSalesBetween(ctx, from, to)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load POS sales")
	}
	posIDs := make([]uuid.UUID, len(posSales))
	for i, s := range posSales {
		posIDs[i] = s.ID
	}
	posFaktur, err := uc.repo.ListBySources(ctx, domain.SourcePOSTransaction, posIDs)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load Faktur Pajak")
	}
	posBySource := map[uuid.UUID]domain.TaxInvoice{}
	for _, f := range posFaktur {
		if cur, ok := posBySource[f.SourceID]; !ok || (cur.Status != domain.StatusIssued && f.Status == domain.StatusIssued) {
			posBySource[f.SourceID] = f
		}
	}

	out := &SalesBookDTO{From: from, To: to, Rows: []SalesBookRow{}}
	for _, inv := range invoices {
		st := strings.ToLower(strings.TrimSpace(inv.SaleType))
		if st == "" {
			if inv.Currency != "" && !strings.EqualFold(inv.Currency, "IDR") {
				st = "export"
			} else {
				st = "local"
			}
		}
		if saleTypeFilter != "" && st != saleTypeFilter {
			continue
		}
		curr := strings.ToUpper(strings.TrimSpace(inv.Currency))
		if curr == "" {
			curr = "IDR"
		}
		rate := inv.ExchangeRate
		if rate <= 0 {
			rate = 1
		}
		conv := func(v float64) float64 {
			if curr == "IDR" || rate == 1 {
				return round2(v)
			}
			return round2(v * rate)
		}
		base := invoiceTaxBase(inv)
		row := SalesBookRow{
			InvoiceID: inv.ID, Date: inv.Date, InvoiceNumber: inv.Number,
			SaleType: st, Currency: curr, ExchangeRate: rate,
			CustomerName: inv.CustomerName,
			Gross:        conv(base + inv.Discount - inv.AdditionalCost),
			Discount:     conv(inv.Discount),
			TaxBase:      conv(base),
			VATAmount:    conv(inv.VATAmt),
			Total:        conv(inv.Total),
		}
		if inv.CustomerID != nil {
			if c, err := uc.src.CustomerByID(ctx, *inv.CustomerID); err == nil && c != nil {
				row.CustomerNPWP, row.CustomerNIK = c.NPWP, c.NIK
			}
		}
		if row.CustomerNPWP == "" && row.CustomerNIK == "" {
			if c, ok := customers[strings.ToLower(strings.TrimSpace(inv.CustomerName))]; ok {
				row.CustomerNPWP, row.CustomerNIK = c.NPWP, c.NIK
			}
		}
		if f, ok := bySource[inv.ID]; ok {
			id := f.ID
			row.TaxInvoiceID, row.TaxInvoiceNo, row.TaxNumber, row.TaxInvoiceStat = &id, f.Number, f.TaxNumber, f.Status
			if f.CounterpartyNPWP != "" {
				row.CustomerNPWP = f.CounterpartyNPWP
			}
			if f.CounterpartyNIK != "" {
				row.CustomerNIK = f.CounterpartyNIK
			}
		}
		if inv.VATAmt > 0 && row.TaxInvoiceStat != domain.StatusIssued {
			out.PendingFaktur++
		}
		out.Rows = append(out.Rows, row)
		out.Gross, out.Discount, out.TaxBase, out.VATAmount, out.Total = out.Gross+row.Gross, out.Discount+row.Discount, out.TaxBase+row.TaxBase, out.VATAmount+row.VATAmount, out.Total+row.Total
	}
	// POS sales with PPN follow the invoices; most have no Faktur Pajak, which is normal for retail.
	if saleTypeFilter == "" || saleTypeFilter == "local" {
		for i := range posSales {
			s := &posSales[i]
			base := posTaxBase(s)
			row := SalesBookRow{InvoiceID: s.ID, Date: s.Date, InvoiceNumber: s.Number + " (POS)", SaleType: "local", Currency: "IDR", ExchangeRate: 1, CustomerName: s.Customer,
				Gross: round2(base + s.Discount), Discount: s.Discount, TaxBase: base, VATAmount: s.Tax, Total: s.Total}
			if f, ok := posBySource[s.ID]; ok {
				id := f.ID
				row.TaxInvoiceID, row.TaxInvoiceNo, row.TaxNumber, row.TaxInvoiceStat = &id, f.Number, f.TaxNumber, f.Status
				row.CustomerNPWP, row.CustomerNIK = f.CounterpartyNPWP, f.CounterpartyNIK
			}
			out.Rows = append(out.Rows, row)
			out.Gross, out.Discount, out.TaxBase, out.VATAmount, out.Total = out.Gross+row.Gross, out.Discount+row.Discount, out.TaxBase+row.TaxBase, out.VATAmount+row.VATAmount, out.Total+row.Total
		}
	}
	sort.SliceStable(out.Rows, func(i, j int) bool { return out.Rows[i].Date < out.Rows[j].Date })
	out.Count = len(out.Rows)
	out.Gross, out.Discount, out.TaxBase, out.VATAmount, out.Total = round2(out.Gross), round2(out.Discount), round2(out.TaxBase), round2(out.VATAmount), round2(out.Total)
	return out, nil
}

type VATPeriodRow struct {
	Period    string  `json:"period"`
	OutputVAT float64 `json:"outputVat"`
	InputVAT  float64 `json:"inputVat"`
	// OutputReturnVAT / InputReturnVAT are the PPN reversed by sales and
	// purchase returns (nota retur) in the period; they are deducted from
	// OutputVAT / InputVAT in Net.
	OutputReturnVAT float64 `json:"outputReturnVat"`
	InputReturnVAT  float64 `json:"inputReturnVat"`
	// Net is output minus input: positive = PPN kurang bayar, negative = lebih bayar.
	Net float64 `json:"net"`
	// OutputWithoutFaktur / InputWithoutFaktur are PPN booked on invoices that
	// have no issued Faktur Pajak yet, so they are not in the figures above.
	OutputWithoutFaktur float64 `json:"outputWithoutFaktur"`
	InputWithoutFaktur  float64 `json:"inputWithoutFaktur"`
}

type VATSummaryDTO struct {
	From    string         `json:"from"`
	To      string         `json:"to"`
	Periods []VATPeriodRow `json:"periods"`
	Total   VATPeriodRow   `json:"total"`
}

// VATSummary (ringkasan SPT Masa PPN) nets PPN Keluaran against creditable PPN
// Masukan per tax period, using issued Faktur Pajak. Defaults to January of
// the current year through today.
func (uc *taxUseCase) VATSummary(ctx context.Context, from, to string) (*VATSummaryDTO, error) {
	if err := checkRange(from, to); err != nil {
		return nil, err
	}
	now := uc.now()
	if from == "" {
		from = time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	}
	if to == "" {
		to = uc.today()
	}
	if from > to {
		return nil, apperrors.NewBadRequest("from cannot be after to")
	}
	fromP, toP := from[:7], to[:7]

	issued, err := uc.repo.ListTaxInvoices(ctx, domain.InvoiceFilter{Status: domain.StatusIssued})
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load Faktur Pajak")
	}
	rows := map[string]*VATPeriodRow{}
	row := func(p string) *VATPeriodRow {
		if rows[p] == nil {
			rows[p] = &VATPeriodRow{Period: p}
		}
		return rows[p]
	}
	issuedSource := map[uuid.UUID]bool{}
	for _, f := range issued {
		issuedSource[f.SourceID] = true
		if f.Period < fromP || f.Period > toP {
			continue
		}
		if f.Direction == domain.DirectionOutput {
			row(f.Period).OutputVAT += f.VATAmount
		} else {
			row(f.Period).InputVAT += f.VATAmount
		}
	}

	sales, err := uc.src.SalesInvoicesBetween(ctx, from, to)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load sales invoices")
	}
	for _, inv := range sales {
		if inv.VATAmt > 0 && !issuedSource[inv.ID] && len(inv.Date) >= 7 {
			row(inv.Date[:7]).OutputWithoutFaktur += inv.VATAmt
		}
	}
	// Retail POS PPN is output VAT too; it only counts once a Faktur Pajak (or
	// the retail summary) is issued, so un-fakturred POS PPN is listed apart.
	posSales, err := uc.src.POSSalesBetween(ctx, from, to)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load POS sales")
	}
	for _, s := range posSales {
		if s.Tax > 0 && !issuedSource[s.ID] && len(s.Date) >= 7 {
			row(s.Date[:7]).OutputWithoutFaktur += s.Tax
		}
	}
	purchases, err := uc.src.PurchaseInvoicesBetween(ctx, from, to)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load purchase invoices")
	}
	for _, inv := range purchases {
		if inv.VATAmt > 0 && inv.VATCreditable && !issuedSource[inv.ID] && len(inv.Date) >= 7 {
			row(inv.Date[:7]).InputWithoutFaktur += inv.VATAmt
		}
	}

	retOut, retIn, err := uc.src.ReturnVATBetween(ctx, from, to)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load returns")
	}
	for _, x := range retOut {
		if len(x.Date) >= 7 {
			row(x.Date[:7]).OutputReturnVAT += x.VAT
		}
	}
	for _, x := range retIn {
		if len(x.Date) >= 7 {
			row(x.Date[:7]).InputReturnVAT += x.VAT
		}
	}

	out := &VATSummaryDTO{From: from, To: to, Periods: []VATPeriodRow{}, Total: VATPeriodRow{Period: "total"}}
	for _, r := range rows {
		r.OutputReturnVAT, r.InputReturnVAT = round2(r.OutputReturnVAT), round2(r.InputReturnVAT)
		r.OutputVAT, r.InputVAT = round2(r.OutputVAT), round2(r.InputVAT)
		r.OutputWithoutFaktur, r.InputWithoutFaktur = round2(r.OutputWithoutFaktur), round2(r.InputWithoutFaktur)
		r.Net = round2(r.OutputVAT - r.OutputReturnVAT - r.InputVAT + r.InputReturnVAT)
		out.Periods = append(out.Periods, *r)
		out.Total.OutputVAT += r.OutputVAT
		out.Total.InputVAT += r.InputVAT
		out.Total.OutputReturnVAT += r.OutputReturnVAT
		out.Total.InputReturnVAT += r.InputReturnVAT
		out.Total.OutputWithoutFaktur += r.OutputWithoutFaktur
		out.Total.InputWithoutFaktur += r.InputWithoutFaktur
	}
	sort.Slice(out.Periods, func(i, j int) bool { return out.Periods[i].Period < out.Periods[j].Period })
	out.Total.OutputVAT, out.Total.InputVAT = round2(out.Total.OutputVAT), round2(out.Total.InputVAT)
	out.Total.OutputWithoutFaktur, out.Total.InputWithoutFaktur = round2(out.Total.OutputWithoutFaktur), round2(out.Total.InputWithoutFaktur)
	out.Total.OutputReturnVAT, out.Total.InputReturnVAT = round2(out.Total.OutputReturnVAT), round2(out.Total.InputReturnVAT)
	out.Total.Net = round2(out.Total.OutputVAT - out.Total.OutputReturnVAT - out.Total.InputVAT + out.Total.InputReturnVAT)
	return out, nil
}
