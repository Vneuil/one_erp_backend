package domain

import (
	"context"

	"github.com/google/uuid"
)

const (
	ScopeMine     = "mine"
	ScopeAssigned = "assigned"
	ScopeTeam     = "team"
)

type Filter struct {
	CompanyID uuid.UUID
	Viewer    Viewer
	Scope     string
	UserID    uuid.UUID // team scope: only this person's todos
	Status    string
	Priority  string
	Search    string
	Offset    int
	Limit     int
}

type Summary struct {
	UserID     uuid.UUID `json:"userId"`
	Todo       int64     `json:"todo"`
	InProgress int64     `json:"inProgress"`
	Done       int64     `json:"done"`
	Overdue    int64     `json:"overdue"`
}

type Repository interface {
	Transaction(ctx context.Context, fn func(Repository) error) error

	Create(ctx context.Context, t *Todo) error
	Get(ctx context.Context, companyID, id uuid.UUID) (*Todo, error) // nil, nil when absent
	Save(ctx context.Context, t *Todo) error
	Delete(ctx context.Context, t *Todo) error
	List(ctx context.Context, f Filter) ([]Todo, int64, error)
	Summaries(ctx context.Context, companyID uuid.UUID, today string) ([]Summary, error)
	CommentCounts(ctx context.Context, todoIDs []uuid.UUID) (map[uuid.UUID]int64, error)

	CreateComment(ctx context.Context, c *Comment) error
	GetComment(ctx context.Context, id uuid.UUID) (*Comment, error)
	ListComments(ctx context.Context, todoID uuid.UUID) ([]Comment, error)
	SaveComment(ctx context.Context, c *Comment) error
	DeleteComment(ctx context.Context, c *Comment) error
	GetAttachment(ctx context.Context, id uuid.UUID) (*Attachment, error)

	CreateRevisions(ctx context.Context, revs []Revision) error
	ListRevisions(ctx context.Context, todoID uuid.UUID) ([]Revision, error)
}
