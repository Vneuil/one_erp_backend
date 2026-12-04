package application

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
)

func TestQC_DraftPostAndLock(t *testing.T) {
	repo := newMockSievingOvenRepo()
	uc := NewQCUseCase(repo)

	staffCtx := actor.WithName(actor.WithRoles(context.Background(), []string{"staff"}), "Budi Operator")
	supervisorCtx := actor.WithName(actor.WithRoles(context.Background(), []string{"supervisor"}), "Sari Supervisor")
	adminCtx := actor.WithName(actor.WithRoles(context.Background(), []string{"admin"}), "Admin QA")
	ownerCtx := actor.WithName(actor.WithRoles(context.Background(), []string{"owner"}), "Pak Owner")

	// 1. Newly created document starts as draft
	created, err := uc.CreateMagnetTrapLog(staffCtx, CreateMagnetTrapLogDTO{
		MachineNo:      "Mesin Ayak 01",
		CheckDate:      "2026-12-04",
		Room:           "Ayak Mentah",
		PICResponsible: "Mandor Ayak",
		PICName:        "Budi Operator",
		GaussPoints:    []float64{710, 720, 730},
	})
	if err != nil {
		t.Fatalf("CreateMagnetTrapLog failed: %v", err)
	}
	if created.DocumentStatus != types.DocStatusDraft {
		t.Fatalf("expected DocumentStatus=%q, got %q", types.DocStatusDraft, created.DocumentStatus)
	}

	// 2. Staff can update while still draft
	updatedDraft, err := uc.UpdateMagnetTrapLog(staffCtx, created.ID, UpdateMagnetTrapLogDTO{
		Room: "Ayak Matang",
	})
	if err != nil {
		t.Fatalf("staff UpdateMagnetTrapLog while draft failed: %v", err)
	}
	if updatedDraft.Room != "Ayak Matang" {
		t.Errorf("expected Room=Ayak Matang, got %q", updatedDraft.Room)
	}

	// 3. Post transitions to posted and records PostedBy + PostedAt
	res, err := uc.PostQCDocument(supervisorCtx, "cmt", created.ID)
	if err != nil {
		t.Fatalf("PostQCDocument failed: %v", err)
	}
	posted, ok := res.(*domain.MagnetTrapLog)
	if !ok {
		t.Fatalf("expected *domain.MagnetTrapLog, got %T", res)
	}
	if posted.DocumentStatus != types.DocStatusPosted {
		t.Errorf("expected DocumentStatus=%q, got %q", types.DocStatusPosted, posted.DocumentStatus)
	}
	if posted.PostedBy != "Sari Supervisor" {
		t.Errorf("expected PostedBy=%q, got %q", "Sari Supervisor", posted.PostedBy)
	}
	if posted.PostedAt == nil {
		t.Errorf("expected PostedAt to be set")
	}

	// 4. Double-post returns 409 Conflict
	if _, err := uc.PostQCDocument(supervisorCtx, "cmt", created.ID); err == nil {
		t.Fatalf("expected double-post error, got nil")
	} else {
		var appErr *apperrors.AppError
		if !errors.As(err, &appErr) || appErr.StatusCode != http.StatusConflict {
			t.Errorf("expected 409 Conflict on double post, got %v", err)
		}
	}

	// 5. After posting, staff and supervisor cannot update or delete (403 Forbidden)
	for _, tc := range []struct {
		name string
		ctx  context.Context
	}{
		{name: "staff", ctx: staffCtx},
		{name: "supervisor", ctx: supervisorCtx},
	} {
		if _, err := uc.UpdateMagnetTrapLog(tc.ctx, created.ID, UpdateMagnetTrapLogDTO{Room: "Illegal"}); err == nil {
			t.Errorf("%s UpdateMagnetTrapLog after post should fail, got nil", tc.name)
		} else {
			var appErr *apperrors.AppError
			if !errors.As(err, &appErr) || appErr.StatusCode != http.StatusForbidden {
				t.Errorf("%s UpdateMagnetTrapLog expected 403 Forbidden, got %v", tc.name, err)
			}
		}

		if err := uc.DeleteMagnetTrapLog(tc.ctx, created.ID); err == nil {
			t.Errorf("%s DeleteMagnetTrapLog after post should fail, got nil", tc.name)
		} else {
			var appErr *apperrors.AppError
			if !errors.As(err, &appErr) || appErr.StatusCode != http.StatusForbidden {
				t.Errorf("%s DeleteMagnetTrapLog expected 403 Forbidden, got %v", tc.name, err)
			}
		}
	}

	// 6. Admin and Owner can override posted document
	adminUpdated, err := uc.UpdateMagnetTrapLog(adminCtx, created.ID, UpdateMagnetTrapLogDTO{Room: "Override Admin"})
	if err != nil {
		t.Fatalf("admin override failed: %v", err)
	}
	if adminUpdated.Room != "Override Admin" {
		t.Errorf("expected Room='Override Admin', got %q", adminUpdated.Room)
	}

	ownerUpdated, err := uc.UpdateMagnetTrapLog(ownerCtx, created.ID, UpdateMagnetTrapLogDTO{Room: "Override Owner"})
	if err != nil {
		t.Fatalf("owner override failed: %v", err)
	}
	if ownerUpdated.Room != "Override Owner" {
		t.Errorf("expected Room='Override Owner', got %q", ownerUpdated.Room)
	}
}
