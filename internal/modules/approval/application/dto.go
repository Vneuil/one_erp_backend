package application

import (
	"time"

	"github.com/divinecoid/one-backend/internal/modules/approval/domain"
	"github.com/google/uuid"
)

type WorkflowLevelDTO struct {
	LevelOrder     int        `json:"levelOrder"`
	ApproverRoleID *uuid.UUID `json:"approverRoleId,omitempty"`
	ApproverRole   string     `json:"approverRole"`
	StepName       string     `json:"stepName,omitempty"`
}

type CreateWorkflowDTO struct {
	Condition    string             `json:"condition"`
	DocumentType string             `json:"documentType"`
	Name         string             `json:"name"`
	MinAmount    float64            `json:"minAmount"`
	MaxAmount    *float64           `json:"maxAmount"`
	Levels       []WorkflowLevelDTO `json:"levels"`
}

type UpdateWorkflowDTO struct {
	Condition    string             `json:"condition"`
	DocumentType string             `json:"documentType"`
	Name         string             `json:"name"`
	MinAmount    float64            `json:"minAmount"`
	MaxAmount    *float64           `json:"maxAmount"`
	IsActive     *bool              `json:"isActive,omitempty"`
	Levels       []WorkflowLevelDTO `json:"levels"`
}

type WorkflowResponseDTO struct {
	Condition    string             `json:"condition"`
	ID           uuid.UUID          `json:"id"`
	DocumentType string             `json:"documentType"`
	Name         string             `json:"name"`
	MinAmount    float64            `json:"minAmount"`
	MaxAmount    *float64           `json:"maxAmount"`
	IsActive     bool               `json:"isActive"`
	Levels       []WorkflowLevelDTO `json:"levels"`
	CreatedAt    time.Time          `json:"createdAt"`
}

func ToWorkflowResponse(w *domain.ApprovalWorkflow) WorkflowResponseDTO {
	levels := make([]WorkflowLevelDTO, len(w.Levels))
	for i, l := range w.Levels {
		levels[i] = WorkflowLevelDTO{
			LevelOrder:     l.LevelOrder,
			ApproverRoleID: l.ApproverRoleID,
			ApproverRole:   l.ApproverRole,
			StepName:       l.StepName,
		}
	}
	return WorkflowResponseDTO{
		ID: w.ID, Condition: w.Condition, DocumentType: w.DocumentType, Name: w.Name, MinAmount: w.MinAmount,
		MaxAmount: w.MaxAmount, IsActive: w.IsActive, Levels: levels, CreatedAt: w.CreatedAt,
	}
}

func ToWorkflowResponseList(items []domain.ApprovalWorkflow) []WorkflowResponseDTO {
	result := make([]WorkflowResponseDTO, len(items))
	for i, w := range items {
		result[i] = ToWorkflowResponse(&w)
	}
	return result
}

type StepResponseDTO struct {
	ID             uuid.UUID  `json:"id"`
	LevelOrder     int        `json:"levelOrder"`
	ApproverRoleID *uuid.UUID `json:"approverRoleId,omitempty"`
	ApproverRole   string     `json:"approverRole"`
	StepName       string     `json:"stepName,omitempty"`
	Status         string     `json:"status"`
	ActedByID      *uuid.UUID `json:"actedById,omitempty"`
	ActedByName    string     `json:"actedByName,omitempty"`
	ActedAt        *time.Time `json:"actedAt,omitempty"`
	Comments       string     `json:"comments,omitempty"`
}

type RequestResponseDTO struct {
	Category string `json:"category,omitempty"`
	ID             uuid.UUID         `json:"id"`
	WorkflowID     uuid.UUID         `json:"workflowId"`
	DocumentType   string            `json:"documentType"`
	DocumentID     uuid.UUID         `json:"documentId"`
	DocumentNumber string            `json:"documentNumber"`
	Amount         float64           `json:"amount"`
	Summary        string            `json:"summary,omitempty"`
	RequesterName  string            `json:"requesterName"`
	RequesterEmail string            `json:"requesterEmail,omitempty"`
	Status         string            `json:"status"`
	CurrentLevel   int               `json:"currentLevel"`
	Steps          []StepResponseDTO `json:"steps"`
	CreatedAt      time.Time         `json:"createdAt"`
}

func ToRequestResponse(r *domain.ApprovalRequest) RequestResponseDTO {
	steps := make([]StepResponseDTO, len(r.Steps))
	for i, s := range r.Steps {
		steps[i] = StepResponseDTO{
			ID: s.ID, LevelOrder: s.LevelOrder, ApproverRoleID: s.ApproverRoleID,
			ApproverRole: s.ApproverRole, StepName: s.StepName, Status: s.Status,
			ActedByID: s.ActedByID, ActedByName: s.ActedByName, ActedAt: s.ActedAt, Comments: s.Comments,
		}
	}
	return RequestResponseDTO{
		ID: r.ID, Category: r.Category, WorkflowID: r.WorkflowID, DocumentType: r.DocumentType, DocumentID: r.DocumentID,
		DocumentNumber: r.DocumentNumber, Amount: r.Amount, Summary: r.Summary,
		RequesterName: r.RequesterName, RequesterEmail: r.RequesterEmail,
		Status: r.Status, CurrentLevel: r.CurrentLevel, Steps: steps, CreatedAt: r.CreatedAt,
	}
}

func ToRequestResponseList(items []domain.ApprovalRequest) []RequestResponseDTO {
	result := make([]RequestResponseDTO, len(items))
	for i, r := range items {
		result[i] = ToRequestResponse(&r)
	}
	return result
}

type SubmitDocumentDTO struct {
	DocumentType   string
	DocumentID     uuid.UUID
	DocumentNumber string
	Amount         float64
	Summary        string
	RequesterID    *uuid.UUID
	RequesterName  string
	RequesterEmail string
	// SkipActorEmailFallback prevents lazy SubmitDocument calls triggered by an
	// approver/rejector from accidentally recording the approver as the requester
	// (which would trigger a false self-approval 403).
	SkipActorEmailFallback bool `json:"-"`
	// SalesOrderLinked picks between Sales Order and internal stock workflows.
	SalesOrderLinked bool
	// Category is copied onto the request (see domain.ApprovalRequest.Category).
	Category string
}

type SubmitResultDTO struct {
	RequiresApproval bool                `json:"requiresApproval"`
	Request          *RequestResponseDTO `json:"request,omitempty"`
}

type ActOnStepDTO struct {
	ActorName string `json:"actorName"`
	ActorRole string `json:"actorRole"`
	Comments  string `json:"comments"`
}

type BulkActOnStepsDTO struct {
	RequestIDs []uuid.UUID `json:"requestIds"`
	ActorName  string      `json:"actorName"`
	ActorRole  string      `json:"actorRole"`
	Comments   string      `json:"comments"`
}

type BulkActFailureDTO struct {
	RequestID      uuid.UUID `json:"requestId"`
	DocumentNumber string    `json:"documentNumber,omitempty"`
	Error          string    `json:"error"`
}

type BulkActResultDTO struct {
	Succeeded []RequestResponseDTO `json:"succeeded"`
	Failed    []BulkActFailureDTO  `json:"failed"`
	Total     int                  `json:"total"`
}
