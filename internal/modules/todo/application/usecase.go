// Package application enforces who may see and change a todo.
package application

import (
	"context"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/todo/domain"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/inbox"
	"github.com/google/uuid"
)

const (
	MaxImageBytes = 2 << 20
	MaxFiles      = 5
	maxTitle      = 255
	maxText       = 10_000
)

var jakarta = time.FixedZone("WIB", 7*60*60)

type UseCase struct {
	repo   domain.Repository
	dir    Directory
	store  storage.Storage
	notify inbox.Sender
	now    func() time.Time
}

func New(repo domain.Repository, dir Directory, store storage.Storage, notify inbox.Sender) *UseCase {
	return &UseCase{repo: repo, dir: dir, store: store, notify: notify, now: time.Now}
}

func (uc *UseCase) today() string { return uc.now().In(jakarta).Format("2006-01-02") }

func (uc *UseCase) viewer(ctx context.Context, c Caller) (domain.Viewer, error) {
	owner, err := uc.dir.IsOwner(ctx, c.CompanyID, c.UserID)
	if err != nil {
		return domain.Viewer{}, apperrors.NewInternal(err, "Gagal memeriksa hak akses")
	}
	return domain.Viewer{ID: c.UserID, IsOwner: owner}, nil
}

func internal(err error) error { return apperrors.NewInternal(err, "Gagal memproses todo") }

// load returns a todo the caller may see. One they may not see is reported as
// missing, so its existence does not leak.
func (uc *UseCase) load(ctx context.Context, c Caller, id uuid.UUID) (*domain.Todo, domain.Viewer, error) {
	v, err := uc.viewer(ctx, c)
	if err != nil {
		return nil, v, err
	}
	t, err := uc.repo.Get(ctx, c.CompanyID, id)
	if err != nil {
		return nil, v, internal(err)
	}
	if t == nil || !t.CanView(v) {
		return nil, v, apperrors.NewNotFound("Todo tidak ditemukan")
	}
	return t, v, nil
}

// Context tells the screen who the caller is and whom they may give tasks to:
// an Owner anybody, otherwise only direct reports.
func (uc *UseCase) Context(ctx context.Context, c Caller) (*ContextDTO, error) {
	v, err := uc.viewer(ctx, c)
	if err != nil {
		return nil, err
	}
	people, err := uc.assignable(ctx, c, v)
	if err != nil {
		return nil, err
	}
	return &ContextDTO{UserID: c.UserID, IsOwner: v.IsOwner, Assignees: people}, nil
}

func (uc *UseCase) assignable(ctx context.Context, c Caller, v domain.Viewer) ([]Person, error) {
	var people []Person
	var err error
	if v.IsOwner {
		people, err = uc.dir.Members(ctx, c.CompanyID)
	} else {
		people, err = uc.dir.DirectReports(ctx, c.CompanyID, c.UserID)
	}
	if err != nil {
		return nil, internal(err)
	}
	out := make([]Person, 0, len(people))
	for _, p := range people {
		if p.ID != c.UserID {
			out = append(out, p)
		}
	}
	return out, nil
}

func oneOf(value, label string, allowed ...string) error {
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	return apperrors.NewBadRequest(label + " tidak valid")
}

func validate(t *domain.Todo) error {
	if t.Title == "" {
		return apperrors.NewBadRequest("Judul wajib diisi")
	}
	if utf8.RuneCountInString(t.Title) > maxTitle {
		return apperrors.NewBadRequest("Judul maksimal 255 karakter")
	}
	if utf8.RuneCountInString(t.Description) > maxText {
		return apperrors.NewBadRequest("Deskripsi terlalu panjang")
	}
	if t.DueDate != "" {
		if _, err := time.Parse("2006-01-02", t.DueDate); err != nil {
			return apperrors.NewBadRequest("Deadline tidak valid")
		}
	}
	if err := oneOf(t.Status, "Status", domain.StatusTodo, domain.StatusInProgress, domain.StatusDone); err != nil {
		return err
	}
	if err := oneOf(t.Priority, "Prioritas", domain.PriorityLow, domain.PriorityMedium, domain.PriorityHigh); err != nil {
		return err
	}
	return oneOf(t.Visibility, "Visibilitas", domain.VisibilityPublic, domain.VisibilityPrivate)
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func (uc *UseCase) stampCompleted(t *domain.Todo) {
	if t.Status != domain.StatusDone {
		t.CompletedAt = nil
	} else if t.CompletedAt == nil {
		now := uc.now().UTC()
		t.CompletedAt = &now
	}
}

func (uc *UseCase) Create(ctx context.Context, c Caller, dto CreateDTO) (*TodoDTO, error) {
	v, err := uc.viewer(ctx, c)
	if err != nil {
		return nil, err
	}
	t := &domain.Todo{
		CompanyID: c.CompanyID, UserID: c.UserID,
		Title: strings.TrimSpace(dto.Title), Description: strings.TrimSpace(dto.Description),
		Status: orDefault(dto.Status, domain.StatusTodo), Priority: orDefault(dto.Priority, domain.PriorityMedium),
		DueDate: dto.DueDate, Visibility: orDefault(dto.Visibility, domain.VisibilityPrivate),
	}
	if dto.AssigneeID != nil && *dto.AssigneeID != uuid.Nil && *dto.AssigneeID != c.UserID {
		people, err := uc.assignable(ctx, c, v)
		if err != nil {
			return nil, err
		}
		allowed := false
		for _, p := range people {
			allowed = allowed || p.ID == *dto.AssigneeID
		}
		if !allowed {
			return nil, apperrors.NewForbidden("Anda hanya bisa memberi tugas ke bawahan langsung")
		}
		by := c.UserID
		t.UserID, t.AssignedBy = *dto.AssigneeID, &by
	}
	if err := validate(t); err != nil {
		return nil, err
	}
	uc.stampCompleted(t)
	if err := uc.repo.Create(ctx, t); err != nil {
		return nil, internal(err)
	}
	if t.AssignedBy != nil {
		uc.send(ctx, c, t, []uuid.UUID{t.UserID}, "Tugas baru untuk Anda", "memberi Anda tugas")
	}
	return uc.one(ctx, v, t)
}

func (uc *UseCase) Get(ctx context.Context, c Caller, id uuid.UUID) (*TodoDTO, error) {
	t, v, err := uc.load(ctx, c, id)
	if err != nil {
		return nil, err
	}
	return uc.one(ctx, v, t)
}

func (uc *UseCase) List(ctx context.Context, c Caller, q ListQuery) ([]TodoDTO, int64, error) {
	v, err := uc.viewer(ctx, c)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := uc.repo.List(ctx, domain.Filter{
		CompanyID: c.CompanyID, Viewer: v, Scope: q.Scope, UserID: q.UserID,
		Status: q.Status, Priority: q.Priority, Search: q.Search,
		Offset: (q.Page - 1) * q.PerPage, Limit: q.PerPage,
	})
	if err != nil {
		return nil, 0, internal(err)
	}
	out, err := uc.present(ctx, v, items)
	return out, total, err
}

func (uc *UseCase) Update(ctx context.Context, c Caller, id uuid.UUID, dto UpdateDTO) (*TodoDTO, error) {
	t, v, err := uc.load(ctx, c, id)
	if err != nil {
		return nil, err
	}
	next := *t
	var changes []domain.Revision
	contentChanged := false
	set := func(field string, target *string, value *string, trim bool) {
		if value == nil {
			return
		}
		s := *value
		if trim {
			s = strings.TrimSpace(s)
		}
		if s == *target {
			return
		}
		changes = append(changes, domain.Revision{TodoID: t.ID, ActorID: c.UserID, Action: domain.ActionEdit, Field: field, OldValue: *target, NewValue: s})
		*target = s
		if field != "status" {
			contentChanged = true
		}
	}
	set("title", &next.Title, dto.Title, true)
	set("description", &next.Description, dto.Description, true)
	set("status", &next.Status, dto.Status, false)
	set("priority", &next.Priority, dto.Priority, false)
	set("dueDate", &next.DueDate, dto.DueDate, false)
	set("visibility", &next.Visibility, dto.Visibility, false)

	if len(changes) == 0 {
		return uc.one(ctx, v, t)
	}
	if (contentChanged && !t.CanEdit(v)) || !t.CanChangeStatus(v) {
		return nil, apperrors.NewForbidden("Anda tidak boleh mengubah todo ini")
	}
	if err := validate(&next); err != nil {
		return nil, err
	}
	uc.stampCompleted(&next)
	override := t.OwnerOverride(v)
	if override {
		now := uc.now().UTC()
		next.EditedByOwnerAt = &now
	} else {
		changes = nil
	}
	err = uc.repo.Transaction(ctx, func(tx domain.Repository) error {
		if err := tx.Save(ctx, &next); err != nil {
			return err
		}
		return tx.CreateRevisions(ctx, changes)
	})
	if err != nil {
		return nil, internal(err)
	}
	if override {
		uc.send(ctx, c, &next, []uuid.UUID{next.UserID}, "Todo Anda diubah Owner", "mengubah todo")
	}
	return uc.one(ctx, v, &next)
}

// Delete removes a todo. When an Owner deletes someone else's, it stays visible
// (read-only) to the people involved, marked as deleted by the Owner.
func (uc *UseCase) Delete(ctx context.Context, c Caller, id uuid.UUID) error {
	t, v, err := uc.load(ctx, c, id)
	if err != nil {
		return err
	}
	if !t.CanEdit(v) {
		return apperrors.NewForbidden("Anda tidak boleh menghapus todo ini")
	}
	if !t.OwnerOverride(v) {
		if err := uc.repo.Delete(ctx, t); err != nil {
			return internal(err)
		}
		return nil
	}
	now := uc.now().UTC()
	t.DeletedByOwnerAt = &now
	err = uc.repo.Transaction(ctx, func(tx domain.Repository) error {
		if err := tx.Save(ctx, t); err != nil {
			return err
		}
		return tx.CreateRevisions(ctx, []domain.Revision{{TodoID: t.ID, ActorID: c.UserID, Action: domain.ActionDelete}})
	})
	if err != nil {
		return internal(err)
	}
	uc.send(ctx, c, t, []uuid.UUID{t.UserID}, "Todo Anda dihapus Owner", "menghapus todo")
	return nil
}

func (uc *UseCase) Monitoring(ctx context.Context, c Caller) ([]SummaryDTO, error) {
	v, err := uc.viewer(ctx, c)
	if err != nil {
		return nil, err
	}
	if !v.IsOwner {
		return nil, apperrors.NewForbidden("Hanya Owner yang dapat memantau todo tim")
	}
	sums, err := uc.repo.Summaries(ctx, c.CompanyID, uc.today())
	if err != nil {
		return nil, internal(err)
	}
	byUser := map[uuid.UUID]domain.Summary{}
	for _, s := range sums {
		byUser[s.UserID] = s
	}
	members, err := uc.dir.Members(ctx, c.CompanyID)
	if err != nil {
		return nil, internal(err)
	}
	out := make([]SummaryDTO, 0, len(members))
	for _, m := range members {
		if m.ID == c.UserID {
			continue
		}
		s := byUser[m.ID]
		out = append(out, SummaryDTO{UserID: m.ID, UserName: m.Name, Todo: s.Todo, InProgress: s.InProgress, Done: s.Done, Overdue: s.Overdue})
	}
	return out, nil
}

// --- comments

func commentText(body string) (string, error) {
	body = strings.TrimSpace(body)
	if utf8.RuneCountInString(body) > maxText {
		return "", apperrors.NewBadRequest("Komentar terlalu panjang")
	}
	return body, nil
}

func checkUpload(u Upload) error {
	switch strings.ToLower(filepath.Ext(u.Name)) {
	case ".png", ".jpg", ".jpeg":
		if len(u.Content) > MaxImageBytes {
			return apperrors.NewBadRequest("Ukuran gambar maksimal 2 MB: " + u.Name)
		}
	}
	_, err := attachment.Check(u.Name, u.Content)
	return err
}

func (uc *UseCase) AddComment(ctx context.Context, c Caller, todoID uuid.UUID, body string, files []Upload) (*CommentDTO, error) {
	t, v, err := uc.load(ctx, c, todoID)
	if err != nil {
		return nil, err
	}
	if !t.CanComment(v) {
		return nil, apperrors.NewForbidden("Todo ini sudah tidak bisa dikomentari")
	}
	if body, err = commentText(body); err != nil {
		return nil, err
	}
	if body == "" && len(files) == 0 {
		return nil, apperrors.NewBadRequest("Isi komentar atau lampirkan file")
	}
	if len(files) > MaxFiles {
		return nil, apperrors.NewBadRequest("Maksimal 5 file per komentar")
	}
	// Reject the whole comment before anything is stored.
	for _, f := range files {
		if err := checkUpload(f); err != nil {
			return nil, err
		}
	}
	comment := &domain.Comment{TodoID: t.ID, UserID: c.UserID, Body: body}
	discard := func() {
		for _, a := range comment.Attachments {
			attachment.Discard(ctx, uc.store, a.StorageKey)
		}
	}
	for _, f := range files {
		s, err := attachment.Save(ctx, uc.store, "todos/"+c.CompanyID.String(), f.Name, f.Content)
		if err != nil {
			discard()
			return nil, err
		}
		comment.Attachments = append(comment.Attachments, domain.Attachment{FileName: s.Name, StorageKey: s.Key, ContentType: s.ContentType, Size: s.Size})
	}
	if err := uc.repo.CreateComment(ctx, comment); err != nil {
		discard()
		return nil, internal(err)
	}
	// Tell the doer, the assigner and everyone already in the thread.
	to := []uuid.UUID{t.UserID}
	if t.AssignedBy != nil {
		to = append(to, *t.AssignedBy)
	}
	if prev, err := uc.repo.ListComments(ctx, t.ID); err == nil {
		for _, p := range prev {
			to = append(to, p.UserID)
		}
	}
	uc.send(ctx, c, t, to, "Komentar baru di Todo", "mengomentari todo")
	out, err := uc.presentComments(ctx, t, v, []domain.Comment{*comment})
	if err != nil {
		return nil, err
	}
	return &out[0], nil
}

func (uc *UseCase) Comments(ctx context.Context, c Caller, todoID uuid.UUID) ([]CommentDTO, error) {
	t, v, err := uc.load(ctx, c, todoID)
	if err != nil {
		return nil, err
	}
	list, err := uc.repo.ListComments(ctx, t.ID)
	if err != nil {
		return nil, internal(err)
	}
	return uc.presentComments(ctx, t, v, list)
}

// ownComment loads a comment the caller may change: their own, or any for an Owner.
func (uc *UseCase) ownComment(ctx context.Context, c Caller, todoID, commentID uuid.UUID) (*domain.Todo, domain.Viewer, *domain.Comment, error) {
	t, v, err := uc.load(ctx, c, todoID)
	if err != nil {
		return nil, v, nil, err
	}
	m, err := uc.repo.GetComment(ctx, commentID)
	if err != nil {
		return nil, v, nil, internal(err)
	}
	if m == nil || m.TodoID != t.ID {
		return nil, v, nil, apperrors.NewNotFound("Komentar tidak ditemukan")
	}
	if !t.CanComment(v) || m.DeletedByOwnerAt != nil || (m.UserID != c.UserID && !v.IsOwner) {
		return nil, v, nil, apperrors.NewForbidden("Anda tidak boleh mengubah komentar ini")
	}
	return t, v, m, nil
}

func (uc *UseCase) UpdateComment(ctx context.Context, c Caller, todoID, commentID uuid.UUID, body string) error {
	t, _, m, err := uc.ownComment(ctx, c, todoID, commentID)
	if err != nil {
		return err
	}
	if body, err = commentText(body); err != nil {
		return err
	}
	if body == "" && len(m.Attachments) == 0 {
		return apperrors.NewBadRequest("Komentar tidak boleh kosong")
	}
	if body == m.Body {
		return nil
	}
	now := uc.now().UTC()
	var revs []domain.Revision
	if m.UserID != c.UserID {
		revs = append(revs, domain.Revision{TodoID: t.ID, CommentID: &m.ID, ActorID: c.UserID, Action: domain.ActionEdit, Field: "comment", OldValue: m.Body, NewValue: body})
		m.EditedByOwnerAt = &now
	} else {
		m.EditedAt = &now
	}
	m.Body = body
	err = uc.repo.Transaction(ctx, func(tx domain.Repository) error {
		if err := tx.SaveComment(ctx, m); err != nil {
			return err
		}
		return tx.CreateRevisions(ctx, revs)
	})
	if err != nil {
		return internal(err)
	}
	if len(revs) > 0 {
		uc.send(ctx, c, t, []uuid.UUID{m.UserID}, "Komentar Anda diubah Owner", "mengubah komentar Anda di todo")
	}
	return nil
}

func (uc *UseCase) DeleteComment(ctx context.Context, c Caller, todoID, commentID uuid.UUID) error {
	t, _, m, err := uc.ownComment(ctx, c, todoID, commentID)
	if err != nil {
		return err
	}
	if m.UserID == c.UserID {
		if err := uc.repo.DeleteComment(ctx, m); err != nil {
			return internal(err)
		}
		for _, a := range m.Attachments {
			attachment.Discard(ctx, uc.store, a.StorageKey)
		}
		return nil
	}
	now := uc.now().UTC()
	m.DeletedByOwnerAt = &now
	err = uc.repo.Transaction(ctx, func(tx domain.Repository) error {
		if err := tx.SaveComment(ctx, m); err != nil {
			return err
		}
		return tx.CreateRevisions(ctx, []domain.Revision{{TodoID: t.ID, CommentID: &m.ID, ActorID: c.UserID, Action: domain.ActionDelete, Field: "comment", OldValue: m.Body}})
	})
	if err != nil {
		return internal(err)
	}
	uc.send(ctx, c, t, []uuid.UUID{m.UserID}, "Komentar Anda dihapus Owner", "menghapus komentar Anda di todo")
	return nil
}

func commentHidden(m *domain.Comment, v domain.Viewer) bool {
	return m.DeletedByOwnerAt != nil && !v.IsOwner && m.UserID != v.ID
}

// Attachment returns a stored file after re-checking that the caller may still
// see the todo it belongs to. Files are only ever addressed by their record id.
func (uc *UseCase) Attachment(ctx context.Context, c Caller, id uuid.UUID) (*domain.Attachment, []byte, error) {
	notFound := apperrors.NewNotFound("File tidak ditemukan")
	a, err := uc.repo.GetAttachment(ctx, id)
	if err != nil {
		return nil, nil, internal(err)
	}
	if a == nil {
		return nil, nil, notFound
	}
	m, err := uc.repo.GetComment(ctx, a.CommentID)
	if err != nil {
		return nil, nil, internal(err)
	}
	if m == nil {
		return nil, nil, notFound
	}
	_, v, err := uc.load(ctx, c, m.TodoID)
	if err != nil || commentHidden(m, v) {
		return nil, nil, notFound
	}
	data, err := attachment.Load(ctx, uc.store, a.StorageKey)
	if err != nil {
		return nil, nil, err
	}
	return a, data, nil
}

// Revisions lists what the Owner changed. It can hold text from before a todo
// was made public, so colleagues who merely see the todo get nothing.
func (uc *UseCase) Revisions(ctx context.Context, c Caller, todoID uuid.UUID) ([]RevisionDTO, error) {
	t, v, err := uc.load(ctx, c, todoID)
	if err != nil {
		return nil, err
	}
	revs, err := uc.repo.ListRevisions(ctx, t.ID)
	if err != nil {
		return nil, internal(err)
	}
	comments, err := uc.repo.ListComments(ctx, t.ID)
	if err != nil {
		return nil, internal(err)
	}
	mine := map[uuid.UUID]bool{}
	for _, m := range comments {
		mine[m.ID] = m.UserID == c.UserID
	}
	ids := make([]uuid.UUID, 0, len(revs))
	for _, r := range revs {
		ids = append(ids, r.ActorID)
	}
	people, err := uc.dir.People(ctx, ids)
	if err != nil {
		return nil, internal(err)
	}
	out := []RevisionDTO{}
	for _, r := range revs {
		if r.CommentID != nil {
			if !v.IsOwner && !mine[*r.CommentID] {
				continue
			}
		} else if !t.Involved(v) {
			continue
		}
		out = append(out, RevisionDTO{ID: r.ID, CommentID: r.CommentID, ActorName: people[r.ActorID].Name,
			Action: r.Action, Field: r.Field, OldValue: r.OldValue, NewValue: r.NewValue, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

// --- presentation

func (uc *UseCase) one(ctx context.Context, v domain.Viewer, t *domain.Todo) (*TodoDTO, error) {
	out, err := uc.present(ctx, v, []domain.Todo{*t})
	if err != nil {
		return nil, err
	}
	return &out[0], nil
}

func (uc *UseCase) present(ctx context.Context, v domain.Viewer, items []domain.Todo) ([]TodoDTO, error) {
	var userIDs, todoIDs []uuid.UUID
	for _, t := range items {
		todoIDs = append(todoIDs, t.ID)
		userIDs = append(userIDs, t.UserID)
		if t.AssignedBy != nil {
			userIDs = append(userIDs, *t.AssignedBy)
		}
	}
	people, err := uc.dir.People(ctx, userIDs)
	if err != nil {
		return nil, internal(err)
	}
	counts, err := uc.repo.CommentCounts(ctx, todoIDs)
	if err != nil {
		return nil, internal(err)
	}
	today := uc.today()
	out := make([]TodoDTO, 0, len(items))
	for i := range items {
		t := &items[i]
		d := TodoDTO{
			ID: t.ID, UserID: t.UserID, UserName: people[t.UserID].Name, AssignedBy: t.AssignedBy,
			Title: t.Title, Description: t.Description, Status: t.Status, Priority: t.Priority,
			DueDate: t.DueDate, Visibility: t.Visibility,
			Overdue:      t.Status != domain.StatusDone && t.DueDate != "" && t.DueDate < today,
			CommentCount: counts[t.ID], CompletedAt: t.CompletedAt, CreatedAt: t.CreatedAt,
			EditedByOwnerAt: t.EditedByOwnerAt, DeletedByOwnerAt: t.DeletedByOwnerAt,
			CanEdit: t.CanEdit(v), CanChangeStatus: t.CanChangeStatus(v), CanComment: t.CanComment(v),
			CanViewHistory: t.Involved(v),
		}
		if t.AssignedBy != nil {
			d.AssignedByName = people[*t.AssignedBy].Name
		}
		out = append(out, d)
	}
	return out, nil
}

func (uc *UseCase) presentComments(ctx context.Context, t *domain.Todo, v domain.Viewer, list []domain.Comment) ([]CommentDTO, error) {
	ids := make([]uuid.UUID, 0, len(list))
	for _, m := range list {
		ids = append(ids, m.UserID)
	}
	people, err := uc.dir.People(ctx, ids)
	if err != nil {
		return nil, internal(err)
	}
	out := make([]CommentDTO, 0, len(list))
	for i := range list {
		m := &list[i]
		d := CommentDTO{
			ID: m.ID, UserID: m.UserID, UserName: people[m.UserID].Name, CreatedAt: m.CreatedAt,
			EditedAt: m.EditedAt, EditedByOwnerAt: m.EditedByOwnerAt, DeletedByOwnerAt: m.DeletedByOwnerAt,
			Attachments: []AttachmentDTO{}, Hidden: commentHidden(m, v),
			CanEdit: t.CanComment(v) && m.DeletedByOwnerAt == nil && (m.UserID == v.ID || v.IsOwner),
		}
		if !d.Hidden {
			d.Body = m.Body
			for _, a := range m.Attachments {
				d.Attachments = append(d.Attachments, AttachmentDTO{ID: a.ID, FileName: a.FileName, ContentType: a.ContentType, Size: a.Size})
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// send notifies the given people, skipping the actor and anyone who can no
// longer see the todo.
func (uc *UseCase) send(ctx context.Context, c Caller, t *domain.Todo, to []uuid.UUID, title, verb string) {
	if uc.notify == nil {
		return
	}
	people, err := uc.dir.People(ctx, append(to, c.UserID))
	if err != nil {
		return
	}
	sent := map[uuid.UUID]bool{c.UserID: true}
	for _, id := range to {
		if sent[id] {
			continue
		}
		sent[id] = true
		owner, err := uc.dir.IsOwner(ctx, c.CompanyID, id)
		if err != nil || !t.CanView(domain.Viewer{ID: id, IsOwner: owner}) {
			continue
		}
		uc.notify(ctx, people[id].Email, title, people[c.UserID].Name+" "+verb+" \""+t.Title+"\"", "/todos?id="+t.ID.String())
	}
}
