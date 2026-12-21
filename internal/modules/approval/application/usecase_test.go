package application

import (
	"context"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/approval/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

type mockApprovalRepo struct {
	domain.ApprovalRepository
	workflows map[uuid.UUID]*domain.ApprovalWorkflow
	requests  map[uuid.UUID]*domain.ApprovalRequest
}

func newMockApprovalRepo() *mockApprovalRepo {
	return &mockApprovalRepo{
		workflows: make(map[uuid.UUID]*domain.ApprovalWorkflow),
		requests:  make(map[uuid.UUID]*domain.ApprovalRequest),
	}
}

func (m *mockApprovalRepo) CreateWorkflow(ctx context.Context, w *domain.ApprovalWorkflow) error {
	if w.ID == uuid.Nil {
		w.ID = uuid.New()
	}
	w.CreatedAt = time.Now()
	m.workflows[w.ID] = w
	return nil
}

func (m *mockApprovalRepo) GetWorkflowByID(ctx context.Context, id uuid.UUID) (*domain.ApprovalWorkflow, error) {
	w, ok := m.workflows[id]
	if !ok {
		return nil, nil
	}
	return w, nil
}

func (m *mockApprovalRepo) UpdateWorkflow(ctx context.Context, w *domain.ApprovalWorkflow) error {
	m.workflows[w.ID] = w
	return nil
}

func (m *mockApprovalRepo) DeleteWorkflow(ctx context.Context, id uuid.UUID) error {
	delete(m.workflows, id)
	return nil
}

func (m *mockApprovalRepo) ListWorkflows(ctx context.Context, documentType string) ([]domain.ApprovalWorkflow, error) {
	var out []domain.ApprovalWorkflow
	for _, w := range m.workflows {
		if documentType == "" || w.DocumentType == documentType {
			out = append(out, *w)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].MinAmount < out[j].MinAmount
	})
	return out, nil
}

func (m *mockApprovalRepo) ListMatchingWorkflows(ctx context.Context, documentType string, amount float64) ([]domain.ApprovalWorkflow, error) {
	var out []domain.ApprovalWorkflow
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

func (m *mockApprovalRepo) CreateRequest(ctx context.Context, req *domain.ApprovalRequest) error {
	if req.ID == uuid.Nil {
		req.ID = uuid.New()
	}
	if req.CreatedAt.IsZero() {
		req.CreatedAt = time.Now()
	}
	for i := range req.Steps {
		if req.Steps[i].ID == uuid.Nil {
			req.Steps[i].ID = uuid.New()
		}
		req.Steps[i].RequestID = req.ID
	}
	m.requests[req.ID] = req
	return nil
}

func (m *mockApprovalRepo) GetActiveRequestForDocument(ctx context.Context, documentType string, documentID uuid.UUID) (*domain.ApprovalRequest, error) {
	var latest *domain.ApprovalRequest
	for _, r := range m.requests {
		if r.DocumentType == documentType && r.DocumentID == documentID {
			if latest == nil || r.CreatedAt.After(latest.CreatedAt) || r.CreatedAt.Equal(latest.CreatedAt) {
				latest = r
			}
		}
	}
	return latest, nil
}

func (m *mockApprovalRepo) GetRequestByID(ctx context.Context, id uuid.UUID) (*domain.ApprovalRequest, error) {
	r, ok := m.requests[id]
	if !ok {
		return nil, nil
	}
	return r, nil
}

func (m *mockApprovalRepo) UpdateRequest(ctx context.Context, r *domain.ApprovalRequest) error {
	m.requests[r.ID] = r
	return nil
}

func (m *mockApprovalRepo) UpdateStep(ctx context.Context, s *domain.ApprovalStep) error {
	if r, ok := m.requests[s.RequestID]; ok {
		for i := range r.Steps {
			if r.Steps[i].ID == s.ID {
				r.Steps[i] = *s
			}
		}
	}
	return nil
}

func (m *mockApprovalRepo) ListPendingStepsForRole(ctx context.Context, role string) ([]domain.ApprovalStep, error) {
	var out []domain.ApprovalStep
	for _, r := range m.requests {
		if r.Status != domain.StatusPending {
			continue
		}
		for _, s := range r.Steps {
			if s.Status == domain.StatusPending && s.LevelOrder == r.CurrentLevel {
				if strings.EqualFold(role, "admin") || strings.EqualFold(s.ApproverRole, role) {
					out = append(out, s)
				}
			}
		}
	}
	return out, nil
}

func TestUpdateWorkflow(t *testing.T) {
	repo := newMockApprovalRepo()
	uc := NewApprovalUseCase(repo)

	// Create initial workflow
	created, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "purchase_order",
		Name:         "PO Approval 1",
		MinAmount:    10000000,
		Levels: []WorkflowLevelDTO{
			{LevelOrder: 1, ApproverRole: "manager"},
		},
	})
	if err != nil {
		t.Fatalf("failed to create workflow: %v", err)
	}

	// Test successful update
	isActive := false
	updated, err := uc.UpdateWorkflow(context.Background(), created.ID, UpdateWorkflowDTO{
		DocumentType: "purchase_order",
		Name:         "PO Approval Revised",
		MinAmount:    25000000,
		IsActive:     &isActive,
		Levels: []WorkflowLevelDTO{
			{LevelOrder: 1, ApproverRole: "manager"},
			{LevelOrder: 2, ApproverRole: "admin"},
		},
	})
	if err != nil {
		t.Fatalf("failed to update workflow: %v", err)
	}

	if updated.Name != "PO Approval Revised" {
		t.Errorf("expected name 'PO Approval Revised', got %q", updated.Name)
	}
	if updated.MinAmount != 25000000 {
		t.Errorf("expected minAmount 25000000, got %f", updated.MinAmount)
	}
	if updated.IsActive != false {
		t.Errorf("expected isActive false, got %v", updated.IsActive)
	}
	if len(updated.Levels) != 2 {
		t.Fatalf("expected 2 levels, got %d", len(updated.Levels))
	}
	if updated.Levels[1].ApproverRole != "admin" {
		t.Errorf("expected level 2 role 'admin', got %q", updated.Levels[1].ApproverRole)
	}

	// Test non-existent workflow
	_, err = uc.UpdateWorkflow(context.Background(), uuid.New(), UpdateWorkflowDTO{
		DocumentType: "purchase_order",
		Name:         "Ghost",
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "manager"}},
	})
	if err == nil {
		t.Error("expected error for non-existent workflow, got nil")
	}

	// Test invalid empty levels
	_, err = uc.UpdateWorkflow(context.Background(), created.ID, UpdateWorkflowDTO{
		DocumentType: "purchase_order",
		Name:         "No Levels",
		Levels:       []WorkflowLevelDTO{},
	})
	if err == nil {
		t.Error("expected error for empty levels, got nil")
	}
}

func TestSubmitAndActWithCustomRBACRoleInActorContext(t *testing.T) {
	repo := newMockApprovalRepo()
	uc := NewApprovalUseCase(repo)

	max499k := 499999.0
	_, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "SO Minimal",
		MinAmount:    0,
		MaxAmount:    &max499k,
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "manager"}},
	})
	if err != nil {
		t.Fatalf("failed to create SO minimal workflow: %v", err)
	}
	_, err = uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "SO >= 500rb",
		MinAmount:    500000,
		Levels: []WorkflowLevelDTO{
			{LevelOrder: 1, ApproverRole: "manager"},
			{LevelOrder: 2, ApproverRole: "admin"},
		},
	})
	if err != nil {
		t.Fatalf("failed to create SO >= 500rb workflow: %v", err)
	}

	// Amount 6000 matches the 0-threshold workflow (1 level: manager).
	res, err := uc.SubmitDocument(context.Background(), SubmitDocumentDTO{
		DocumentType:   "sales_order",
		DocumentID:     uuid.New(),
		DocumentNumber: "SO-202611-0001",
		Amount:         6000,
		RequesterName:  "Customer A",
	})
	if err != nil {
		t.Fatalf("SubmitDocument failed: %v", err)
	}
	if !res.RequiresApproval || res.Request == nil {
		t.Fatal("expected RequiresApproval=true for 6000 SO")
	}
	if len(res.Request.Steps) != 1 || res.Request.Steps[0].ApproverRole != "manager" {
		t.Fatalf("expected 1 manager step, got %+v", res.Request.Steps)
	}

	// Plain staff without RBAC Manager role cannot list or approve.
	staffCtx := actor.WithRoles(context.Background(), []string{"staff"})
	pending, err := uc.ListMyPendingApprovals(staffCtx, "staff")
	if err != nil {
		t.Fatalf("ListMyPendingApprovals failed: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("expected 0 pending approvals for plain staff, got %d", len(pending))
	}
	if _, err := uc.ApproveStep(staffCtx, res.Request.ID, ActOnStepDTO{ActorName: "staff@x.com", ActorRole: "staff"}); err == nil {
		t.Fatal("expected error when plain staff tries to approve manager step")
	}

	// Staff assigned RBAC "Manager" role can list and approve.
	rbacMgrCtx := actor.WithRoles(context.Background(), []string{"staff", "Manager"})
	pending, err = uc.ListMyPendingApprovals(rbacMgrCtx, "staff")
	if err != nil {
		t.Fatalf("ListMyPendingApprovals failed: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending approval for RBAC Manager, got %d", len(pending))
	}
	approved, err := uc.ApproveStep(rbacMgrCtx, res.Request.ID, ActOnStepDTO{ActorName: "mgr@x.com", ActorRole: "staff"})
	if err != nil {
		t.Fatalf("expected RBAC Manager to approve step, got error: %v", err)
	}
	if approved.Status != domain.StatusApproved {
		t.Fatalf("expected final status approved, got %q", approved.Status)
	}
}

func TestWorkflowAmountRangeAndOverlapValidation(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }
	repo := newMockApprovalRepo()
	uc := NewApprovalUseCase(repo)

	// Invalid: maxAmount < minAmount
	if _, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "Invalid Range",
		MinAmount:    500000,
		MaxAmount:    ptr(100000),
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "manager"}},
	}); err == nil {
		t.Fatal("expected error when maxAmount < minAmount")
	}

	// Valid Tier 1: SO 0 - 500.000
	tier1, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "SO Tier 1",
		MinAmount:    0,
		MaxAmount:    ptr(500000),
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "manager"}},
	})
	if err != nil {
		t.Fatalf("failed to create SO Tier 1: %v", err)
	}

	// Overlap at exact boundary 500.000 should be rejected
	if _, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "SO Boundary Collision",
		MinAmount:    500000,
		MaxAmount:    ptr(1000000),
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "admin"}},
	}); err == nil {
		t.Fatal("expected overlap error at boundary 500000")
	}

	// Overlap with unlimited upper bound should be rejected
	if _, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "SO Unlimited Collision",
		MinAmount:    400000,
		MaxAmount:    nil,
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "admin"}},
	}); err == nil {
		t.Fatal("expected overlap error when unlimited range overlaps Tier 1")
	}

	// Same range for different documentType (purchase_order) is allowed
	if _, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "purchase_order",
		Name:         "PO Tier 1",
		MinAmount:    0,
		MaxAmount:    ptr(500000),
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "manager"}},
	}); err != nil {
		t.Fatalf("same range on different documentType should succeed, got: %v", err)
	}

	// Non-overlapping Tier 2: SO 500.001 - unlimited
	tier2, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "SO Tier 2",
		MinAmount:    500001,
		MaxAmount:    nil,
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "admin"}},
	})
	if err != nil {
		t.Fatalf("failed to create non-overlapping SO Tier 2: %v", err)
	}

	// Updating Tier 1 to collide with Tier 2 should fail
	if _, err := uc.UpdateWorkflow(context.Background(), tier1.ID, UpdateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "SO Tier 1 Expanded",
		MinAmount:    0,
		MaxAmount:    ptr(600000),
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "manager"}},
	}); err == nil {
		t.Fatal("expected error when updating Tier 1 to overlap Tier 2")
	}

	// Updating Tier 1 within valid range should succeed
	if _, err := uc.UpdateWorkflow(context.Background(), tier1.ID, UpdateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "SO Tier 1 Updated",
		MinAmount:    0,
		MaxAmount:    ptr(499999),
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "manager"}},
	}); err != nil {
		t.Fatalf("expected valid update on Tier 1 to succeed, got: %v", err)
	}

	// Deactivating Tier 2 allows creating a new workflow in its range,
	// and re-activating Tier 2 while the new one is active fails.
	inactive := false
	if _, err := uc.UpdateWorkflow(context.Background(), tier2.ID, UpdateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         tier2.Name,
		MinAmount:    tier2.MinAmount,
		MaxAmount:    tier2.MaxAmount,
		IsActive:     &inactive,
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "admin"}},
	}); err != nil {
		t.Fatalf("failed to deactivate Tier 2: %v", err)
	}

	if _, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "SO Tier 2 Replacement",
		MinAmount:    500000,
		MaxAmount:    nil,
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "manager"}},
	}); err != nil {
		t.Fatalf("creating replacement while old tier is inactive should succeed, got: %v", err)
	}

	active := true
	if _, err := uc.UpdateWorkflow(context.Background(), tier2.ID, UpdateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         tier2.Name,
		MinAmount:    tier2.MinAmount,
		MaxAmount:    tier2.MaxAmount,
		IsActive:     &active,
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "admin"}},
	}); err == nil {
		t.Fatal("expected overlap error when re-activating Tier 2")
	}

	// Verify SubmitDocument matches exact tier by amount
	lowRes, err := uc.SubmitDocument(context.Background(), SubmitDocumentDTO{
		DocumentType: "sales_order", DocumentID: uuid.New(), DocumentNumber: "SO-1", Amount: 6000,
	})
	if err != nil || !lowRes.RequiresApproval || lowRes.Request.WorkflowID != tier1.ID {
		t.Fatalf("expected amount 6000 to match Tier 1 (%s), got %+v (err=%v)", tier1.ID, lowRes, err)
	}
	highRes, err := uc.SubmitDocument(context.Background(), SubmitDocumentDTO{
		DocumentType: "sales_order", DocumentID: uuid.New(), DocumentNumber: "SO-2", Amount: 500000,
	})
	if err != nil || !highRes.RequiresApproval || highRes.Request.WorkflowID == tier1.ID {
		t.Fatalf("expected amount 500000 to match Tier 2 Replacement, got %+v (err=%v)", highRes, err)
	}
}

type richTestCallback struct {
	stepCalls    []StepResponseDTO
	approvedBy   string
	approvedNote string
	rejectedBy   string
	rejectedNote string
}

func (c *richTestCallback) OnApproved(ctx context.Context, documentID uuid.UUID) error { return nil }
func (c *richTestCallback) OnRejected(ctx context.Context, documentID uuid.UUID) error { return nil }
func (c *richTestCallback) OnStepApproved(ctx context.Context, documentID uuid.UUID, step StepResponseDTO) error {
	c.stepCalls = append(c.stepCalls, step)
	return nil
}
func (c *richTestCallback) OnApprovedWithActor(ctx context.Context, documentID uuid.UUID, actorName, comments string) error {
	c.approvedBy = actorName
	c.approvedNote = comments
	return nil
}
func (c *richTestCallback) OnRejectedWithReason(ctx context.Context, documentID uuid.UUID, reason, actorName string) error {
	c.rejectedNote = reason
	c.rejectedBy = actorName
	return nil
}

func TestDynamicRegistryNonNominalRoleIDAndSoD(t *testing.T) {
	RegisterDocumentType(DocumentTypeDescriptor{
		Code:                "qc_test_non_nominal",
		Module:              "qc",
		Label:               "QC Non-Nominal Test",
		ShortCode:           "QCT",
		RequiresAmountRange: false,
		BadgeTone:           "teal",
	})
	desc, ok := GetDocumentType("qc_test_non_nominal")
	if !ok || desc.RequiresAmountRange {
		t.Fatalf("expected registered non-nominal document type, got ok=%v desc=%+v", ok, desc)
	}

	repo := newMockApprovalRepo()
	uc := NewApprovalUseCase(repo)
	cb := &richTestCallback{}
	uc.RegisterCallback("qc_test_non_nominal", cb)

	roleID := uuid.New()
	// Even if invalid nominal bounds are sent, non-nominal normalizes to [0, nil]
	wf, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "qc_test_non_nominal",
		Name:         "Monitoring QC",
		MinAmount:    500,
		MaxAmount:    func() *float64 { v := 100.0; return &v }(),
		Levels: []WorkflowLevelDTO{
			{
				LevelOrder:     1,
				ApproverRoleID: &roleID,
				ApproverRole:   "QC Staff Old Name",
				StepName:       "Monitoring Harian",
			},
		},
	})
	if err != nil {
		t.Fatalf("expected non-nominal workflow creation to succeed, got %v", err)
	}
	if wf.MinAmount != 0 || wf.MaxAmount != nil {
		t.Fatalf("expected non-nominal workflow range [0, nil], got [%.2f, %v]", wf.MinAmount, wf.MaxAmount)
	}

	// Second active workflow on the same non-nominal type must conflict
	if _, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "qc_test_non_nominal",
		Name:         "Duplicate",
		Levels:       []WorkflowLevelDTO{{LevelOrder: 1, ApproverRole: "Another Role"}},
	}); err == nil {
		t.Fatal("expected overlap conflict for second active non-nominal workflow")
	}

	// Submit with requester email for SoD
	submitRes, err := uc.SubmitDocument(context.Background(), SubmitDocumentDTO{
		DocumentType:   "qc_test_non_nominal",
		DocumentID:     uuid.New(),
		DocumentNumber: "CMT-001",
		Amount:         0,
		Summary:        "2026-12-05 • Line 1 • Avg 725 mT",
		RequesterName:  "Operator A",
		RequesterEmail: "operator@example.com",
	})
	if err != nil || !submitRes.RequiresApproval || submitRes.Request == nil {
		t.Fatalf("expected approval required, got %+v (err=%v)", submitRes, err)
	}
	if submitRes.Request.Summary == "" || submitRes.Request.Steps[0].StepName != "Monitoring Harian" {
		t.Fatalf("expected summary and stepName preserved, got %+v", submitRes.Request)
	}

	// Self-approval blocked even if actor holds the matching roleID
	selfCtx := actor.WithRoleID(actor.WithEmail(actor.WithRoles(context.Background(), []string{"QC Staff Renamed"}), "operator@example.com"), roleID)
	if _, err := uc.ApproveStep(selfCtx, submitRes.Request.ID, ActOnStepDTO{ActorName: "Operator A"}); err == nil {
		t.Fatal("expected SoD error when requester tries to approve own submission")
	}

	// Different user whose role was renamed still matches via ApproverRoleID
	qcUserID := uuid.New()
	qcCtx := actor.WithUserID(actor.WithRoleID(actor.WithEmail(actor.WithRoles(context.Background(), []string{"QC Staff Renamed"}), "qc@example.com"), roleID), qcUserID)
	approved, err := uc.ApproveStep(qcCtx, submitRes.Request.ID, ActOnStepDTO{
		ActorName: "Siti QC",
		ActorRole: "staff",
		Comments:  "Sesuai standar",
	})
	if err != nil {
		t.Fatalf("expected approval via ApproverRoleID after role rename to succeed, got %v", err)
	}
	if approved.Status != domain.StatusApproved {
		t.Fatalf("expected approved status, got %s", approved.Status)
	}
	if approved.Steps[0].ActedByID == nil || *approved.Steps[0].ActedByID != qcUserID {
		t.Fatalf("expected step ActedByID=%s, got %v", qcUserID, approved.Steps[0].ActedByID)
	}
	if len(cb.stepCalls) != 1 || cb.stepCalls[0].ActedByID == nil || *cb.stepCalls[0].ActedByID != qcUserID || cb.approvedBy != "Siti QC" || cb.approvedNote != "Sesuai standar" {
		t.Fatalf("expected rich callbacks invoked with ActedByID, got stepCalls=%d approvedBy=%q note=%q", len(cb.stepCalls), cb.approvedBy, cb.approvedNote)
	}
}

type bulkTestCallback struct {
	approvedIDs  []uuid.UUID
	rejectedIDs  []uuid.UUID
	rejectedNote string
}

func (c *bulkTestCallback) OnApproved(ctx context.Context, documentID uuid.UUID) error {
	c.approvedIDs = append(c.approvedIDs, documentID)
	return nil
}

func (c *bulkTestCallback) OnRejected(ctx context.Context, documentID uuid.UUID) error {
	c.rejectedIDs = append(c.rejectedIDs, documentID)
	return nil
}

func (c *bulkTestCallback) OnRejectedWithReason(ctx context.Context, documentID uuid.UUID, reason, actorName string) error {
	c.rejectedIDs = append(c.rejectedIDs, documentID)
	c.rejectedNote = reason
	return nil
}

func setupBulkTestUseCase(t *testing.T, docType string, approverRole string) (ApprovalUseCase, *bulkTestCallback) {
	t.Helper()
	repo := newMockApprovalRepo()
	uc := NewApprovalUseCase(repo)
	cb := &bulkTestCallback{}
	uc.RegisterCallback(docType, cb)

	_, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: docType,
		Name:         "Bulk Workflow",
		MinAmount:    0,
		Levels: []WorkflowLevelDTO{
			{LevelOrder: 1, ApproverRole: approverRole, StepName: "Manager Review"},
		},
	})
	if err != nil {
		t.Fatalf("CreateWorkflow failed: %v", err)
	}
	return uc, cb
}

func TestBulkApproveSteps_Success(t *testing.T) {
	uc, cb := setupBulkTestUseCase(t, "bulk_po_success", "manager")

	doc1, doc2 := uuid.New(), uuid.New()
	sub1, err := uc.SubmitDocument(context.Background(), SubmitDocumentDTO{
		DocumentType: "bulk_po_success", DocumentID: doc1, DocumentNumber: "PO-001", Amount: 1000,
		RequesterName: "Staff A", RequesterEmail: "staffa@example.com",
	})
	if err != nil || sub1.Request == nil {
		t.Fatalf("SubmitDocument 1 failed: %v", err)
	}
	sub2, err := uc.SubmitDocument(context.Background(), SubmitDocumentDTO{
		DocumentType: "bulk_po_success", DocumentID: doc2, DocumentNumber: "PO-002", Amount: 2000,
		RequesterName: "Staff B", RequesterEmail: "staffb@example.com",
	})
	if err != nil || sub2.Request == nil {
		t.Fatalf("SubmitDocument 2 failed: %v", err)
	}

	mgrCtx := actor.WithEmail(context.Background(), "manager@example.com")
	res, err := uc.BulkApproveSteps(mgrCtx, BulkActOnStepsDTO{
		RequestIDs: []uuid.UUID{sub1.Request.ID, sub2.Request.ID},
		ActorName:  "Manager One",
		ActorRole:  "manager",
		Comments:   "Batch approved",
	})
	if err != nil {
		t.Fatalf("BulkApproveSteps failed: %v", err)
	}
	if res.Total != 2 || len(res.Succeeded) != 2 || len(res.Failed) != 0 {
		t.Fatalf("expected 2 succeeded / 0 failed, got %+v", res)
	}
	if len(cb.approvedIDs) != 2 {
		t.Fatalf("expected 2 approval callbacks, got %d", len(cb.approvedIDs))
	}
	for _, r := range res.Succeeded {
		if r.Status != domain.StatusApproved {
			t.Fatalf("expected approved status, got %s", r.Status)
		}
	}
}

func TestBulkApproveSteps_PartialFailureAndDedup(t *testing.T) {
	uc, cb := setupBulkTestUseCase(t, "bulk_po_partial", "manager")

	validSub, err := uc.SubmitDocument(context.Background(), SubmitDocumentDTO{
		DocumentType: "bulk_po_partial", DocumentID: uuid.New(), DocumentNumber: "PO-VALID", Amount: 1000,
		RequesterName: "Staff A", RequesterEmail: "staffa@example.com",
	})
	if err != nil || validSub.Request == nil {
		t.Fatalf("SubmitDocument valid failed: %v", err)
	}
	selfSub, err := uc.SubmitDocument(context.Background(), SubmitDocumentDTO{
		DocumentType: "bulk_po_partial", DocumentID: uuid.New(), DocumentNumber: "PO-SELF", Amount: 1000,
		RequesterName: "Manager One", RequesterEmail: "manager@example.com",
	})
	if err != nil || selfSub.Request == nil {
		t.Fatalf("SubmitDocument self failed: %v", err)
	}
	unknownID := uuid.New()

	mgrCtx := actor.WithEmail(context.Background(), "manager@example.com")
	res, err := uc.BulkApproveSteps(mgrCtx, BulkActOnStepsDTO{
		RequestIDs: []uuid.UUID{validSub.Request.ID, validSub.Request.ID, uuid.Nil, selfSub.Request.ID, unknownID},
		ActorName:  "Manager One",
		ActorRole:  "manager",
	})
	if err != nil {
		t.Fatalf("BulkApproveSteps failed: %v", err)
	}
	if res.Total != 3 {
		t.Fatalf("expected deduplicated total=3, got %d", res.Total)
	}
	if len(res.Succeeded) != 1 || res.Succeeded[0].ID != validSub.Request.ID {
		t.Fatalf("expected only validSub to succeed, got %+v", res.Succeeded)
	}
	if len(res.Failed) != 2 {
		t.Fatalf("expected 2 failures, got %+v", res.Failed)
	}
	if res.Failed[0].RequestID != selfSub.Request.ID || res.Failed[0].DocumentNumber != "PO-SELF" || strings.TrimSpace(res.Failed[0].Error) == "" {
		t.Fatalf("expected selfSub failure with DocumentNumber PO-SELF, got %+v", res.Failed[0])
	}
	if res.Failed[1].RequestID != unknownID || res.Failed[1].DocumentNumber != "" || strings.TrimSpace(res.Failed[1].Error) == "" {
		t.Fatalf("expected unknownID failure without DocumentNumber, got %+v", res.Failed[1])
	}
	if len(cb.approvedIDs) != 1 {
		t.Fatalf("expected 1 approval callback, got %d", len(cb.approvedIDs))
	}
}

func TestBulkApproveSteps_EmptyIDs(t *testing.T) {
	uc, _ := setupBulkTestUseCase(t, "bulk_po_empty", "manager")

	if _, err := uc.BulkApproveSteps(context.Background(), BulkActOnStepsDTO{}); err == nil {
		t.Fatal("expected error for empty requestIds")
	}
	if _, err := uc.BulkApproveSteps(context.Background(), BulkActOnStepsDTO{RequestIDs: []uuid.UUID{uuid.Nil}}); err == nil {
		t.Fatal("expected error when only nil UUID is passed")
	}
}

func TestBulkRejectSteps_Success(t *testing.T) {
	uc, cb := setupBulkTestUseCase(t, "bulk_po_reject", "manager")

	sub1, err := uc.SubmitDocument(context.Background(), SubmitDocumentDTO{
		DocumentType: "bulk_po_reject", DocumentID: uuid.New(), DocumentNumber: "PO-R1", Amount: 1500,
		RequesterName: "Staff A", RequesterEmail: "staffa@example.com",
	})
	if err != nil || sub1.Request == nil {
		t.Fatalf("SubmitDocument 1 failed: %v", err)
	}
	sub2, err := uc.SubmitDocument(context.Background(), SubmitDocumentDTO{
		DocumentType: "bulk_po_reject", DocumentID: uuid.New(), DocumentNumber: "PO-R2", Amount: 2500,
		RequesterName: "Staff B", RequesterEmail: "staffb@example.com",
	})
	if err != nil || sub2.Request == nil {
		t.Fatalf("SubmitDocument 2 failed: %v", err)
	}

	mgrCtx := actor.WithEmail(context.Background(), "manager@example.com")
	res, err := uc.BulkRejectSteps(mgrCtx, BulkActOnStepsDTO{
		RequestIDs: []uuid.UUID{sub1.Request.ID, sub2.Request.ID},
		ActorName:  "Manager One",
		ActorRole:  "manager",
		Comments:   "Anggaran ditunda",
	})
	if err != nil {
		t.Fatalf("BulkRejectSteps failed: %v", err)
	}
	if res.Total != 2 || len(res.Succeeded) != 2 || len(res.Failed) != 0 {
		t.Fatalf("expected 2 succeeded / 0 failed, got %+v", res)
	}
	if len(cb.rejectedIDs) != 2 || cb.rejectedNote != "Anggaran ditunda" {
		t.Fatalf("expected 2 rejection callbacks with reason, got count=%d note=%q", len(cb.rejectedIDs), cb.rejectedNote)
	}
	for _, r := range res.Succeeded {
		if r.Status != domain.StatusRejected || r.Steps[0].Comments != "Anggaran ditunda" {
			t.Fatalf("expected rejected status with comments, got %+v", r)
		}
	}
}

func TestSubmitDocumentRejectsDuplicatePendingAndAllowsResubmitAfterRejection(t *testing.T) {
	repo := newMockApprovalRepo()
	uc := NewApprovalUseCase(repo)
	ctx := context.Background()

	_, err := uc.CreateWorkflow(ctx, CreateWorkflowDTO{
		DocumentType: "purchase_request",
		Name:         "Two-Level PR",
		MinAmount:    0,
		Levels: []WorkflowLevelDTO{
			{LevelOrder: 1, ApproverRole: "manager"},
			{LevelOrder: 2, ApproverRole: "owner"},
		},
	})
	if err != nil {
		t.Fatalf("CreateWorkflow failed: %v", err)
	}

	docID := uuid.New()
	sub1, err := uc.SubmitDocument(ctx, SubmitDocumentDTO{
		DocumentType:   "purchase_request",
		DocumentID:     docID,
		DocumentNumber: "PR-001",
		Amount:         100000,
		RequesterName:  "staff@x.com",
	})
	if err != nil || !sub1.RequiresApproval || sub1.Request == nil {
		t.Fatalf("first submit failed: %v %+v", err, sub1)
	}

	// Duplicate submit while pending must fail.
	if _, err := uc.SubmitDocument(ctx, SubmitDocumentDTO{
		DocumentType:   "purchase_request",
		DocumentID:     docID,
		DocumentNumber: "PR-001",
		Amount:         100000,
		RequesterName:  "staff@x.com",
	}); err == nil {
		t.Fatal("expected conflict on duplicate pending submission")
	}

	// Approve level 1 -> still pending at level 2.
	step1, err := uc.ApproveStep(ctx, sub1.Request.ID, ActOnStepDTO{ActorName: "mgr", ActorRole: "manager"})
	if err != nil || step1.Status != domain.StatusPending || step1.CurrentLevel != 2 {
		t.Fatalf("expected pending at level 2, got %+v err=%v", step1, err)
	}

	// Reject at level 2 -> rejected.
	rej, err := uc.RejectStep(ctx, sub1.Request.ID, ActOnStepDTO{ActorName: "owner", ActorRole: "owner", Comments: "kurang jelas"})
	if err != nil || rej.Status != domain.StatusRejected {
		t.Fatalf("expected rejected, got %+v err=%v", rej, err)
	}

	// Resubmit after rejection creates a brand new request starting at level 1.
	sub2, err := uc.SubmitDocument(ctx, SubmitDocumentDTO{
		DocumentType:   "purchase_request",
		DocumentID:     docID,
		DocumentNumber: "PR-001",
		Amount:         100000,
		RequesterName:  "staff@x.com",
	})
	if err != nil || !sub2.RequiresApproval || sub2.Request == nil {
		t.Fatalf("resubmit after rejection failed: %v %+v", err, sub2)
	}
	if sub2.Request.ID == sub1.Request.ID || sub2.Request.CurrentLevel != 1 || sub2.Request.Status != domain.StatusPending {
		t.Fatalf("expected fresh request at level 1, got %+v", sub2.Request)
	}
}

func TestSkipActorEmailFallbackAndResilientRoleNameMatch(t *testing.T) {
	repo := newMockApprovalRepo()
	uc := NewApprovalUseCase(repo)

	oldRoleID := uuid.New()
	recreatedRoleID := uuid.New()
	if _, err := uc.CreateWorkflow(context.Background(), CreateWorkflowDTO{
		DocumentType: "sales_order",
		Name:         "SO Flow",
		MinAmount:    0,
		Levels: []WorkflowLevelDTO{
			{LevelOrder: 1, ApproverRoleID: &oldRoleID, ApproverRole: "Finance"},
		},
	}); err != nil {
		t.Fatalf("CreateWorkflow failed: %v", err)
	}

	// Approver triggers lazy SubmitDocument with SkipActorEmailFallback: true
	approverCtx := actor.WithRoleIDs(
		actor.WithRoles(actor.WithEmail(context.Background(), "mimin@company.com"), []string{"staff", "Finance"}),
		[]uuid.UUID{recreatedRoleID},
	)
	sub, err := uc.SubmitDocument(approverCtx, SubmitDocumentDTO{
		DocumentType:           "sales_order",
		DocumentID:             uuid.New(),
		DocumentNumber:         "SO-LAZY-001",
		Amount:                 100000,
		RequesterName:          "Customer",
		RequesterEmail:         "",
		SkipActorEmailFallback: true,
	})
	if err != nil || !sub.RequiresApproval || sub.Request == nil {
		t.Fatalf("SubmitDocument failed: %v %+v", err, sub)
	}
	if sub.Request.RequesterEmail != "" {
		t.Fatalf("expected empty RequesterEmail with SkipActorEmailFallback=true, got %q", sub.Request.RequesterEmail)
	}

	// Resilient role matching: user holds recreatedRoleID (different UUID) but same role name "Finance"
	approved, err := uc.ApproveStep(approverCtx, sub.Request.ID, ActOnStepDTO{
		ActorName: "Ibu Mimin",
		ActorRole: "staff",
		Comments:  "OK",
	})
	if err != nil {
		t.Fatalf("expected resilient role-name match to succeed even after role recreation, got %v", err)
	}
	if approved.Status != domain.StatusApproved {
		t.Fatalf("expected approved status, got %q", approved.Status)
	}
}
