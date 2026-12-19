package application

import (
	"context"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/supplier/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

const certDateLayout = "2006-01-02"

// certExpiringSoonMonths: a valid certificate is flagged "expiring_soon" this
// many calendar months before ValidUntil.
const certExpiringSoonMonths = 1

// Effective statuses returned to clients.
const (
	CertEffActive       = "active"
	CertEffExpiringSoon = "expiring_soon"
	CertEffExpired      = "expired"
	CertEffNotYetValid  = "not_yet_valid"
	CertEffSuspended    = "suspended"
	CertEffRevoked      = "revoked"
)

type CreateCertificateDTO struct {
	SupplierID     uuid.UUID `json:"supplierId"`
	Scheme         string    `json:"scheme"`
	Number         string    `json:"number"`
	Issuer         string    `json:"issuer,omitempty"`
	ValidFrom      string    `json:"validFrom,omitempty"`
	ValidUntil     string    `json:"validUntil,omitempty"`
	Attachment     string    `json:"attachment,omitempty"`
	AttachmentName string    `json:"attachmentName,omitempty"`
	Notes          string    `json:"notes,omitempty"`
}

type UpdateCertificateDTO struct {
	Scheme         *string `json:"scheme,omitempty"`
	Number         *string `json:"number,omitempty"`
	Issuer         *string `json:"issuer,omitempty"`
	ValidFrom      *string `json:"validFrom,omitempty"`
	ValidUntil     *string `json:"validUntil,omitempty"`
	Attachment     *string `json:"attachment,omitempty"`
	AttachmentName *string `json:"attachmentName,omitempty"`
	Notes          *string `json:"notes,omitempty"`
}

type SetCertificateStatusDTO struct {
	// Action: suspend | resume | revoke
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
}

type CertificateResponseDTO struct {
	ID              uuid.UUID `json:"id"`
	SupplierID      uuid.UUID `json:"supplierId"`
	SupplierName    string    `json:"supplierName,omitempty"`
	SupplierCode    string    `json:"supplierCode,omitempty"`
	Scheme          string    `json:"scheme"`
	Number          string    `json:"number"`
	Issuer          string    `json:"issuer,omitempty"`
	ValidFrom       string    `json:"validFrom,omitempty"`
	ValidUntil      string    `json:"validUntil,omitempty"`
	Status          string    `json:"status"`
	StatusReason    string    `json:"statusReason,omitempty"`
	EffectiveStatus string    `json:"effectiveStatus"`
	// DaysLeft is days until ValidUntil (negative once expired); nil when open-ended.
	DaysLeft       *int   `json:"daysLeft,omitempty"`
	Attachment     string `json:"attachment,omitempty"`
	AttachmentName string `json:"attachmentName,omitempty"`
	Notes          string `json:"notes,omitempty"`
}

// CertificateEffectiveStatus derives what a certificate is worth today: a
// suspended or revoked certificate is never valid, otherwise the dates decide.
func CertificateEffectiveStatus(status, validFrom, validUntil string, now time.Time) string {
	switch status {
	case domain.CertStatusRevoked:
		return CertEffRevoked
	case domain.CertStatusSuspended:
		return CertEffSuspended
	}
	today := now.Format(certDateLayout)
	if validUntil != "" && validUntil < today {
		return CertEffExpired
	}
	if validFrom != "" && validFrom > today {
		return CertEffNotYetValid
	}
	if validUntil != "" && validUntil <= now.AddDate(0, certExpiringSoonMonths, 0).Format(certDateLayout) {
		return CertEffExpiringSoon
	}
	return CertEffActive
}

func toCertificateResponse(c *domain.SupplierCertificate, now time.Time) CertificateResponseDTO {
	dto := CertificateResponseDTO{
		ID: c.ID, SupplierID: c.SupplierID, SupplierName: c.SupplierName, SupplierCode: c.SupplierCode,
		Scheme: c.Scheme, Number: c.Number, Issuer: c.Issuer, ValidFrom: c.ValidFrom, ValidUntil: c.ValidUntil,
		Status: c.Status, StatusReason: c.StatusReason,
		EffectiveStatus: CertificateEffectiveStatus(c.Status, c.ValidFrom, c.ValidUntil, now),
		Attachment:      c.Attachment, AttachmentName: c.AttachmentName, Notes: c.Notes,
	}
	if c.ValidUntil != "" {
		if end, err := time.ParseInLocation(certDateLayout, c.ValidUntil, now.Location()); err == nil {
			today, _ := time.ParseInLocation(certDateLayout, now.Format(certDateLayout), now.Location())
			days := int(end.Sub(today).Hours() / 24)
			dto.DaysLeft = &days
		}
	}
	return dto
}

type CertificateUseCase interface {
	Create(ctx context.Context, dto CreateCertificateDTO) (*CertificateResponseDTO, error)
	GetByID(ctx context.Context, id uuid.UUID) (*CertificateResponseDTO, error)
	List(ctx context.Context, supplierID *uuid.UUID) ([]CertificateResponseDTO, error)
	Update(ctx context.Context, id uuid.UUID, dto UpdateCertificateDTO) (*CertificateResponseDTO, error)
	SetStatus(ctx context.Context, id uuid.UUID, dto SetCertificateStatusDTO) (*CertificateResponseDTO, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type certificateUseCase struct {
	repo domain.CertificateRepository
	now  func() time.Time
}

func NewCertificateUseCase(repo domain.CertificateRepository) CertificateUseCase {
	return &certificateUseCase{repo: repo, now: time.Now}
}

func validateCertDates(from, until string) error {
	var f, u time.Time
	var err error
	if from != "" {
		if f, err = time.Parse(certDateLayout, from); err != nil {
			return apperrors.NewBadRequest("validFrom must be in YYYY-MM-DD format")
		}
	}
	if until != "" {
		if u, err = time.Parse(certDateLayout, until); err != nil {
			return apperrors.NewBadRequest("validUntil must be in YYYY-MM-DD format")
		}
	}
	if from != "" && until != "" && u.Before(f) {
		return apperrors.NewBadRequest("validUntil cannot be before validFrom")
	}
	return nil
}

func (uc *certificateUseCase) Create(ctx context.Context, dto CreateCertificateDTO) (*CertificateResponseDTO, error) {
	scheme := strings.TrimSpace(dto.Scheme)
	if dto.SupplierID == uuid.Nil || scheme == "" {
		return nil, apperrors.NewBadRequest("supplierId and scheme are required")
	}
	if strings.TrimSpace(dto.Number) == "" {
		return nil, apperrors.NewBadRequest("Certificate number is required")
	}
	if err := validateCertDates(dto.ValidFrom, dto.ValidUntil); err != nil {
		return nil, err
	}
	ok, err := uc.repo.SupplierExists(ctx, dto.SupplierID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to verify supplier")
	}
	if !ok {
		return nil, apperrors.NewNotFound("Supplier not found")
	}
	c := &domain.SupplierCertificate{
		SupplierID: dto.SupplierID, Scheme: scheme, Number: strings.TrimSpace(dto.Number),
		Issuer: strings.TrimSpace(dto.Issuer), ValidFrom: dto.ValidFrom, ValidUntil: dto.ValidUntil,
		Status: domain.CertStatusActive, Attachment: dto.Attachment, AttachmentName: dto.AttachmentName,
		Notes: strings.TrimSpace(dto.Notes),
	}
	if err := uc.repo.Create(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create certificate")
	}
	resp := toCertificateResponse(c, uc.now())
	return &resp, nil
}

func (uc *certificateUseCase) List(ctx context.Context, supplierID *uuid.UUID) ([]CertificateResponseDTO, error) {
	items, err := uc.repo.List(ctx, supplierID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list certificates")
	}
	now := uc.now()
	out := make([]CertificateResponseDTO, len(items))
	for i := range items {
		out[i] = toCertificateResponse(&items[i], now)
	}
	return out, nil
}

func (uc *certificateUseCase) get(ctx context.Context, id uuid.UUID) (*domain.SupplierCertificate, error) {
	c, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get certificate")
	}
	if c == nil {
		return nil, apperrors.NewNotFound("Certificate not found")
	}
	return c, nil
}

func (uc *certificateUseCase) GetByID(ctx context.Context, id uuid.UUID) (*CertificateResponseDTO, error) {
	c, err := uc.get(ctx, id)
	if err != nil {
		return nil, err
	}
	resp := toCertificateResponse(c, uc.now())
	return &resp, nil
}

func (uc *certificateUseCase) Update(ctx context.Context, id uuid.UUID, dto UpdateCertificateDTO) (*CertificateResponseDTO, error) {
	c, err := uc.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if dto.Scheme != nil {
		if strings.TrimSpace(*dto.Scheme) == "" {
			return nil, apperrors.NewBadRequest("scheme cannot be empty")
		}
		c.Scheme = strings.TrimSpace(*dto.Scheme)
	}
	if dto.Number != nil {
		if strings.TrimSpace(*dto.Number) == "" {
			return nil, apperrors.NewBadRequest("Certificate number cannot be empty")
		}
		c.Number = strings.TrimSpace(*dto.Number)
	}
	if dto.Issuer != nil {
		c.Issuer = strings.TrimSpace(*dto.Issuer)
	}
	if dto.ValidFrom != nil {
		c.ValidFrom = *dto.ValidFrom
	}
	if dto.ValidUntil != nil {
		c.ValidUntil = *dto.ValidUntil
	}
	if err := validateCertDates(c.ValidFrom, c.ValidUntil); err != nil {
		return nil, err
	}
	if dto.Attachment != nil {
		c.Attachment = *dto.Attachment
	}
	if dto.AttachmentName != nil {
		c.AttachmentName = *dto.AttachmentName
	}
	if dto.Notes != nil {
		c.Notes = strings.TrimSpace(*dto.Notes)
	}
	if err := uc.repo.Update(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update certificate")
	}
	resp := toCertificateResponse(c, uc.now())
	return &resp, nil
}

// SetStatus suspends, resumes or revokes a certificate. A reason is required
// to suspend or revoke; a revoked certificate cannot be resumed (issue a new one).
func (uc *certificateUseCase) SetStatus(ctx context.Context, id uuid.UUID, dto SetCertificateStatusDTO) (*CertificateResponseDTO, error) {
	c, err := uc.get(ctx, id)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(dto.Reason)
	switch strings.ToLower(strings.TrimSpace(dto.Action)) {
	case "suspend":
		if reason == "" {
			return nil, apperrors.NewBadRequest("A reason is required to suspend a certificate")
		}
		if c.Status == domain.CertStatusRevoked {
			return nil, apperrors.NewConflict("A revoked certificate cannot be suspended")
		}
		c.Status, c.StatusReason = domain.CertStatusSuspended, reason
	case "revoke":
		if reason == "" {
			return nil, apperrors.NewBadRequest("A reason is required to revoke a certificate")
		}
		c.Status, c.StatusReason = domain.CertStatusRevoked, reason
	case "resume":
		if c.Status == domain.CertStatusRevoked {
			return nil, apperrors.NewConflict("A revoked certificate cannot be resumed; register a new certificate")
		}
		c.Status, c.StatusReason = domain.CertStatusActive, ""
	default:
		return nil, apperrors.NewBadRequest("action must be suspend, resume or revoke")
	}
	if err := uc.repo.Update(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update certificate status")
	}
	resp := toCertificateResponse(c, uc.now())
	return &resp, nil
}

func (uc *certificateUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	if _, err := uc.get(ctx, id); err != nil {
		return err
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete certificate")
	}
	return nil
}
