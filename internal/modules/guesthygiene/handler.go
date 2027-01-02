package guesthygiene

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

func rulesOf(f *Form) string {
	if f.Rules != "" {
		return f.Rules
	}
	return DefaultRulesID
}

func rulesENOf(f *Form) string {
	if f.RulesEN != "" {
		return f.RulesEN
	}
	return DefaultRulesEN
}

type formBody struct {
	Name           string  `json:"name"`
	WelcomeMessage string  `json:"welcomeMessage"`
	SuccessMessage string  `json:"successMessage"`
	Rules          string  `json:"rules"`
	RulesEN        string  `json:"rulesEn"`
	NotifyEmail    *string `json:"notifyEmail"`
	IsActive       *bool   `json:"isActive"`
}

func (b formBody) input() FormInput {
	return FormInput{Name: b.Name, WelcomeMessage: b.WelcomeMessage, SuccessMessage: b.SuccessMessage, Rules: b.Rules, RulesEN: b.RulesEN, NotifyEmail: b.NotifyEmail, IsActive: b.IsActive}
}

func (h *handler) questions(c *fiber.Ctx) error {
	return response.OK(c, "Questions retrieved", Questions)
}

func (h *handler) listForms(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	out, err := s.repo.listForms(tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c)))
	if err != nil {
		return apperrors.NewInternal(err, "Failed to list forms")
	}
	for i := range out {
		out[i].Rules, out[i].RulesEN = rulesOf(&out[i]), rulesENOf(&out[i]) // show the effective text
	}
	return response.OK(c, "Forms retrieved", out)
}

func (h *handler) createForm(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	claims := middleware.CurrentUser(c)
	if claims == nil || claims.CompanyID == nil {
		return apperrors.NewBadRequest("No active company")
	}
	var in formBody
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
	v, err := s.createForm(ctx, *claims.CompanyID, middleware.CurrentTenantID(c), in.input())
	if err != nil {
		return err
	}
	return response.Success(c, fiber.StatusCreated, "Form created", v)
}

func (h *handler) updateForm(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := idParam(c)
	if err != nil {
		return err
	}
	var in formBody
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	v, err := s.updateForm(tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c)), id, in.input())
	if err != nil {
		return err
	}
	return response.OK(c, "Form updated", v)
}

func (h *handler) deleteForm(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := idParam(c)
	if err != nil {
		return err
	}
	if err := s.deleteForm(tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c)), id); err != nil {
		return err
	}
	return response.OK(c, "Form deleted", nil)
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
	f := entryFilter{Search: c.Query("search"), From: c.Query("from"), To: c.Query("to"), RiskOnly: c.Query("risk") == "1"}
	for _, d := range []string{f.From, f.To} {
		if d != "" && !validDate(d) {
			return apperrors.NewBadRequest("from and to must be YYYY-MM-DD")
		}
	}
	if raw := c.Query("formId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return apperrors.NewBadRequest("Invalid formId")
		}
		f.FormID = &id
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
		return apperrors.NewInternal(err, "Failed to list entries")
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Entries retrieved", out,
		types.PaginationMeta{CurrentPage: page, PerPage: per, TotalItems: total, TotalPages: int((total + int64(per) - 1) / int64(per))})
}

func (h *handler) verifyEntry(c *fiber.Ctx) error {
	s, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := idParam(c)
	if err != nil {
		return err
	}
	var in struct {
		Verified bool   `json:"verified"`
		By       string `json:"by"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	if err := s.verify(tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c)), id, in.Verified, in.By); err != nil {
		return err
	}
	return response.OK(c, "Verification saved", nil)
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
		return apperrors.NewInternal(err, "Failed to delete entry")
	}
	if !ok {
		return apperrors.NewNotFound("Entry not found")
	}
	return response.OK(c, "Entry deleted", nil)
}

// --------------------------------------------------------------- public side

// notFound is deliberately identical for unknown, inactive and broken keys, so
// probing reveals nothing.
func notFound() error { return apperrors.NewNotFound("Form not found") }

func (h *handler) load(c *fiber.Ctx) (*service, *Form, error) {
	key := c.Params("key")
	idx, err := h.reg.lookup(c.UserContext(), key)
	if err != nil {
		slog.Error("guesthygiene lookup failed", "error", err)
		return nil, nil, notFound()
	}
	if idx == nil {
		return nil, nil, notFound()
	}
	db, err := h.manager.GetDB(c.UserContext(), idx.CompanyID)
	if err != nil {
		slog.Error("guesthygiene: tenant database unavailable", "companyId", idx.CompanyID, "error", err)
		return nil, nil, notFound()
	}
	f, err := newRepository(db).getFormByKey(c.UserContext(), key)
	if err != nil || f == nil || !f.IsActive {
		return nil, nil, notFound()
	}
	compID := idx.CompanyID
	audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
		CompanyID:   &compID,
		TenantID:    f.TenantID,
		ActorType:   "public",
		UserName:    "Tamu Publik",
		EntityTable: "guesthygiene_forms",
		EntityID:    f.ID.String(),
		EntityLabel: f.Name,
	})
	return h.svc(db), f, nil
}

func (h *handler) info(c *fiber.Ctx) error {
	_, f, err := h.load(c)
	if err != nil {
		return err
	}
	return response.OK(c, "Form retrieved", fiber.Map{"name": f.Name, "welcomeMessage": f.WelcomeMessage, "successMessage": f.SuccessMessage,
		"rules": rulesOf(f), "rulesEn": rulesENOf(f), "questions": Questions})
}

func (h *handler) submit(c *fiber.Ctx) error {
	s, f, err := h.load(c)
	if err != nil {
		return err
	}
	var in struct {
		Name      string          `json:"name"`
		Company   string          `json:"company"`
		Answers   map[string]bool `json:"answers"`
		Declared  bool            `json:"declared"`
		Signature string          `json:"signature"`
		Website   string          `json:"website"` // honeypot
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), f.TenantID)
	if err := s.accept(ctx, f, Submission{Name: in.Name, Company: in.Company, Answers: in.Answers, Declared: in.Declared, Signature: in.Signature, Honeypot: in.Website}); err != nil {
		return err
	}
	audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
		UserName:  in.Name,
		ActorType: "public",
		SubAction: "PUBLIC_SUBMIT",
		Summary:   "Submit Higiene Tamu publik: " + f.Name + " (" + in.Name + ")",
	})
	return response.OK(c, "Submitted", fiber.Map{"message": f.SuccessMessage})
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
