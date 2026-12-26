package application

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Person struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
}

// Directory is what the todo rules need to know about people.
type Directory interface {
	Members(ctx context.Context, companyID uuid.UUID) ([]Person, error)
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
	IsOwner(ctx context.Context, companyID, userID uuid.UUID) (bool, error)
	DirectReports(ctx context.Context, companyID, userID uuid.UUID) ([]Person, error)
}

// Caller is the signed-in account.
type Caller struct {
	CompanyID uuid.UUID
	UserID    uuid.UUID
}

type CreateDTO struct {
	AssigneeID  *uuid.UUID `json:"assigneeId"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Priority    string     `json:"priority"`
	DueDate     string     `json:"dueDate"`
	Visibility  string     `json:"visibility"`
}

// UpdateDTO changes only the fields that are present.
type UpdateDTO struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
	Priority    *string `json:"priority"`
	DueDate     *string `json:"dueDate"`
	Visibility  *string `json:"visibility"`
}

type ListQuery struct {
	Scope    string
	UserID   uuid.UUID
	Status   string
	Priority string
	Search   string
	Page     int
	PerPage  int
}

type TodoDTO struct {
	ID               uuid.UUID  `json:"id"`
	UserID           uuid.UUID  `json:"userId"`
	UserName         string     `json:"userName"`
	AssignedBy       *uuid.UUID `json:"assignedBy,omitempty"`
	AssignedByName   string     `json:"assignedByName,omitempty"`
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	Status           string     `json:"status"`
	Priority         string     `json:"priority"`
	DueDate          string     `json:"dueDate"`
	Visibility       string     `json:"visibility"`
	Overdue          bool       `json:"overdue"`
	CommentCount     int64      `json:"commentCount"`
	CompletedAt      *time.Time `json:"completedAt,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	EditedByOwnerAt  *time.Time `json:"editedByOwnerAt,omitempty"`
	DeletedByOwnerAt *time.Time `json:"deletedByOwnerAt,omitempty"`

	CanEdit         bool `json:"canEdit"`
	CanChangeStatus bool `json:"canChangeStatus"`
	CanComment      bool `json:"canComment"`
	CanViewHistory  bool `json:"canViewHistory"`
}

type AttachmentDTO struct {
	ID          uuid.UUID `json:"id"`
	FileName    string    `json:"fileName"`
	ContentType string    `json:"contentType"`
	Size        int64     `json:"size"`
}

type CommentDTO struct {
	ID               uuid.UUID       `json:"id"`
	UserID           uuid.UUID       `json:"userId"`
	UserName         string          `json:"userName"`
	Body             string          `json:"body"`
	Hidden           bool            `json:"hidden"` // deleted by the Owner and not yours
	CreatedAt        time.Time       `json:"createdAt"`
	EditedAt         *time.Time      `json:"editedAt,omitempty"`
	EditedByOwnerAt  *time.Time      `json:"editedByOwnerAt,omitempty"`
	DeletedByOwnerAt *time.Time      `json:"deletedByOwnerAt,omitempty"`
	Attachments      []AttachmentDTO `json:"attachments"`
	CanEdit          bool            `json:"canEdit"`
}

type RevisionDTO struct {
	ID        uuid.UUID  `json:"id"`
	CommentID *uuid.UUID `json:"commentId,omitempty"`
	ActorName string     `json:"actorName"`
	Action    string     `json:"action"`
	Field     string     `json:"field"`
	OldValue  string     `json:"oldValue"`
	NewValue  string     `json:"newValue"`
	CreatedAt time.Time  `json:"createdAt"`
}

type ContextDTO struct {
	UserID    uuid.UUID `json:"userId"`
	IsOwner   bool      `json:"isOwner"`
	Assignees []Person  `json:"assignees"`
}

type SummaryDTO struct {
	UserID     uuid.UUID `json:"userId"`
	UserName   string    `json:"userName"`
	Todo       int64     `json:"todo"`
	InProgress int64     `json:"inProgress"`
	Done       int64     `json:"done"`
	Overdue    int64     `json:"overdue"`
}

// Upload is one file sent with a comment.
type Upload struct {
	Name    string
	Content []byte
}
