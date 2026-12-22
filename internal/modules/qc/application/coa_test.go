package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/google/uuid"
)

type memCOARepo struct {
	items map[uuid.UUID]*domain.CertificateOfAnalysis
}

func (m *memCOARepo) Create(_ context.Context, c *domain.CertificateOfAnalysis) error {
	m.items[c.ID] = c
	return nil
}
func (m *memCOARepo) GetByID(_ context.Context, id uuid.UUID) (*domain.CertificateOfAnalysis, error) {
	return m.items[id], nil
}
func (m *memCOARepo) List(context.Context, string) ([]domain.CertificateOfAnalysis, error) {
	out := make([]domain.CertificateOfAnalysis, 0, len(m.items))
	for _, v := range m.items {
		out = append(out, *v)
	}
	return out, nil
}
func (m *memCOARepo) Update(_ context.Context, c *domain.CertificateOfAnalysis) error {
	m.items[c.ID] = c
	return nil
}
func (m *memCOARepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(m.items, id)
	return nil
}
func (m *memCOARepo) CountBySuffix(context.Context, string) (int64, error) {
	return int64(len(m.items)), nil
}

func TestCOA_NumberingAndDefaultParameters(t *testing.T) {
	if got := FormatCOADocumentNumber(13, "2026-08-15"); got != "013/COA-M/VIII/2026" {
		t.Fatalf("got %q, want 013/COA-M/VIII/2026", got)
	}
	uc := NewCOAUseCase(&memCOARepo{items: map[uuid.UUID]*domain.CertificateOfAnalysis{}})
	coa, err := uc.Create(context.Background(), CreateCOADTO{
		IssueDate:   "2026-12-22",
		ProductName: "Organic Coconut Sugar",
		LotNumber:   "GS-BJ-20261222-00001",
		Consignee:   "Buyer GmbH",
	})
	if err != nil {
		t.Fatal(err)
	}
	if coa.DocumentNo != "001/COA-M/XII/2026" {
		t.Fatalf("documentNo = %q", coa.DocumentNo)
	}
	if len(coa.Parameters) != 12 {
		t.Fatalf("expected 12 default COA parameters, got %d", len(coa.Parameters))
	}
	if coa.Producer != "CV. Manna Anugerah Sejahtera" || coa.PreparedByName != "Yoshua Mario Sumbodo" {
		t.Fatalf("unexpected defaults: producer=%q preparedBy=%q", coa.Producer, coa.PreparedByName)
	}
}
