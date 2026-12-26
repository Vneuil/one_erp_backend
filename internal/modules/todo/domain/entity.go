// Package domain holds the employee Todo List: personal tasks, tasks assigned by
// an Owner or direct manager, their comments and the history of Owner changes.
package domain

import (
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

const (
	StatusTodo       = "todo"
	StatusInProgress = "in_progress"
	StatusDone       = "done"

	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"

	VisibilityPublic  = "public"
	VisibilityPrivate = "private"

	ActionEdit   = "edit"
	ActionDelete = "delete"
)

// Todo lives in the company's tenant database. UserID is who has to do it;
// AssignedBy is set only when somebody else gave them the task.
type Todo struct {
	types.BaseEntity
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index"`
	UserID      uuid.UUID  `gorm:"type:uuid;not null;index"`
	AssignedBy  *uuid.UUID `gorm:"type:uuid;index"`
	Title       string     `gorm:"type:varchar(255);not null"`
	Description string     `gorm:"type:text"`
	Status      string     `gorm:"type:varchar(20);not null;default:'todo';index"`
	Priority    string     `gorm:"type:varchar(10);not null;default:'medium'"`
	DueDate     string     `gorm:"type:varchar(10)"` // YYYY-MM-DD, empty = none
	Visibility  string     `gorm:"type:varchar(10);not null;default:'private'"`
	CompletedAt *time.Time

	EditedByOwnerAt  *time.Time
	DeletedByOwnerAt *time.Time
}

func (Todo) TableName() string { return "todos" }

type Comment struct {
	types.BaseEntity
	TodoID uuid.UUID `gorm:"type:uuid;not null;index"`
	UserID uuid.UUID `gorm:"type:uuid;not null;index"`
	Body   string    `gorm:"type:text"`

	EditedAt         *time.Time
	EditedByOwnerAt  *time.Time
	DeletedByOwnerAt *time.Time

	Attachments []Attachment `gorm:"foreignKey:CommentID"`
}

func (Comment) TableName() string { return "todo_comments" }

type Attachment struct {
	types.BaseEntity
	CommentID   uuid.UUID `gorm:"type:uuid;not null;index"`
	FileName    string    `gorm:"type:varchar(255);not null"`
	StorageKey  string    `gorm:"type:text;not null"`
	ContentType string    `gorm:"type:varchar(150);not null"`
	Size        int64
}

func (Attachment) TableName() string { return "todo_comment_attachments" }

// Revision keeps what an Owner overwrote in somebody else's todo or comment.
type Revision struct {
	types.BaseEntity
	TodoID    uuid.UUID  `gorm:"type:uuid;not null;index"`
	CommentID *uuid.UUID `gorm:"type:uuid;index"`
	ActorID   uuid.UUID  `gorm:"type:uuid;not null"`
	Action    string     `gorm:"type:varchar(10);not null"`
	Field     string     `gorm:"type:varchar(30)"`
	OldValue  string     `gorm:"type:text"`
	NewValue  string     `gorm:"type:text"`
}

func (Revision) TableName() string { return "todo_revisions" }
