package domain

import (
	"context"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// Certificate statuses stored on SupplierCertificate.Status. Validity by date
// (expired / not yet valid) is derived at read time, never stored.
const (
	CertStatusActive    = "active"
	CertStatusSuspended = "suspended"
	CertStatusRevoked   = "revoked"
)

// SupplierCertificate is a certificate held by a vendor (Halal, Organic EU,
// FSSC, ...). The table name "certifications" and column names are shared with
// the lot-trace reader in modules/qc, which lists a vendor's certificates.
type SupplierCertificate struct {
	types.BaseEntity
	CompanyID  *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID   *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	SupplierID uuid.UUID  `gorm:"type:uuid;not null;index" json:"supplierId"`
	// Scheme is the certificate type, e.g. "Halal", "Organic EU", "FSSC 22000".
	Scheme string `gorm:"type:varchar(100);not null;index" json:"scheme"`
	Number string `gorm:"type:varchar(100)" json:"number"`
	Issuer string `gorm:"type:varchar(150)" json:"issuer,omitempty"`
	// IssuerID links to the Lembaga Sertifikasi master; Issuer keeps its name.
	IssuerID       *uuid.UUID `gorm:"type:uuid;index" json:"issuerId,omitempty"`
	ValidFrom      string     `gorm:"type:varchar(20)" json:"validFrom,omitempty"`
	ValidUntil     string     `gorm:"type:varchar(20);index" json:"validUntil,omitempty"`
	Status         string     `gorm:"type:varchar(20);not null;default:'active'" json:"status"`
	StatusReason   string     `gorm:"type:varchar(255)" json:"statusReason,omitempty"`
	Attachment     string     `gorm:"type:text" json:"attachment,omitempty"`
	AttachmentName string     `gorm:"type:varchar(255)" json:"attachmentName,omitempty"`
	Notes          string     `gorm:"type:varchar(255)" json:"notes,omitempty"`
	// RenewalLetter is the vendor's statement that an expired (or expiring)
	// certificate is being renewed. It does not change the certificate's validity.
	RenewalLetter     string `gorm:"type:text" json:"renewalLetter,omitempty"`
	RenewalLetterName string `gorm:"type:varchar(255)" json:"renewalLetterName,omitempty"`

	// Filled by the repository from the suppliers table (read-only).
	SupplierName string `gorm:"-" json:"supplierName,omitempty"`
	SupplierCode string `gorm:"-" json:"supplierCode,omitempty"`
}

func (SupplierCertificate) TableName() string {
	return "certifications"
}

type CertificateRepository interface {
	Create(ctx context.Context, c *SupplierCertificate) error
	GetByID(ctx context.Context, id uuid.UUID) (*SupplierCertificate, error)
	// List returns certificates (with supplier name/code), optionally for one supplier.
	List(ctx context.Context, supplierID *uuid.UUID) ([]SupplierCertificate, error)
	Update(ctx context.Context, c *SupplierCertificate) error
	Delete(ctx context.Context, id uuid.UUID) error
	// SupplierExists reports whether the vendor exists.
	SupplierExists(ctx context.Context, id uuid.UUID) (bool, error)
}
