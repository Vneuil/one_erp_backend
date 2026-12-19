package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/google/uuid"
)

func TestComputePBKStatus(t *testing.T) {
	tests := []struct {
		name      string
		passedQty int
		failedQty int
		expected  string
	}{
		{
			name:      "All passed zero failed",
			passedQty: 100,
			failedQty: 0,
			expected:  "passed",
		},
		{
			name:      "All failed zero passed",
			passedQty: 0,
			failedQty: 50,
			expected:  "failed",
		},
		{
			name:      "Partial passed and failed",
			passedQty: 95,
			failedQty: 5,
			expected:  "partial",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := computePBKStatus(tt.passedQty, tt.failedQty)
			if got != tt.expected {
				t.Errorf("computePBKStatus(%d, %d) = %v; want %v", tt.passedQty, tt.failedQty, got, tt.expected)
			}
		})
	}
}

func TestComputeCASStatus(t *testing.T) {
	tests := []struct {
		name              string
		cabinSafe         bool
		undercarriageSafe bool
		cargoAreaSafe     bool
		floorClean        bool
		wallRightClean    bool
		wallLeftClean     bool
		ceilingClean      bool
		doorClean         bool
		expected          string
	}{
		{
			name:              "All safe and all clean",
			cabinSafe:         true,
			undercarriageSafe: true,
			cargoAreaSafe:     true,
			floorClean:        true,
			wallRightClean:    true,
			wallLeftClean:     true,
			ceilingClean:      true,
			doorClean:         true,
			expected:          "cleared",
		},
		{
			name:              "Suspicious goods in cabin",
			cabinSafe:         false,
			undercarriageSafe: true,
			cargoAreaSafe:     true,
			floorClean:        true,
			wallRightClean:    true,
			wallLeftClean:     true,
			ceilingClean:      true,
			doorClean:         true,
			expected:          "rejected",
		},
		{
			name:              "Suspicious goods under carriage",
			cabinSafe:         true,
			undercarriageSafe: false,
			cargoAreaSafe:     true,
			floorClean:        true,
			wallRightClean:    true,
			wallLeftClean:     true,
			ceilingClean:      true,
			doorClean:         true,
			expected:          "rejected",
		},
		{
			name:              "All safe but floor dirty",
			cabinSafe:         true,
			undercarriageSafe: true,
			cargoAreaSafe:     true,
			floorClean:        false,
			wallRightClean:    true,
			wallLeftClean:     true,
			ceilingClean:      true,
			doorClean:         true,
			expected:          "flagged",
		},
		{
			name:              "All safe but door dirty",
			cabinSafe:         true,
			undercarriageSafe: true,
			cargoAreaSafe:     true,
			floorClean:        true,
			wallRightClean:    true,
			wallLeftClean:     true,
			ceilingClean:      true,
			doorClean:         false,
			expected:          "flagged",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := computeCASStatus(
				tt.cabinSafe, tt.undercarriageSafe, tt.cargoAreaSafe,
				tt.floorClean, tt.wallRightClean, tt.wallLeftClean, tt.ceilingClean, tt.doorClean,
			)
			if got != tt.expected {
				t.Errorf("computeCASStatus() = %v; want %v", got, tt.expected)
			}
		})
	}
}

func TestComputePBDStatus(t *testing.T) {
	moistureLow := 1.8
	moistureHigh := 3.5

	tests := []struct {
		name           string
		acceptedWeight float64
		rejectedWeight float64
		moisture       *float64
		foreignClean   bool
		expectedStatus string
	}{
		{
			name:           "Standard passed with low moisture",
			acceptedWeight: 1000,
			rejectedWeight: 0,
			moisture:       &moistureLow,
			foreignClean:   true,
			expectedStatus: "passed",
		},
		{
			name:           "Conditional due to high moisture",
			acceptedWeight: 1000,
			rejectedWeight: 0,
			moisture:       &moistureHigh,
			foreignClean:   true,
			expectedStatus: "conditional",
		},
		{
			name:           "Conditional due to partial rejection",
			acceptedWeight: 900,
			rejectedWeight: 100,
			moisture:       &moistureLow,
			foreignClean:   true,
			expectedStatus: "conditional",
		},
		{
			name:           "Rejected due to foreign matter contamination",
			acceptedWeight: 1000,
			rejectedWeight: 0,
			moisture:       &moistureLow,
			foreignClean:   false,
			expectedStatus: "rejected",
		},
		{
			name:           "Rejected total rejection zero accepted",
			acceptedWeight: 0,
			rejectedWeight: 1000,
			moisture:       &moistureLow,
			foreignClean:   true,
			expectedStatus: "rejected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, _ := computePBDStatus(tt.acceptedWeight, tt.rejectedWeight, tt.moisture, tt.foreignClean)
			if status != tt.expectedStatus {
				t.Errorf("computePBDStatus() status = %v; want %v", status, tt.expectedStatus)
			}
		})
	}
}

type mockPBDRepo struct {
	domain.QCRepository
	checks map[uuid.UUID]*domain.RawMaterialIncomingCheck
}

func newMockPBDRepo() *mockPBDRepo {
	return &mockPBDRepo{checks: make(map[uuid.UUID]*domain.RawMaterialIncomingCheck)}
}

func (m *mockPBDRepo) CreateIncomingCheck(_ context.Context, check *domain.RawMaterialIncomingCheck) error {
	if check.ID == uuid.Nil {
		check.ID = uuid.New()
	}
	m.checks[check.ID] = check
	return nil
}

func (m *mockPBDRepo) GetIncomingCheckByID(_ context.Context, id uuid.UUID) (*domain.RawMaterialIncomingCheck, error) {
	return m.checks[id], nil
}

func (m *mockPBDRepo) ListIncomingChecks(_ context.Context, month string, date string, lbmNo string) ([]domain.RawMaterialIncomingCheck, error) {
	var out []domain.RawMaterialIncomingCheck
	for _, c := range m.checks {
		if month != "" && c.CheckMonth != month {
			continue
		}
		if date != "" && c.CheckDate != date {
			continue
		}
		if lbmNo != "" && c.LBMNo != lbmNo {
			continue
		}
		out = append(out, *c)
	}
	return out, nil
}

func (m *mockPBDRepo) UpdateIncomingCheck(_ context.Context, check *domain.RawMaterialIncomingCheck) error {
	m.checks[check.ID] = check
	return nil
}

func (m *mockPBDRepo) CreateBrontolReport(_ context.Context, _ *domain.BrontolReport) error {
	return nil
}

func (m *mockPBDRepo) CreateRejectReturnReport(_ context.Context, _ *domain.RejectReturnReport) error {
	return nil
}

func TestIncomingCheckPBDRev05Lifecycle(t *testing.T) {
	repo := newMockPBDRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	bTrue := true
	bFalse := false
	moisture := 1.75
	brix := 78.5
	ph := 6.4
	passRate := 98.5

	created, err := uc.CreateIncomingCheck(ctx, CreateIncomingCheckDTO{
		FairtradeStatus:    "FAIRTRADE",
		Certifications:     "ORGANIC EU, ORGANIC USDA",
		CheckDate:          "2026-11-26",
		SupplierName:       "Pak Wiryo",
		ProductName:        "Gula Semut Kelapa Organik",
		ItemCode:           "26O48PW01",
		ItemType:           "barang oven",
		SampleBags:         13,
		NetWeight:          1000,
		AcceptedWeight:     1000,
		CheckPackaging:     &bTrue,
		CheckShape:         &bTrue,
		CheckTaste:         &bTrue,
		CheckAroma:         &bTrue,
		ColorScore:         1,
		MoistureContent:    &moisture,
		BrixValue:          &brix,
		CheckSolubility:    &bTrue,
		PhValue:            &ph,
		CheckPackageLabel:  &bTrue,
		PassRatePercent:    &passRate,
		InspectionDecision: "LOLOS",
		QCName:             "Adin",
		QAName:             "Mario",
	})
	if err != nil {
		t.Fatalf("CreateIncomingCheck error: %v", err)
	}
	if created.DocumentCode != "QC-002-PBD" || created.RevisionCode != "05" {
		t.Errorf("unexpected doc code/rev: %s / %s", created.DocumentCode, created.RevisionCode)
	}
	if created.FairtradeStatus != "FAIRTRADE" || created.Certifications != "ORGANIC EU, ORGANIC USDA" {
		t.Errorf("unexpected certification metadata: %s / %s", created.FairtradeStatus, created.Certifications)
	}
	if created.ItemCode != "26O48PW01" || created.BatchNo != "26O48PW01" || created.ItemType != "Barang Oven" {
		t.Errorf("unexpected item identity: %+v", created)
	}
	if !created.ForeignMatterClean {
		t.Errorf("expected omitted ForeignMatterClean to default to true")
	}
	if created.ColorScore != 1 || created.PhValue == nil || *created.PhValue != 6.4 {
		t.Errorf("unexpected color/pH: %d / %v", created.ColorScore, created.PhValue)
	}
	if created.PassRatePercent != 98.5 || created.InspectionDecision != "LOLOS" {
		t.Errorf("unexpected passRate/decision: %v / %s", created.PassRatePercent, created.InspectionDecision)
	}

	defaultItem, err := uc.CreateIncomingCheck(ctx, CreateIncomingCheckDTO{
		CheckDate:    "2026-11-26",
		SupplierName: "Pak Budi",
		ProductName:  "Gula Kelapa",
	})
	if err != nil {
		t.Fatalf("CreateIncomingCheck default itemType error: %v", err)
	}
	if defaultItem.ItemType != "Barang Mentah" {
		t.Errorf("expected default itemType Barang Mentah, got %s", defaultItem.ItemType)
	}
	if _, err := uc.CreateIncomingCheck(ctx, CreateIncomingCheckDTO{
		CheckDate:    "2026-11-26",
		SupplierName: "Pak Budi",
		ProductName:  "Gula Kelapa",
		ItemType:     "Bahan Baku",
	}); err == nil {
		t.Errorf("expected error for invalid itemType Bahan Baku")
	}

	listed, err := uc.ListIncomingChecks(ctx, "2026-11", "", "")
	if err != nil || len(listed) != 2 {
		t.Fatalf("ListIncomingChecks by month expected 2, got %d (err=%v)", len(listed), err)
	}

	passRateLow := 60.0
	updated, err := uc.UpdateIncomingCheck(ctx, created.ID, UpdateIncomingCheckDTO{
		ItemType:           "Barang Jadi",
		CheckTaste:         &bFalse,
		ColorScore:         3,
		PassRatePercent:    &passRateLow,
		InspectionDecision: "DITOLAK",
		AcceptedWeight:     600,
		RejectedWeight:     400,
	})
	if err != nil {
		t.Fatalf("UpdateIncomingCheck error: %v", err)
	}
	if updated.ItemType != "Barang Jadi" {
		t.Errorf("expected updated itemType Barang Jadi, got %s", updated.ItemType)
	}
	if updated.InspectionDecision != "DITOLAK" || updated.OverallStatus != "rejected" {
		t.Errorf("expected DITOLAK / rejected, got %s / %s", updated.InspectionDecision, updated.OverallStatus)
	}
	if updated.ColorScore != 3 || updated.ColorAppearance != "3 - Dark Brown" {
		t.Errorf("expected color score 3 (Dark Brown), got %d / %s", updated.ColorScore, updated.ColorAppearance)
	}
}

type mockPBKRepo struct {
	domain.QCRepository
	checks map[uuid.UUID]*domain.PackagingQualityCheck
}

func newMockPBKRepo() *mockPBKRepo {
	return &mockPBKRepo{checks: make(map[uuid.UUID]*domain.PackagingQualityCheck)}
}

func (m *mockPBKRepo) CreatePackagingCheck(_ context.Context, check *domain.PackagingQualityCheck) error {
	if check.ID == uuid.Nil {
		check.ID = uuid.New()
	}
	m.checks[check.ID] = check
	return nil
}

func (m *mockPBKRepo) GetPackagingCheckByID(_ context.Context, id uuid.UUID) (*domain.PackagingQualityCheck, error) {
	return m.checks[id], nil
}

func (m *mockPBKRepo) ListPackagingChecks(_ context.Context, month string, _ string) ([]domain.PackagingQualityCheck, error) {
	var out []domain.PackagingQualityCheck
	for _, c := range m.checks {
		if month != "" && c.CheckMonth != month {
			continue
		}
		out = append(out, *c)
	}
	return out, nil
}

func (m *mockPBKRepo) UpdatePackagingCheck(_ context.Context, check *domain.PackagingQualityCheck) error {
	m.checks[check.ID] = check
	return nil
}

func (m *mockPBKRepo) CreateBrontolReport(_ context.Context, _ *domain.BrontolReport) error {
	return nil
}

func (m *mockPBKRepo) CreateRejectReturnReport(_ context.Context, _ *domain.RejectReturnReport) error {
	return nil
}

func TestPackagingCheckPBKRevisi03Lifecycle(t *testing.T) {
	repo := newMockPBKRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	created, err := uc.CreatePackagingCheck(ctx, CreatePackagingCheckDTO{
		FairtradeStatus: "NON FAIRTRADE",
		CheckMonth:      "2026-12",
		CheckDate:       "2026-12-04",
		SupplierName:    "PT Kemasan Jaya",
		ItemName:        "Karung Kraft Liner",
		ItemCode:        "KMS-KRF-025",
		MaterialType:    "Kertas Kraft Multiwall + Inner PE",
		BaseColor:       "Coklat",
		Dimension:       "45 x 75 cm",
		TotalQty:        500,
		SampleQty:       13,
		PassedQty:       500,
		PassedCondition: "Bersih, utuh",
		PassedSpec:      "Sesuai Spek",
		FailedQty:       0,
		QCName:          "Adin",
		QAName:          "Mario",
	})
	if err != nil {
		t.Fatalf("CreatePackagingCheck error: %v", err)
	}
	if created.MaterialType != "Kertas Kraft Multiwall + Inner PE" {
		t.Errorf("expected freetext MaterialType preserved, got %q", created.MaterialType)
	}
	if created.PassedSpec != "Sesuai Spek" || created.FairtradeStatus != "NON FAIRTRADE" {
		t.Errorf("unexpected PassedSpec/FairtradeStatus: %q / %q", created.PassedSpec, created.FairtradeStatus)
	}
	if created.LBMNo != "" {
		t.Errorf("expected empty LBMNo, got %q", created.LBMNo)
	}

	listed, err := uc.ListPackagingChecks(ctx, "2026-12", "")
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListPackagingChecks expected 1, got %d (err=%v)", len(listed), err)
	}

	newSpec := "Ketebalan 120 gsm OK"
	newFt := ""
	updated, err := uc.UpdatePackagingCheck(ctx, created.ID, UpdatePackagingCheckDTO{
		FairtradeStatus: &newFt,
		MaterialType:    "Plastik HDPE Food Grade",
		PassedQty:       495,
		PassedCondition: "Bersih, utuh",
		PassedSpec:      &newSpec,
		FailedQty:       5,
		FailedCondition: "Sobek bagian lipatan",
	})
	if err != nil {
		t.Fatalf("UpdatePackagingCheck error: %v", err)
	}
	if updated.MaterialType != "Plastik HDPE Food Grade" || updated.PassedSpec != newSpec || updated.FairtradeStatus != "" {
		t.Errorf("unexpected updated PBK fields: %+v", updated)
	}
	if updated.OverallStatus != "partial" {
		t.Errorf("expected partial status, got %s", updated.OverallStatus)
	}
}

type mockHygienePreOpRepo struct {
	domain.QCRepository
	hygChecks   map[uuid.UUID]*domain.PersonalHygieneCheck
	preOpChecks map[uuid.UUID]*domain.PreOpSanitationCheck
}

func newMockHygienePreOpRepo() *mockHygienePreOpRepo {
	return &mockHygienePreOpRepo{
		hygChecks:   make(map[uuid.UUID]*domain.PersonalHygieneCheck),
		preOpChecks: make(map[uuid.UUID]*domain.PreOpSanitationCheck),
	}
}

func (m *mockHygienePreOpRepo) CreateHygieneCheck(_ context.Context, check *domain.PersonalHygieneCheck) error {
	if check.ID == uuid.Nil {
		check.ID = uuid.New()
	}
	m.hygChecks[check.ID] = check
	return nil
}

func (m *mockHygienePreOpRepo) GetHygieneCheckByID(_ context.Context, id uuid.UUID) (*domain.PersonalHygieneCheck, error) {
	return m.hygChecks[id], nil
}

func (m *mockHygienePreOpRepo) UpdateHygieneCheck(_ context.Context, check *domain.PersonalHygieneCheck) error {
	m.hygChecks[check.ID] = check
	return nil
}

func (m *mockHygienePreOpRepo) CreatePreOpCheck(_ context.Context, check *domain.PreOpSanitationCheck) error {
	if check.ID == uuid.Nil {
		check.ID = uuid.New()
	}
	m.preOpChecks[check.ID] = check
	return nil
}

func (m *mockHygienePreOpRepo) GetPreOpCheckByID(_ context.Context, id uuid.UUID) (*domain.PreOpSanitationCheck, error) {
	return m.preOpChecks[id], nil
}

func (m *mockHygienePreOpRepo) UpdatePreOpCheck(_ context.Context, check *domain.PreOpSanitationCheck) error {
	m.preOpChecks[check.ID] = check
	return nil
}

func TestPersonalHygieneCPH_8Indicators(t *testing.T) {
	repo := newMockHygienePreOpRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	bTrue := true
	bFalse := false

	passed, err := uc.CreateHygieneCheck(ctx, CreateHygieneCheckDTO{
		CheckDate:      "2026-12-02",
		Shift:          "Pagi",
		Line:           "Packing",
		EmployeeName:   "Siti",
		HealthFit:      true,
		WorkWearClean:  true,
		WorkShoesClean: true,
		HairNet:        true,
		MaskClean:      &bTrue,
		NailsClean:     true,
		GlovesClean:    &bTrue,
		NoJewelry:      true,
		HandWashing:    true,
		InspectorName:  "QC Rina",
		PICResponsible: "Pak Budi",
		MonitorName:    "QC Rina",
		QAVerifiedBy:   "QA Mario",
		QAVerifiedDate: "2026-12-02",
	})
	if err != nil {
		t.Fatalf("CreateHygieneCheck failed: %v", err)
	}
	if passed.DocumentCode != "QC-027-CPH" || passed.RevisionCode != "01" {
		t.Errorf("expected QC-027-CPH / 01, got %s / %s", passed.DocumentCode, passed.RevisionCode)
	}
	if !passed.IsPassed || !passed.MaskClean || !passed.GlovesClean {
		t.Errorf("expected passed CPH with mask and gloves true, got %+v", passed)
	}

	// Failing mask should fail CPH even when older 7 indicators are true
	failedMask, err := uc.CreateHygieneCheck(ctx, CreateHygieneCheckDTO{
		CheckDate:      "2026-12-02",
		Shift:          "Pagi",
		Line:           "Packing",
		EmployeeName:   "Bambang",
		HealthFit:      true,
		WorkWearClean:  true,
		WorkShoesClean: true,
		HairNet:        true,
		MaskClean:      &bFalse,
		NailsClean:     true,
		GlovesClean:    &bTrue,
		NoJewelry:      true,
		HandWashing:    true,
		InspectorName:  "QC Rina",
	})
	if err != nil {
		t.Fatalf("CreateHygieneCheck failed mask test error: %v", err)
	}
	if failedMask.IsPassed {
		t.Errorf("expected IsPassed=false when MaskClean=false")
	}
}

func TestPreOpSanitationSSO_RoomChecklistAndGauss(t *testing.T) {
	repo := newMockHygienePreOpRepo()
	uc := NewQCUseCase(repo)
	ctx := context.Background()

	lowGauss := 6500.0
	resLow, err := uc.CreatePreOpCheck(ctx, CreatePreOpCheckDTO{
		CheckDate:          "2026-12-02",
		CheckTime:          "07:00",
		Shift:              "Pagi",
		Room:               "Ayak Mentah",
		FloorClean:         true,
		WallCeilingClean:   true,
		EquipmentSanitized: true,
		TrashBinClosed:     true,
		LightingProtected:  true,
		PestControlIntact:  true,
		GaussReading:       &lowGauss,
		InspectorName:      "QC Adin",
	})
	if err != nil {
		t.Fatalf("CreatePreOpCheck low gauss error: %v", err)
	}
	if resLow.DocumentCode != "PRO-006-SSO" || resLow.RevisionCode != "00" {
		t.Errorf("expected PRO-006-SSO / 00, got %s / %s", resLow.DocumentCode, resLow.RevisionCode)
	}
	if resLow.Status != "action_required" {
		t.Errorf("expected status action_required when Gauss < 7000, got %s", resLow.Status)
	}

	okGauss := 7200.0
	resChecklistFail, err := uc.CreatePreOpCheck(ctx, CreatePreOpCheckDTO{
		CheckDate:          "2026-12-02",
		CheckTime:          "07:10",
		Shift:              "Pagi",
		Room:               "Ayak Matang",
		FloorClean:         true,
		WallCeilingClean:   true,
		EquipmentSanitized: true,
		TrashBinClosed:     true,
		LightingProtected:  true,
		PestControlIntact:  true,
		GaussReading:       &okGauss,
		ChecklistItems:     `[{"code":"magnet","label":"Magnet Trap >= 7000 Gauss","passed":true},{"code":"sieve","label":"Ayakan tidak sobek","passed":false}]`,
		InspectorName:      "QC Adin",
	})
	if err != nil {
		t.Fatalf("CreatePreOpCheck checklist error: %v", err)
	}
	if resChecklistFail.Status != "action_required" {
		t.Errorf("expected status action_required when ChecklistItems has passed=false, got %s", resChecklistFail.Status)
	}
}
