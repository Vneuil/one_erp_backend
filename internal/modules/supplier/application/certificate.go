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
	SupplierID uuid.UUID `json:"supplierId"`
	Scheme     string    `json:"scheme"`
	Number     string    `json:"number"`
	Issuer     string    `json:"issuer,omitempty"`
	// IssuerID picks the Lembaga Sertifikasi from the master; it overrides Issuer.
	IssuerID       *uuid.UUID `json:"issuerId,omitempty"`
	ValidFrom      string     `json:"validFrom,omitempty"`
	ValidUntil     string     `json:"validUntil,omitempty"`
	Attachment     string     `json:"attachment,omitempty"`
	AttachmentName string     `json:"attachmentName,omitempty"`
	Notes          string     `json:"notes,omitempty"`
}

// BatchCreateCertificatesDTO registers several certificates (one per Jenis
// Sertifikat) for one vendor in a single call. IssuerID is the default
// Lembaga Sertifikasi for every item that does not name its own.
type BatchCreateCertificatesDTO struct {
	SupplierID uuid.UUID              `json:"supplierId"`
	IssuerID   *uuid.UUID             `json:"issuerId,omitempty"`
	Items      []CreateCertificateDTO `json:"items"`
}

type UpdateCertificateDTO struct {
	Scheme *string `json:"scheme,omitempty"`
	Number *string `json:"number,omitempty"`
	Issuer *string `json:"issuer,omitempty"`
	// IssuerID: zero UUID clears the master link (Issuer text is then kept as typed).
	IssuerID       *uuid.UUID `json:"issuerId,omitempty"`
	ValidFrom      *string    `json:"validFrom,omitempty"`
	ValidUntil     *string    `json:"validUntil,omitempty"`
	Attachment     *string    `json:"attachment,omitempty"`
	AttachmentName *string    `json:"attachmentName,omitempty"`
	Notes          *string    `json:"notes,omitempty"`
	// RenewalLetter* are set by the upload endpoint only.
	RenewalLetter     *string `json:"-"`
	RenewalLetterName *string `json:"-"`
}

type SetCertificateStatusDTO struct {
	// Action: suspend | resume | revoke
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
}

type CertificateResponseDTO struct {
	ID              uuid.UUID  `json:"id"`
	SupplierID      uuid.UUID  `json:"supplierId"`
	SupplierName    string     `json:"supplierName,omitempty"`
	SupplierCode    string     `json:"supplierCode,omitempty"`
	Scheme          string     `json:"scheme"`
	Number          string     `json:"number"`
	Issuer          string     `json:"issuer,omitempty"`
	IssuerID        *uuid.UUID `json:"issuerId,omitempty"`
	ValidFrom       string     `json:"validFrom,omitempty"`
	ValidUntil      string     `json:"validUntil,omitempty"`
	Status          string     `json:"status"`
	StatusReason    string     `json:"statusReason,omitempty"`
	EffectiveStatus string     `json:"effectiveStatus"`
	// DaysLeft is days until ValidUntil (negative once expired); nil when open-ended.
	DaysLeft       *int   `json:"daysLeft,omitempty"`
	Attachment     string `json:"attachment,omitempty"`
	AttachmentName string `json:"attachmentName,omitempty"`
	Notes          string `json:"notes,omitempty"`
	// RenewalLetterName is set once a renewal statement letter is uploaded.
	RenewalLetter     string `json:"-"`
	RenewalLetterName string `json:"renewalLetterName,omitempty"`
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
		Scheme: c.Scheme, Number: c.Number, Issuer: c.Issuer, IssuerID: c.IssuerID, ValidFrom: c.ValidFrom, ValidUntil: c.ValidUntil,
		Status: c.Status, StatusReason: c.StatusReason,
		EffectiveStatus: CertificateEffectiveStatus(c.Status, c.ValidFrom, c.ValidUntil, now),
		Attachment:      c.Attachment, AttachmentName: c.AttachmentName, Notes: c.Notes,
		RenewalLetter: c.RenewalLetter, RenewalLetterName: c.RenewalLetterName,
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
	// CreateBatch registers many certificates for one vendor at once. Every item
	// is validated first, so either all of them are saved or none.
	CreateBatch(ctx context.Context, dto BatchCreateCertificatesDTO) ([]CertificateResponseDTO, error)
	GetByID(ctx context.Context, id uuid.UUID) (*CertificateResponseDTO, error)
	List(ctx context.Context, supplierID *uuid.UUID) ([]CertificateResponseDTO, error)
	Update(ctx context.Context, id uuid.UUID, dto UpdateCertificateDTO) (*CertificateResponseDTO, error)
	SetStatus(ctx context.Context, id uuid.UUID, dto SetCertificateStatusDTO) (*CertificateResponseDTO, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type certificateUseCase struct {
	repo   domain.CertificateRepository
	bodies domain.CertificationBodyRepository
	now    func() time.Time
}

// NewCertificateUseCase builds the use case; pass the Lembaga Sertifikasi
// repository to resolve issuerId against the master.
func NewCertificateUseCase(repo domain.CertificateRepository, bodies ...domain.CertificationBodyRepository) CertificateUseCase {
	uc := &certificateUseCase{repo: repo, now: time.Now}
	if len(bodies) > 0 {
		uc.bodies = bodies[0]
	}
	return uc
}

// resolveIssuer returns the issuer name for an issuerId (the master wins over free text).
func (uc *certificateUseCase) resolveIssuer(ctx context.Context, id *uuid.UUID, typed string) (*uuid.UUID, string, error) {
	typed = strings.TrimSpace(typed)
	if id == nil || *id == uuid.Nil {
		return nil, typed, nil
	}
	if uc.bodies == nil {
		return nil, typed, apperrors.NewBadRequest("Lembaga sertifikasi tidak tersedia")
	}
	b, err := uc.bodies.GetByID(ctx, *id)
	if err != nil {
		return nil, "", apperrors.NewInternal(err, "Failed to look up certification body")
	}
	if b == nil {
		return nil, "", apperrors.NewNotFound("Lembaga sertifikasi tidak ditemukan")
	}
	return id, b.Name, nil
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

// build validates one certificate and turns it into an entity (nothing is saved).
func (uc *certificateUseCase) build(ctx context.Context, dto CreateCertificateDTO) (*domain.SupplierCertificate, error) {
	scheme := strings.TrimSpace(dto.Scheme)
	if dto.SupplierID == uuid.Nil || scheme == "" {
		return nil, apperrors.NewBadRequest("supplierId and scheme are required")
	}
	if strings.TrimSpace(dto.Number) == "" {
		return nil, apperrors.NewBadRequest("Certificate number is required (" + scheme + ")")
	}
	if err := validateCertDates(dto.ValidFrom, dto.ValidUntil); err != nil {
		return nil, err
	}
	issuerID, issuer, err := uc.resolveIssuer(ctx, dto.IssuerID, dto.Issuer)
	if err != nil {
		return nil, err
	}
	return &domain.SupplierCertificate{
		SupplierID: dto.SupplierID, Scheme: scheme, Number: strings.TrimSpace(dto.Number),
		Issuer: issuer, IssuerID: issuerID, ValidFrom: dto.ValidFrom, ValidUntil: dto.ValidUntil,
		Status: domain.CertStatusActive, Attachment: dto.Attachment, AttachmentName: dto.AttachmentName,
		Notes: strings.TrimSpace(dto.Notes),
	}, nil
}

func (uc *certificateUseCase) requireSupplier(ctx context.Context, id uuid.UUID) error {
	ok, err := uc.repo.SupplierExists(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to verify supplier")
	}
	if !ok {
		return apperrors.NewNotFound("Supplier not found")
	}
	return nil
}

func (uc *certificateUseCase) Create(ctx context.Context, dto CreateCertificateDTO) (*CertificateResponseDTO, error) {
	c, err := uc.build(ctx, dto)
	if err != nil {
		return nil, err
	}
	if err := uc.requireSupplier(ctx, dto.SupplierID); err != nil {
		return nil, err
	}
	if err := uc.repo.Create(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create certificate")
	}
	resp := toCertificateResponse(c, uc.now())
	return &resp, nil
}

func (uc *certificateUseCase) CreateBatch(ctx context.Context, dto BatchCreateCertificatesDTO) ([]CertificateResponseDTO, error) {
	if dto.SupplierID == uuid.Nil {
		return nil, apperrors.NewBadRequest("supplierId is required")
	}
	if len(dto.Items) == 0 {
		return nil, apperrors.NewBadRequest("Pilih minimal satu jenis sertifikat")
	}
	if err := uc.requireSupplier(ctx, dto.SupplierID); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	built := make([]*domain.SupplierCertificate, 0, len(dto.Items))
	for _, item := range dto.Items {
		item.SupplierID = dto.SupplierID
		if item.IssuerID == nil && strings.TrimSpace(item.Issuer) == "" {
			item.IssuerID = dto.IssuerID
		}
		c, err := uc.build(ctx, item)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(c.Scheme)
		if seen[key] {
			return nil, apperrors.NewBadRequest("Jenis sertifikat " + c.Scheme + " diisi lebih dari sekali")
		}
		seen[key] = true
		built = append(built, c)
	}
	now := uc.now()
	out := make([]CertificateResponseDTO, 0, len(built))
	for _, c := range built {
		if err := uc.repo.Create(ctx, c); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to create certificate "+c.Scheme)
		}
		out = append(out, toCertificateResponse(c, now))
	}
	return out, nil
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
	if dto.IssuerID != nil {
		if *dto.IssuerID == uuid.Nil {
			c.IssuerID = nil
		} else {
			id, name, err := uc.resolveIssuer(ctx, dto.IssuerID, "")
			if err != nil {
				return nil, err
			}
			c.IssuerID, c.Issuer = id, name
		}
	} else if dto.Issuer != nil {
		c.Issuer = strings.TrimSpace(*dto.Issuer)
		c.IssuerID = nil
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
	if dto.RenewalLetter != nil {
		c.RenewalLetter = *dto.RenewalLetter
	}
	if dto.RenewalLetterName != nil {
		c.RenewalLetterName = *dto.RenewalLetterName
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
