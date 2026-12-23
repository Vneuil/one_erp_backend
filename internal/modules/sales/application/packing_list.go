package application

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// DerivePackingListNumberFromCI converts a Commercial Invoice number into a
// Packing List number by replacing the leading "CI" prefix with "PL" while
// keeping the separator intact (e.g. "CI 110.12.26" -> "PL 110.12.26",
// "CI-001-1226" -> "PL-001-1226", "CI/2026/001" -> "PL/2026/001").
func DerivePackingListNumberFromCI(ciNumber string) string {
	s := strings.TrimSpace(ciNumber)
	if s == "" {
		return ""
	}
	upper := strings.ToUpper(s)
	if strings.HasPrefix(upper, "CI") && len(s) >= 3 {
		sep := s[2]
		if sep == ' ' || sep == '-' || sep == '/' || sep == '.' {
			return "PL" + s[2:]
		}
	}
	if strings.HasPrefix(upper, "PL") {
		return s
	}
	return "PL-" + s
}

func formatQtyNumber(v float64) string {
	rounded := math.Round(v*1000) / 1000
	if rounded == math.Trunc(rounded) {
		return formatWithCommas(int64(rounded))
	}
	raw := strconv.FormatFloat(rounded, 'f', -1, 64)
	parts := strings.SplitN(raw, ".", 2)
	intPart, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return raw
	}
	if len(parts) == 2 {
		return formatWithCommas(intPart) + "." + parts[1]
	}
	return formatWithCommas(intPart)
}

func formatWithCommas(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		b.WriteByte(',')
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func normalizeRefLabel(v string) string {
	if strings.TrimSpace(v) == "PO. #" {
		return "PO. #"
	}
	return "Ref #"
}

// withPartyName puts the party's name above its address, as printed on the PL.
func withPartyName(name, address string) string {
	name, address = strings.TrimSpace(name), strings.TrimSpace(address)
	if address == "" || name == "" || strings.Contains(strings.ToLower(address), strings.ToLower(name)) {
		return address
	}
	return name + "\n" + address
}

// formatWeightNumber always shows two decimals (three when needed).
func formatWeightNumber(v float64) string {
	s := formatQtyNumber(v)
	i := strings.IndexByte(s, '.')
	switch {
	case i < 0:
		return s + ".00"
	case len(s)-i-1 == 1:
		return s + "0"
	}
	return s
}

// BuildPackingListSayTotal builds the summary sentence e.g.
// "Say Total 800 Bags + 2 Pcs around G.W 20,160.00 kg".
func BuildPackingListSayTotal(lines []domain.PackingListLine, totalGW float64) string {
	type unitGroup struct {
		unit string
		qty  float64
	}
	var groups []unitGroup
	idxByUnit := make(map[string]int)

	for _, l := range lines {
		if l.Quantity == 0 {
			continue
		}
		u := strings.TrimSpace(l.Unit)
		if u == "" {
			u = "Units"
		}
		key := strings.ToLower(u)
		if idx, ok := idxByUnit[key]; ok {
			groups[idx].qty += l.Quantity
		} else {
			idxByUnit[key] = len(groups)
			groups = append(groups, unitGroup{unit: u, qty: l.Quantity})
		}
	}

	qtyParts := make([]string, 0, len(groups))
	for _, g := range groups {
		qtyParts = append(qtyParts, fmt.Sprintf("%s %s", formatQtyNumber(g.qty), g.unit))
	}
	qtyText := "0 Items"
	if len(qtyParts) > 0 {
		qtyText = strings.Join(qtyParts, " + ")
	}
	return fmt.Sprintf("Say Total %s around G.W %s kg", qtyText, formatWeightNumber(totalGW))
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

type PackingListLineDTO struct {
	SortOrder     int        `json:"sortOrder"`
	ProductID     *uuid.UUID `json:"productId,omitempty"`
	ItemCode      string     `json:"itemCode,omitempty"`
	Description   string     `json:"description"`
	BatchNumber   string     `json:"batchNumber,omitempty"`
	Quantity      float64    `json:"quantity"`
	Unit          string     `json:"unit"`
	NetWeightKg   float64    `json:"netWeightKg"`
	GrossWeightKg float64    `json:"grossWeightKg"`
	TotalLabel    string     `json:"totalLabel,omitempty"`
	IsSample      bool       `json:"isSample"`
}

func (l *PackingListLineDTO) UnmarshalJSON(data []byte) error {
	type Alias PackingListLineDTO
	aux := struct {
		ProductID *string `json:"productId,omitempty"`
		*Alias
	}{
		Alias: (*Alias)(l),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if aux.ProductID != nil && strings.TrimSpace(*aux.ProductID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(*aux.ProductID))
		if err != nil {
			return fmt.Errorf("invalid productId: %w", err)
		}
		l.ProductID = &id
	} else {
		l.ProductID = nil
	}
	return nil
}

type CreatePackingListDTO struct {
	Number             string               `json:"number,omitempty"`
	TradeInvoiceID     *uuid.UUID           `json:"tradeInvoiceId,omitempty"`
	TradeInvoiceNumber string               `json:"tradeInvoiceNumber,omitempty"`
	SalesOrderID       *uuid.UUID           `json:"salesOrderId,omitempty"`
	CustomerID         *uuid.UUID           `json:"customerId,omitempty"`
	CustomerName       string               `json:"customerName,omitempty"`
	IssueDate          string               `json:"issueDate,omitempty"`
	RefNumber          string               `json:"refNumber,omitempty"`
	RefLabel           string               `json:"refLabel,omitempty"`
	InvoiceTo          string               `json:"invoiceTo,omitempty"`
	DeliverTo          string               `json:"deliverTo,omitempty"`
	ConsigneeTaxID     string               `json:"consigneeTaxId,omitempty"`
	ConsigneePhone     string               `json:"consigneePhone,omitempty"`
	NotifyParty        string               `json:"notifyParty,omitempty"`
	PurchaseContract   string               `json:"purchaseContract,omitempty"`
	UnloadingPort      string               `json:"unloadingPort,omitempty"`
	Destination        string               `json:"destination,omitempty"`
	ContainerNumber    string               `json:"containerNumber,omitempty"`
	SealNumber         string               `json:"sealNumber,omitempty"`
	PSSummary          string               `json:"psSummary,omitempty"`
	Notes              string               `json:"notes,omitempty"`
	SayTotalText       string               `json:"sayTotalText,omitempty"`
	Lines              []PackingListLineDTO `json:"lines,omitempty"`
}

func (dto *CreatePackingListDTO) UnmarshalJSON(data []byte) error {
	type Alias CreatePackingListDTO
	aux := struct {
		TradeInvoiceID *string `json:"tradeInvoiceId,omitempty"`
		SalesOrderID   *string `json:"salesOrderId,omitempty"`
		CustomerID     *string `json:"customerId,omitempty"`
		*Alias
	}{
		Alias: (*Alias)(dto),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	parseOpt := func(s *string) (*uuid.UUID, error) {
		if s == nil || strings.TrimSpace(*s) == "" {
			return nil, nil
		}
		id, err := uuid.Parse(strings.TrimSpace(*s))
		if err != nil {
			return nil, err
		}
		return &id, nil
	}
	var err error
	if dto.TradeInvoiceID, err = parseOpt(aux.TradeInvoiceID); err != nil {
		return fmt.Errorf("invalid tradeInvoiceId: %w", err)
	}
	if dto.SalesOrderID, err = parseOpt(aux.SalesOrderID); err != nil {
		return fmt.Errorf("invalid salesOrderId: %w", err)
	}
	if dto.CustomerID, err = parseOpt(aux.CustomerID); err != nil {
		return fmt.Errorf("invalid customerId: %w", err)
	}
	return nil
}

type UpdatePackingListDTO struct {
	Number             *string              `json:"number,omitempty"`
	TradeInvoiceID     *uuid.UUID           `json:"tradeInvoiceId,omitempty"`
	TradeInvoiceNumber *string              `json:"tradeInvoiceNumber,omitempty"`
	SalesOrderID       *uuid.UUID           `json:"salesOrderId,omitempty"`
	CustomerID         *uuid.UUID           `json:"customerId,omitempty"`
	CustomerName       *string              `json:"customerName,omitempty"`
	IssueDate          *string              `json:"issueDate,omitempty"`
	RefNumber          *string              `json:"refNumber,omitempty"`
	RefLabel           *string              `json:"refLabel,omitempty"`
	InvoiceTo          *string              `json:"invoiceTo,omitempty"`
	DeliverTo          *string              `json:"deliverTo,omitempty"`
	ConsigneeTaxID     *string              `json:"consigneeTaxId,omitempty"`
	ConsigneePhone     *string              `json:"consigneePhone,omitempty"`
	NotifyParty        *string              `json:"notifyParty,omitempty"`
	PurchaseContract   *string              `json:"purchaseContract,omitempty"`
	UnloadingPort      *string              `json:"unloadingPort,omitempty"`
	Destination        *string              `json:"destination,omitempty"`
	ContainerNumber    *string              `json:"containerNumber,omitempty"`
	SealNumber         *string              `json:"sealNumber,omitempty"`
	PSSummary          *string              `json:"psSummary,omitempty"`
	Notes              *string              `json:"notes,omitempty"`
	SayTotalText       *string              `json:"sayTotalText,omitempty"`
	Lines              []PackingListLineDTO `json:"lines,omitempty"`
}

func (dto *UpdatePackingListDTO) UnmarshalJSON(data []byte) error {
	type Alias UpdatePackingListDTO
	aux := struct {
		TradeInvoiceID *string `json:"tradeInvoiceId,omitempty"`
		SalesOrderID   *string `json:"salesOrderId,omitempty"`
		CustomerID     *string `json:"customerId,omitempty"`
		*Alias
	}{
		Alias: (*Alias)(dto),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	parseOpt := func(s *string) (*uuid.UUID, error) {
		if s == nil || strings.TrimSpace(*s) == "" {
			return nil, nil
		}
		id, err := uuid.Parse(strings.TrimSpace(*s))
		if err != nil {
			return nil, err
		}
		return &id, nil
	}
	var err error
	if dto.TradeInvoiceID, err = parseOpt(aux.TradeInvoiceID); err != nil {
		return fmt.Errorf("invalid tradeInvoiceId: %w", err)
	}
	if dto.SalesOrderID, err = parseOpt(aux.SalesOrderID); err != nil {
		return fmt.Errorf("invalid salesOrderId: %w", err)
	}
	if dto.CustomerID, err = parseOpt(aux.CustomerID); err != nil {
		return fmt.Errorf("invalid customerId: %w", err)
	}
	return nil
}

type PackingListUseCase interface {
	Create(ctx context.Context, dto CreatePackingListDTO) (*domain.PackingList, error)
	Update(ctx context.Context, id uuid.UUID, dto UpdatePackingListDTO) (*domain.PackingList, error)
	Get(ctx context.Context, id uuid.UUID) (*domain.PackingList, error)
	List(ctx context.Context, filter domain.PackingListFilter) ([]domain.PackingList, types.PaginationMeta, error)
	Issue(ctx context.Context, id uuid.UUID) (*domain.PackingList, error)
	Cancel(ctx context.Context, id uuid.UUID, reason string) (*domain.PackingList, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type packingListUseCase struct {
	repo      domain.PackingListRepository
	tradeRepo domain.TradeInvoiceRepository
}

func NewPackingListUseCase(repo domain.PackingListRepository, tradeRepo domain.TradeInvoiceRepository) PackingListUseCase {
	return &packingListUseCase{repo: repo, tradeRepo: tradeRepo}
}

func buildPackingListLines(dtos []PackingListLineDTO) ([]domain.PackingListLine, float64, float64, error) {
	lines := make([]domain.PackingListLine, 0, len(dtos))
	var totalNW, totalGW float64
	for i, l := range dtos {
		desc := strings.TrimSpace(l.Description)
		if desc == "" {
			return nil, 0, 0, apperrors.NewBadRequest(fmt.Sprintf("Deskripsi pada baris %d wajib diisi", i+1))
		}
		if l.Quantity < 0 || l.NetWeightKg < 0 || l.GrossWeightKg < 0 {
			return nil, 0, 0, apperrors.NewBadRequest(fmt.Sprintf("Qty/berat pada baris %d tidak boleh negatif", i+1))
		}
		unit := strings.TrimSpace(l.Unit)
		if unit == "" {
			unit = "Bags"
		}
		sortOrder := l.SortOrder
		if sortOrder == 0 {
			sortOrder = i + 1
		}
		totalLabel := strings.TrimSpace(l.TotalLabel)
		if totalLabel == "" && l.Quantity > 0 {
			totalLabel = fmt.Sprintf("%s %s", formatQtyNumber(l.Quantity), unit)
		}
		nw := round3(l.NetWeightKg)
		gw := round3(l.GrossWeightKg)
		totalNW += nw
		totalGW += gw
		lines = append(lines, domain.PackingListLine{
			SortOrder:     sortOrder,
			ProductID:     l.ProductID,
			ItemCode:      strings.TrimSpace(l.ItemCode),
			Description:   desc,
			BatchNumber:   strings.TrimSpace(l.BatchNumber),
			Quantity:      round3(l.Quantity),
			Unit:          unit,
			NetWeightKg:   nw,
			GrossWeightKg: gw,
			TotalLabel:    totalLabel,
			IsSample:      l.IsSample,
		})
	}
	return lines, round3(totalNW), round3(totalGW), nil
}

var plRevisionSuffix = regexp.MustCompile(`(?i)-R\d+$`)

// availableNumber returns number if it is unused. A number held only by a
// cancelled Packing List stays with that document for the audit trail, and the
// replacement gets the next free revision (PL-001-1226 -> PL-001-1226-R1).
func (uc *packingListUseCase) availableNumber(ctx context.Context, number string) (string, error) {
	existing, err := uc.repo.GetByNumber(ctx, number)
	if err != nil {
		return "", apperrors.NewInternal(err, "Gagal memeriksa nomor Packing List")
	}
	if existing == nil {
		return number, nil
	}
	if existing.Status != domain.PackingListStatusCancelled {
		return "", apperrors.NewConflict(fmt.Sprintf("Nomor Packing List '%s' sudah digunakan", number))
	}
	base := plRevisionSuffix.ReplaceAllString(number, "")
	for rev := 1; rev <= 100; rev++ {
		candidate := fmt.Sprintf("%s-R%d", base, rev)
		taken, err := uc.repo.GetByNumber(ctx, candidate)
		if err != nil {
			return "", apperrors.NewInternal(err, "Gagal memeriksa nomor Packing List")
		}
		if taken == nil {
			return candidate, nil
		}
	}
	return "", apperrors.NewConflict(fmt.Sprintf("Revisi nomor Packing List '%s' sudah habis", base))
}

// ensureCIUsable rejects a cancelled CI, and a CI that already has a Packing
// List which is not cancelled (other than selfID).
func (uc *packingListUseCase) ensureCIUsable(ctx context.Context, ci *domain.TradeInvoice, selfID uuid.UUID) error {
	if ci.Status == domain.TradeStatusCancelled {
		return apperrors.NewConflict(fmt.Sprintf("Commercial Invoice '%s' sudah dibatalkan", ci.Number))
	}
	filter := domain.PackingListFilter{TradeInvoiceID: &ci.ID}
	filter.Page, filter.PerPage = 1, 100
	linked, _, err := uc.repo.List(ctx, filter)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal memeriksa Packing List dari Commercial Invoice")
	}
	for _, other := range linked {
		if other.ID != selfID && other.Status != domain.PackingListStatusCancelled {
			return apperrors.NewConflict(fmt.Sprintf("Commercial Invoice '%s' sudah punya Packing List %s. Batalkan dulu Packing List tersebut.", ci.Number, other.Number))
		}
	}
	return nil
}

func (uc *packingListUseCase) loadCI(ctx context.Context, id uuid.UUID) (*domain.TradeInvoice, error) {
	ci, err := uc.tradeRepo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat Commercial Invoice")
	}
	if ci == nil {
		return nil, apperrors.NewNotFound("Commercial Invoice tidak ditemukan")
	}
	return ci, nil
}

func (uc *packingListUseCase) Create(ctx context.Context, dto CreatePackingListDTO) (*domain.PackingList, error) {
	issueDate := strings.TrimSpace(dto.IssueDate)
	if issueDate == "" {
		issueDate = time.Now().Format("2006-01-02")
	}

	pl := &domain.PackingList{
		TradeInvoiceID:     dto.TradeInvoiceID,
		TradeInvoiceNumber: strings.TrimSpace(dto.TradeInvoiceNumber),
		SalesOrderID:       dto.SalesOrderID,
		CustomerID:         dto.CustomerID,
		CustomerName:       strings.TrimSpace(dto.CustomerName),
		IssueDate:          issueDate,
		RefNumber:          strings.TrimSpace(dto.RefNumber),
		RefLabel:           normalizeRefLabel(dto.RefLabel),
		InvoiceTo:          strings.TrimSpace(dto.InvoiceTo),
		DeliverTo:          strings.TrimSpace(dto.DeliverTo),
		ConsigneeTaxID:     strings.TrimSpace(dto.ConsigneeTaxID),
		ConsigneePhone:     strings.TrimSpace(dto.ConsigneePhone),
		NotifyParty:        strings.TrimSpace(dto.NotifyParty),
		PurchaseContract:   strings.TrimSpace(dto.PurchaseContract),
		UnloadingPort:      strings.TrimSpace(dto.UnloadingPort),
		Destination:        strings.TrimSpace(dto.Destination),
		ContainerNumber:    strings.TrimSpace(dto.ContainerNumber),
		SealNumber:         strings.TrimSpace(dto.SealNumber),
		PSSummary:          strings.TrimSpace(dto.PSSummary),
		Notes:              strings.TrimSpace(dto.Notes),
		Status:             domain.PackingListStatusDraft,
		CreatedBy:          actor.DisplayNameFrom(ctx),
	}
	if pl.CreatedBy == "" {
		pl.CreatedBy = actor.EmailFrom(ctx)
	}
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		pl.CreatedByID = &uid
	}

	var linkedCI *domain.TradeInvoice
	if dto.TradeInvoiceID != nil && uc.tradeRepo != nil {
		ci, err := uc.loadCI(ctx, *dto.TradeInvoiceID)
		if err != nil {
			return nil, err
		}
		if err := uc.ensureCIUsable(ctx, ci, uuid.Nil); err != nil {
			return nil, err
		}
		linkedCI = ci
		if pl.TradeInvoiceNumber == "" {
			pl.TradeInvoiceNumber = ci.Number
		}
		if pl.CustomerID == nil {
			pl.CustomerID = ci.CustomerID
		}
		if pl.CustomerName == "" {
			pl.CustomerName = ci.CustomerName
		}
		if pl.SalesOrderID == nil {
			pl.SalesOrderID = ci.SalesOrderID
		}
		if pl.InvoiceTo == "" {
			pl.InvoiceTo = withPartyName(pl.CustomerName, ci.BillingAddr)
		}
		if pl.DeliverTo == "" {
			pl.DeliverTo = withPartyName(pl.CustomerName, ci.ShippingAddr)
		}
		if pl.RefNumber == "" && ci.CustomerPONumber != "" {
			pl.RefNumber = ci.CustomerPONumber
		}
		if pl.Destination == "" && ci.Destination != "" {
			pl.Destination = ci.Destination
		}
		if pl.ConsigneePhone == "" && ci.ContactPhone != "" {
			pl.ConsigneePhone = ci.ContactPhone
		}
	}

	number := strings.TrimSpace(dto.Number)
	if number == "" {
		if linkedCI != nil && strings.TrimSpace(linkedCI.Number) != "" {
			number = DerivePackingListNumberFromCI(linkedCI.Number)
		} else if pl.TradeInvoiceNumber != "" {
			number = DerivePackingListNumberFromCI(pl.TradeInvoiceNumber)
		} else {
			gen, err := docseq.Next(ctx, uc.repo, "PL", issueDate)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Gagal membuat nomor Packing List")
			}
			number = gen
		}
	}

	number, err := uc.availableNumber(ctx, number)
	if err != nil {
		return nil, err
	}
	pl.Number = number

	lineDTOs := dto.Lines
	if len(lineDTOs) == 0 && linkedCI != nil && len(linkedCI.Lines) > 0 {
		lineDTOs = make([]PackingListLineDTO, 0, len(linkedCI.Lines))
		for i, cl := range linkedCI.Lines {
			lineDTOs = append(lineDTOs, PackingListLineDTO{
				SortOrder:   i + 1,
				ProductID:   cl.ProductID,
				ItemCode:    cl.ItemCode,
				Description: cl.Description,
				Quantity:    cl.Quantity,
				Unit:        cl.Unit,
				NetWeightKg: cl.NetWeightKg,
			})
		}
	}

	lines, totalNW, totalGW, err := buildPackingListLines(lineDTOs)
	if err != nil {
		return nil, err
	}
	pl.Lines = lines
	pl.TotalNetWeightKg = totalNW
	pl.TotalGrossWeightKg = totalGW

	if customSay := strings.TrimSpace(dto.SayTotalText); customSay != "" {
		pl.SayTotalText = customSay
	} else {
		pl.SayTotalText = BuildPackingListSayTotal(lines, totalGW)
	}

	if err := uc.repo.Create(ctx, pl); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan Packing List")
	}
	return uc.Get(ctx, pl.ID)
}

func (uc *packingListUseCase) Update(ctx context.Context, id uuid.UUID, dto UpdatePackingListDTO) (*domain.PackingList, error) {
	pl, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if pl.Status != domain.PackingListStatusDraft {
		return nil, apperrors.NewConflict("Hanya Packing List berstatus draft yang dapat diubah")
	}

	if dto.Number != nil {
		nextNum := strings.TrimSpace(*dto.Number)
		if nextNum == "" {
			return nil, apperrors.NewBadRequest("Nomor Packing List tidak boleh kosong")
		}
		if !strings.EqualFold(nextNum, pl.Number) {
			dup, err := uc.repo.GetByNumber(ctx, nextNum)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Gagal memeriksa nomor Packing List")
			}
			if dup != nil && dup.ID != pl.ID {
				return nil, apperrors.NewConflict(fmt.Sprintf("Nomor Packing List '%s' sudah digunakan", nextNum))
			}
			pl.Number = nextNum
		}
	}
	if dto.TradeInvoiceID != nil {
		changed := pl.TradeInvoiceID == nil || *pl.TradeInvoiceID != *dto.TradeInvoiceID
		if changed && uc.tradeRepo != nil {
			ci, err := uc.loadCI(ctx, *dto.TradeInvoiceID)
			if err != nil {
				return nil, err
			}
			if err := uc.ensureCIUsable(ctx, ci, pl.ID); err != nil {
				return nil, err
			}
		}
		pl.TradeInvoiceID = dto.TradeInvoiceID
	}
	if dto.TradeInvoiceNumber != nil {
		pl.TradeInvoiceNumber = strings.TrimSpace(*dto.TradeInvoiceNumber)
	}
	if dto.SalesOrderID != nil {
		pl.SalesOrderID = dto.SalesOrderID
	}
	if dto.CustomerID != nil {
		pl.CustomerID = dto.CustomerID
	}
	if dto.CustomerName != nil {
		pl.CustomerName = strings.TrimSpace(*dto.CustomerName)
	}
	if dto.IssueDate != nil {
		if d := strings.TrimSpace(*dto.IssueDate); d != "" {
			pl.IssueDate = d
		}
	}
	if dto.RefNumber != nil {
		pl.RefNumber = strings.TrimSpace(*dto.RefNumber)
	}
	if dto.RefLabel != nil {
		pl.RefLabel = normalizeRefLabel(*dto.RefLabel)
	}
	if dto.InvoiceTo != nil {
		pl.InvoiceTo = strings.TrimSpace(*dto.InvoiceTo)
	}
	if dto.DeliverTo != nil {
		pl.DeliverTo = strings.TrimSpace(*dto.DeliverTo)
	}
	if dto.ConsigneeTaxID != nil {
		pl.ConsigneeTaxID = strings.TrimSpace(*dto.ConsigneeTaxID)
	}
	if dto.ConsigneePhone != nil {
		pl.ConsigneePhone = strings.TrimSpace(*dto.ConsigneePhone)
	}
	if dto.NotifyParty != nil {
		pl.NotifyParty = strings.TrimSpace(*dto.NotifyParty)
	}
	if dto.PurchaseContract != nil {
		pl.PurchaseContract = strings.TrimSpace(*dto.PurchaseContract)
	}
	if dto.UnloadingPort != nil {
		pl.UnloadingPort = strings.TrimSpace(*dto.UnloadingPort)
	}
	if dto.Destination != nil {
		pl.Destination = strings.TrimSpace(*dto.Destination)
	}
	if dto.ContainerNumber != nil {
		pl.ContainerNumber = strings.TrimSpace(*dto.ContainerNumber)
	}
	if dto.SealNumber != nil {
		pl.SealNumber = strings.TrimSpace(*dto.SealNumber)
	}
	if dto.PSSummary != nil {
		pl.PSSummary = strings.TrimSpace(*dto.PSSummary)
	}
	if dto.Notes != nil {
		pl.Notes = strings.TrimSpace(*dto.Notes)
	}

	if dto.Lines != nil {
		lines, totalNW, totalGW, err := buildPackingListLines(dto.Lines)
		if err != nil {
			return nil, err
		}
		if err := uc.repo.ReplaceLines(ctx, pl.ID, lines); err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memperbarui baris Packing List")
		}
		pl.Lines = lines
		pl.TotalNetWeightKg = totalNW
		pl.TotalGrossWeightKg = totalGW
	}

	if dto.SayTotalText != nil && strings.TrimSpace(*dto.SayTotalText) != "" {
		pl.SayTotalText = strings.TrimSpace(*dto.SayTotalText)
	} else {
		pl.SayTotalText = BuildPackingListSayTotal(pl.Lines, pl.TotalGrossWeightKg)
	}

	if err := uc.repo.Update(ctx, pl); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui Packing List")
	}
	return uc.Get(ctx, id)
}

func (uc *packingListUseCase) Get(ctx context.Context, id uuid.UUID) (*domain.PackingList, error) {
	pl, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil Packing List")
	}
	if pl == nil {
		return nil, apperrors.NewNotFound("Packing List tidak ditemukan")
	}
	return pl, nil
}

func (uc *packingListUseCase) List(ctx context.Context, filter domain.PackingListFilter) ([]domain.PackingList, types.PaginationMeta, error) {
	filter.SetDefaults()
	items, total, err := uc.repo.List(ctx, filter)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Gagal mengambil daftar Packing List")
	}
	return items, types.NewPaginationMeta(total, filter.Page, filter.PerPage), nil
}

func (uc *packingListUseCase) Issue(ctx context.Context, id uuid.UUID) (*domain.PackingList, error) {
	pl, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if pl.Status != domain.PackingListStatusDraft {
		return nil, apperrors.NewConflict("Hanya Packing List berstatus draft yang dapat diterbitkan")
	}
	if len(pl.Lines) == 0 {
		return nil, apperrors.NewBadRequest("Packing List harus memiliki minimal 1 baris barang sebelum diterbitkan")
	}
	if pl.TradeInvoiceID != nil && uc.tradeRepo != nil {
		ci, err := uc.tradeRepo.GetByID(ctx, *pl.TradeInvoiceID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memuat Commercial Invoice")
		}
		if ci != nil && ci.Status == domain.TradeStatusCancelled {
			return nil, apperrors.NewConflict(fmt.Sprintf("Commercial Invoice '%s' sudah dibatalkan", ci.Number))
		}
	}
	now := time.Now()
	pl.Status = domain.PackingListStatusIssued
	pl.IssuedAt = &now
	pl.IssuedBy = actor.DisplayNameFrom(ctx)
	if pl.IssuedBy == "" {
		pl.IssuedBy = actor.EmailFrom(ctx)
	}
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		pl.IssuedByID = &uid
	}
	if err := uc.repo.Update(ctx, pl); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menerbitkan Packing List")
	}
	return pl, nil
}

func (uc *packingListUseCase) Cancel(ctx context.Context, id uuid.UUID, reason string) (*domain.PackingList, error) {
	pl, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if pl.Status == domain.PackingListStatusCancelled {
		return pl, nil
	}
	now := time.Now()
	pl.Status = domain.PackingListStatusCancelled
	pl.CancelledAt = &now
	pl.CancelReason = strings.TrimSpace(reason)
	if err := uc.repo.Update(ctx, pl); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membatalkan Packing List")
	}
	return pl, nil
}

func (uc *packingListUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	pl, err := uc.Get(ctx, id)
	if err != nil {
		return err
	}
	if pl.Status != domain.PackingListStatusDraft {
		return apperrors.NewConflict("Hanya Packing List berstatus draft yang dapat dihapus")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus Packing List")
	}
	return nil
}
