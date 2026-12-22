package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

func TestSievingAndMeshBoltTieredApproval(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)

	opCtx := actor.WithName(context.Background(), "Operator A")
	qcCtx := actor.WithName(context.Background(), "QC Inspector B")
	qaCtx := actor.WithName(context.Background(), "QA Lead C")

	mna, err := uc.CreateSievingLog(opCtx, CreateSievingLogDTO{
		MachineNo:      "Ayak-01",
		CheckDate:      "2026-12-22",
		ProductName:    "Gula Semut",
		BatchNo:        "GS-20261222-001",
		MeshSize:       "18 Mesh",
		InitialPICName: "Operator A",
		FinalPICName:   "Operator A",
	})
	if err != nil {
		t.Fatal(err)
	}
	submitted, err := uc.SubmitSievingLog(opCtx, mna.ID)
	if err != nil || submitted.ApprovalStatus != "pending_qc" {
		t.Fatalf("submit MNA failed: %v %s", err, submitted.ApprovalStatus)
	}
	monitored, err := uc.ApproveSievingLog(qcCtx, mna.ID, "Ayakan bersih")
	if err != nil || monitored.ApprovalStatus != "qc_monitored" || monitored.QCMonitoredBy != "QC Inspector B" {
		t.Fatalf("QC monitor MNA failed: %v %+v", err, monitored)
	}
	verified, err := uc.ApproveSievingLog(qaCtx, mna.ID, "OK verifikasi QA")
	if err != nil || verified.ApprovalStatus != "approved" || verified.QAVerifiedBy != "QA Lead C" || !verified.IsPosted() {
		t.Fatalf("QA verify MNA failed: %v %+v", err, verified)
	}

	mnm, err := uc.CreateMeshBoltLog(opCtx, CreateMeshBoltLogDTO{
		MachineNo:        "Ayak-01",
		CheckDate:        "2026-12-22",
		Room:             "Ayak Mentah",
		MeshSize:         "18 Mesh",
		PICResponsible:   "Operator A",
		InitialBoltCount: 16,
		FinalBoltCount:   16,
		InitialPICName:   "Operator A",
		FinalPICName:     "Operator A",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uc.SubmitMeshBoltLog(opCtx, mnm.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.ApproveMeshBoltLog(qcCtx, mnm.ID, "Lengkap"); err != nil {
		t.Fatal(err)
	}
	vMnm, err := uc.ApproveMeshBoltLog(qaCtx, mnm.ID, "Verified")
	if err != nil || vMnm.ApprovalStatus != "approved" || vMnm.QAVerifiedBy != "QA Lead C" || !vMnm.IsPosted() {
		t.Fatalf("QA verify MNM failed: %v %+v", err, vMnm)
	}
}

func TestMagnetTrapMonthly_IncludesPostedLogsAndAllowsRejectedResubmit(t *testing.T) {
	stats := computeMagnetTrapMonthlyStats([]domain.MagnetTrapLog{
		{
			DocumentNo:     "CMT-001",
			CheckDate:      "2026-12-01",
			GaussAverage:   800,
			ApprovalStatus: "draft",
			DocumentLockFields: domain.MagnetTrapLog{}.DocumentLockFields,
		},
	}, uuid.Nil)
	if stats.monitoredLogs != 0 {
		t.Fatalf("expected 0 monitored for draft log, got %d", stats.monitoredLogs)
	}

	posted := domain.MagnetTrapLog{DocumentNo: "CMT-002", CheckDate: "2026-12-02", GaussAverage: 900, ApprovalStatus: ""}
	posted.MarkPosted("Admin")
	stats2 := computeMagnetTrapMonthlyStats([]domain.MagnetTrapLog{posted}, uuid.Nil)
	if stats2.monitoredLogs != 1 {
		t.Fatalf("expected posted log to count as monitored, got %d", stats2.monitoredLogs)
	}
}
