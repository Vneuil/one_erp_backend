package application

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/shared/withholding"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PPhSummaryRowDTO struct {
	SourceType    string    `json:"sourceType"` // purchase_invoice | purchase_return
	SourceID      uuid.UUID `json:"sourceId"`
	DocNumber     string    `json:"docNumber"`
	Date          string    `json:"date"`
	SupplierID    uuid.UUID `json:"supplierId"`
	SupplierName  string    `json:"supplierName"`
	PPhType       string    `json:"pphType"`
	PPhLabel      string    `json:"pphLabel"`
	PPhRate       float64   `json:"pphRate"`
	TaxBase       float64   `json:"taxBase"`
	GrossTotal    float64   `json:"grossTotal"`
	PPhAmount     float64   `json:"pphAmount"` // negative for returns
	Currency      string    `json:"currency"`
	ExchangeRate  float64   `json:"exchangeRate"`
}

type PPhVendorGroupDTO struct {
	SupplierID   uuid.UUID `json:"supplierId"`
	SupplierName string    `json:"supplierName"`
	PPh21Amount  float64   `json:"pph21Amount"`
	PPh22Amount  float64   `json:"pph22Amount"`
	PPh23Amount  float64   `json:"pph23Amount"`
	GrossPPh     float64   `json:"grossPph"`
	ReturnPPh    float64   `json:"returnPph"`
	NetPPh       float64   `json:"netPph"`
	DocCount     int       `json:"docCount"`
}

type PPhTypeGroupDTO struct {
	PPhType  string  `json:"pphType"`
	PPhLabel string  `json:"pphLabel"`
	GrossPPh float64 `json:"grossPph"`
	ReturnPPh float64 `json:"returnPph"`
	NetPPh   float64 `json:"netPph"`
	DocCount int     `json:"docCount"`
}

type PPhSummaryReportDTO struct {
	From          string              `json:"from"`
	To            string              `json:"to"`
	FilterType    string              `json:"filterType,omitempty"`
	Rows          []PPhSummaryRowDTO  `json:"rows"`
	ByVendor      []PPhVendorGroupDTO `json:"byVendor"`
	ByType        []PPhTypeGroupDTO   `json:"byType"`
	TotalGrossPPh float64             `json:"totalGrossPph"`
	TotalReturnPPh float64            `json:"totalReturnPph"`
	TotalNetPPh   float64             `json:"totalNetPph"`
}

func r2(v float64) float64 { return math.Round(v*100) / 100 }

// BuildPPhSummaryReport aggregates PPh 21 (komisi), PPh 22, and PPh 23 across
// purchase invoices and purchase returns, grouped per vendor and per PPh type (S3-07).
func BuildPPhSummaryReport(ctx context.Context, db *gorm.DB, from, to, pphTypeFilter, supplierIDFilter string) (*PPhSummaryReportDTO, error) {
	normFilter := withholding.NormalizeType(pphTypeFilter)
	var supID *uuid.UUID
	if s := strings.TrimSpace(supplierIDFilter); s != "" {
		if parsed, err := uuid.Parse(s); err == nil {
			supID = &parsed
		}
	}

	out := &PPhSummaryReportDTO{
		From:       from,
		To:         to,
		FilterType: normFilter,
		Rows:       []PPhSummaryRowDTO{},
		ByVendor:   []PPhVendorGroupDTO{},
		ByType:     []PPhTypeGroupDTO{},
	}

	type rawInv struct {
		ID            uuid.UUID
		InvoiceNumber string
		InvoiceDate   string
		SupplierID    uuid.UUID
		SupplierName  string
		PPhType       string
		PPhRate       float64
		PPhBase       float64
		PPhAmount     float64
		TotalAmount   float64
		Currency      string
		ExchangeRate  float64
	}
	var invs []rawInv
	if db.Migrator().HasTable("procurement_purchase_invoices") {
		q := tenantctx.Scope(ctx, db.WithContext(ctx).Table("procurement_purchase_invoices")).
			Where("deleted_at IS NULL").
			Where("pph_amount > 0").
			Where("LOWER(status) NOT IN ?", []string{"cancelled", "rejected"})
		if from != "" {
			q = q.Where("invoice_date >= ?", from)
		}
		if to != "" {
			q = q.Where("invoice_date <= ?", to)
		}
		if normFilter != "" {
			q = q.Where("pph_type = ?", normFilter)
		}
		if supID != nil {
			q = q.Where("supplier_id = ?", *supID)
		}
		if err := q.Select("id, invoice_number, invoice_date, supplier_id, supplier_name, pph_type, pph_rate, pph_base, pph_amount, total_amount, COALESCE(NULLIF(currency,''),'IDR') AS currency, CASE WHEN exchange_rate > 0 THEN exchange_rate ELSE 1 END AS exchange_rate").
			Order("invoice_date asc").Scan(&invs).Error; err != nil {
			return nil, err
		}
	}

	type rawRet struct {
		ID             uuid.UUID
		ReturnNo       string
		ReturnDate     string
		SupplierID     uuid.UUID
		SupplierName   string
		PPhType        string
		PPhRate        float64
		PPhBase        float64
		PPhAmount      float64
		CreditedAmount float64
	}
	var rets []rawRet
	if db.Migrator().HasTable("procurement_purchase_returns") {
		q := tenantctx.Scope(ctx, db.WithContext(ctx).Table("procurement_purchase_returns")).
			Where("deleted_at IS NULL").
			Where("pph_amount > 0")
		if from != "" {
			q = q.Where("return_date >= ?", from)
		}
		if to != "" {
			q = q.Where("return_date <= ?", to)
		}
		if normFilter != "" {
			q = q.Where("pph_type = ?", normFilter)
		}
		if supID != nil {
			q = q.Where("supplier_id = ?", *supID)
		}
		if err := q.Select("id, return_no, return_date, supplier_id, supplier_name, pph_type, pph_rate, pph_base, pph_amount, credited_amount").
			Order("return_date asc").Scan(&rets).Error; err != nil {
			return nil, err
		}
	}

	vendorMap := map[uuid.UUID]*PPhVendorGroupDTO{}
	typeMap := map[string]*PPhTypeGroupDTO{}

	addGroup := func(sup uuid.UUID, supName, pType string, amt float64, isReturn bool) {
		t := withholding.NormalizeType(pType)
		if t == "" {
			t = pType
		}
		vg, ok := vendorMap[sup]
		if !ok {
			vg = &PPhVendorGroupDTO{SupplierID: sup, SupplierName: supName}
			vendorMap[sup] = vg
		}
		tg, ok := typeMap[t]
		if !ok {
			tg = &PPhTypeGroupDTO{PPhType: t, PPhLabel: withholding.Label(t)}
			typeMap[t] = tg
		}
		vg.DocCount++
		tg.DocCount++
		signed := amt
		if isReturn {
			signed = -amt
			vg.ReturnPPh = r2(vg.ReturnPPh + amt)
			tg.ReturnPPh = r2(tg.ReturnPPh + amt)
			out.TotalReturnPPh = r2(out.TotalReturnPPh + amt)
		} else {
			vg.GrossPPh = r2(vg.GrossPPh + amt)
			tg.GrossPPh = r2(tg.GrossPPh + amt)
			out.TotalGrossPPh = r2(out.TotalGrossPPh + amt)
		}
		vg.NetPPh = r2(vg.NetPPh + signed)
		tg.NetPPh = r2(tg.NetPPh + signed)
		out.TotalNetPPh = r2(out.TotalNetPPh + signed)
		switch t {
		case withholding.TypePPh21Commission:
			vg.PPh21Amount = r2(vg.PPh21Amount + signed)
		case withholding.TypePPh22:
			vg.PPh22Amount = r2(vg.PPh22Amount + signed)
		case withholding.TypePPh23:
			vg.PPh23Amount = r2(vg.PPh23Amount + signed)
		}
	}

	for _, i := range invs {
		rate := i.ExchangeRate
		if rate <= 0 {
			rate = 1
		}
		pphIDR := r2(i.PPhAmount * rate)
		out.Rows = append(out.Rows, PPhSummaryRowDTO{
			SourceType:   "purchase_invoice",
			SourceID:     i.ID,
			DocNumber:    i.InvoiceNumber,
			Date:         i.InvoiceDate,
			SupplierID:   i.SupplierID,
			SupplierName: i.SupplierName,
			PPhType:      i.PPhType,
			PPhLabel:     withholding.Label(i.PPhType),
			PPhRate:      i.PPhRate,
			TaxBase:      r2(i.PPhBase * rate),
			GrossTotal:   r2(i.TotalAmount * rate),
			PPhAmount:    pphIDR,
			Currency:     i.Currency,
			ExchangeRate: rate,
		})
		addGroup(i.SupplierID, i.SupplierName, i.PPhType, pphIDR, false)
	}

	for _, ret := range rets {
		out.Rows = append(out.Rows, PPhSummaryRowDTO{
			SourceType:   "purchase_return",
			SourceID:     ret.ID,
			DocNumber:    ret.ReturnNo,
			Date:         ret.ReturnDate,
			SupplierID:   ret.SupplierID,
			SupplierName: ret.SupplierName,
			PPhType:      ret.PPhType,
			PPhLabel:     withholding.Label(ret.PPhType),
			PPhRate:      ret.PPhRate,
			TaxBase:      r2(ret.PPhBase),
			GrossTotal:   r2(ret.CreditedAmount),
			PPhAmount:    -r2(ret.PPhAmount),
			Currency:     "IDR",
			ExchangeRate: 1,
		})
		addGroup(ret.SupplierID, ret.SupplierName, ret.PPhType, r2(ret.PPhAmount), true)
	}

	for _, v := range vendorMap {
		out.ByVendor = append(out.ByVendor, *v)
	}
	sort.Slice(out.ByVendor, func(i, j int) bool { return out.ByVendor[i].SupplierName < out.ByVendor[j].SupplierName })

	for _, t := range typeMap {
		out.ByType = append(out.ByType, *t)
	}
	sort.Slice(out.ByType, func(i, j int) bool { return out.ByType[i].PPhType < out.ByType[j].PPhType })

	sort.SliceStable(out.Rows, func(i, j int) bool { return out.Rows[i].Date < out.Rows[j].Date })
	return out, nil
}
