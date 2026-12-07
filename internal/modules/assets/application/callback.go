package application

import (
	"context"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/google/uuid"
)

// assetReassessmentApprovalCallback implements approvalApp.DocumentStatusCallback
// and its actor/reason extensions so approving or rejecting an asset reassessment
// from the generic Approval Center applies or rejects the reassessment cleanly.
type assetReassessmentApprovalCallback struct {
	uc AssetsUseCase
}

func NewAssetReassessmentApprovalCallback(uc AssetsUseCase) approvalApp.DocumentStatusCallback {
	return &assetReassessmentApprovalCallback{uc: uc}
}

func (c *assetReassessmentApprovalCallback) OnApproved(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizeReassessmentApproved(ctx, documentID, "", "", false)
}

func (c *assetReassessmentApprovalCallback) OnApprovedWithActor(ctx context.Context, documentID uuid.UUID, actorName string, comments string) error {
	return c.uc.FinalizeReassessmentApproved(ctx, documentID, actorName, comments, false)
}

func (c *assetReassessmentApprovalCallback) OnRejected(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizeReassessmentRejected(ctx, documentID, "Rejected via approval workflow", "")
}

func (c *assetReassessmentApprovalCallback) OnRejectedWithReason(ctx context.Context, documentID uuid.UUID, reason string, actorName string) error {
	return c.uc.FinalizeReassessmentRejected(ctx, documentID, reason, actorName)
}
