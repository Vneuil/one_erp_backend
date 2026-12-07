package application

import (
	"context"
	"math"
	"testing"
	"time"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/divinecoid/one-backend/internal/modules/assets/domain"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

type fakeApprovalUC struct {
	approvalApp.ApprovalUseCase
	requiresApproval bool
	submitted        []approvalApp.SubmitDocumentDTO
	reqID            uuid.UUID
}

func (f *fakeApprovalUC) SubmitDocument(_ context.Context, dto approvalApp.SubmitDocumentDTO) (*approvalApp.SubmitResultDTO, error) {
	f.submitted = append(f.submitted, dto)
	if !f.requiresApproval {
		return &approvalApp.SubmitResultDTO{RequiresApproval: false}, nil
	}
	if f.reqID == uuid.Nil {
		f.reqID = uuid.New()
	}
	return &approvalApp.SubmitResultDTO{
		RequiresApproval: true,
		Request: &approvalApp.RequestResponseDTO{
			ID:             f.reqID,
			DocumentType:   dto.DocumentType,
			DocumentID:     dto.DocumentID,
			DocumentNumber: dto.DocumentNumber,
			Status:         "pending",
		},
	}, nil
}

func actorCtx(name, email string) context.Context {
	ctx := context.Background()
	ctx = actor.WithUserID(ctx, uuid.New())
	ctx = actor.WithName(ctx, name)
	ctx = actor.WithEmail(ctx, email)
	return ctx
}

func newTestUCWithApproval(requiresApproval bool) (AssetsUseCase, *fakeAssetsRepo, *fakeLedger, *fakeApprovalUC) {
	repo := &fakeAssetsRepo{}
	led := &fakeLedger{docs: map[string][]financeApp.LedgerLine{}}
	app := &fakeApprovalUC{requiresApproval: requiresApproval}
	uc := NewAssetsUseCase(repo, WithLedger(led), WithApproval(app))
	return uc, repo, led, app
}

func TestStraightLineWithResidualValueUserExample(t *testing.T) {
	uc, _, _, _ := newTestUCWithApproval(false)
	ctx := actorCtx("Akuntan", "acc@divine.id")

	rv := 50_000_000.0
	created, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:     "MCH-EX-01",
		Name:          "Mesin Produksi",
		Category:      "Machinery & Equipment",
		PurchaseDate:  monthsAgo(0),
		PurchasePrice: 500_000_000,
		CommercialBook: &DepreciationBookInputDTO{
			DepreciationMethod:    domain.MethodStraightLine,
			UsefulLifeYears:       10,
			ResidualValue:         &rv,
			ResidualValueBasis:    domain.ResidualBasisEstimatedResale,
			DepreciationFrequency: domain.FrequencyMonthly,
		},
	})
	if err != nil {
		t.Fatalf("CreateAsset failed: %v", err)
	}
	comm := created.Books[domain.BookTypeCommercial]
	if comm.DepreciableBase != 450_000_000 {
		t.Fatalf("expected depreciable base 450,000,000, got %v", comm.DepreciableBase)
	}
	if comm.MonthlyDepreciation != 3_750_000 {
		t.Fatalf("expected monthly depreciation 3,750,000, got %v", comm.MonthlyDepreciation)
	}

	res, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, time.Now().Format("2006-01"), false)
	if err != nil || res.PostedCount != 1 || res.TotalAmount != 3_750_000 {
		t.Fatalf("unexpected post result: %+v err=%v", res, err)
	}
}

func TestResidualValueFloorGuard(t *testing.T) {
	uc, _, _, _ := newTestUCWithApproval(false)
	ctx := actorCtx("Akuntan", "acc@divine.id")

	rv := 2000.0
	created, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:     "FLR-01",
		Name:          "Laptop Uji",
		Category:      "IT & Computers",
		PurchaseDate:  monthsAgo(14),
		PurchasePrice: 14000,
		CommercialBook: &DepreciationBookInputDTO{
			UsefulLifeYears:       1, // 12 months * 1000/month = 12000 depreciable
			ResidualValue:         &rv,
			ResidualValueBasis:    domain.ResidualBasisMarketValue,
			DepreciationFrequency: domain.FrequencyMonthly,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	period := time.Now().Format("2006-01")
	res, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, period, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.PostedCount != 12 || res.TotalAmount != 12000 {
		t.Fatalf("expected 12 months totaling 12000, got %+v", res)
	}

	got, err := uc.GetAssetByID(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CurrentBookValue != 2000 || got.AccumulatedDepreciation != 12000 {
		t.Fatalf("expected bookValue=2000 (residual), accum=12000, got bv=%v accum=%v", got.CurrentBookValue, got.AccumulatedDepreciation)
	}
}

func TestProspectiveReassessmentPreservesHistoryAndAutoApproves(t *testing.T) {
	uc, repo, _, _ := newTestUCWithApproval(false)
	ctx := actorCtx("Finance", "fin@divine.id")

	rv := 0.0
	created, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:     "RAS-01",
		Name:          "Mesin Press",
		Category:      "Machinery & Equipment",
		PurchaseDate:  monthsAgo(6),
		PurchasePrice: 12000,
		CommercialBook: &DepreciationBookInputDTO{
			UsefulLifeMonths:      12,
			ResidualValue:         &rv,
			DepreciationFrequency: domain.FrequencyMonthly,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Post first 6 months (monthsAgo(6) .. monthsAgo(1)) -> 6 * 1000 = 6000
	lastMonth := time.Now().AddDate(0, -1, 0).Format("2006-01")
	res, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, lastMonth, true)
	if err != nil || res.PostedCount != 6 || res.TotalAmount != 6000 {
		t.Fatalf("expected 6 months posted (6000), got %+v err=%v", res, err)
	}

	// Reassess effective current month: new residual = 3000 -> NBV=6000, rem=6 months -> (6000-3000)/6 = 500/month
	newRV := 3000.0
	effDate := time.Now().Format("2006-01-02")
	re, err := uc.CreateReassessment(ctx, created.ID, CreateReassessmentDTO{
		BookType:              domain.BookTypeCommercial,
		EffectiveDate:         effDate,
		NewResidualValue:      &newRV,
		NewResidualValueBasis: domain.ResidualBasisTechnicalEstimation,
		Reason:                "Re-estimasi nilai bekas mesin berdasarkan evaluasi tim engineering",
		SubmitNow:             true,
	})
	if err != nil {
		t.Fatalf("CreateReassessment failed: %v", err)
	}
	if re.Status != domain.ReassessmentStatusApproved || !re.AutoApproved {
		t.Fatalf("expected auto-approved reassessment, got status=%s auto=%v", re.Status, re.AutoApproved)
	}
	if re.NBVAtEffectiveDate != 6000 || re.NewPeriodicDepreciation != 500 || re.RemainingMonths != 6 {
		t.Fatalf("unexpected simulation numbers: %+v", re)
	}

	// Post current month -> must be 500, and old 6 postings must still be 1000 each
	curMonth := time.Now().Format("2006-01")
	res2, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, curMonth, false)
	if err != nil || res2.PostedCount != 1 || res2.TotalAmount != 500 {
		t.Fatalf("expected 500 for current month, got %+v err=%v", res2, err)
	}

	historical := 0
	for _, p := range repo.postings {
		if p.Period < curMonth {
			if p.Amount != 1000 {
				t.Fatalf("historical posting mutated: %+v", p)
			}
			historical++
		}
	}
	if historical != 6 {
		t.Fatalf("expected 6 untouched historical postings, got %d", historical)
	}

	logs, err := uc.ListAssetAuditLogs(ctx, created.ID)
	if err != nil || len(logs) < 3 {
		t.Fatalf("expected audit logs for creation and reassessment, got %d err=%v", len(logs), err)
	}
}

func TestReassessmentRejectsEffectiveDateOnPostedPeriod(t *testing.T) {
	uc, _, _, _ := newTestUCWithApproval(false)
	ctx := actorCtx("Finance", "fin@divine.id")

	created, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:       "VAL-01",
		Name:            "Server",
		Category:        "IT & Computers",
		PurchaseDate:    monthsAgo(2),
		PurchasePrice:   12000,
		UsefulLifeYears: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	lastMonth := time.Now().AddDate(0, -1, 0).Format("2006-01")
	if _, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, lastMonth, true); err != nil {
		t.Fatal(err)
	}

	newRV := 1000.0
	if _, err := uc.CreateReassessment(ctx, created.ID, CreateReassessmentDTO{
		BookType:         domain.BookTypeCommercial,
		EffectiveDate:    monthsAgo(1),
		NewResidualValue: &newRV,
		Reason:           "Mencoba tanggal efektif di bulan yang sudah diposting",
	}); err == nil {
		t.Fatal("reassessment with effective date on already-posted month must fail")
	}
}

func TestReassessmentPauseWhenNBVAtOrBelowNewResidual(t *testing.T) {
	uc, _, _, _ := newTestUCWithApproval(false)
	ctx := actorCtx("Finance", "fin@divine.id")

	created, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:       "PAU-01",
		Name:            "Mesin CNC",
		Category:        "Machinery & Equipment",
		PurchaseDate:    monthsAgo(6),
		PurchasePrice:   12000,
		UsefulLifeYears: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	lastMonth := time.Now().AddDate(0, -1, 0).Format("2006-01")
	if _, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, lastMonth, true); err != nil {
		t.Fatal(err)
	}

	// NBV = 6000; new residual = 7000 (>= NBV) -> pause depreciation (0)
	newRV := 7000.0
	re, err := uc.CreateReassessment(ctx, created.ID, CreateReassessmentDTO{
		BookType:         domain.BookTypeCommercial,
		EffectiveDate:    time.Now().Format("2006-01-02"),
		NewResidualValue: &newRV,
		Reason:           "Harga pasar bekas mesin naik melebihi nilai buku tercatat",
		SubmitNow:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if re.NewPeriodicDepreciation != 0 {
		t.Fatalf("expected paused periodic depreciation 0, got %v", re.NewPeriodicDepreciation)
	}
	res, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, time.Now().Format("2006-01"), false)
	if err != nil || res.PostedCount != 0 {
		t.Fatalf("expected no posting when paused by residual floor, got %+v err=%v", res, err)
	}
}

func TestReassessmentWithActiveWorkflowCallback(t *testing.T) {
	uc, repo, _, _ := newTestUCWithApproval(true)
	ctx := actorCtx("Staff Asset", "staff@divine.id")

	created, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:       "WF-01",
		Name:            "Forklift",
		Category:        "Vehicles",
		PurchaseDate:    monthsAgo(2),
		PurchasePrice:   24000,
		UsefulLifeYears: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	newRV := 4000.0
	re, err := uc.CreateReassessment(ctx, created.ID, CreateReassessmentDTO{
		BookType:         domain.BookTypeCommercial,
		EffectiveDate:    time.Now().Format("2006-01-02"),
		NewResidualValue: &newRV,
		Reason:           "Penyesuaian nilai residu forklift sesuai hasil inspeksi pasar",
		SubmitNow:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if re.Status != domain.ReassessmentStatusPendingApproval {
		t.Fatalf("expected pending_approval when workflow exists, got %s", re.Status)
	}

	// Simulate rejection via callback
	cb := NewAssetReassessmentApprovalCallback(uc).(approvalApp.RejectWithReasonCallback)
	if err := cb.OnRejectedWithReason(ctx, re.ID, "Dokumen penilaian belum dilampirkan", "CFO"); err != nil {
		t.Fatal(err)
	}
	book, _ := repo.GetBook(ctx, created.ID, domain.BookTypeCommercial)
	if book.ResidualValue != 0 {
		t.Fatalf("rejected reassessment must not mutate book residual value, got %v", book.ResidualValue)
	}

	// Create second reassessment and approve via callback
	re2, err := uc.CreateReassessment(ctx, created.ID, CreateReassessmentDTO{
		BookType:         domain.BookTypeCommercial,
		EffectiveDate:    time.Now().Format("2006-01-02"),
		NewResidualValue: &newRV,
		Reason:           "Pengajuan ulang lengkap dengan dokumen appraisal resmi",
		SubmitNow:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	cbApprove := NewAssetReassessmentApprovalCallback(uc).(approvalApp.ApproveWithActorCallback)
	if err := cbApprove.OnApprovedWithActor(ctx, re2.ID, "CFO", "Disetujui"); err != nil {
		t.Fatal(err)
	}
	book, _ = repo.GetBook(ctx, created.ID, domain.BookTypeCommercial)
	if book.ResidualValue != 4000 {
		t.Fatalf("approved reassessment must update book residual value to 4000, got %v", book.ResidualValue)
	}
}

func TestUpdateAssetLocksParametersAfterPosting(t *testing.T) {
	uc, _, _, _ := newTestUCWithApproval(false)
	ctx := actorCtx("Admin", "admin@divine.id")

	created, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:       "LCK-01",
		Name:            "Printer Industri",
		Category:        "Machinery & Equipment",
		PurchaseDate:    monthsAgo(1),
		PurchasePrice:   12000,
		UsefulLifeYears: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, monthsAgo(1)[:7], false); err != nil {
		t.Fatal(err)
	}

	// Attempting to change residualValue directly must be rejected.
	newRV := 1000.0
	if _, err := uc.UpdateAsset(ctx, created.ID, UpdateAssetDTO{ResidualValue: &newRV}); err == nil {
		t.Fatal("editing residual value after posting via UpdateAsset must fail")
	}

	// Administrative fields like Name & Location still succeed.
	updated, err := uc.UpdateAsset(ctx, created.ID, UpdateAssetDTO{Name: "Printer Industri Rev 2", Location: "Gudang B"})
	if err != nil || updated.Name != "Printer Industri Rev 2" {
		t.Fatalf("administrative update failed: %+v err=%v", updated, err)
	}
}

func TestCommercialAndFiscalBooksIndependent(t *testing.T) {
	uc, _, led, _ := newTestUCWithApproval(false)
	ctx := actorCtx("Tax", "tax@divine.id")

	commRV := 50_000_000.0
	fiscRV := 0.0
	_, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:     "DUAL-01",
		Name:          "Mesin Dual Book",
		Category:      "Machinery & Equipment",
		PurchaseDate:  monthsAgo(0),
		PurchasePrice: 500_000_000,
		CommercialBook: &DepreciationBookInputDTO{
			UsefulLifeYears:       10,
			ResidualValue:         &commRV,
			ResidualValueBasis:    domain.ResidualBasisEstimatedResale,
			DepreciationFrequency: domain.FrequencyMonthly,
		},
		FiscalBook: &DepreciationBookInputDTO{
			UsefulLifeYears:       8,
			ResidualValue:         &fiscRV,
			ResidualValueBasis:    domain.ResidualBasisZeroValue,
			DepreciationFrequency: domain.FrequencyMonthly,
			FiscalGroup:           "kel_2",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	period := time.Now().Format("2006-01")
	if _, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, period, false); err != nil {
		t.Fatal(err)
	}
	docsAfterComm := len(led.docs)

	fiscRes, err := uc.PostDepreciationForBook(ctx, domain.BookTypeFiscal, period, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(led.docs) != docsAfterComm {
		t.Fatal("fiscal depreciation must NOT post to GL")
	}
	if math.Abs(fiscRes.TotalAmount-round2(500_000_000.0/96.0)) > 0.02 {
		t.Fatalf("unexpected fiscal amount: %v", fiscRes.TotalAmount)
	}

	comp, err := uc.DepreciationComparisonReport(ctx, period)
	if err != nil || len(comp.Lines) != 1 {
		t.Fatalf("comparison report failed: %+v err=%v", comp, err)
	}
	line := comp.Lines[0]
	expectedDiff := round2(3_750_000 - round2(500_000_000.0/96.0))
	if math.Abs(line.PeriodDifference-expectedDiff) > 0.02 {
		t.Fatalf("expected period diff %v, got %v", expectedDiff, line.PeriodDifference)
	}
}

func TestQuarterlyAndAnnualFrequencies(t *testing.T) {
	uc, _, _, _ := newTestUCWithApproval(false)
	ctx := actorCtx("Acc", "acc@divine.id")

	// Start in Jan 2025 -> Q1 ends 2025-03 (3 months * 1000 = 3000); Feb 2025 is not a quarter end.
	rv := 0.0
	_, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:     "QTR-01",
		Name:          "Peralatan Kuartal",
		Category:      "Furniture & Office",
		PurchaseDate:  "2025-01-10",
		PurchasePrice: 12000,
		CommercialBook: &DepreciationBookInputDTO{
			UsefulLifeYears:       1,
			ResidualValue:         &rv,
			DepreciationFrequency: domain.FrequencyQuarterly,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	resFeb, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, "2025-02", false)
	if err != nil || resFeb.PostedCount != 0 {
		t.Fatalf("2025-02 must not post for quarterly frequency: %+v err=%v", resFeb, err)
	}
	resMar, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, "2025-03", false)
	if err != nil || resMar.PostedCount != 1 || resMar.TotalAmount != 3000 {
		t.Fatalf("2025-03 must post 3000 for Q1, got %+v err=%v", resMar, err)
	}
}

func TestDisposeAssetWithResidualValue(t *testing.T) {
	uc, _, led, _ := newTestUCWithApproval(false)
	ctx := actorCtx("Acc", "acc@divine.id")

	rv := 2000.0
	created, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:     "DSP-01",
		Name:          "Mesin Tua",
		Category:      "Machinery & Equipment",
		PurchaseDate:  monthsAgo(14),
		PurchasePrice: 14000,
		FundingSource: "cash",
		CommercialBook: &DepreciationBookInputDTO{
			UsefulLifeYears:       1,
			ResidualValue:         &rv,
			DepreciationFrequency: domain.FrequencyMonthly,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Post all 12 months (accumulated 12000, book value = residual 2000)
	if _, err := uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, time.Now().Format("2006-01"), true); err != nil {
		t.Fatal(err)
	}

	// Dispose for 2500 -> gain = 500
	disp, err := uc.DisposeAsset(ctx, created.ID, DisposeAssetDTO{Proceeds: 2500})
	if err != nil {
		t.Fatalf("DisposeAsset with residual value failed: %v", err)
	}
	if disp.Status != "Disposed" || disp.DisposalGainLoss != 500 {
		t.Fatalf("unexpected disposal result: %+v", disp)
	}
	lines := led.docs["asset-disposal:"+created.ID.String()]
	dr, cr := sumLines(lines)
	if math.Abs(dr-cr) > 0.001 {
		t.Fatalf("unbalanced disposal journal: dr=%v cr=%v", dr, cr)
	}
}

func TestUpdateDraftReassessmentAndRejectNonDraft(t *testing.T) {
	uc, _, _, _ := newTestUCWithApproval(false)
	ctx := actorCtx("Acc", "acc@divine.id")

	created, err := uc.CreateAsset(ctx, CreateAssetDTO{
		AssetCode:       "EDT-01",
		Name:            "Mesin Edit",
		Category:        "Machinery & Equipment",
		PurchaseDate:    monthsAgo(2),
		PurchasePrice:   12000,
		UsefulLifeYears: 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	rv1 := 1200.0
	draft, err := uc.CreateReassessment(ctx, created.ID, CreateReassessmentDTO{
		BookType:         domain.BookTypeCommercial,
		EffectiveDate:    time.Now().Format("2006-01-02"),
		NewResidualValue: &rv1,
		Reason:           "Draft awal penilaian ulang nilai residu",
		SubmitNow:        false,
	})
	if err != nil || draft.Status != domain.ReassessmentStatusDraft {
		t.Fatalf("expected draft reassessment, got %+v err=%v", draft, err)
	}

	rv2 := 2400.0
	updated, err := uc.UpdateReassessment(ctx, draft.ID, CreateReassessmentDTO{
		EffectiveDate:         time.Now().Format("2006-01-02"),
		NewResidualValue:      &rv2,
		NewResidualValueBasis: domain.ResidualBasisMarketValue,
		Reason:                "Revisi draft nilai residu sesuai harga pasar terkini",
		SubmitNow:             true,
	})
	if err != nil {
		t.Fatalf("UpdateReassessment failed: %v", err)
	}
	if updated.NewResidualValue != 2400 || updated.Status != domain.ReassessmentStatusApproved {
		t.Fatalf("unexpected updated reassessment: %+v", updated)
	}

	if _, err := uc.UpdateReassessment(ctx, draft.ID, CreateReassessmentDTO{
		EffectiveDate:    time.Now().Format("2006-01-02"),
		NewResidualValue: &rv1,
		Reason:           "Mencoba mengedit reassessment yang sudah disetujui",
	}); err == nil {
		t.Fatal("editing an approved reassessment must be rejected")
	}
}
