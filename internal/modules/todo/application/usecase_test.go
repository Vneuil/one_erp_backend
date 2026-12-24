// Runs against a real Postgres. Set TODO_TEST_PG_DSN to a scratch database:
//
//	TODO_TEST_PG_DSN="host=localhost user=postgres password=... dbname=todo_test sslmode=disable" go test ./internal/modules/todo/... ./internal/modules/user/...
package application_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	hrmDomain "github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	rbacDomain "github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	"github.com/divinecoid/one-backend/internal/modules/todo/application"
	"github.com/divinecoid/one-backend/internal/modules/todo/domain"
	"github.com/divinecoid/one-backend/internal/modules/todo/infrastructure"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	userInfra "github.com/divinecoid/one-backend/internal/modules/user/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type world struct {
	t                                        *testing.T
	db                                       *gorm.DB
	uc                                       *application.UseCase
	company                                  uuid.UUID
	ownerRole                                uuid.UUID
	owner, admin, boss, staff, peer, outside application.Caller
	notified                                 []string
}

func setup(t *testing.T) *world {
	dsn := os.Getenv("TODO_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TODO_TEST_PG_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&userDomain.User{}, &userDomain.UserRoleAssignment{}, &rbacDomain.Role{},
		&tenantDomain.CompanyMembership{}, &hrmDomain.Employee{},
		&domain.Todo{}, &domain.Comment{}, &domain.Attachment{}, &domain.Revision{}); err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, db: db, company: uuid.New()}
	person := func(name string, company uuid.UUID) application.Caller {
		u := &userDomain.User{CompanyID: &company, Name: name, Email: name + "-" + uuid.NewString() + "@test.local", PasswordHash: "x", Role: userDomain.RoleStaff, IsActive: true}
		must(t, db.Create(u).Error)
		return application.Caller{CompanyID: company, UserID: u.ID}
	}
	w.owner, w.admin, w.boss = person("owner", w.company), person("admin", w.company), person("boss", w.company)
	w.staff, w.peer = person("staff", w.company), person("peer", w.company)
	w.outside = person("outside", uuid.New())

	role := &rbacDomain.Role{CompanyID: w.company, Name: "Owner", JobDescription: "-", IsSystem: true}
	must(t, db.Create(role).Error)
	w.ownerRole = role.ID
	must(t, db.Create(&userDomain.UserRoleAssignment{UserID: w.owner.UserID, RoleID: role.ID}).Error)

	bossEmp := &hrmDomain.Employee{NIP: "B1", Name: "boss", Department: "d", Role: "r", UserID: &w.boss.UserID}
	must(t, db.Create(bossEmp).Error)
	must(t, db.Create(&hrmDomain.Employee{NIP: "S1", Name: "staff", Department: "d", Role: "r", UserID: &w.staff.UserID, ManagerID: &bossEmp.ID}).Error)

	w.uc = application.New(infrastructure.NewRepository(db), infrastructure.NewDirectory(db, db), storage.NewLocal(t.TempDir()),
		func(_ context.Context, email, title, _, _ string) {
			w.notified = append(w.notified, strings.SplitN(email, "-", 2)[0]+":"+title)
		})
	return w
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func status(err error) int {
	var e *apperrors.AppError
	if errors.As(err, &e) {
		return e.StatusCode
	}
	return 0
}

var ctx = context.Background()

func ptr(s string) *string { return &s }

func (w *world) create(c application.Caller, dto application.CreateDTO) *application.TodoDTO {
	w.t.Helper()
	out, err := w.uc.Create(ctx, c, dto)
	must(w.t, err)
	return out
}

func TestVisibility(t *testing.T) {
	w := setup(t)
	private := w.create(w.staff, application.CreateDTO{Title: "rahasia"})
	public := w.create(w.staff, application.CreateDTO{Title: "umum", Visibility: "public"})

	for name, c := range map[string]application.Caller{"peer": w.peer, "admin": w.admin, "boss": w.boss, "outside company": w.outside} {
		if _, err := w.uc.Get(ctx, c, private.ID); status(err) != 404 {
			t.Errorf("%s must not see a private todo, got %v", name, err)
		}
		if _, err := w.uc.Comments(ctx, c, private.ID); status(err) != 404 {
			t.Errorf("%s must not read its comments, got %v", name, err)
		}
	}
	if _, err := w.uc.Get(ctx, w.owner, private.ID); err != nil {
		t.Errorf("owner must see private todos: %v", err)
	}
	got, err := w.uc.Get(ctx, w.peer, public.ID)
	must(t, err)
	if got.CanEdit || got.CanChangeStatus || !got.CanComment {
		t.Errorf("peer rights on public todo: %+v", got)
	}
	if _, err := w.uc.Update(ctx, w.peer, public.ID, application.UpdateDTO{Title: ptr("x")}); status(err) != 403 {
		t.Errorf("peer edit: %v", err)
	}
	if err := w.uc.Delete(ctx, w.peer, public.ID); status(err) != 403 {
		t.Errorf("peer delete: %v", err)
	}
	// A company outside this one gets nothing even for public items.
	if _, err := w.uc.Get(ctx, w.outside, public.ID); status(err) != 404 {
		t.Errorf("other company: %v", err)
	}

	count := func(c application.Caller) int64 {
		_, n, err := w.uc.List(ctx, c, application.ListQuery{Scope: "team", Page: 1, PerPage: 50})
		must(t, err)
		return n
	}
	if n := count(w.peer); n != 1 {
		t.Errorf("peer team list = %d, want 1", n)
	}
	if n := count(w.owner); n != 2 {
		t.Errorf("owner team list = %d, want 2", n)
	}
}

func TestAssignment(t *testing.T) {
	w := setup(t)
	assign := func(from, to application.Caller) error {
		_, err := w.uc.Create(ctx, from, application.CreateDTO{Title: "tugas", AssigneeID: &to.UserID})
		return err
	}
	if err := assign(w.peer, w.staff); status(err) != 403 {
		t.Errorf("peer must not assign: %v", err)
	}
	if err := assign(w.admin, w.staff); status(err) != 403 {
		t.Errorf("admin without owner role must not assign: %v", err)
	}
	if err := assign(w.boss, w.peer); status(err) != 403 {
		t.Errorf("boss may only assign direct reports: %v", err)
	}
	if err := assign(w.owner, w.outside); status(err) != 403 {
		t.Errorf("owner must not assign outside the company: %v", err)
	}
	must(t, assign(w.owner, w.peer))

	task := w.create(w.boss, application.CreateDTO{Title: "tugas", AssigneeID: &w.staff.UserID})
	if task.AssignedByName != "boss" || task.UserName != "staff" {
		t.Errorf("assignment flag: %+v", task)
	}
	if _, err := w.uc.Update(ctx, w.staff, task.ID, application.UpdateDTO{Status: ptr("done")}); err != nil {
		t.Errorf("assignee changes status: %v", err)
	}
	if _, err := w.uc.Update(ctx, w.staff, task.ID, application.UpdateDTO{Title: ptr("lain")}); status(err) != 403 {
		t.Errorf("assignee must not rewrite: %v", err)
	}
	if err := w.uc.Delete(ctx, w.staff, task.ID); status(err) != 403 {
		t.Errorf("assignee must not delete: %v", err)
	}
	up, err := w.uc.Update(ctx, w.boss, task.ID, application.UpdateDTO{Title: ptr("revisi")})
	must(t, err)
	if up.EditedByOwnerAt != nil {
		t.Error("the assigner's edit is not an owner edit")
	}
}

func TestOwnerChangesAreFlaggedAndRecorded(t *testing.T) {
	w := setup(t)
	mine := w.create(w.staff, application.CreateDTO{Title: "asli", Visibility: "public"})

	got, err := w.uc.Update(ctx, w.owner, mine.ID, application.UpdateDTO{Title: ptr("diubah")})
	must(t, err)
	if got.EditedByOwnerAt == nil {
		t.Fatal("owner edit not flagged")
	}
	revs, err := w.uc.Revisions(ctx, w.staff, mine.ID)
	must(t, err)
	if len(revs) != 1 || revs[0].OldValue != "asli" || revs[0].NewValue != "diubah" {
		t.Fatalf("revisions = %+v", revs)
	}
	if revs, _ := w.uc.Revisions(ctx, w.peer, mine.ID); len(revs) != 0 {
		t.Error("a colleague must not read previous text")
	}

	must(t, w.uc.Delete(ctx, w.owner, mine.ID))
	got, err = w.uc.Get(ctx, w.staff, mine.ID)
	must(t, err)
	if got.DeletedByOwnerAt == nil || got.CanEdit || got.CanComment {
		t.Errorf("tombstone for the employee: %+v", got)
	}
	if _, err := w.uc.Get(ctx, w.peer, mine.ID); status(err) != 404 {
		t.Errorf("colleagues must not see it any more: %v", err)
	}

	// The employee deleting their own really removes it.
	other := w.create(w.staff, application.CreateDTO{Title: "buang"})
	must(t, w.uc.Delete(ctx, w.staff, other.ID))
	if _, err := w.uc.Get(ctx, w.owner, other.ID); status(err) != 404 {
		t.Errorf("own delete: %v", err)
	}
}

func TestCommentsAndAttachments(t *testing.T) {
	w := setup(t)
	todo := w.create(w.staff, application.CreateDTO{Title: "umum", Visibility: "public"})

	big := make([]byte, application.MaxImageBytes+1)
	for _, bad := range []application.Upload{{Name: "a.png", Content: big}, {Name: "a.exe", Content: []byte("x")}} {
		if _, err := w.uc.AddComment(ctx, w.peer, todo.ID, "x", []application.Upload{bad}); status(err) != 400 {
			t.Errorf("%s accepted: %v", bad.Name, err)
		}
	}
	w.notified = nil
	c, err := w.uc.AddComment(ctx, w.peer, todo.ID, "lihat ini", []application.Upload{{Name: "a.pdf", Content: big}})
	must(t, err)
	if len(c.Attachments) != 1 {
		t.Fatal("no attachment")
	}
	if len(w.notified) != 1 || !strings.HasPrefix(w.notified[0], "staff:") {
		t.Errorf("notified = %v", w.notified)
	}
	file := c.Attachments[0].ID
	if _, data, err := w.uc.Attachment(ctx, w.boss, file); err != nil || len(data) != len(big) {
		t.Errorf("download while public: %v", err)
	}

	// Making the todo private cuts colleagues off, files included.
	_, err = w.uc.Update(ctx, w.staff, todo.ID, application.UpdateDTO{Visibility: ptr("private")})
	must(t, err)
	for _, who := range []application.Caller{w.peer, w.boss, w.outside} {
		if _, _, err := w.uc.Attachment(ctx, who, file); status(err) != 404 {
			t.Errorf("download after private: %v", err)
		}
	}
	_, err = w.uc.Update(ctx, w.staff, todo.ID, application.UpdateDTO{Visibility: ptr("public")})
	must(t, err)

	if err := w.uc.UpdateComment(ctx, w.staff, todo.ID, c.ID, "bukan punyaku"); status(err) != 403 {
		t.Errorf("editing another's comment: %v", err)
	}
	must(t, w.uc.UpdateComment(ctx, w.owner, todo.ID, c.ID, "diubah owner"))
	must(t, w.uc.DeleteComment(ctx, w.owner, todo.ID, c.ID))

	list, err := w.uc.Comments(ctx, w.boss, todo.ID)
	must(t, err)
	if len(list) != 1 || !list[0].Hidden || list[0].Body != "" || len(list[0].Attachments) != 0 {
		t.Errorf("others see a placeholder: %+v", list)
	}
	if _, _, err := w.uc.Attachment(ctx, w.boss, file); status(err) != 404 {
		t.Errorf("file of an owner-deleted comment: %v", err)
	}
	list, _ = w.uc.Comments(ctx, w.peer, todo.ID)
	if list[0].Hidden || list[0].Body != "diubah owner" || list[0].EditedByOwnerAt == nil || list[0].DeletedByOwnerAt == nil {
		t.Errorf("author sees what was removed: %+v", list[0])
	}
	revs, _ := w.uc.Revisions(ctx, w.peer, todo.ID)
	if len(revs) != 2 || revs[1].OldValue != "lihat ini" {
		t.Errorf("author's history = %+v", revs)
	}
}

func TestMonitoringIsOwnerOnly(t *testing.T) {
	w := setup(t)
	w.create(w.staff, application.CreateDTO{Title: "telat", DueDate: "2020-01-01"})
	if _, err := w.uc.Monitoring(ctx, w.admin); status(err) != 403 {
		t.Errorf("admin monitoring: %v", err)
	}
	rows, err := w.uc.Monitoring(ctx, w.owner)
	must(t, err)
	for _, r := range rows {
		if r.UserName == "staff" && (r.Todo != 1 || r.Overdue != 1) {
			t.Errorf("staff summary = %+v", r)
		}
		if r.UserName == "outside" {
			t.Error("other company listed")
		}
	}
}

func TestOwnerRoleIsGuarded(t *testing.T) {
	w := setup(t)
	users := userInfra.NewUserRepository(w.db)
	as := func(c application.Caller) context.Context { return actor.WithUserID(ctx, c.UserID) }

	if err := users.ReplaceUserRoles(as(w.admin), w.admin.UserID, []uuid.UUID{w.ownerRole}); status(err) != 403 {
		t.Errorf("admin granting itself Owner: %v", err)
	}
	if err := users.ReplaceUserRoles(as(w.admin), w.owner.UserID, nil); status(err) != 403 {
		t.Errorf("admin revoking Owner: %v", err)
	}
	if err := users.Delete(as(w.admin), w.owner.UserID); status(err) != 403 {
		t.Errorf("admin deleting the Owner: %v", err)
	}
	u, err := users.GetByID(ctx, w.owner.UserID)
	must(t, err)
	u.Email = "takeover-" + uuid.NewString() + "@test.local"
	if err := users.Update(as(w.admin), u); status(err) != 403 {
		t.Errorf("admin changing the Owner's email: %v", err)
	}
	must(t, users.ReplaceUserRoles(as(w.owner), w.boss.UserID, []uuid.UUID{w.ownerRole}))
}
