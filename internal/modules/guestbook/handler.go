package guestbook

import (
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type handler struct {
	reg     *registry
	manager *tenantMgr.Manager
}

func (h *handler) svc(db *gorm.DB) *service {
	return &service{repo: newRepository(db), reg: h.reg, now: time.Now}
}

// ---------------------------------------------------------------- admin side

func (h *handler) resolve(c *fiber.Ctx) (*service, error) {
	db := middleware.TenantDB(c)
	if db == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	return h.svc(db), nil
}

func idParam(c *fiber.Ctx) (uuid.UUID, error) {
	v, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, apperrors.NewBadRequest("Invalid id format")
	}
	return v, nil
}

type bookBody struct {
	Name           string  `json:"name"`
	WelcomeMessage string  `json:"welcomeMessage"`
	SuccessMessage string  `json:"successMessage"`
	Rules          string  `json:"rules"`
	RulesEN        string  `json:"rulesEn"`
	NotifyEmail    *string `json:"notifyEmail"`
	IsActive       *bool   `json:"isActive"`
	EnableCheckout *bool   `json:"enableCheckout"`
}

func (b bookBody) input() BookInput {
	return BookInput{Name: b.Name, WelcomeMessage: b.WelcomeMessage, SuccessMessage: b.SuccessMessage, Rules: b.Rules, RulesEN: b.RulesEN, NotifyEmail: b.NotifyEmail, IsActive: b.IsActive, EnableCheckout: b.EnableCheckout}
}

func (h *handler) listBooks(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
	out, err := s.repo.listBooks(ctx)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to list guest books")
	}
	if len(out) == 0 {
		claims := middleware.CurrentUser(c)
		if claims != nil && claims.CompanyID != nil && h.reg != nil {
			if def, cErr := s.createBook(ctx, *claims.CompanyID, middleware.CurrentTenantID(c), BookInput{Name: "Factory"}); cErr == nil && def != nil {
				out = []Book{*def}
			}
		}
	}
	for i := range out {
		out[i].Rules, out[i].RulesEN = rulesOf(&out[i]), rulesENOf(&out[i]) // show the effective text so the editor starts from what visitors see
	}
	return response.OK(c, "Guest books retrieved", out)
}

func (h *handler) createBook(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	claims := middleware.CurrentUser(c)
	if claims == nil || claims.CompanyID == nil {
		return apperrors.NewBadRequest("No active company")
	}
	var in bookBody
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
	v, err := s.createBook(ctx, *claims.CompanyID, middleware.CurrentTenantID(c), in.input())
	if err != nil {
		return err
	}
	return response.Success(c, fiber.StatusCreated, "Guest book created", v)
}

func (h *handler) updateBook(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := idParam(c)
	if err != nil {
		return err
	}
	var in bookBody
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	v, err := s.updateBook(tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c)), id, in.input())
	if err != nil {
		return err
	}
	return response.OK(c, "Guest book updated", v)
}

func (h *handler) deleteBook(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := idParam(c)
	if err != nil {
		return err
	}
	if err := s.deleteBook(tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c)), id); err != nil {
		return err
	}
	return response.OK(c, "Guest book deleted", nil)
}

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func (h *handler) listEntries(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	f := entryFilter{Search: c.Query("search"), From: c.Query("from"), To: c.Query("to")}
	for _, d := range []string{f.From, f.To} {
		if d != "" && !validDate(d) {
			return apperrors.NewBadRequest("from and to must be YYYY-MM-DD")
		}
	}
	if raw := c.Query("bookId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return apperrors.NewBadRequest("Invalid bookId")
		}
		f.BookID = &id
	}
	page, _ := strconv.Atoi(c.Query("page", "1"))
	per, _ := strconv.Atoi(c.Query("perPage", "20"))
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 200 {
		per = 20
	}
	f.Limit, f.Offset = per, (page-1)*per
	out, total, err := s.repo.listEntries(tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c)), f)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to list guests")
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Guests retrieved", out, types.PaginationMeta{CurrentPage: page, PerPage: per, TotalItems: total, TotalPages: int((total + int64(per) - 1) / int64(per))})
}

func (h *handler) deleteEntry(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := idParam(c)
	if err != nil {
		return err
	}
	ok, err := s.repo.deleteEntry(tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c)), id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to delete guest entry")
	}
	if !ok {
		return apperrors.NewNotFound("Guest entry not found")
	}
	return response.OK(c, "Guest entry deleted", nil)
}

// --------------------------------------------------------------- public side

// notFound is deliberately identical for unknown, inactive and broken keys, so
// probing reveals nothing.
func notFound() error { return apperrors.NewNotFound("Guest book not found") }

func (h *handler) load(c *fiber.Ctx) (*service, *Book, error) {
	key := c.Params("key")
	idx, err := h.reg.lookup(c.UserContext(), key)
	if err != nil {
		slog.Error("guestbook lookup failed", "error", err)
		return nil, nil, notFound()
	}
	if idx == nil {
		return nil, nil, notFound()
	}
	db, err := h.manager.GetDB(c.UserContext(), idx.CompanyID)
	if err != nil {
		slog.Error("guestbook: tenant database unavailable", "companyId", idx.CompanyID, "error", err)
		return nil, nil, notFound()
	}
	book, err := newRepository(db).getBookByKey(c.UserContext(), key)
	if err != nil || book == nil || !book.IsActive {
		return nil, nil, notFound()
	}
	compID := idx.CompanyID
	audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
		CompanyID:   &compID,
		TenantID:    book.TenantID,
		ActorType:   "public",
		UserName:    "Tamu Publik",
		EntityTable: "guestbook_books",
		EntityID:    book.ID.String(),
		EntityLabel: book.Name,
	})
	return h.svc(db), book, nil
}

func (h *handler) info(c *fiber.Ctx) error {
	_, book, err := h.load(c)
	if err != nil {
		return err
	}
	return response.OK(c, "Guest book retrieved", fiber.Map{"name": book.Name, "welcomeMessage": book.WelcomeMessage, "successMessage": book.SuccessMessage, "enableCheckout": book.EnableCheckout, "rules": rulesOf(book), "rulesEn": rulesENOf(book)})
}

func (h *handler) submit(c *fiber.Ctx) error {
	s, book, err := h.load(c)
	if err != nil {
		return err
	}
	var in struct {
		Name           string `json:"name"`
		IDNumber       string `json:"idNumber"`
		Company        string `json:"company"`
		MeetWho        string `json:"meetWho"`
		Purpose        string `json:"purpose"`
		Phone          string `json:"phone"`
		Email          string `json:"email"`
		Notes          string `json:"notes"`
		HasAppointment bool   `json:"hasAppointment"`
		Acknowledged   bool   `json:"acknowledged"`
		Website        string `json:"website"` // honeypot
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), book.TenantID)
	token, err := s.accept(ctx, book, Submission{Name: in.Name, IDNumber: in.IDNumber, Company: in.Company, MeetWho: in.MeetWho,
		Purpose: in.Purpose, Phone: in.Phone, Email: in.Email, Notes: in.Notes, HasAppointment: in.HasAppointment, Acknowledged: in.Acknowledged, Honeypot: in.Website})
	if err != nil {
		return err
	}
	audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
		UserName:  in.Name,
		UserEmail: in.Email,
		ActorType: "public",
		SubAction: "PUBLIC_SUBMIT",
		Summary:   "Submit Buku Tamu publik: " + book.Name + " (" + in.Name + ")",
	})
	return response.OK(c, "Submitted", fiber.Map{"message": book.SuccessMessage, "checkoutToken": token})
}

// rateLimit is a small per-process fixed-window limiter keyed by client IP,
// enough to blunt casual abuse of a public form.
func rateLimit(max int, window time.Duration) fiber.Handler {
	type bucket struct {
		start time.Time
		n     int
	}
	var (
		mu      sync.Mutex
		buckets = map[string]*bucket{}
		swept   = time.Now()
	)
	return func(c *fiber.Ctx) error {
		now := time.Now()
		ip := c.IP()
		mu.Lock()
		if now.Sub(swept) > window {
			for k, b := range buckets {
				if now.Sub(b.start) > window {
					delete(buckets, k)
				}
			}
			swept = now
		}
		b := buckets[ip]
		if b == nil || now.Sub(b.start) > window {
			b = &bucket{start: now}
			buckets[ip] = b
		}
		b.n++
		blocked := b.n > max
		mu.Unlock()
		if blocked {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"success": false,
				"error":   fiber.Map{"code": "RATE_LIMITED", "message": "Too many requests, please try again shortly"},
			})
		}
		return c.Next()
	}
}

func (h *handler) checkoutEntry(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := idParam(c)
	if err != nil {
		return err
	}
	if err := s.checkout(tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c)), id); err != nil {
		return err
	}
	return response.OK(c, "Guest checked out", nil)
}

func (h *handler) publicCheckout(c *fiber.Ctx) error {
	s, book, err := h.load(c)
	if err != nil {
		return err
	}
	var in struct {
		Token string `json:"token"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	if err := s.checkoutByToken(tenantctx.WithTenantID(c.UserContext(), book.TenantID), book, in.Token); err != nil {
		return err
	}
	return response.OK(c, "Checked out", nil)
}

func rulesOf(b *Book) string {
	if b.Rules != "" {
		return b.Rules
	}
	return DefaultRulesID
}

func rulesENOf(b *Book) string {
	if b.RulesEN != "" {
		return b.RulesEN
	}
	return DefaultRulesEN
}

func (h *handler) decideEntry(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := idParam(c)
	if err != nil {
		return err
	}
	var in struct {
		Decision string `json:"decision"`
		Approver string `json:"approver"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	if err := s.decide(tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c)), id, in.Decision, in.Approver); err != nil {
		return err
	}
	return response.OK(c, "Approval saved", nil)
}
