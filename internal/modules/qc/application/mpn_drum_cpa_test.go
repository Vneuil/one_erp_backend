package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/google/uuid"
)

type mockMPNDrumCPARepo struct {
	domain.QCRepository
	mpn map[uuid.UUID]*domain.LiquidSugarCoolingLog
	mpd map[uuid.UUID]*domain.DrumClosureMonitoringLog
	cpa map[uuid.UUID]*domain.EquipmentCleaningLog
}

func newMockMPNDrumCPARepo() *mockMPNDrumCPARepo {
	return &mockMPNDrumCPARepo{
		mpn: make(map[uuid.UUID]*domain.LiquidSugarCoolingLog),
		mpd: make(map[uuid.UUID]*domain.DrumClosureMonitoringLog),
		cpa: make(map[uuid.UUID]*domain.EquipmentCleaningLog),
	}
}

func (m *mockMPNDrumCPARepo) CreateLiquidSugarCoolingLog(_ context.Context, log *domain.LiquidSugarCoolingLog) error {
	if log.ID == uuid.Nil {
		log.ID = uuid.New()
	}
	m.mpn[log.ID] = log
	return nil
}
func (m *mockMPNDrumCPARepo) GetLiquidSugarCoolingLogByID(_ context.Context, id uuid.UUID) (*domain.LiquidSugarCoolingLog, error) {
	if v, ok := m.mpn[id]; ok {
		return v, nil
	}
	return nil, errNotFound
}
func (m *mockMPNDrumCPARepo) ListLiquidSugarCoolingLogs(_ context.Context, _, _ string) ([]domain.LiquidSugarCoolingLog, error) {
	var out []domain.LiquidSugarCoolingLog
	for _, v := range m.mpn {
		out = append(out, *v)
	}
	return out, nil
}
func (m *mockMPNDrumCPARepo) UpdateLiquidSugarCoolingLog(_ context.Context, log *domain.LiquidSugarCoolingLog) error {
	m.mpn[log.ID] = log
	return nil
}
func (m *mockMPNDrumCPARepo) DeleteLiquidSugarCoolingLog(_ context.Context, id uuid.UUID) error {
	delete(m.mpn, id)
	return nil
}

func (m *mockMPNDrumCPARepo) CreateDrumClosureLog(_ context.Context, log *domain.DrumClosureMonitoringLog) error {
	if log.ID == uuid.Nil {
		log.ID = uuid.New()
	}
	m.mpd[log.ID] = log
	return nil
}
func (m *mockMPNDrumCPARepo) GetDrumClosureLogByID(_ context.Context, id uuid.UUID) (*domain.DrumClosureMonitoringLog, error) {
	if v, ok := m.mpd[id]; ok {
		return v, nil
	}
	return nil, errNotFound
}
func (m *mockMPNDrumCPARepo) ListDrumClosureLogs(_ context.Context, _, _ string) ([]domain.DrumClosureMonitoringLog, error) {
	var out []domain.DrumClosureMonitoringLog
	for _, v := range m.mpd {
		out = append(out, *v)
	}
	return out, nil
}
func (m *mockMPNDrumCPARepo) UpdateDrumClosureLog(_ context.Context, log *domain.DrumClosureMonitoringLog) error {
	m.mpd[log.ID] = log
	return nil
}
func (m *mockMPNDrumCPARepo) DeleteDrumClosureLog(_ context.Context, id uuid.UUID) error {
	delete(m.mpd, id)
	return nil
}

func (m *mockMPNDrumCPARepo) CreateEquipmentCleaningLog(_ context.Context, log *domain.EquipmentCleaningLog) error {
	if log.ID == uuid.Nil {
		log.ID = uuid.New()
	}
	m.cpa[log.ID] = log
	return nil
}
func (m *mockMPNDrumCPARepo) GetEquipmentCleaningLogByID(_ context.Context, id uuid.UUID) (*domain.EquipmentCleaningLog, error) {
	if v, ok := m.cpa[id]; ok {
		return v, nil
	}
	return nil, errNotFound
}
func (m *mockMPNDrumCPARepo) ListEquipmentCleaningLogs(_ context.Context, _, _, _ string) ([]domain.EquipmentCleaningLog, error) {
	var out []domain.EquipmentCleaningLog
	for _, v := range m.cpa {
		out = append(out, *v)
	}
	return out, nil
}
func (m *mockMPNDrumCPARepo) UpdateEquipmentCleaningLog(_ context.Context, log *domain.EquipmentCleaningLog) error {
	m.cpa[log.ID] = log
	return nil
}
func (m *mockMPNDrumCPARepo) DeleteEquipmentCleaningLog(_ context.Context, id uuid.UUID) error {
	delete(m.cpa, id)
	return nil
}

func TestMPN_DrumClosure_and_CPA_Lifecycle(t *testing.T) {
	repo := newMockMPNDrumCPARepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	// MPN: >35°C triggers action_required
	mpnFail, err := uc.CreateLiquidSugarCoolingLog(ctx, CreateCoolingLogDTO{
		CheckDate: "2026-12-03", BatchNo: "GC-MPN-01", CoolingStartTime: "10:00", CoolingEndTime: "11:30",
		InitialTemp: 88, FinalTemp: 39.5, AmbientTemp: 28, PICName: "Sajiman",
	})
	if err != nil {
		t.Fatalf("CreateLiquidSugarCoolingLog failed: %v", err)
	}
	if mpnFail.DocumentCode != "QC-051-MPN" || mpnFail.IsTempStandardMet || mpnFail.OverallStatus != "action_required" {
		t.Errorf("expected QC-051-MPN action_required for >35C, got %+v", mpnFail)
	}

	// Drum closure: seal not intact triggers action_required
	bFalse := false
	mpdFail, err := uc.CreateDrumClosureLog(ctx, CreateDrumClosureLogDTO{
		CheckDate: "2026-12-03", BatchNo: "GC-MPN-01", DrumNo: "DRM-01", ClosureTime: "12:00",
		TempAtClosure: 32, IsSealIntact: &bFalse, PICName: "Sajiman",
	})
	if err != nil {
		t.Fatalf("CreateDrumClosureLog failed: %v", err)
	}
	if mpdFail.DocumentCode != "QC-052-MPD" || mpdFail.OverallStatus != "action_required" {
		t.Errorf("expected QC-052-MPD action_required when seal not intact, got %+v", mpdFail)
	}

	// CPA: passed cleaning log & post lock
	bTrue := true
	cpaOK, err := uc.CreateEquipmentCleaningLog(ctx, CreateEquipmentCleaningDTO{
		CheckDate: "2026-12-03", Room: "Gula Cair", EquipmentName: "Tangki Masak 01", CleaningType: "harian",
		StartTime: "15:00", EndTime: "15:45", IsCleanVerified: &bTrue, OperatorName: "Sajiman", QCVerifierName: "Adin",
	})
	if err != nil {
		t.Fatalf("CreateEquipmentCleaningLog failed: %v", err)
	}
	if cpaOK.DocumentCode != "PRO-008-CPA" || cpaOK.OverallStatus != "passed" {
		t.Errorf("expected PRO-008-CPA passed, got %+v", cpaOK)
	}
	if _, err := uc.PostQCDocument(ctx, "cpa", cpaOK.ID); err != nil {
		t.Fatalf("PostQCDocument cpa failed: %v", err)
	}
}
