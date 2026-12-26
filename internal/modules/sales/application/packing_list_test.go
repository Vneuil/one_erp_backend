package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type memPackingListRepo struct {
	items map[uuid.UUID]*domain.PackingList
}

func newMemPackingListRepo() *memPackingListRepo {
	return &memPackingListRepo{items: make(map[uuid.UUID]*domain.PackingList)}
}

func (m *memPackingListRepo) Create(_ context.Context, pl *domain.PackingList) error {
	if pl.ID == uuid.Nil {
		pl.ID = uuid.New()
	}
	cp := *pl
	cp.Lines = append([]domain.PackingListLine(nil), pl.Lines...)
	m.items[pl.ID] = &cp
	return nil
}

func (m *memPackingListRepo) Update(_ context.Context, pl *domain.PackingList) error {
	existing, ok := m.items[pl.ID]
	if !ok {
		return nil
	}
	cp := *pl
	cp.Lines = append([]domain.PackingListLine(nil), existing.Lines...)
	m.items[pl.ID] = &cp
	return nil
}

func (m *memPackingListRepo) ReplaceLines(_ context.Context, id uuid.UUID, lines []domain.PackingListLine) error {
	existing, ok := m.items[id]
	if !ok {
		return nil
	}
	cp := make([]domain.PackingListLine, len(lines))
	copy(cp, lines)
	for i := range cp {
		cp[i].PackingListID = id
		if cp[i].ID == uuid.Nil {
			cp[i].ID = uuid.New()
		}
	}
	existing.Lines = cp
	return nil
}

func (m *memPackingListRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.PackingList, error) {
	pl, ok := m.items[id]
	if !ok {
		return nil, nil
	}
	cp := *pl
	cp.Lines = append([]domain.PackingListLine(nil), pl.Lines...)
	return &cp, nil
}

func (m *memPackingListRepo) GetByNumber(_ context.Context, number string) (*domain.PackingList, error) {
	for _, pl := range m.items {
		if strings.EqualFold(strings.TrimSpace(pl.Number), strings.TrimSpace(number)) {
			cp := *pl
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memPackingListRepo) List(_ context.Context, filter domain.PackingListFilter) ([]domain.PackingList, int64, error) {
	out := make([]domain.PackingList, 0, len(m.items))
	for _, pl := range m.items {
		if filter.Status != "" && pl.Status != filter.Status {
			continue
		}
		if filter.TradeInvoiceID != nil && (pl.TradeInvoiceID == nil || *pl.TradeInvoiceID != *filter.TradeInvoiceID) {
			continue
		}
		out = append(out, *pl)
	}
	return out, int64(len(out)), nil
}

func (m *memPackingListRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(m.items, id)
	return nil
}

type stubTradeRepo struct {
	items map[uuid.UUID]*domain.TradeInvoice
}

func (s *stubTradeRepo) Create(context.Context, *domain.TradeInvoice) error { return nil }
func (s *stubTradeRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.TradeInvoice, error) {
	return s.items[id], nil
}
func (s *stubTradeRepo) Delete(context.Context, uuid.UUID) error            { return nil }
func (s *stubTradeRepo) Update(context.Context, *domain.TradeInvoice) error { return nil }
func (s *stubTradeRepo) ReplaceLines(context.Context, uuid.UUID, []domain.TradeInvoiceLine) error {
	return nil
}
func (s *stubTradeRepo) List(context.Context, string, types.PaginationQuery) ([]domain.TradeInvoice, int64, error) {
	return nil, 0, nil
}
func (s *stubTradeRepo) CountByKind(context.Context, string) (int64, error) { return 0, nil }

func TestDerivePackingListNumberFromCI(t *testing.T) {
	cases := map[string]string{
		"CI 110.12.26": "PL 110.12.26",
		"CI-001-1226":  "PL-001-1226",
		"CI/2026/015":  "PL/2026/015",
		"INV-009":      "PL-INV-009",
		"PL 110.12.26": "PL 110.12.26",
		"":             "",
	}
	for in, want := range cases {
		if got := DerivePackingListNumberFromCI(in); got != want {
			t.Errorf("DerivePackingListNumberFromCI(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBuildPackingListSayTotal(t *testing.T) {
	lines := []domain.PackingListLine{
		{Quantity: 800, Unit: "Bags", GrossWeightKg: 20160},
		{Quantity: 2, Unit: "Pcs", GrossWeightKg: 1.5, IsSample: true},
	}
	got := BuildPackingListSayTotal(lines, 20161.5)
	want := "Say Total 800 Bags + 2 Pcs around G.W 20,161.50 kg"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	single := []domain.PackingListLine{{Quantity: 400, Unit: "Bags"}}
	if g := BuildPackingListSayTotal(single, 10080); g != "Say Total 400 Bags around G.W 10,080.00 kg" {
		t.Fatalf("got %q", g)
	}
}

func TestPackingListLifecycle(t *testing.T) {
	ctx := context.Background()
	plRepo := newMemPackingListRepo()
	ciID := uuid.New()
	ci := &domain.TradeInvoice{
		Kind:         domain.TradeKindCI,
		Number:       "CI 110.12.26",
		CustomerName: "Export Buyer Pte Ltd",
		BillingAddr:  "Singapore",
		ShippingAddr: "Port of Singapore",
		Destination:  "Singapore",
		Lines: []domain.TradeInvoiceLine{
			{ItemCode: "104464OC", Description: "Coconut Sugar Organic", Quantity: 800, Unit: "Bags", NetWeightKg: 20000},
		},
	}
	ci.ID = ciID
	uc := NewPackingListUseCase(plRepo, &stubTradeRepo{items: map[uuid.UUID]*domain.TradeInvoice{ciID: ci}})

	// 1. Create linked to CI -> derives PL 110.12.26 and copies line
	created, err := uc.Create(ctx, CreatePackingListDTO{
		TradeInvoiceID: &ciID,
		IssueDate:      "2026-12-22",
	})
	if err != nil {
		t.Fatalf("create linked PL: %v", err)
	}
	if created.Number != "PL 110.12.26" {
		t.Fatalf("expected PL 110.12.26, got %q", created.Number)
	}
	if len(created.Lines) != 1 || created.Lines[0].ItemCode != "104464OC" {
		t.Fatalf("expected copied line from CI, got %+v", created.Lines)
	}

	// 2. Duplicate number rejected
	if _, err := uc.Create(ctx, CreatePackingListDTO{Number: "PL 110.12.26"}); err == nil {
		t.Fatal("expected duplicate number error")
	}

	// 3. Standalone PL auto-numbered via docseq
	standalone, err := uc.Create(ctx, CreatePackingListDTO{
		IssueDate:    "2026-12-22",
		CustomerName: "Local Exporter",
		Lines: []PackingListLineDTO{
			{Description: "Sample Sugar", BatchNumber: "B-001", Quantity: 2, Unit: "Pcs", NetWeightKg: 1, GrossWeightKg: 1.2, IsSample: true},
		},
	})
	if err != nil {
		t.Fatalf("create standalone PL: %v", err)
	}
	if !strings.HasPrefix(standalone.Number, "PL-") {
		t.Fatalf("expected standalone PL-* number, got %q", standalone.Number)
	}

	// 4. Update draft (edit number, lines, totals)
	newNum := "PL 110.12.26-REV"
	updated, err := uc.Update(ctx, created.ID, UpdatePackingListDTO{
		Number: &newNum,
		Lines: []PackingListLineDTO{
			{Description: "Coconut Sugar Organic", BatchNumber: "B1", Quantity: 500, Unit: "Bags", NetWeightKg: 12500, GrossWeightKg: 12600},
			{Description: "Coconut Sugar Organic", BatchNumber: "B2", Quantity: 300, Unit: "Bags", NetWeightKg: 7500, GrossWeightKg: 7560},
		},
	})
	if err != nil {
		t.Fatalf("update draft PL: %v", err)
	}
	if updated.Number != newNum || updated.TotalNetWeightKg != 20000 || updated.TotalGrossWeightKg != 20160 {
		t.Fatalf("unexpected updated PL: %+v", updated)
	}
	if updated.SayTotalText != "Say Total 800 Bags around G.W 20,160.00 kg" {
		t.Fatalf("unexpected say total: %q", updated.SayTotalText)
	}

	// 5. Issue PL -> cannot update or delete once issued
	issued, err := uc.Issue(ctx, created.ID)
	if err != nil {
		t.Fatalf("issue PL: %v", err)
	}
	if issued.Status != domain.PackingListStatusIssued {
		t.Fatalf("expected issued status, got %q", issued.Status)
	}
	if _, err := uc.Update(ctx, created.ID, UpdatePackingListDTO{Number: &newNum}); err == nil {
		t.Fatal("expected error updating issued PL")
	}
	if err := uc.Delete(ctx, created.ID); err == nil {
		t.Fatal("expected error deleting issued PL")
	}

	// 6. Cancel works on issued PL; delete works on draft standalone PL
	cancelled, err := uc.Cancel(ctx, created.ID, "Revision requested")
	if err != nil {
		t.Fatalf("cancel PL: %v", err)
	}
	if cancelled.Status != domain.PackingListStatusCancelled || cancelled.CancelReason != "Revision requested" {
		t.Fatalf("unexpected cancelled PL: %+v", cancelled)
	}
	if err := uc.Delete(ctx, standalone.ID); err != nil {
		t.Fatalf("delete draft standalone PL: %v", err)
	}
}

func TestPackingListCancelledNumberAndCIRules(t *testing.T) {
	ctx := context.Background()
	ciID := uuid.New()
	ci := &domain.TradeInvoice{Kind: domain.TradeKindCI, Number: "CI-001-1226", Status: domain.TradeStatusDraft}
	ci.ID = ciID
	uc := NewPackingListUseCase(newMemPackingListRepo(), &stubTradeRepo{items: map[uuid.UUID]*domain.TradeInvoice{ciID: ci}})
	dto := CreatePackingListDTO{
		TradeInvoiceID: &ciID,
		IssueDate:      "2026-12-23",
		Lines:          []PackingListLineDTO{{Description: "Sugar", Quantity: 1, Unit: "Pcs"}},
	}

	first, err := uc.Create(ctx, dto)
	if err != nil {
		t.Fatalf("create first: %v", err)
	}

	// One active PL per CI, even under a different number.
	other := dto
	other.Number = "PL-OTHER"
	if _, err := uc.Create(ctx, other); err == nil {
		t.Fatal("expected second active PL for the same CI to be rejected")
	}

	// A cancelled PL frees the CI; the replacement gets a revision number.
	for _, want := range []string{"PL-001-1226-R1", "PL-001-1226-R2"} {
		if _, err := uc.Cancel(ctx, first.ID, "salah input"); err != nil {
			t.Fatalf("cancel: %v", err)
		}
		next := dto
		next.Number = first.Number // the form sends the previous number back
		first, err = uc.Create(ctx, next)
		if err != nil {
			t.Fatalf("recreate: %v", err)
		}
		if first.Number != want {
			t.Fatalf("expected %s, got %s", want, first.Number)
		}
	}

	// A cancelled CI blocks both issuing and creating.
	ci.Status = domain.TradeStatusCancelled
	if _, err := uc.Issue(ctx, first.ID); err == nil {
		t.Fatal("expected issue to be rejected for a cancelled CI")
	}
	if _, err := uc.Cancel(ctx, first.ID, "CI batal"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := uc.Create(ctx, dto); err == nil {
		t.Fatal("expected create to be rejected for a cancelled CI")
	}
}

func TestPackingListPrintHelpers(t *testing.T) {
	if got := withPartyName("Enjoy Lovely", "Nove Sady 988/2"); got != "Enjoy Lovely\nNove Sady 988/2" {
		t.Fatalf("unexpected: %q", got)
	}
	if got := withPartyName("Enjoy Lovely", "ENJOY LOVELY, Brno"); got != "ENJOY LOVELY, Brno" {
		t.Fatalf("name must not repeat: %q", got)
	}
	if got := withPartyName("Enjoy Lovely", ""); got != "" {
		t.Fatalf("empty address stays empty: %q", got)
	}
	if normalizeRefLabel("PO. #") != "PO. #" || normalizeRefLabel("apa saja") != "Ref #" {
		t.Fatal("unexpected ref label")
	}
}
