package application

import (
	"context"

	"github.com/google/uuid"
)

// QCGateReader defines cross-module QC/QA compliance gates enforced by manufacturing workflows.
type QCGateReader interface {
	// CheckPreOpSanitationForDate ensures at least one approved PRO-006-SSO check exists for the date.
	CheckPreOpSanitationForDate(ctx context.Context, checkDate string) error
	// VerifyInspectionPassed ensures the referenced QCInspection exists, is not voided, and passed.
	VerifyInspectionPassed(ctx context.Context, inspectionID uuid.UUID) error
	// CheckBatchReleaseGates ensures no blocking QC failures exist and final release inspection passed.
	CheckBatchReleaseGates(ctx context.Context, batchNo string, productionOrderID *uuid.UUID) error
}

// WithQCGateReader injects a QC compliance gate reader into ManufacturingUseCase.
func WithQCGateReader(r QCGateReader) Option {
	return func(uc *manufacturingUseCase) { uc.qcGateReader = r }
}
