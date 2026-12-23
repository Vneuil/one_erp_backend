package domain

import "github.com/google/uuid"

// Viewer is the signed-in person a permission question is asked for.
type Viewer struct {
	ID      uuid.UUID
	IsOwner bool
}

// IsAssigner reports whether v gave this task to someone else.
func (t *Todo) IsAssigner(v Viewer) bool { return t.AssignedBy != nil && *t.AssignedBy == v.ID }

// Involved is the people who may read a private or Owner-deleted todo.
func (t *Todo) Involved(v Viewer) bool { return v.IsOwner || t.UserID == v.ID || t.IsAssigner(v) }

func (t *Todo) CanView(v Viewer) bool {
	return t.Involved(v) || (t.Visibility == VisibilityPublic && t.DeletedByOwnerAt == nil)
}

// CanEdit covers content and deletion. Someone who was assigned a task may not
// rewrite or remove it.
func (t *Todo) CanEdit(v Viewer) bool {
	if t.DeletedByOwnerAt != nil {
		return false
	}
	return v.IsOwner || t.IsAssigner(v) || (t.UserID == v.ID && t.AssignedBy == nil)
}

func (t *Todo) CanChangeStatus(v Viewer) bool {
	return t.DeletedByOwnerAt == nil && (t.CanEdit(v) || t.UserID == v.ID)
}

func (t *Todo) CanComment(v Viewer) bool { return t.DeletedByOwnerAt == nil && t.CanView(v) }

// OwnerOverride reports whether a change by v must be flagged and recorded: an
// Owner touching something that is neither theirs nor a task they handed out.
func (t *Todo) OwnerOverride(v Viewer) bool {
	return v.IsOwner && t.UserID != v.ID && !t.IsAssigner(v)
}
