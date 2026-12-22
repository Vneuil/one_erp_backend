package domain

import (
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// CertificateOfAnalysis represents a standalone QA Certificate of Analysis (COA).
// Intentionally decoupled from other operational modules per UAT S2-22.
type CertificateOfAnalysis struct {
	types.BaseEntity
	types.DocumentLockFields
	CompanyID         *uuid.UUID         `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID          *uuid.UUID         `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	DocumentNo        string             `gorm:"type:varchar(80);uniqueIndex;not null" json:"documentNo"`
	IssueDate         string             `gorm:"type:varchar(10);not null;index" json:"issueDate"` // YYYY-MM-DD
	ProductName       string             `gorm:"type:varchar(255);not null" json:"productName"`
	GenericName       string             `gorm:"type:varchar(255)" json:"genericName,omitempty"`
	Producer          string             `gorm:"type:varchar(255);default:'CV. Manna Anugerah Sejahtera'" json:"producer"`
	Consignee         string             `gorm:"type:varchar(255)" json:"consignee,omitempty"`
	LotNumber         string             `gorm:"type:varchar(120);index" json:"lotNumber,omitempty"`
	ManufacturingDate string             `gorm:"type:varchar(20)" json:"manufacturingDate,omitempty"`
	BestBeforeDate    string             `gorm:"type:varchar(20)" json:"bestBeforeDate,omitempty"`
	PreparedByName    string             `gorm:"type:varchar(150);default:'Yoshua Mario Sumbodo'" json:"preparedByName"`
	PreparedByTitle   string             `gorm:"type:varchar(150);default:'Quality Assurance'" json:"preparedByTitle"`
	Notes             string             `gorm:"type:text" json:"notes,omitempty"`
	Parameters        []COAParameterLine `gorm:"foreignKey:COAID;constraint:OnDelete:CASCADE" json:"parameters,omitempty"`
}

func (CertificateOfAnalysis) TableName() string {
	return "qc_certificates_of_analysis"
}

// COAParameterLine is one fillable row on a COA test parameter table.
type COAParameterLine struct {
	types.BaseEntity
	COAID            uuid.UUID `gorm:"type:uuid;not null;index" json:"coaId"`
	SortOrder        int       `gorm:"not null;default:0" json:"sortOrder"`
	Item             string    `gorm:"type:varchar(150);not null" json:"item"`
	UOM              string    `gorm:"type:varchar(60)" json:"uom,omitempty"`
	Result           string    `gorm:"type:varchar(150)" json:"result,omitempty"`
	Standard         string    `gorm:"type:varchar(150)" json:"standard,omitempty"`
	MethodOfAnalysis string    `gorm:"type:varchar(200)" json:"methodOfAnalysis,omitempty"`
}

func (COAParameterLine) TableName() string {
	return "qc_coa_parameter_lines"
}
