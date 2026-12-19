package application

import (
	"context"
	"errors"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/manufacturing/domain"
	"github.com/google/uuid"
)

type stubQCGateReader struct {
	ssoErr        error
	inspectionErr error
	releaseErr    error
}

func (s *stubQCGateReader) CheckPreOpSanitationForDate(_ context.Context, _ string) error {
	return s.ssoErr
}
func (s *stubQCGateReader) VerifyInspectionPassed(_ context.Context, _ uuid.UUID) error {
	return s.inspectionErr
}
func (s *stubQCGateReader) CheckBatchReleaseGates(_ context.Context, _ string, _ *uuid.UUID) error {
	return s.releaseErr
}

func TestQCGatekeepers_SSO_Inspection_Release_LST_LHO(t *testing.T) {
	ctx := context.Background()

	t.Run("ReleaseOrder blocked when SSO not approved", func(t *testing.T) {
		f := newFixture(t)
		f.uc.qcGateReader = &stubQCGateReader{ssoErr: errors.New("SSO belum approved")}
		ord := f.newOrder(t, 5, "")
		if _, err := f.uc.ReleaseOrder(ctx, ord.ID); err == nil {
			t.Fatal("expected ReleaseOrder to fail when SSO gate returns error")
		}
	})

	t.Run("SetStepQCPass blocked when inspection not passed", func(t *testing.T) {
		f := newFixture(t)
		f.uc.qcGateReader = &stubQCGateReader{inspectionErr: errors.New("Inspeksi belum passed")}
		ord := f.newOrder(t, 5, "")
		if _, err := f.uc.SetStepQCPass(ctx, ord.ID, ord.Steps[2].ID, uuid.New(), true); err == nil {
			t.Fatal("expected SetStepQCPass to fail when inspection gate rejects")
		}
	})

	t.Run("CompleteBatch blocked when release gate fails", func(t *testing.T) {
		f := newFixture(t)
		f.uc.qcGateReader = &stubQCGateReader{releaseErr: errors.New("VMD/PJD belum lolos")}
		ord := f.newOrder(t, 5, "")
		if _, err := f.uc.ReleaseOrder(ctx, ord.ID); err != nil {
			t.Fatalf("unexpected release err: %v", err)
		}
		_ = f.log(t, ord, 0, 5)
		_ = f.log(t, ord, 1, 5)
		_ = f.log(t, ord, 2, 5)
		if _, err := f.uc.CompleteBatch(ctx, ord.ID, CompleteBatchDTO{QuantityCompleted: 2}); err == nil {
			t.Fatal("expected CompleteBatch to fail when release gate blocks")
		}
	})

	t.Run("AcceptLSTByWarehouse blocked when status is not verified_qc", func(t *testing.T) {
		repo := newLhpLstMockRepo()
		uc := &manufacturingUseCase{repo: repo}
		lst, err := uc.CreateLST(ctx, CreateLSTInput{
			HandoverDate: "2026-12-03",
			HandedOverBy: "Produksi",
			Items:        []CreateLSTItemInput{{ItemName: "Gula Semut", BatchNo: "B-1", UnitKg: 25, QuantityPcs: 1}},
		})
		if err != nil {
			t.Fatalf("CreateLST error: %v", err)
		}
		if _, err := uc.AcceptLSTByWarehouse(ctx, lst.ID, "Gudang"); err == nil {
			t.Fatal("expected AcceptLSTByWarehouse to block unverified draft LST")
		}
	})

	t.Run("LHO moisture > 2.0 percent rejected", func(t *testing.T) {
		f := newFixture(t)
		_, err := f.uc.CreateOvenLog(ctx, CreateOvenLogDTO{
			Date:         "2026-12-03",
			OvenNumber:   "Oven 01",
			OperatorName: "Sajiman",
			Shift:        "Pagi",
			Cycles: []OvenCycleLineDTO{
				{
					CycleNumber:     1,
					TimeIn:          "08:00",
					TimeOut:         "10:00",
					Temperature:     100,
					MoistureContent: 2.3,
				},
			},
		})
		if err == nil {
			t.Fatal("expected CreateOvenLog to reject cycle moisture > 2.0%")
		}
	})
}

var _ domain.OvenProductionLog
