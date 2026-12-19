package domain

import (
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// Company represents an organization/company entity in the ERP system
type Company struct {
	types.BaseEntity
	Code                 string     `gorm:"type:varchar(50);uniqueIndex;not null" json:"code"`
	Name                 string     `gorm:"type:varchar(255);not null" json:"name"`
	Email                string     `gorm:"type:varchar(255)" json:"email,omitempty"`
	Phone                string     `gorm:"type:varchar(50)" json:"phone,omitempty"`
	Fax                  string     `gorm:"type:varchar(50)" json:"fax,omitempty"`
	Address              string     `gorm:"type:text" json:"address,omitempty"`
	City                 string     `gorm:"type:varchar(100)" json:"city,omitempty"`
	Province             string     `gorm:"type:varchar(100)" json:"province,omitempty"`
	Country              string     `gorm:"type:varchar(100)" json:"country,omitempty"`
	PostalCode           string     `gorm:"type:varchar(20)" json:"postalCode,omitempty"`
	TaxID                string     `gorm:"type:varchar(50)" json:"taxId,omitempty"` // NPWP / Tax Registration
	CertificationCodes   string     `gorm:"type:text" json:"certificationCodes,omitempty"` // Newline-separated header certification codes (e.g. CU, OC, FLO-ID)
	Currency             string     `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	LogoKey              string     `gorm:"type:text" json:"logoKey,omitempty"`
	SignatureKey         string     `gorm:"type:text" json:"signatureKey,omitempty"`
	SignerName           string     `gorm:"type:varchar(150)" json:"signerName,omitempty"`
	SignerTitle          string     `gorm:"type:varchar(150)" json:"signerTitle,omitempty"`
	DefaultBankAccountID *uuid.UUID `gorm:"type:uuid" json:"defaultBankAccountId,omitempty"`
	DefaultInvoiceNote   string     `gorm:"type:text" json:"defaultInvoiceNote,omitempty"`
	IsActive             bool       `gorm:"default:true" json:"isActive"`
}

func (Company) TableName() string {
	return "companies"
}
