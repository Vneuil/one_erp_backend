package application

import (
	"context"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/google/uuid"
)

type magnetTrapLogApprovalCallback struct {
	uc QCUseCase
}

func NewMagnetTrapLogApprovalCallback(uc QCUseCase) approvalApp.DocumentStatusCallback {
	return &magnetTrapLogApprovalCallback{uc: uc}
}

func (c *magnetTrapLogApprovalCallback) OnStepApproved(ctx context.Context, documentID uuid.UUID, step approvalApp.StepResponseDTO) error {
	return c.uc.OnMagnetTrapStepApproved(ctx, documentID, step)
}

func (c *magnetTrapLogApprovalCallback) OnApproved(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizeMagnetTrapApproved(ctx, documentID, "", "")
}

func (c *magnetTrapLogApprovalCallback) OnApprovedWithActor(ctx context.Context, documentID uuid.UUID, actorName string, comments string) error {
	return c.uc.FinalizeMagnetTrapApproved(ctx, documentID, actorName, comments)
}

func (c *magnetTrapLogApprovalCallback) OnRejected(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizeMagnetTrapRejected(ctx, documentID, "", "")
}

func (c *magnetTrapLogApprovalCallback) OnRejectedWithReason(ctx context.Context, documentID uuid.UUID, reason string, actorName string) error {
	return c.uc.FinalizeMagnetTrapRejected(ctx, documentID, reason, actorName)
}

type magnetTrapMonthlyApprovalCallback struct {
	uc QCUseCase
}

func NewMagnetTrapMonthlyApprovalCallback(uc QCUseCase) approvalApp.DocumentStatusCallback {
	return &magnetTrapMonthlyApprovalCallback{uc: uc}
}

func (c *magnetTrapMonthlyApprovalCallback) OnApproved(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizeMagnetTrapMonthlyApproved(ctx, documentID, "", "")
}

func (c *magnetTrapMonthlyApprovalCallback) OnApprovedWithActor(ctx context.Context, documentID uuid.UUID, actorName string, comments string) error {
	return c.uc.FinalizeMagnetTrapMonthlyApproved(ctx, documentID, actorName, comments)
}

func (c *magnetTrapMonthlyApprovalCallback) OnRejected(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizeMagnetTrapMonthlyRejected(ctx, documentID, "", "")
}

func (c *magnetTrapMonthlyApprovalCallback) OnRejectedWithReason(ctx context.Context, documentID uuid.UUID, reason string, actorName string) error {
	return c.uc.FinalizeMagnetTrapMonthlyRejected(ctx, documentID, reason, actorName)
}

type sievingLogApprovalCallback struct {
	uc QCUseCase
}

func NewSievingLogApprovalCallback(uc QCUseCase) approvalApp.DocumentStatusCallback {
	return &sievingLogApprovalCallback{uc: uc}
}

func (c *sievingLogApprovalCallback) OnStepApproved(ctx context.Context, documentID uuid.UUID, step approvalApp.StepResponseDTO) error {
	return c.uc.OnSievingStepApproved(ctx, documentID, step)
}
func (c *sievingLogApprovalCallback) OnApproved(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizeSievingApproved(ctx, documentID, "", "")
}
func (c *sievingLogApprovalCallback) OnApprovedWithActor(ctx context.Context, documentID uuid.UUID, actorName string, comments string) error {
	return c.uc.FinalizeSievingApproved(ctx, documentID, actorName, comments)
}
func (c *sievingLogApprovalCallback) OnRejected(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizeSievingRejected(ctx, documentID, "", "")
}
func (c *sievingLogApprovalCallback) OnRejectedWithReason(ctx context.Context, documentID uuid.UUID, reason string, actorName string) error {
	return c.uc.FinalizeSievingRejected(ctx, documentID, reason, actorName)
}

type meshBoltLogApprovalCallback struct {
	uc QCUseCase
}

func NewMeshBoltLogApprovalCallback(uc QCUseCase) approvalApp.DocumentStatusCallback {
	return &meshBoltLogApprovalCallback{uc: uc}
}

func (c *meshBoltLogApprovalCallback) OnStepApproved(ctx context.Context, documentID uuid.UUID, step approvalApp.StepResponseDTO) error {
	return c.uc.OnMeshBoltStepApproved(ctx, documentID, step)
}
func (c *meshBoltLogApprovalCallback) OnApproved(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizeMeshBoltApproved(ctx, documentID, "", "")
}
func (c *meshBoltLogApprovalCallback) OnApprovedWithActor(ctx context.Context, documentID uuid.UUID, actorName string, comments string) error {
	return c.uc.FinalizeMeshBoltApproved(ctx, documentID, actorName, comments)
}
func (c *meshBoltLogApprovalCallback) OnRejected(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizeMeshBoltRejected(ctx, documentID, "", "")
}
func (c *meshBoltLogApprovalCallback) OnRejectedWithReason(ctx context.Context, documentID uuid.UUID, reason string, actorName string) error {
	return c.uc.FinalizeMeshBoltRejected(ctx, documentID, reason, actorName)
}
