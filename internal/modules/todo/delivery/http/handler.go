package http

import (
	"io"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	hropsInfra "github.com/divinecoid/one-backend/internal/modules/hrops/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/todo/application"
	"github.com/divinecoid/one-backend/internal/modules/todo/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Handler struct {
	control *gorm.DB
	store   storage.Storage
}

func NewHandler(control *gorm.DB, store storage.Storage) *Handler {
	return &Handler{control: control, store: store}
}

func (h *Handler) resolve(c *fiber.Ctx) (*application.UseCase, application.Caller, error) {
	tenantDB := middleware.TenantDB(c)
	claims := middleware.CurrentUser(c)
	if tenantDB == nil || claims == nil || claims.CompanyID == nil {
		return nil, application.Caller{}, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	uc := application.New(
		infrastructure.NewRepository(tenantDB),
		infrastructure.NewDirectory(h.control, tenantDB),
		h.store,
		hropsInfra.NewInboxSender(tenantDB),
	)
	return uc, application.Caller{CompanyID: *claims.CompanyID, UserID: claims.UserID}, nil
}

func param(c *fiber.Ctx, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params(name))
	if err != nil {
		return uuid.Nil, apperrors.NewBadRequest("Invalid " + name + " format")
	}
	return id, nil
}

// withID resolves the use case and the :id parameter together.
func (h *Handler) withID(c *fiber.Ctx) (*application.UseCase, application.Caller, uuid.UUID, error) {
	uc, caller, err := h.resolve(c)
	if err != nil {
		return nil, caller, uuid.Nil, err
	}
	id, err := param(c, "id")
	return uc, caller, id, err
}

func (h *Handler) Context(c *fiber.Ctx) error {
	uc, caller, err := h.resolve(c)
	if err != nil {
		return err
	}
	out, err := uc.Context(c.UserContext(), caller)
	if err != nil {
		return err
	}
	return response.OK(c, "OK", out)
}

func (h *Handler) Monitoring(c *fiber.Ctx) error {
	uc, caller, err := h.resolve(c)
	if err != nil {
		return err
	}
	out, err := uc.Monitoring(c.UserContext(), caller)
	if err != nil {
		return err
	}
	return response.OK(c, "OK", out)
}

func (h *Handler) List(c *fiber.Ctx) error {
	uc, caller, err := h.resolve(c)
	if err != nil {
		return err
	}
	page := types.PaginationQuery{Page: c.QueryInt("page"), PerPage: c.QueryInt("perPage")}
	page.SetDefaults()
	q := application.ListQuery{
		Scope: c.Query("scope"), Status: c.Query("status"), Priority: c.Query("priority"),
		Search: c.Query("search"), Page: page.Page, PerPage: page.PerPage,
	}
	if raw := c.Query("userId"); raw != "" {
		if q.UserID, err = uuid.Parse(raw); err != nil {
			return apperrors.NewBadRequest("Invalid userId format")
		}
	}
	items, total, err := uc.List(c.UserContext(), caller, q)
	if err != nil {
		return err
	}
	return response.OK(c, "OK", fiber.Map{"items": items, "meta": types.NewPaginationMeta(total, page.Page, page.PerPage)})
}

func (h *Handler) Create(c *fiber.Ctx) error {
	uc, caller, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.CreateDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	out, err := uc.Create(c.UserContext(), caller, dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Todo dibuat", out)
}

func (h *Handler) Get(c *fiber.Ctx) error {
	uc, caller, id, err := h.withID(c)
	if err != nil {
		return err
	}
	out, err := uc.Get(c.UserContext(), caller, id)
	if err != nil {
		return err
	}
	return response.OK(c, "OK", out)
}

func (h *Handler) Update(c *fiber.Ctx) error {
	uc, caller, id, err := h.withID(c)
	if err != nil {
		return err
	}
	var dto application.UpdateDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	out, err := uc.Update(c.UserContext(), caller, id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Todo diperbarui", out)
}

func (h *Handler) Delete(c *fiber.Ctx) error {
	uc, caller, id, err := h.withID(c)
	if err != nil {
		return err
	}
	if err := uc.Delete(c.UserContext(), caller, id); err != nil {
		return err
	}
	return response.OK(c, "Todo dihapus", nil)
}

func (h *Handler) Revisions(c *fiber.Ctx) error {
	uc, caller, id, err := h.withID(c)
	if err != nil {
		return err
	}
	out, err := uc.Revisions(c.UserContext(), caller, id)
	if err != nil {
		return err
	}
	return response.OK(c, "OK", out)
}

func (h *Handler) Comments(c *fiber.Ctx) error {
	uc, caller, id, err := h.withID(c)
	if err != nil {
		return err
	}
	out, err := uc.Comments(c.UserContext(), caller, id)
	if err != nil {
		return err
	}
	return response.OK(c, "OK", out)
}

// uploads reads the "files" parts of a multipart comment, refusing oversized
// ones before they are held in memory.
func uploads(c *fiber.Ctx) ([]application.Upload, error) {
	if !strings.HasPrefix(c.Get(fiber.HeaderContentType), fiber.MIMEMultipartForm) {
		return nil, nil
	}
	form, err := c.MultipartForm()
	if err != nil {
		return nil, apperrors.NewBadRequest("Invalid upload")
	}
	headers := form.File["files"]
	if len(headers) > application.MaxFiles {
		return nil, apperrors.NewBadRequest("Maksimal 5 file per komentar")
	}
	var out []application.Upload
	for _, fh := range headers {
		if fh.Size > attachment.MaxBytes {
			return nil, apperrors.NewBadRequest("Ukuran file maksimal 10 MB: " + fh.Filename)
		}
		f, err := fh.Open()
		if err != nil {
			return nil, apperrors.NewBadRequest("Gagal membaca file yang diunggah")
		}
		data, err := io.ReadAll(io.LimitReader(f, attachment.MaxBytes+1))
		f.Close()
		if err != nil {
			return nil, apperrors.NewBadRequest("Gagal membaca file yang diunggah")
		}
		out = append(out, application.Upload{Name: fh.Filename, Content: data})
	}
	return out, nil
}

type commentBody struct {
	Body string `json:"body" form:"body"`
}

func (h *Handler) AddComment(c *fiber.Ctx) error {
	uc, caller, id, err := h.withID(c)
	if err != nil {
		return err
	}
	var dto commentBody
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	files, err := uploads(c)
	if err != nil {
		return err
	}
	out, err := uc.AddComment(c.UserContext(), caller, id, dto.Body, files)
	if err != nil {
		return err
	}
	return response.Created(c, "Komentar ditambahkan", out)
}

func (h *Handler) UpdateComment(c *fiber.Ctx) error {
	uc, caller, id, err := h.withID(c)
	if err != nil {
		return err
	}
	cid, err := param(c, "commentId")
	if err != nil {
		return err
	}
	var dto commentBody
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	if err := uc.UpdateComment(c.UserContext(), caller, id, cid, dto.Body); err != nil {
		return err
	}
	return response.OK(c, "Komentar diperbarui", nil)
}

func (h *Handler) DeleteComment(c *fiber.Ctx) error {
	uc, caller, id, err := h.withID(c)
	if err != nil {
		return err
	}
	cid, err := param(c, "commentId")
	if err != nil {
		return err
	}
	if err := uc.DeleteComment(c.UserContext(), caller, id, cid); err != nil {
		return err
	}
	return response.OK(c, "Komentar dihapus", nil)
}

func (h *Handler) Download(c *fiber.Ctx) error {
	uc, caller, id, err := h.withID(c)
	if err != nil {
		return err
	}
	a, data, err := uc.Attachment(c.UserContext(), caller, id)
	if err != nil {
		return err
	}
	c.Set("Content-Type", a.ContentType)
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Disposition", "attachment; filename=\""+a.FileName+"\"")
	return c.Send(data)
}
