// Package doclock enforces document immutability and SuperAdmin override rules.
package doclock

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
)

// IsDocumentFinal reports whether the document is in a finalized state.
func IsDocumentFinal(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "final", "approved", "completed", "posted", "transferred",
		"verified_qc", "accepted_warehouse", "warehouse_approved", "in_production":
		return true
	default:
		return false
	}
}

// CanOverrideFinal reports whether the caller in ctx has permission
// to edit or override a finalized document (via RBAC "final-doc-override"
// when active, or legacy admin/owner fallback otherwise).
func CanOverrideFinal(ctx context.Context) bool {
	return actor.CanOverrideFinalDoc(ctx)
}

// CheckModification verifies if a document at a given status can be modified.
// For final/approved documents, regular users (including supervisors) are blocked (403),
// while SuperAdmin (Owner/Admin) is granted override privileges.
func CheckModification(status string, isSuperAdmin bool) error {
	if IsDocumentFinal(status) {
		if !isSuperAdmin {
			return apperrors.NewForbidden("Dokumen telah final dan dikunci")
		}
	}
	return nil
}

// CheckModificationCtx checks whether the actor in ctx may modify a document in status.
func CheckModificationCtx(ctx context.Context, status string) error {
	return CheckModification(status, CanOverrideFinal(ctx))
}
