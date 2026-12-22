package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/approval/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/sod"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type ApprovalUseCase interface {
	CreateWorkflow(ctx context.Context, dto CreateWorkflowDTO) (*WorkflowResponseDTO, error)
	ListWorkflows(ctx context.Context, documentType string) ([]WorkflowResponseDTO, error)
	UpdateWorkflow(ctx context.Context, id uuid.UUID, dto UpdateWorkflowDTO) (*WorkflowResponseDTO, error)
	DeleteWorkflow(ctx context.Context, id uuid.UUID) error

	// SubmitDocument is called by other modules (e.g. procurement) when a
	// document is created/submitted. It finds the most specific active
	// workflow matching the document type and amount; if none matches, the
	// document needs no approval (RequiresApproval=false) - this is what
	// makes the whole system "dynamic": a document type with no configured
	// rule is simply never gated.
	SubmitDocument(ctx context.Context, dto SubmitDocumentDTO) (*SubmitResultDTO, error)
	HasActiveWorkflow(ctx context.Context, documentType string) (bool, error)
	GetActiveRequestForDocument(ctx context.Context, documentType string, documentID uuid.UUID) (*RequestResponseDTO, error)

	ApproveStep(ctx context.Context, requestID uuid.UUID, dto ActOnStepDTO) (*RequestResponseDTO, error)
	RejectStep(ctx context.Context, requestID uuid.UUID, dto ActOnStepDTO) (*RequestResponseDTO, error)
	BulkApproveSteps(ctx context.Context, dto BulkActOnStepsDTO) (*BulkActResultDTO, error)
	BulkRejectSteps(ctx context.Context, dto BulkActOnStepsDTO) (*BulkActResultDTO, error)

	ListMyPendingApprovals(ctx context.Context, role string) ([]RequestResponseDTO, error)
	ListRequests(ctx context.Context, query types.PaginationQuery, documentType string, status string) ([]RequestResponseDTO, types.PaginationMeta, error)

	// RegisterCallback wires a DocumentStatusCallback for a document type
	// into this use case instance. ApproveStep/RejectStep invoke it exactly
	// once whenever a request of that document type reaches a final
	// approved/rejected state, regardless of which HTTP endpoint drove it
	// there - see callback.go for why this matters.
	RegisterCallback(documentType string, cb DocumentStatusCallback)
}

type approvalUseCase struct {
	repo      domain.ApprovalRepository
	callbacks map[string]DocumentStatusCallback
}

func NewApprovalUseCase(repo domain.ApprovalRepository) ApprovalUseCase {
	return &approvalUseCase{repo: repo, callbacks: make(map[string]DocumentStatusCallback)}
}

func (uc *approvalUseCase) RegisterCallback(documentType string, cb DocumentStatusCallback) {
	if uc.callbacks == nil {
		uc.callbacks = make(map[string]DocumentStatusCallback)
	}
	uc.callbacks[documentType] = cb
}

func validateWorkflowAmountRange(minAmount float64, maxAmount *float64) error {
	if minAmount < 0 {
		return apperrors.NewBadRequest("Batas bawah nominal (minAmount) tidak boleh negatif")
	}
	if maxAmount != nil {
		if *maxAmount < 0 {
			return apperrors.NewBadRequest("Batas atas nominal (maxAmount) tidak boleh negatif")
		}
		if *maxAmount < minAmount {
			return apperrors.NewBadRequest("Batas atas nominal (maxAmount) harus lebih besar atau sama dengan batas bawah (minAmount)")
		}
	}
	return nil
}

// workflowRangesOverlap reports whether two inclusive intervals [aMin, aMax]
// and [bMin, bMax] (where nil max means +infinity) share at least one amount.
func workflowRangesOverlap(aMin float64, aMax *float64, bMin float64, bMax *float64) bool {
	return (aMax == nil || *aMax >= bMin) && (bMax == nil || *bMax >= aMin)
}

func formatWorkflowRange(minAmount float64, maxAmount *float64) string {
	if maxAmount == nil {
		return fmt.Sprintf("Rp %.0f - Tidak Terbatas", minAmount)
	}
	return fmt.Sprintf("Rp %.0f - Rp %.0f", minAmount, *maxAmount)
}

func (uc *approvalUseCase) ensureNoWorkflowOverlap(ctx context.Context, documentType string, excludeID uuid.UUID, minAmount float64, maxAmount *float64, condition string) error {
	existing, err := uc.repo.ListWorkflows(ctx, documentType)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to validate approval workflow ranges")
	}
	for _, w := range existing {
		if w.ID == excludeID || !w.IsActive || w.Condition != condition {
			continue
		}
		if workflowRangesOverlap(minAmount, maxAmount, w.MinAmount, w.MaxAmount) {
			return apperrors.NewConflict(fmt.Sprintf(
				"Rentang nominal bersinggungan dengan workflow aktif '%s' (%s) pada jenis dokumen yang sama",
				w.Name,
				formatWorkflowRange(w.MinAmount, w.MaxAmount),
			))
		}
	}
	return nil
}

func normalizeWorkflowRange(docType string, minAmount float64, maxAmount *float64) (float64, *float64, error) {
	if desc, ok := GetDocumentType(docType); ok && !desc.RequiresAmountRange {
		return 0, nil, nil
	}
	if err := validateWorkflowAmountRange(minAmount, maxAmount); err != nil {
		return 0, nil, err
	}
	return minAmount, maxAmount, nil
}

func normalizeCondition(c string) (string, error) {
	switch c = strings.TrimSpace(c); c {
	case domain.ConditionAny, domain.ConditionSalesOrder, domain.ConditionNonSalesOrder:
		return c, nil
	}
	return "", apperrors.NewBadRequest("condition must be empty, sales_order or non_sales_order")
}

func (uc *approvalUseCase) CreateWorkflow(ctx context.Context, dto CreateWorkflowDTO) (*WorkflowResponseDTO, error) {
	docType := strings.TrimSpace(dto.DocumentType)
	name := strings.TrimSpace(dto.Name)
	if docType == "" || name == "" {
		return nil, apperrors.NewBadRequest("documentType and name are required")
	}
	if len(dto.Levels) == 0 {
		return nil, apperrors.NewBadRequest("At least one approval level is required")
	}
	condition, err := normalizeCondition(dto.Condition)
	if err != nil {
		return nil, err
	}
	minAmt, maxAmt, err := normalizeWorkflowRange(docType, dto.MinAmount, dto.MaxAmount)
	if err != nil {
		return nil, err
	}
	if err := uc.ensureNoWorkflowOverlap(ctx, docType, uuid.Nil, minAmt, maxAmt, condition); err != nil {
		return nil, err
	}

	levels := make([]domain.ApprovalWorkflowLevel, len(dto.Levels))
	for i, l := range dto.Levels {
		role := strings.TrimSpace(l.ApproverRole)
		if role == "" && l.ApproverRoleID == nil {
			return nil, apperrors.NewBadRequest("Each level requires an approverRole")
		}
		levels[i] = domain.ApprovalWorkflowLevel{
			LevelOrder:     i + 1,
			ApproverRoleID: l.ApproverRoleID,
			ApproverRole:   role,
			StepName:       strings.TrimSpace(l.StepName),
		}
	}

	w := &domain.ApprovalWorkflow{
		DocumentType: docType,
		Name:         name,
		MinAmount:    minAmt,
		MaxAmount:    maxAmt,
		Condition:    condition,
		IsActive:     true,
		Levels:       levels,
	}
	if err := uc.repo.CreateWorkflow(ctx, w); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create approval workflow")
	}
	res := ToWorkflowResponse(w)
	return &res, nil
}

func (uc *approvalUseCase) ListWorkflows(ctx context.Context, documentType string) ([]WorkflowResponseDTO, error) {
	items, err := uc.repo.ListWorkflows(ctx, documentType)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list approval workflows")
	}
	return ToWorkflowResponseList(items), nil
}

func (uc *approvalUseCase) UpdateWorkflow(ctx context.Context, id uuid.UUID, dto UpdateWorkflowDTO) (*WorkflowResponseDTO, error) {
	w, err := uc.repo.GetWorkflowByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get approval workflow")
	}
	if w == nil {
		return nil, apperrors.NewNotFound("Approval workflow not found")
	}

	docType := strings.TrimSpace(dto.DocumentType)
	name := strings.TrimSpace(dto.Name)
	if docType == "" || name == "" {
		return nil, apperrors.NewBadRequest("documentType and name are required")
	}
	if len(dto.Levels) == 0 {
		return nil, apperrors.NewBadRequest("At least one approval level is required")
	}
	condition, err := normalizeCondition(dto.Condition)
	if err != nil {
		return nil, err
	}
	minAmt, maxAmt, err := normalizeWorkflowRange(docType, dto.MinAmount, dto.MaxAmount)
	if err != nil {
		return nil, err
	}

	targetActive := w.IsActive
	if dto.IsActive != nil {
		targetActive = *dto.IsActive
	}
	if targetActive {
		if err := uc.ensureNoWorkflowOverlap(ctx, docType, w.ID, minAmt, maxAmt, condition); err != nil {
			return nil, err
		}
	}

	levels := make([]domain.ApprovalWorkflowLevel, len(dto.Levels))
	for i, l := range dto.Levels {
		role := strings.TrimSpace(l.ApproverRole)
		if role == "" && l.ApproverRoleID == nil {
			return nil, apperrors.NewBadRequest("Each level requires an approverRole")
		}
		levels[i] = domain.ApprovalWorkflowLevel{
			WorkflowID:     w.ID,
			LevelOrder:     i + 1,
			ApproverRoleID: l.ApproverRoleID,
			ApproverRole:   role,
			StepName:       strings.TrimSpace(l.StepName),
		}
	}

	w.DocumentType = docType
	w.Name = name
	w.MinAmount = minAmt
	w.MaxAmount = maxAmt
	w.Condition = condition
	w.IsActive = targetActive
	w.Levels = levels

	if err := uc.repo.UpdateWorkflow(ctx, w); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update approval workflow")
	}

	updated, err := uc.repo.GetWorkflowByID(ctx, id)
	if err != nil || updated == nil {
		res := ToWorkflowResponse(w)
		return &res, nil
	}
	res := ToWorkflowResponse(updated)
	return &res, nil
}

func (uc *approvalUseCase) DeleteWorkflow(ctx context.Context, id uuid.UUID) error {
	if err := uc.repo.DeleteWorkflow(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete approval workflow")
	}
	return nil
}

func (uc *approvalUseCase) HasActiveWorkflow(ctx context.Context, documentType string) (bool, error) {
	items, err := uc.repo.ListWorkflows(ctx, strings.TrimSpace(documentType))
	if err != nil {
		return false, apperrors.NewInternal(err, "Failed to check approval workflows")
	}
	for _, w := range items {
		if w.IsActive && len(w.Levels) > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (uc *approvalUseCase) SubmitDocument(ctx context.Context, dto SubmitDocumentDTO) (*SubmitResultDTO, error) {
	existing, err := uc.repo.GetActiveRequestForDocument(ctx, dto.DocumentType, dto.DocumentID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing approval request")
	}
	if existing != nil && existing.Status == domain.StatusPending {
		return nil, apperrors.NewConflict("Dokumen ini sudah memiliki permintaan approval yang sedang berjalan")
	}

	matches, err := uc.repo.ListMatchingWorkflows(ctx, dto.DocumentType, dto.Amount)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to match approval workflow")
	}
	matches = domain.SelectWorkflows(matches, dto.SalesOrderLinked)
	if len(matches) == 0 {
		return &SubmitResultDTO{RequiresApproval: false}, nil
	}
	workflow := matches[0]
	if len(workflow.Levels) == 0 {
		return &SubmitResultDTO{RequiresApproval: false}, nil
	}

	steps := make([]domain.ApprovalStep, len(workflow.Levels))
	for i, l := range workflow.Levels {
		steps[i] = domain.ApprovalStep{
			LevelOrder:     l.LevelOrder,
			ApproverRoleID: l.ApproverRoleID,
			ApproverRole:   l.ApproverRole,
			StepName:       l.StepName,
			Status:         domain.StatusPending,
		}
	}

	requesterEmail := strings.TrimSpace(dto.RequesterEmail)
	if requesterEmail == "" && !dto.SkipActorEmailFallback {
		requesterEmail = strings.TrimSpace(actor.EmailFrom(ctx))
	}
	requesterID := dto.RequesterID
	if requesterID == nil && !dto.SkipActorEmailFallback {
		if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
			requesterID = &uid
		}
	}

	req := &domain.ApprovalRequest{
		WorkflowID:     workflow.ID,
		Category:       dto.Category,
		DocumentType:   dto.DocumentType,
		DocumentID:     dto.DocumentID,
		DocumentNumber: dto.DocumentNumber,
		Amount:         dto.Amount,
		Summary:        strings.TrimSpace(dto.Summary),
		RequesterID:    requesterID,
		RequesterName:  dto.RequesterName,
		RequesterEmail: requesterEmail,
		Status:         domain.StatusPending,
		CurrentLevel:   1,
		Steps:          steps,
	}
	if err := uc.repo.CreateRequest(ctx, req); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create approval request")
	}

	res := ToRequestResponse(req)
	return &SubmitResultDTO{RequiresApproval: true, Request: &res}, nil
}

func (uc *approvalUseCase) GetActiveRequestForDocument(ctx context.Context, documentType string, documentID uuid.UUID) (*RequestResponseDTO, error) {
	req, err := uc.repo.GetActiveRequestForDocument(ctx, documentType, documentID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get approval request")
	}
	if req == nil {
		return nil, nil
	}
	res := ToRequestResponse(req)
	return &res, nil
}

func (uc *approvalUseCase) currentStep(req *domain.ApprovalRequest) *domain.ApprovalStep {
	for i := range req.Steps {
		if req.Steps[i].LevelOrder == req.CurrentLevel {
			return &req.Steps[i]
		}
	}
	return nil
}

func roleMatches(actorRole, requiredRole string) bool {
	return strings.EqualFold(actorRole, requiredRole) || strings.EqualFold(actorRole, "admin")
}

func effectiveActorRoles(ctx context.Context, primaryRole string) []string {
	candidates := append([]string{primaryRole}, actor.RolesFrom(ctx)...)
	seen := make(map[string]bool, len(candidates))
	roles := make([]string, 0, len(candidates))
	for _, r := range candidates {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		key := strings.ToLower(r)
		if !seen[key] {
			seen[key] = true
			roles = append(roles, r)
		}
	}
	return roles
}

func roleMatchesActor(ctx context.Context, actorRole, requiredRole string) bool {
	for _, r := range effectiveActorRoles(ctx, actorRole) {
		if roleMatches(r, requiredRole) {
			return true
		}
	}
	return false
}

func roleMatchesStep(ctx context.Context, actorRole string, step *domain.ApprovalStep) bool {
	if roleMatchesActor(ctx, actorRole, "admin") {
		return true
	}
	if step.ApproverRoleID != nil {
		for _, id := range actor.RoleIDsFrom(ctx) {
			if *step.ApproverRoleID == id {
				return true
			}
		}
	}
	// Fall back to role name even when ApproverRoleID is set so renamed/recreated
	// roles with the same name never cause an orphaned approval step deadlock.
	return roleMatchesActor(ctx, actorRole, step.ApproverRole)
}

func (uc *approvalUseCase) ApproveStep(ctx context.Context, requestID uuid.UUID, dto ActOnStepDTO) (*RequestResponseDTO, error) {
	req, err := uc.repo.GetRequestByID(ctx, requestID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get approval request")
	}
	if req == nil {
		return nil, apperrors.NewNotFound("Approval request not found")
	}
	if req.Status != domain.StatusPending {
		return nil, apperrors.NewConflict("This approval request is no longer pending")
	}

	if req.RequesterEmail != "" {
		if err := sod.ForbidSelfApproval(ctx, req.RequesterEmail); err != nil {
			return nil, err
		}
	}

	step := uc.currentStep(req)
	if step == nil {
		return nil, apperrors.NewInternal(nil, "Approval request has no current step")
	}
	if !roleMatchesStep(ctx, dto.ActorRole, step) {
		return nil, apperrors.NewForbidden("You are not the approver for the current level")
	}

	now := time.Now()
	step.Status = domain.StatusApproved
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		step.ActedByID = &uid
	}
	step.ActedByName = dto.ActorName
	step.ActedAt = &now
	step.Comments = dto.Comments
	if err := uc.repo.UpdateStep(ctx, step); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update approval step")
	}

	if dto.ActorName != "" && actor.NameFrom(ctx) == "" {
		ctx = actor.WithName(ctx, dto.ActorName)
	}

	maxLevel := 0
	for _, s := range req.Steps {
		if s.LevelOrder > maxLevel {
			maxLevel = s.LevelOrder
		}
	}
	finalApproved := req.CurrentLevel >= maxLevel
	if finalApproved {
		req.Status = domain.StatusApproved
	} else {
		req.CurrentLevel++
	}
	if err := uc.repo.UpdateRequest(ctx, req); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update approval request")
	}

	if cb, ok := uc.callbacks[req.DocumentType]; ok && cb != nil {
		if stepCb, ok := cb.(StepActionCallback); ok {
			stepDTO := StepResponseDTO{
				ID: step.ID, LevelOrder: step.LevelOrder, ApproverRoleID: step.ApproverRoleID,
				ApproverRole: step.ApproverRole, StepName: step.StepName, Status: step.Status,
				ActedByID: step.ActedByID, ActedByName: step.ActedByName, ActedAt: step.ActedAt, Comments: step.Comments,
			}
			if err := stepCb.OnStepApproved(ctx, req.DocumentID, stepDTO); err != nil {
				return nil, apperrors.NewInternal(err, "Approval step approved but failed to update step progress on the underlying document")
			}
		}
		if finalApproved {
			if actorCb, ok := cb.(ApproveWithActorCallback); ok {
				if err := actorCb.OnApprovedWithActor(ctx, req.DocumentID, dto.ActorName, dto.Comments); err != nil {
					return nil, apperrors.NewInternal(err, "Approval request approved but failed to update the underlying document")
				}
			} else if err := cb.OnApproved(ctx, req.DocumentID); err != nil {
				return nil, apperrors.NewInternal(err, "Approval request approved but failed to update the underlying document")
			}
		}
	}

	res := ToRequestResponse(req)
	return &res, nil
}

func (uc *approvalUseCase) RejectStep(ctx context.Context, requestID uuid.UUID, dto ActOnStepDTO) (*RequestResponseDTO, error) {
	req, err := uc.repo.GetRequestByID(ctx, requestID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get approval request")
	}
	if req == nil {
		return nil, apperrors.NewNotFound("Approval request not found")
	}
	if req.Status != domain.StatusPending {
		return nil, apperrors.NewConflict("This approval request is no longer pending")
	}

	step := uc.currentStep(req)
	if step == nil {
		return nil, apperrors.NewInternal(nil, "Approval request has no current step")
	}
	if !roleMatchesStep(ctx, dto.ActorRole, step) {
		return nil, apperrors.NewForbidden("You are not the approver for the current level")
	}

	now := time.Now()
	step.Status = domain.StatusRejected
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		step.ActedByID = &uid
	}
	step.ActedByName = dto.ActorName
	step.ActedAt = &now
	step.Comments = dto.Comments
	if err := uc.repo.UpdateStep(ctx, step); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update approval step")
	}

	if dto.ActorName != "" && actor.NameFrom(ctx) == "" {
		ctx = actor.WithName(ctx, dto.ActorName)
	}

	req.Status = domain.StatusRejected
	if err := uc.repo.UpdateRequest(ctx, req); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update approval request")
	}

	if cb, ok := uc.callbacks[req.DocumentType]; ok && cb != nil {
		if reasonCb, ok := cb.(RejectWithReasonCallback); ok {
			if err := reasonCb.OnRejectedWithReason(ctx, req.DocumentID, dto.Comments, dto.ActorName); err != nil {
				return nil, apperrors.NewInternal(err, "Approval request rejected but failed to update the underlying document")
			}
		} else if err := cb.OnRejected(ctx, req.DocumentID); err != nil {
			return nil, apperrors.NewInternal(err, "Approval request rejected but failed to update the underlying document")
		}
	}

	res := ToRequestResponse(req)
	return &res, nil
}

func (uc *approvalUseCase) BulkApproveSteps(ctx context.Context, dto BulkActOnStepsDTO) (*BulkActResultDTO, error) {
	return uc.bulkActOnSteps(ctx, dto, uc.ApproveStep)
}

func (uc *approvalUseCase) BulkRejectSteps(ctx context.Context, dto BulkActOnStepsDTO) (*BulkActResultDTO, error) {
	return uc.bulkActOnSteps(ctx, dto, uc.RejectStep)
}

func (uc *approvalUseCase) bulkActOnSteps(
	ctx context.Context,
	dto BulkActOnStepsDTO,
	action func(context.Context, uuid.UUID, ActOnStepDTO) (*RequestResponseDTO, error),
) (*BulkActResultDTO, error) {
	if len(dto.RequestIDs) == 0 {
		return nil, apperrors.NewBadRequest("At least one approval request ID is required")
	}

	seen := make(map[uuid.UUID]bool, len(dto.RequestIDs))
	uniqueIDs := make([]uuid.UUID, 0, len(dto.RequestIDs))
	for _, id := range dto.RequestIDs {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		uniqueIDs = append(uniqueIDs, id)
	}
	if len(uniqueIDs) == 0 {
		return nil, apperrors.NewBadRequest("At least one valid approval request ID is required")
	}

	res := &BulkActResultDTO{
		Succeeded: make([]RequestResponseDTO, 0, len(uniqueIDs)),
		Failed:    make([]BulkActFailureDTO, 0),
		Total:     len(uniqueIDs),
	}
	stepDTO := ActOnStepDTO{
		ActorName: dto.ActorName,
		ActorRole: dto.ActorRole,
		Comments:  dto.Comments,
	}

	for _, id := range uniqueIDs {
		updated, err := action(ctx, id, stepDTO)
		if err != nil {
			errMsg := err.Error()
			var appErr *apperrors.AppError
			if errors.As(err, &appErr) && appErr.Message != "" {
				errMsg = appErr.Message
			}
			failure := BulkActFailureDTO{
				RequestID: id,
				Error:     errMsg,
			}
			if existing, lookupErr := uc.repo.GetRequestByID(ctx, id); lookupErr == nil && existing != nil {
				failure.DocumentNumber = existing.DocumentNumber
			}
			res.Failed = append(res.Failed, failure)
			continue
		}
		res.Succeeded = append(res.Succeeded, *updated)
	}

	return res, nil
}

func (uc *approvalUseCase) ListMyPendingApprovals(ctx context.Context, role string) ([]RequestResponseDTO, error) {
	roles := effectiveActorRoles(ctx, role)
	if len(roles) == 0 {
		roles = []string{role}
	}
	for _, r := range roles {
		if strings.EqualFold(r, "admin") {
			roles = []string{"admin"}
			break
		}
	}

	seen := make(map[uuid.UUID]bool)
	result := make([]RequestResponseDTO, 0)
	for _, r := range roles {
		steps, err := uc.repo.ListPendingStepsForRole(ctx, r)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to list pending approvals")
		}
		for _, s := range steps {
			if seen[s.RequestID] {
				continue
			}
			seen[s.RequestID] = true
			req, err := uc.repo.GetRequestByID(ctx, s.RequestID)
			if err != nil || req == nil {
				continue
			}
			result = append(result, ToRequestResponse(req))
		}
	}
	return result, nil
}

func (uc *approvalUseCase) ListRequests(ctx context.Context, query types.PaginationQuery, documentType string, status string) ([]RequestResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListRequests(ctx, query, documentType, status)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list approval requests")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToRequestResponseList(items), meta, nil
}
