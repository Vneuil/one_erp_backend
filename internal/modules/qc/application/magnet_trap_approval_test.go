package application

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	approvalDomain "github.com/divinecoid/one-backend/internal/modules/approval/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type memApprovalRepo struct {
	approvalDomain.ApprovalRepository
	workflows map[uuid.UUID]*approvalDomain.ApprovalWorkflow
	requests  map[uuid.UUID]*approvalDomain.ApprovalRequest
}

func newMemApprovalRepo() *memApprovalRepo {
	return &memApprovalRepo{
		workflows: make(map[uuid.UUID]*approvalDomain.ApprovalWorkflow),
		requests:  make(map[uuid.UUID]*approvalDomain.ApprovalRequest),
	}
}

func (m *memApprovalRepo) CreateWorkflow(ctx context.Context, w *approvalDomain.ApprovalWorkflow) error {
	if w.ID == uuid.Nil {
		w.ID = uuid.New()
	}
	w.CreatedAt = time.Now()
	m.workflows[w.ID] = w
	return nil
}

func (m *memApprovalRepo) GetWorkflowByID(ctx context.Context, id uuid.UUID) (*approvalDomain.ApprovalWorkflow, error) {
	return m.workflows[id], nil
}

func (m *memApprovalRepo) ListWorkflows(ctx context.Context, documentType string) ([]approvalDomain.ApprovalWorkflow, error) {
	var out []approvalDomain.ApprovalWorkflow
	for _, w := range m.workflows {
		if documentType == "" || w.DocumentType == documentType {
			out = append(out, *w)
		}
	}
	return out, nil
}

func (m *memApprovalRepo) ListMatchingWorkflows(ctx context.Context, documentType string, amount float64) ([]approvalDomain.ApprovalWorkflow, error) {
	var out []approvalDomain.ApprovalWorkflow
	for _, w := range m.workflows {
		if w.DocumentType == documentType && w.IsActive && w.MinAmount <= amount && (w.MaxAmount == nil || *w.MaxAmount >= amount) {
			out = append(out, *w)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].MinAmount > out[j].MinAmount
	})
	return out, nil
}

func (m *memApprovalRepo) CreateRequest(ctx context.Context, req *approvalDomain.ApprovalRequest) error {
	if req.ID == uuid.Nil {
		req.ID = uuid.New()
	}
	req.CreatedAt = time.Now()
	for i := range req.Steps {
		if req.Steps[i].ID == uuid.Nil {
			req.Steps[i].ID = uuid.New()
		}
		req.Steps[i].RequestID = req.ID
	}
	m.requests[req.ID] = req
	return nil
}

func (m *memApprovalRepo) GetRequestByID(ctx context.Context, id uuid.UUID) (*approvalDomain.ApprovalRequest, error) {
	return m.requests[id], nil
}

func (m *memApprovalRepo) GetActiveRequestForDocument(ctx context.Context, documentType string, documentID uuid.UUID) (*approvalDomain.ApprovalRequest, error) {
	var latest *approvalDomain.ApprovalRequest
	for _, r := range m.requests {
		if r.DocumentType == documentType && r.DocumentID == documentID {
			if latest == nil || !r.CreatedAt.Before(latest.CreatedAt) {
				latest = r
			}
		}
	}
	return latest, nil
}

func (m *memApprovalRepo) UpdateRequest(ctx context.Context, r *approvalDomain.ApprovalRequest) error {
	m.requests[r.ID] = r
	return nil
}

func (m *memApprovalRepo) UpdateStep(ctx context.Context, s *approvalDomain.ApprovalStep) error {
	if r, ok := m.requests[s.RequestID]; ok {
		for i := range r.Steps {
			if r.Steps[i].ID == s.ID {
				r.Steps[i] = *s
			}
		}
	}
	return nil
}

func newTestQCWithApproval() (QCUseCase, *mockSievingOvenRepo, approvalApp.ApprovalUseCase) {
	repo := newMockSievingOvenRepo()
	appRepo := newMemApprovalRepo()
	appUC := approvalApp.NewApprovalUseCase(appRepo)
	qcUC := NewQCUseCase(repo, WithApprovalUseCase(appUC))
	appUC.RegisterCallback(MagnetTrapLogDocumentType, NewMagnetTrapLogApprovalCallback(qcUC))
	appUC.RegisterCallback(MagnetTrapMonthlyDocumentType, NewMagnetTrapMonthlyApprovalCallback(qcUC))
	return qcUC, repo, appUC
}

func TestMagnetTrap_DynamicParameterThreshold(t *testing.T) {
	repo := newMockSievingOvenRepo()
	// Replace CMT threshold with 850 mT dynamically (no hardcoded 700 in production code)
	for k, p := range repo.parameters {
		if p.ProcessCode == "CMT" {
			v := 850.0
			repo.parameters[k].MinValue = &v
		}
	}
	uc := NewQCUseCase(repo)
	ctx := actor.WithName(context.Background(), "Budi Operator")

	log1, err := uc.CreateMagnetTrapLog(ctx, CreateMagnetTrapLogDTO{
		MachineNo:   "Mesin Ayak 01",
		CheckDate:   "2026-12-05",
		Room:        "Ayak Mentah",
		GaussPoints: []float64{800, 820, 810}, // >= 700, but < 850!
	})
	if err != nil {
		t.Fatalf("CreateMagnetTrapLog failed: %v", err)
	}
	if log1.MinGaussThreshold != 850 {
		t.Fatalf("expected snapshot MinGaussThreshold=850, got %v", log1.MinGaussThreshold)
	}
	if log1.IsPowerSufficient {
		t.Fatalf("expected IsPowerSufficient=false when points < dynamic 850 mT")
	}
	if log1.OverallStatus != "warning" {
		t.Fatalf("expected warning status, got %s", log1.OverallStatus)
	}
}

func TestMagnetTrap_DailyAndMonthlyHierarkiApprovalFlow(t *testing.T) {
	qcUC, _, appUC := newTestQCWithApproval()

	roleOperatorID := uuid.New()
	roleQCStaffID := uuid.New()
	roleQAStaffID := uuid.New()
	roleSupervisorID := uuid.New()

	operatorCtx := actor.WithRoleID(
		actor.WithEmail(actor.WithName(actor.WithRoles(context.Background(), []string{"Operator"}), "Budi Operator"), "op@example.com"),
		roleOperatorID,
	)
	qcStaffCtx := actor.WithRoleID(
		actor.WithEmail(actor.WithName(actor.WithRoles(context.Background(), []string{"QC Staff"}), "Siti QC"), "qc@example.com"),
		roleQCStaffID,
	)
	qaStaffCtx := actor.WithRoleID(
		actor.WithEmail(actor.WithName(actor.WithRoles(context.Background(), []string{"QA Staff"}), "Dina QA"), "qa@example.com"),
		roleQAStaffID,
	)
	supervisorCtx := actor.WithRoleID(
		actor.WithEmail(actor.WithName(actor.WithRoles(context.Background(), []string{"QC & QA Supervisor"}), "Andi Supervisor"), "sup@example.com"),
		roleSupervisorID,
	)

	// Configure dynamic workflows in Hierarki Approval:
	// Daily CMT -> Level 1: QC Staff
	if _, err := appUC.CreateWorkflow(context.Background(), approvalApp.CreateWorkflowDTO{
		DocumentType: MagnetTrapLogDocumentType,
		Name:         "Monitoring Kekuatan Magnet",
		Levels: []approvalApp.WorkflowLevelDTO{
			{LevelOrder: 1, ApproverRoleID: &roleQCStaffID, ApproverRole: "QC Staff", StepName: "Monitoring QC"},
		},
	}); err != nil {
		t.Fatalf("CreateWorkflow daily failed: %v", err)
	}

	// Monthly Verification -> Dynamic 2-level workflow (QA Staff -> QC & QA Supervisor) proving zero hardcoding!
	if _, err := appUC.CreateWorkflow(context.Background(), approvalApp.CreateWorkflowDTO{
		DocumentType: MagnetTrapMonthlyDocumentType,
		Name:         "Verifikasi Bulanan Magnet Trap",
		Levels: []approvalApp.WorkflowLevelDTO{
			{LevelOrder: 1, ApproverRoleID: &roleQAStaffID, ApproverRole: "QA Staff", StepName: "Review QA"},
			{LevelOrder: 2, ApproverRoleID: &roleSupervisorID, ApproverRole: "QC & QA Supervisor", StepName: "Verifikasi Supervisor"},
		},
	}); err != nil {
		t.Fatalf("CreateWorkflow monthly failed: %v", err)
	}

	// 1. Operator creates 2 CMT logs
	log1, err := qcUC.CreateMagnetTrapLog(operatorCtx, CreateMagnetTrapLogDTO{
		MachineNo:   "Mesin Ayak 01",
		CheckDate:   "2026-12-01",
		Room:        "Ayak Mentah",
		GaussPoints: []float64{720, 730, 740},
	})
	if err != nil {
		t.Fatalf("create log1 failed: %v", err)
	}
	log2, err := qcUC.CreateMagnetTrapLog(operatorCtx, CreateMagnetTrapLogDTO{
		MachineNo:   "Mesin Ayak 02",
		CheckDate:   "2026-12-02",
		Room:        "Ayak Matang",
		GaussPoints: []float64{750, 760},
	})
	if err != nil {
		t.Fatalf("create log2 failed: %v", err)
	}

	// Manual /post must be blocked while active workflow exists
	if _, err := qcUC.PostQCDocument(supervisorCtx, "cmt", log1.ID); err == nil {
		t.Fatalf("expected PostQCDocument('cmt') to be blocked when Hierarki Approval workflow is active")
	} else if appErr, ok := err.(*apperrors.AppError); !ok || appErr.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on manual post, got %v", err)
	}

	// 2. Operator submits log1
	sub1, err := qcUC.SubmitMagnetTrapLog(operatorCtx, log1.ID)
	if err != nil || sub1.ApprovalStatus != "pending_approval" {
		t.Fatalf("expected pending_approval after submit, got %+v (err=%v)", sub1, err)
	}

	// Negative: Operator cannot self-approve
	if _, err := qcUC.ApproveMagnetTrapLog(operatorCtx, log1.ID, ApproveMagnetTrapLogDTO{}); err == nil {
		t.Fatalf("expected Operator self-approval to fail")
	}
	// Negative: QA Staff is not the configured Level 1 approver for daily CMT
	if _, err := qcUC.ApproveMagnetTrapLog(qaStaffCtx, log1.ID, ApproveMagnetTrapLogDTO{}); err == nil {
		t.Fatalf("expected non-configured role (QA Staff) to be forbidden on daily CMT")
	}

	// QC Staff rejects log1 -> Operator edits -> resubmits -> QC Staff approves
	rej1, err := qcUC.RejectMagnetTrapLog(qcStaffCtx, log1.ID, RejectQCApprovalDTO{Comments: "Titik 3 kurang jelas"})
	if err != nil || rej1.ApprovalStatus != "rejected" {
		t.Fatalf("expected rejected status, got %+v (err=%v)", rej1, err)
	}
	if _, err := qcUC.UpdateMagnetTrapLog(operatorCtx, log1.ID, UpdateMagnetTrapLogDTO{Notes: "Sudah diukur ulang"}); err != nil {
		t.Fatalf("expected rejected log to be editable, got %v", err)
	}
	if _, err := qcUC.SubmitMagnetTrapLog(operatorCtx, log1.ID); err != nil {
		t.Fatalf("resubmit failed: %v", err)
	}
	app1, err := qcUC.ApproveMagnetTrapLog(qcStaffCtx, log1.ID, ApproveMagnetTrapLogDTO{Comments: "Terpantau baik"})
	if err != nil || app1.ApprovalStatus != "approved" || app1.Log.QCName != "Siti QC" || app1.Log.DocumentStatus != types.DocStatusPosted {
		t.Fatalf("expected log1 approved & posted by Siti QC, got %+v (err=%v)", app1, err)
	}

	// Leave log2 in draft intentionally to test Hybrid Option A -> Warning -> Option B!
	// 3. Create flexible monthly verification across ALL rooms for 2026-12
	monthlyDetail, err := qcUC.CreateMagnetTrapMonthlyVerification(qcStaffCtx, CreateMagnetTrapMonthlyDTO{
		CheckMonth: "2026-12",
		Room:       "", // All rooms combined
		Notes:      "Rekap akhir bulan Desember",
	})
	if err != nil {
		t.Fatalf("CreateMagnetTrapMonthlyVerification failed: %v", err)
	}
	vID := monthlyDetail.Verification.ID

	// Step A: Submit with allowIncompleteLogs=false -> returns Warning Confirmation
	resWarn, err := qcUC.SubmitMagnetTrapMonthlyVerification(qcStaffCtx, vID, SubmitMagnetTrapMonthlyDTO{AllowIncompleteLogs: false})
	if err != nil {
		t.Fatalf("SubmitMagnetTrapMonthlyVerification (Option A check) failed: %v", err)
	}
	if !resWarn.RequiresConfirmation || resWarn.UnmonitoredCount != 1 || resWarn.MonitoredCount != 1 {
		t.Fatalf("expected RequiresConfirmation=true with 1 unmonitored and 1 monitored, got %+v", resWarn)
	}
	if len(resWarn.UnmonitoredLogs) != 1 || resWarn.UnmonitoredLogs[0].ID != log2.ID {
		t.Fatalf("expected log2 in UnmonitoredLogs, got %+v", resWarn.UnmonitoredLogs)
	}

	// Step B: User confirms "Tetap Lanjutkan" -> AllowIncompleteLogs=true
	resGo, err := qcUC.SubmitMagnetTrapMonthlyVerification(qcStaffCtx, vID, SubmitMagnetTrapMonthlyDTO{AllowIncompleteLogs: true})
	if err != nil {
		t.Fatalf("SubmitMagnetTrapMonthlyVerification (Option B proceed) failed: %v", err)
	}
	if resGo.RequiresConfirmation || resGo.Verification.ApprovalStatus != "pending_approval" {
		t.Fatalf("expected pending_approval after Option B confirm, got %+v", resGo)
	}
	if !resGo.Verification.SubmittedWithWarning || resGo.Verification.UnmonitoredCount != 1 {
		t.Fatalf("expected SubmittedWithWarning=true & UnmonitoredCount=1, got %+v", resGo.Verification)
	}

	// 4. Level 1 Monthly: QA Staff approves
	step1Detail, err := qcUC.ApproveMagnetTrapMonthlyVerification(qaStaffCtx, vID, ApproveMagnetTrapMonthlyDTO{Comments: "Data QA lengkap"})
	if err != nil {
		t.Fatalf("Level 1 QA Staff approve monthly failed: %v", err)
	}
	if step1Detail.Verification.ApprovalStatus != "pending_approval" {
		t.Fatalf("expected still pending_approval after Level 1 of 2, got %s", step1Detail.Verification.ApprovalStatus)
	}

	// 5. Level 2 Monthly: QC & QA Supervisor verifies -> Final Approved & Posted + Bulk Stamp
	finalDetail, err := qcUC.ApproveMagnetTrapMonthlyVerification(supervisorCtx, vID, ApproveMagnetTrapMonthlyDTO{Comments: "Terverifikasi akhir bulan"})
	if err != nil {
		t.Fatalf("Level 2 Supervisor verify monthly failed: %v", err)
	}
	if finalDetail.Verification.ApprovalStatus != "approved" || finalDetail.Verification.VerifiedBy != "Andi Supervisor" || finalDetail.Verification.DocumentStatus != types.DocStatusPosted {
		t.Fatalf("expected approved & posted by Andi Supervisor, got %+v", finalDetail.Verification)
	}

	// Verify log1 got bulk-stamped with QAVerifiedBy/At while skipped log2 did NOT
	reloadedLog1, _ := qcUC.GetMagnetTrapLogByID(context.Background(), log1.ID)
	reloadedLog2, _ := qcUC.GetMagnetTrapLogByID(context.Background(), log2.ID)
	if reloadedLog1.QAVerifiedBy != "Andi Supervisor" || reloadedLog1.QAVerifiedAt == nil {
		t.Fatalf("expected log1 bulk stamped by Andi Supervisor, got %+v", reloadedLog1)
	}
	if reloadedLog2.QAVerifiedBy != "" {
		t.Fatalf("expected skipped log2 NOT to be stamped, got %+v", reloadedLog2)
	}

	// Verify period 2026-12 is now locked against creating new logs by non-admin
	if _, err := qcUC.CreateMagnetTrapLog(operatorCtx, CreateMagnetTrapLogDTO{
		MachineNo:   "Mesin Ayak 01",
		CheckDate:   "2026-12-31",
		Room:        "Ayak Mentah",
		GaussPoints: []float64{720},
	}); err == nil || !strings.Contains(err.Error(), "diverifikasi bulanan") {
		t.Fatalf("expected period lock error on 2026-12, got %v", err)
	}

	// An approved recap must not block a supplementary recap for the logs it skipped.
	suppDetail, err := qcUC.CreateMagnetTrapMonthlyVerification(qcStaffCtx, CreateMagnetTrapMonthlyDTO{
		CheckMonth: "2026-12",
		Room:       "",
	})
	if err != nil {
		t.Fatalf("expected supplementary recap to be allowed after approved recap, got %v", err)
	}
	if suppDetail.Verification.ID == vID || suppDetail.Verification.TotalLogs != 1 {
		t.Fatalf("expected new recap covering only the 1 uncovered log, got %+v", suppDetail.Verification)
	}
	if len(suppDetail.Logs) != 1 || suppDetail.Logs[0].ID != log2.ID {
		t.Fatalf("expected supplementary recap to contain only log2, got %+v", suppDetail.Logs)
	}

	// But an unfinished (draft) recap with overlapping scope still blocks another one.
	if _, err := qcUC.CreateMagnetTrapMonthlyVerification(qcStaffCtx, CreateMagnetTrapMonthlyDTO{CheckMonth: "2026-12"}); err == nil {
		t.Fatalf("expected draft supplementary recap to block another recap")
	} else if appErr, ok := err.(*apperrors.AppError); !ok || appErr.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict, got %v", err)
	}
}

func TestMagnetTrap_MonthlySubmitFailsWhenZeroMonitoredLogs(t *testing.T) {
	qcUC, _, _ := newTestQCWithApproval()
	operatorCtx := actor.WithName(context.Background(), "Budi")
	qcStaffCtx := actor.WithName(context.Background(), "Siti")

	if _, err := qcUC.CreateMagnetTrapLog(operatorCtx, CreateMagnetTrapLogDTO{
		MachineNo:   "Mesin Ayak 01",
		CheckDate:   "2026-11-05",
		Room:        "Ayak Mentah",
		GaussPoints: []float64{720},
	}); err != nil {
		t.Fatalf("create draft failed: %v", err)
	}

	detail, err := qcUC.CreateMagnetTrapMonthlyVerification(qcStaffCtx, CreateMagnetTrapMonthlyDTO{
		CheckMonth: "2026-11",
		Room:       "Ayak Mentah",
	})
	if err != nil {
		t.Fatalf("create monthly failed: %v", err)
	}

	// Even with AllowIncompleteLogs=true, cannot submit with 0 monitored logs
	if _, err := qcUC.SubmitMagnetTrapMonthlyVerification(qcStaffCtx, detail.Verification.ID, SubmitMagnetTrapMonthlyDTO{AllowIncompleteLogs: true}); err == nil {
		t.Fatalf("expected error when 0 monitored logs exist")
	}
}
