package domain

import (
	"context"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// CertificationBody is a certifying institution (Lembaga Sertifikasi), e.g. LPPOM
// MUI, Control Union, Ecocert. It is a master list the vendor-certificate form
// picks its issuer from.
type CertificationBody struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID  *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Name      string     `gorm:"type:varchar(150);not null;index" json:"name"`
	// ShortName is the abbreviation people actually say (e.g. "LPPOM").
	ShortName string `gorm:"type:varchar(50)" json:"shortName,omitempty"`
	Country   string `gorm:"type:varchar(100)" json:"country,omitempty"`
	Website   string `gorm:"type:varchar(255)" json:"website,omitempty"`
	Contact   string `gorm:"type:varchar(255)" json:"contact,omitempty"`
	Notes     string `gorm:"type:varchar(255)" json:"notes,omitempty"`
	IsActive  bool   `gorm:"not null;default:true" json:"isActive"`
}

func (CertificationBody) TableName() string { return "certification_bodies" }

type CertificationBodyRepository interface {
	Create(ctx context.Context, b *CertificationBody) error
	GetByID(ctx context.Context, id uuid.UUID) (*CertificationBody, error)
	GetByName(ctx context.Context, name string) (*CertificationBody, error)
	List(ctx context.Context) ([]CertificationBody, error)
	Update(ctx context.Context, b *CertificationBody) error
	Delete(ctx context.Context, id uuid.UUID) error
	// CertificatesUsing counts vendor certificates issued by the body.
	CertificatesUsing(ctx context.Context, id uuid.UUID) (int64, error)
	// RenameInCertificates keeps the denormalised certifications.issuer in sync.
	RenameInCertificates(ctx context.Context, id uuid.UUID, name string) error
}
