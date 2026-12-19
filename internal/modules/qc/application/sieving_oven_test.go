package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

var errNotFound = errors.New("not found")

// mockQCRepo implements minimal QCRepository for testing sieving and oven methods
type mockSievingOvenRepo struct {
	domain.QCRepository
	parameters           map[uuid.UUID]*domain.QCParameter
	sievingLogs          map[uuid.UUID]*domain.SievingMonitoringLog
	magnetLogs           map[uuid.UUID]*domain.MagnetTrapLog
	monthlyVerifications map[uuid.UUID]*domain.MagnetTrapMonthlyVerification
	meshBoltLogs         map[uuid.UUID]*domain.MeshBoltMonitoringLog
	filterMeshLogs       map[uuid.UUID]*domain.FilterMeshMonitoringLog
	bladeLogs            map[uuid.UUID]*domain.BrontolBladeMonitoringLog
	ovenLogs             map[uuid.UUID]*domain.OvenMonitoringLog
	prefixCounters       map[string]int64
}

func newMockSievingOvenRepo() *mockSievingOvenRepo {
	minGauss := 700.0
	cmtParamID := uuid.New()
	return &mockSievingOvenRepo{
		parameters: map[uuid.UUID]*domain.QCParameter{
			cmtParamID: {
				ProcessCode:   "CMT",
				Name:          "Kekuatan Magnet Trap",
				ParamType:     domain.ParamTypeNumeric,
				UnitOfMeasure: "mT",
				MinValue:      &minGauss,
				IsGate:        true,
				IsMandatory:   true,
			},
		},
		sievingLogs:          make(map[uuid.UUID]*domain.SievingMonitoringLog),
		magnetLogs:           make(map[uuid.UUID]*domain.MagnetTrapLog),
		monthlyVerifications: make(map[uuid.UUID]*domain.MagnetTrapMonthlyVerification),
		meshBoltLogs:         make(map[uuid.UUID]*domain.MeshBoltMonitoringLog),
		filterMeshLogs:       make(map[uuid.UUID]*domain.FilterMeshMonitoringLog),
		bladeLogs:            make(map[uuid.UUID]*domain.BrontolBladeMonitoringLog),
		ovenLogs:             make(map[uuid.UUID]*domain.OvenMonitoringLog),
		prefixCounters:       make(map[string]int64),
	}
}

func (m *mockSievingOvenRepo) CreateSievingLog(ctx context.Context, log *domain.SievingMonitoringLog) error {
	log.ID = uuid.New()
	m.sievingLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) GetSievingLogByID(ctx context.Context, id uuid.UUID) (*domain.SievingMonitoringLog, error) {
	if item, ok := m.sievingLogs[id]; ok {
		return item, nil
	}
	return nil, errNotFound
}

func (m *mockSievingOvenRepo) ListSievingLogs(ctx context.Context, month string, category string, machineNo string, batchNo string) ([]domain.SievingMonitoringLog, error) {
	var res []domain.SievingMonitoringLog
	for _, v := range m.sievingLogs {
		if category != "" && v.Category != category {
			continue
		}
		res = append(res, *v)
	}
	return res, nil
}

func (m *mockSievingOvenRepo) UpdateSievingLog(ctx context.Context, log *domain.SievingMonitoringLog) error {
	m.sievingLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) DeleteSievingLog(ctx context.Context, id uuid.UUID) error {
	delete(m.sievingLogs, id)
	return nil
}

func (m *mockSievingOvenRepo) CreateMagnetTrapLog(ctx context.Context, log *domain.MagnetTrapLog) error {
	log.ID = uuid.New()
	m.magnetLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) GetMagnetTrapLogByID(ctx context.Context, id uuid.UUID) (*domain.MagnetTrapLog, error) {
	if item, ok := m.magnetLogs[id]; ok {
		return item, nil
	}
	return nil, errNotFound
}

func (m *mockSievingOvenRepo) ListParameters(ctx context.Context, productID *uuid.UUID, processCode string) ([]domain.QCParameter, error) {
	var res []domain.QCParameter
	for _, p := range m.parameters {
		if strings.TrimSpace(processCode) != "" && !strings.EqualFold(p.ProcessCode, strings.TrimSpace(processCode)) {
			continue
		}
		res = append(res, *p)
	}
	return res, nil
}

func (m *mockSievingOvenRepo) CreateParameter(ctx context.Context, param *domain.QCParameter) error {
	if param.ID == uuid.Nil {
		param.ID = uuid.New()
	}
	m.parameters[param.ID] = param
	return nil
}

func (m *mockSievingOvenRepo) ListMagnetTrapLogs(ctx context.Context, month string, room string, machineNo string) ([]domain.MagnetTrapLog, error) {
	var res []domain.MagnetTrapLog
	for _, v := range m.magnetLogs {
		if strings.TrimSpace(month) != "" && v.CheckMonth != strings.TrimSpace(month) {
			continue
		}
		if strings.TrimSpace(room) != "" && !strings.EqualFold(v.Room, strings.TrimSpace(room)) {
			continue
		}
		if strings.TrimSpace(machineNo) != "" && v.MachineNo != strings.TrimSpace(machineNo) {
			continue
		}
		res = append(res, *v)
	}
	return res, nil
}

func (m *mockSievingOvenRepo) UpdateMagnetTrapLog(ctx context.Context, log *domain.MagnetTrapLog) error {
	m.magnetLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) DeleteMagnetTrapLog(ctx context.Context, id uuid.UUID) error {
	delete(m.magnetLogs, id)
	return nil
}

func (m *mockSievingOvenRepo) CreateMagnetTrapMonthlyVerification(ctx context.Context, v *domain.MagnetTrapMonthlyVerification) error {
	v.ID = uuid.New()
	m.monthlyVerifications[v.ID] = v
	return nil
}

func (m *mockSievingOvenRepo) GetMagnetTrapMonthlyVerificationByID(ctx context.Context, id uuid.UUID) (*domain.MagnetTrapMonthlyVerification, error) {
	if item, ok := m.monthlyVerifications[id]; ok {
		return item, nil
	}
	return nil, errNotFound
}

func (m *mockSievingOvenRepo) ListMagnetTrapMonthlyVerifications(ctx context.Context, month string, room string, status string) ([]domain.MagnetTrapMonthlyVerification, error) {
	var res []domain.MagnetTrapMonthlyVerification
	for _, v := range m.monthlyVerifications {
		if strings.TrimSpace(month) != "" && v.CheckMonth != strings.TrimSpace(month) {
			continue
		}
		if strings.TrimSpace(room) != "" && !strings.EqualFold(v.Room, strings.TrimSpace(room)) {
			continue
		}
		if strings.TrimSpace(status) != "" && v.ApprovalStatus != strings.TrimSpace(status) {
			continue
		}
		res = append(res, *v)
	}
	return res, nil
}

func (m *mockSievingOvenRepo) UpdateMagnetTrapMonthlyVerification(ctx context.Context, v *domain.MagnetTrapMonthlyVerification) error {
	m.monthlyVerifications[v.ID] = v
	return nil
}

func (m *mockSievingOvenRepo) DeleteMagnetTrapMonthlyVerification(ctx context.Context, id uuid.UUID) error {
	delete(m.monthlyVerifications, id)
	return nil
}

func (m *mockSievingOvenRepo) LinkMagnetTrapLogsToMonthlyVerification(ctx context.Context, logIDs []uuid.UUID, verificationID *uuid.UUID) error {
	for _, id := range logIDs {
		if log, ok := m.magnetLogs[id]; ok {
			log.MonthlyVerificationID = verificationID
		}
	}
	return nil
}

func (m *mockSievingOvenRepo) UnlinkMagnetTrapLogsFromMonthlyVerification(ctx context.Context, verificationID uuid.UUID) error {
	for _, log := range m.magnetLogs {
		if log.MonthlyVerificationID != nil && *log.MonthlyVerificationID == verificationID {
			log.MonthlyVerificationID = nil
		}
	}
	return nil
}

func (m *mockSievingOvenRepo) BulkStampMagnetTrapQAVerified(ctx context.Context, verificationID uuid.UUID, verifiedBy string, verifiedAt time.Time) error {
	for _, log := range m.magnetLogs {
		if log.MonthlyVerificationID != nil && *log.MonthlyVerificationID == verificationID {
			log.QAVerifiedBy = verifiedBy
			log.QAVerifiedAt = &verifiedAt
		}
	}
	return nil
}

func (m *mockSievingOvenRepo) ListMagnetTrapLogsByMonthlyVerificationID(ctx context.Context, verificationID uuid.UUID) ([]domain.MagnetTrapLog, error) {
	var res []domain.MagnetTrapLog
	for _, log := range m.magnetLogs {
		if log.MonthlyVerificationID != nil && *log.MonthlyVerificationID == verificationID {
			res = append(res, *log)
		}
	}
	return res, nil
}

func (m *mockSievingOvenRepo) HasApprovedMonthlyVerificationForPeriod(ctx context.Context, month string, room string) (bool, error) {
	for _, v := range m.monthlyVerifications {
		if v.CheckMonth == strings.TrimSpace(month) && v.ApprovalStatus == "approved" {
			if strings.TrimSpace(room) == "" || v.Room == "" || strings.EqualFold(v.Room, strings.TrimSpace(room)) {
				return true, nil
			}
		}
	}
	return false, nil
}

func (m *mockSievingOvenRepo) CreateMeshBoltLog(ctx context.Context, log *domain.MeshBoltMonitoringLog) error {
	log.ID = uuid.New()
	m.meshBoltLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) GetMeshBoltLogByID(ctx context.Context, id uuid.UUID) (*domain.MeshBoltMonitoringLog, error) {
	if item, ok := m.meshBoltLogs[id]; ok {
		return item, nil
	}
	return nil, errNotFound
}

func (m *mockSievingOvenRepo) ListMeshBoltLogs(ctx context.Context, month string, room string, machineNo string, formType string, stageCategory string) ([]domain.MeshBoltMonitoringLog, error) {
	var res []domain.MeshBoltMonitoringLog
	for _, v := range m.meshBoltLogs {
		if formType != "" && !strings.EqualFold(v.FormType, formType) {
			continue
		}
		if stageCategory != "" && !strings.EqualFold(v.StageCategory, stageCategory) {
			continue
		}
		res = append(res, *v)
	}
	return res, nil
}

func (m *mockSievingOvenRepo) UpdateMeshBoltLog(ctx context.Context, log *domain.MeshBoltMonitoringLog) error {
	m.meshBoltLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) DeleteMeshBoltLog(ctx context.Context, id uuid.UUID) error {
	delete(m.meshBoltLogs, id)
	return nil
}

func (m *mockSievingOvenRepo) CreateOvenLog(ctx context.Context, log *domain.OvenMonitoringLog) error {
	log.ID = uuid.New()
	m.ovenLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) GetOvenLogByID(ctx context.Context, id uuid.UUID) (*domain.OvenMonitoringLog, error) {
	if item, ok := m.ovenLogs[id]; ok {
		return item, nil
	}
	return nil, errNotFound
}

func (m *mockSievingOvenRepo) ListOvenLogs(ctx context.Context, month string, ovenNo string, batchNo string) ([]domain.OvenMonitoringLog, error) {
	var res []domain.OvenMonitoringLog
	for _, v := range m.ovenLogs {
		res = append(res, *v)
	}
	return res, nil
}

func (m *mockSievingOvenRepo) UpdateOvenLog(ctx context.Context, log *domain.OvenMonitoringLog) error {
	m.ovenLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) DeleteOvenLog(ctx context.Context, id uuid.UUID) error {
	delete(m.ovenLogs, id)
	return nil
}

func (m *mockSievingOvenRepo) CreateFilterMeshLog(ctx context.Context, log *domain.FilterMeshMonitoringLog) error {
	log.ID = uuid.New()
	m.filterMeshLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) GetFilterMeshLogByID(ctx context.Context, id uuid.UUID) (*domain.FilterMeshMonitoringLog, error) {
	if item, ok := m.filterMeshLogs[id]; ok {
		return item, nil
	}
	return nil, errNotFound
}

func (m *mockSievingOvenRepo) ListFilterMeshLogs(ctx context.Context, month string, category string, location string) ([]domain.FilterMeshMonitoringLog, error) {
	var res []domain.FilterMeshMonitoringLog
	for _, v := range m.filterMeshLogs {
		if category != "" && v.Category != category {
			continue
		}
		res = append(res, *v)
	}
	return res, nil
}

func (m *mockSievingOvenRepo) UpdateFilterMeshLog(ctx context.Context, log *domain.FilterMeshMonitoringLog) error {
	m.filterMeshLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) DeleteFilterMeshLog(ctx context.Context, id uuid.UUID) error {
	delete(m.filterMeshLogs, id)
	return nil
}

func (m *mockSievingOvenRepo) CreateBrontolBladeLog(ctx context.Context, log *domain.BrontolBladeMonitoringLog) error {
	log.ID = uuid.New()
	m.bladeLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) GetBrontolBladeLogByID(ctx context.Context, id uuid.UUID) (*domain.BrontolBladeMonitoringLog, error) {
	if item, ok := m.bladeLogs[id]; ok {
		return item, nil
	}
	return nil, errNotFound
}

func (m *mockSievingOvenRepo) ListBrontolBladeLogs(ctx context.Context, month string, productCode string) ([]domain.BrontolBladeMonitoringLog, error) {
	var res []domain.BrontolBladeMonitoringLog
	for _, v := range m.bladeLogs {
		res = append(res, *v)
	}
	return res, nil
}

func (m *mockSievingOvenRepo) UpdateBrontolBladeLog(ctx context.Context, log *domain.BrontolBladeMonitoringLog) error {
	m.bladeLogs[log.ID] = log
	return nil
}

func (m *mockSievingOvenRepo) DeleteBrontolBladeLog(ctx context.Context, id uuid.UUID) error {
	delete(m.bladeLogs, id)
	return nil
}

func (m *mockSievingOvenRepo) CreateBrontolReport(ctx context.Context, report *domain.BrontolReport) error {
	return nil
}

func (m *mockSievingOvenRepo) CreateRejectReturnReport(ctx context.Context, report *domain.RejectReturnReport) error {
	return nil
}

func (m *mockSievingOvenRepo) CountLogsByPrefix(ctx context.Context, tableName string, prefix string) (int64, error) {
	m.prefixCounters[prefix]++
	return m.prefixCounters[prefix], nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests
// ─────────────────────────────────────────────────────────────────────────────

func TestSievingMNA(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)

	ctx := context.Background()
	log, err := uc.CreateSievingLog(ctx, CreateSievingLogDTO{
		MachineNo:      "Mesin Ayak 01",
		CheckDate:      "2026-03-02",
		Category:       "Mentah",
		ProductName:    "Gula Semut Kelapa Organik",
		BatchNo:        "26O10PW001",
		MeshSize:       "Mesh 18",
		InitialPICName: "Operator Ayak 1",
		FinalPICName:   "Operator Ayak 1",
	})
	if err != nil {
		t.Fatalf("expected no error creating sieving log, got %v", err)
	}

	if log.OverallStatus != "passed" {
		t.Errorf("expected overallStatus passed, got %s", log.OverallStatus)
	}
	if log.Category != "Mentah" {
		t.Errorf("expected category Mentah, got %s", log.Category)
	}
}

func TestMagnetTrapCMT_GaussThreshold(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	// Test case 1: Gauss Sufficient (>= 700 mT)
	log1, err := uc.CreateMagnetTrapLog(ctx, CreateMagnetTrapLogDTO{
		MachineNo:      "Mesin Ayak 01",
		CheckDate:      "2026-03-02",
		Room:           "Ayak Mentah",
		PICResponsible: "Mandor Ayak",
		PICName:        "Operator 1",
		GaussPoint1:    720.0,
		GaussPoint2:    715.0,
		GaussPoint3:    710.0,
	})
	if err != nil {
		t.Fatalf("error creating magnet trap log 1: %v", err)
	}
	if !log1.IsPowerSufficient {
		t.Errorf("expected power sufficient true, got false")
	}
	if log1.OverallStatus != "cleared" {
		t.Errorf("expected overallStatus cleared, got %s", log1.OverallStatus)
	}

	// Test case 2: Gauss Below Critical Limit (< 700 mT)
	log2, err := uc.CreateMagnetTrapLog(ctx, CreateMagnetTrapLogDTO{
		MachineNo:      "Mesin Ayak 01",
		CheckDate:      "2026-03-02",
		Room:           "Ayak Mentah",
		PICResponsible: "Mandor Ayak",
		PICName:        "Operator 1",
		GaussPoint1:    680.0, // Drop below 700 mT!
		GaussPoint2:    710.0,
		GaussPoint3:    700.0,
	})
	if err != nil {
		t.Fatalf("error creating magnet trap log 2: %v", err)
	}
	if log2.IsPowerSufficient {
		t.Errorf("expected power sufficient false for point < 700, got true")
	}
	if log2.OverallStatus != "warning" {
		t.Errorf("expected overallStatus warning, got %s", log2.OverallStatus)
	}
}

func TestMagnetTrapCMT_DynamicGaussPoints(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	// 1. Single point
	single, err := uc.CreateMagnetTrapLog(ctx, CreateMagnetTrapLogDTO{
		MachineNo:      "Mesin Ayak 01",
		CheckDate:      "2026-03-02",
		Room:           "Ayak Mentah",
		PICResponsible: "Mandor Ayak",
		PICName:        "Operator 1",
		GaussPoints:    []float64{710},
	})
	if err != nil {
		t.Fatalf("error creating single-point magnet trap log: %v", err)
	}
	if single.GaussAverage != 710 {
		t.Errorf("expected GaussAverage 710, got %v", single.GaussAverage)
	}
	if !single.IsPowerSufficient {
		t.Errorf("expected IsPowerSufficient true, got false")
	}
	if len(single.GaussPoints) != 1 || single.GaussPoint1 != 710 || single.GaussPoint2 != 0 || single.GaussPoint3 != 0 {
		t.Errorf("unexpected gauss points/legacy sync: %+v", single)
	}

	// 2. Three equal points
	three, err := uc.CreateMagnetTrapLog(ctx, CreateMagnetTrapLogDTO{
		MachineNo:      "Mesin Ayak 01",
		CheckDate:      "2026-03-02",
		Room:           "Ayak Mentah",
		PICResponsible: "Mandor Ayak",
		PICName:        "Operator 1",
		GaussPoints:    []float64{710, 710, 710},
	})
	if err != nil {
		t.Fatalf("error creating 3-point magnet trap log: %v", err)
	}
	if three.GaussAverage != 710 || !three.IsPowerSufficient {
		t.Errorf("expected avg 710 and sufficient=true, got avg=%v sufficient=%v", three.GaussAverage, three.IsPowerSufficient)
	}

	// 3. Five points
	five, err := uc.CreateMagnetTrapLog(ctx, CreateMagnetTrapLogDTO{
		MachineNo:      "Mesin Ayak 01",
		CheckDate:      "2026-03-02",
		Room:           "Ayak Mentah",
		PICResponsible: "Mandor Ayak",
		PICName:        "Operator 1",
		GaussPoints:    []float64{710, 720, 730, 740, 750},
	})
	if err != nil {
		t.Fatalf("error creating 5-point magnet trap log: %v", err)
	}
	if five.GaussAverage != 730 || !five.IsPowerSufficient || len(five.GaussPoints) != 5 {
		t.Errorf("expected avg 730, sufficient=true, len=5; got avg=%v sufficient=%v len=%d", five.GaussAverage, five.IsPowerSufficient, len(five.GaussPoints))
	}

	// 4. Four points with 4th point < 700
	fourLow, err := uc.CreateMagnetTrapLog(ctx, CreateMagnetTrapLogDTO{
		MachineNo:      "Mesin Ayak 01",
		CheckDate:      "2026-03-02",
		Room:           "Ayak Mentah",
		PICResponsible: "Mandor Ayak",
		PICName:        "Operator 1",
		GaussPoints:    []float64{720, 710, 715, 680},
	})
	if err != nil {
		t.Fatalf("error creating 4-point low magnet trap log: %v", err)
	}
	if fourLow.GaussAverage != 706.25 {
		t.Errorf("expected GaussAverage 706.25, got %v", fourLow.GaussAverage)
	}
	if fourLow.IsPowerSufficient {
		t.Errorf("expected IsPowerSufficient false, got true")
	}
	if fourLow.OverallStatus != "warning" {
		t.Errorf("expected OverallStatus warning, got %s", fourLow.OverallStatus)
	}
}

func TestMeshBoltMNM_BoltCountIntegrity(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	// Case 1: All 16 bolts intact
	log1, err := uc.CreateMeshBoltLog(ctx, CreateMeshBoltLogDTO{
		MachineNo:        "Mesin Ayak 01",
		CheckDate:        "2026-03-02",
		MeshSize:         "Mesh 18",
		PICResponsible:   "Mandor Ayak",
		InitialPICName:   "Operator 1",
		FinalPICName:     "Operator 1",
		InitialBoltCount: 16,
		FinalBoltCount:   16,
	})
	if err != nil {
		t.Fatalf("error creating mesh bolt log 1: %v", err)
	}
	if !log1.IsCountMatched {
		t.Errorf("expected isCountMatched true, got false")
	}
	if log1.OverallStatus != "passed" {
		t.Errorf("expected status passed, got %s", log1.OverallStatus)
	}

	// Case 2: 1 Bolt Missing at the end (Hazard Alert!)
	log2, err := uc.CreateMeshBoltLog(ctx, CreateMeshBoltLogDTO{
		MachineNo:        "Mesin Ayak 01",
		CheckDate:        "2026-03-02",
		MeshSize:         "Mesh 18",
		PICResponsible:   "Mandor Ayak",
		InitialPICName:   "Operator 1",
		FinalPICName:     "Operator 1",
		InitialBoltCount: 16,
		FinalBoltCount:   15, // Missing 1 bolt!
	})
	if err != nil {
		t.Fatalf("error creating mesh bolt log 2: %v", err)
	}
	if log2.IsCountMatched {
		t.Errorf("expected isCountMatched false, got true")
	}
	if log2.OverallStatus != "hazard_alert" {
		t.Errorf("expected status hazard_alert, got %s", log2.OverallStatus)
	}
}

func TestOvenMNO_MoistureContentTarget(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	// Case 1: Target Reached (Final Moisture <= 1.5%)
	log1, err := uc.CreateOvenLog(ctx, CreateOvenLogDTO{
		OvenNo:             "Oven 01",
		CheckDate:          "2026-03-02",
		BatchNo:            "26O10PW001",
		ProductName:        "Gula Semut Kelapa Organik",
		InitialTemperature: 60.0,
		InitialTime:        "08:00",
		InitialMoisture:    2.8,
		StabilizedTime:     "08:45",
		ProcessTemperature: 100.0,
		FinalTemperature:   95.0,
		FinalTime:          "11:30",
		FinalMoisture:      1.5, // <= 1.5%
		PICName:            "Operator Oven 1",
	})
	if err != nil {
		t.Fatalf("error creating oven log 1: %v", err)
	}
	if !log1.IsTargetMoistureReached {
		t.Errorf("expected target moisture reached true, got false")
	}
	if log1.OverallStatus != "passed" {
		t.Errorf("expected overallStatus passed, got %s", log1.OverallStatus)
	}

	// Case 2: Moisture Too High (> 1.5%, e.g. 1.8% which previously passed at <= 2.0%) -> re_oven
	log2, err := uc.CreateOvenLog(ctx, CreateOvenLogDTO{
		OvenNo:             "Oven 01",
		CheckDate:          "2026-03-02",
		BatchNo:            "26O10PW001",
		ProductName:        "Gula Semut Kelapa Organik",
		InitialTemperature: 60.0,
		InitialTime:        "08:00",
		InitialMoisture:    3.2,
		StabilizedTime:     "08:45",
		ProcessTemperature: 100.0,
		FinalTemperature:   95.0,
		FinalTime:          "10:30",
		FinalMoisture:      1.8, // > 1.5%
		PICName:            "Operator Oven 1",
	})
	if err != nil {
		t.Fatalf("error creating oven log 2: %v", err)
	}
	if log2.IsTargetMoistureReached {
		t.Errorf("expected target moisture reached false for moisture 1.8%%, got true")
	}
	if log2.OverallStatus != "re_oven" {
		t.Errorf("expected overallStatus re_oven, got %s", log2.OverallStatus)
	}
}

func TestOvenMNO_ActorResolutionReplacesLegacyPlaceholders(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)
	creatorCtx := actor.WithName(context.Background(), "Budi Operator")
	verifierCtx := actor.WithName(context.Background(), "Siti Verifier")

	created, err := uc.CreateOvenLog(creatorCtx, CreateOvenLogDTO{
		OvenNo:             "Oven 01",
		CheckDate:          "2026-12-05",
		BatchNo:            "26O12PW001",
		ProductName:        "Gula Semut Kelapa Organik",
		InitialTemperature: 60.0,
		InitialTime:        "08:00",
		InitialMoisture:    2.6,
		StabilizedTime:     "08:45",
		ProcessTemperature: 100.0,
		FinalTemperature:   98.0,
		FinalTime:          "11:00",
		FinalMoisture:      1.7,
		PICName:            "Operator Oven",
		QCVerifierName:     "Staff QC",
	})
	if err != nil {
		t.Fatalf("CreateOvenLog failed: %v", err)
	}
	if created.PICName != "Budi Operator" {
		t.Errorf("expected PICName=%q, got %q", "Budi Operator", created.PICName)
	}
	if created.QCVerifierName != "" {
		t.Errorf("expected legacy Staff QC to be cleared, got %q", created.QCVerifierName)
	}

	res, err := uc.PostQCDocument(verifierCtx, "mno", created.ID)
	if err != nil {
		t.Fatalf("PostQCDocument failed: %v", err)
	}
	posted, ok := res.(*domain.OvenMonitoringLog)
	if !ok {
		t.Fatalf("expected *domain.OvenMonitoringLog, got %T", res)
	}
	if posted.PostedBy != "Siti Verifier" {
		t.Errorf("expected PostedBy=%q, got %q", "Siti Verifier", posted.PostedBy)
	}
	if posted.QCVerifierName != "Siti Verifier" {
		t.Errorf("expected QCVerifierName=%q, got %q", "Siti Verifier", posted.QCVerifierName)
	}
}

func TestFilterMeshMNP_LiquidSugar(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	log, err := uc.CreateFilterMeshLog(ctx, CreateFilterMeshLogDTO{
		CheckDate:      "2026-12-01",
		Category:       "gula_cair",
		ProductName:    "Gula Kelapa Cair",
		ProductCode:    "GC-001",
		MeshSize:       "Mesh 80",
		PICResponsible: "Sajiman",
		InitialPICName: "Sajiman",
		FinalPICName:   "Sajiman",
	})
	if err != nil {
		t.Fatalf("error creating filter mesh log: %v", err)
	}
	if log.DocumentCode != "QC-045-MNP" {
		t.Errorf("expected DocumentCode QC-045-MNP, got %s", log.DocumentCode)
	}
	if log.OverallStatus != "passed" {
		t.Errorf("expected passed, got %s", log.OverallStatus)
	}
}

func TestFilterMeshMMV_VCO(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	log, err := uc.CreateFilterMeshLog(ctx, CreateFilterMeshLogDTO{
		CheckDate:      "2026-12-01",
		Category:       "vco",
		ProductName:    "Virgin Coconut Oil",
		ProductCode:    "VCO-01",
		MeshSize:       "Mesh 100",
		PICResponsible: "Abel",
		InitialPICName: "Abel",
		FinalPICName:   "Abel",
	})
	if err != nil {
		t.Fatalf("error creating filter mesh log: %v", err)
	}
	if log.DocumentCode != "QC-045-MMV" {
		t.Errorf("expected DocumentCode QC-045-MMV, got %s", log.DocumentCode)
	}
	if log.Location != "Ruang VCO" {
		t.Errorf("expected Location Ruang VCO, got %s", log.Location)
	}
}

// Regression (feedback klien #14): form MMV tidak punya kolom nama produk, jadi
// simpan tanpa productName harus berhasil dan otomatis menjadi kategori VCO.
func TestFilterMeshMMV_WithoutProductName(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	log, err := uc.CreateFilterMeshLog(ctx, CreateFilterMeshLogDTO{
		FormType:       "MMV",
		DocumentCode:   "QC-011-MMV. 01",
		CheckDate:      "2026-12-01",
		MeshSize:       "Mesh 200",
		PICResponsible: "Abel",
		InitialPICName: "Abel",
		FinalPICName:   "Abel",
	})
	if err != nil {
		t.Fatalf("MMV tanpa nama produk harus bisa disimpan: %v", err)
	}
	if log.Category != "vco" || log.ProductName != "" || log.DocumentCode != "QC-045-MMV" {
		t.Errorf("expected category vco / empty product / doc QC-045-MMV, got %s / %q / %s", log.Category, log.ProductName, log.DocumentCode)
	}

	// MNP (gula cair) tetap wajib nama produk.
	_, err = uc.CreateFilterMeshLog(ctx, CreateFilterMeshLogDTO{
		CheckDate:      "2026-12-01",
		MeshSize:       "Mesh 60",
		PICResponsible: "Abel",
		InitialPICName: "Abel",
		FinalPICName:   "Abel",
	})
	if err == nil {
		t.Error("MNP tanpa nama produk harus ditolak")
	}
}

func TestBrontolBladeMPB(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	// Normal check
	log1, err := uc.CreateBrontolBladeLog(ctx, CreateBrontolBladeLogDTO{
		CheckDate:        "2026-12-01",
		ProductName:      "Gula Semut Kelapa",
		PICResponsible:   "Sajiman",
		InitialPICName:   "Sajiman",
		FinalPICName:     "Sajiman",
		InitialCondition: "Baik",
		FinalCondition:   "Baik",
	})
	if err != nil {
		t.Fatalf("error creating blade log: %v", err)
	}
	if log1.DocumentCode != "QC-055-MPB" {
		t.Errorf("expected QC-055-MPB, got %s", log1.DocumentCode)
	}
	if log1.OverallStatus != "passed" {
		t.Errorf("expected passed, got %s", log1.OverallStatus)
	}

	// Hazard alert check (pisau gompal/retak)
	log2, err := uc.CreateBrontolBladeLog(ctx, CreateBrontolBladeLogDTO{
		CheckDate:        "2026-12-01",
		ProductName:      "Gula Semut Kelapa",
		PICResponsible:   "Sajiman",
		InitialPICName:   "Sajiman",
		FinalPICName:     "Sajiman",
		InitialCondition: "Gompal",
		FinalCondition:   "Gompal",
	})
	if err != nil {
		t.Fatalf("error creating blade log 2: %v", err)
	}
	if log2.OverallStatus != "hazard_alert" {
		t.Errorf("expected hazard_alert for blade gompal, got %s", log2.OverallStatus)
	}
}

func TestMeshBolt_MNB_and_MBB(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	// MNB (Tangki Gula Cair)
	mnbLog, err := uc.CreateMeshBoltLog(ctx, CreateMeshBoltLogDTO{
		CheckDate:      "2026-12-01",
		Room:           "Tangki Gula Cair",
		PICResponsible: "Sajiman",
		InitialPICName: "Sajiman",
		FinalPICName:   "Sajiman",
	})
	if err != nil {
		t.Fatalf("error creating MNB log: %v", err)
	}
	if mnbLog.FormType != "MNB" || mnbLog.DocumentCode != "QC-044-MNB" {
		t.Errorf("expected MNB / QC-044-MNB, got %s / %s", mnbLog.FormType, mnbLog.DocumentCode)
	}

	// MBB (Mesin Brontol)
	mbbLog, err := uc.CreateMeshBoltLog(ctx, CreateMeshBoltLogDTO{
		CheckDate:      "2026-12-01",
		Room:           "Mesin Brontol",
		PICResponsible: "Sajiman",
		InitialPICName: "Sajiman",
		FinalPICName:   "Sajiman",
	})
	if err != nil {
		t.Fatalf("error creating MBB log: %v", err)
	}
	if mbbLog.FormType != "MBB" || mbbLog.DocumentCode != "QC-054-MBB" {
		t.Errorf("expected MBB / QC-054-MBB, got %s / %s", mbbLog.FormType, mbbLog.DocumentCode)
	}
}
