package domain

import (
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// LiquidSugarCoolingLog records cooling temperature monitoring for Nectar/Liquid Sugar syrup (Form QC-051-MPN Rev. 00).
type LiquidSugarCoolingLog struct {
	types.BaseEntity
	types.DocumentLockFields
	CompanyID         *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID          *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	DocumentNo        string     `gorm:"type:varchar(50);uniqueIndex;not null" json:"documentNo"`
	DocumentCode      string     `gorm:"type:varchar(50);default:'QC-051-MPN'" json:"documentCode"`
	RevisionCode      string     `gorm:"type:varchar(20);default:'00'" json:"revisionCode"`
	CheckMonth        string     `gorm:"type:varchar(7);not null;index" json:"checkMonth"` // YYYY-MM
	CheckDate         string     `gorm:"type:varchar(10);not null;index" json:"checkDate"` // YYYY-MM-DD
	BatchNo           string     `gorm:"type:varchar(100);not null;index" json:"batchNo"`
	ProductionOrderID *uuid.UUID `gorm:"type:uuid;index" json:"productionOrderId,omitempty"`
	ProductName       string     `gorm:"type:varchar(255);not null" json:"productName"`
	CoolingStartTime  string     `gorm:"type:varchar(10);not null" json:"coolingStartTime"` // HH:mm
	CoolingEndTime    string     `gorm:"type:varchar(10);not null" json:"coolingEndTime"`   // HH:mm
	InitialTemp       float64    `gorm:"type:decimal(6,2);not null;default:0" json:"initialTemp"`
	FinalTemp         float64    `gorm:"type:decimal(6,2);not null;default:0" json:"finalTemp"`
	AmbientTemp       float64    `gorm:"type:decimal(6,2);not null;default:0" json:"ambientTemp"`
	TargetTempMax     float64    `gorm:"type:decimal(6,2);not null;default:35" json:"targetTempMax"`
	IsTempStandardMet bool       `gorm:"not null;default:true" json:"isTempStandardMet"`
	PICName           string     `gorm:"type:varchar(150);not null" json:"picName"`
	QCVerifierName    string     `gorm:"type:varchar(150)" json:"qcVerifierName,omitempty"`
	QAVerifiedBy      string     `gorm:"type:varchar(150)" json:"qaVerifiedBy,omitempty"`
	QAVerifiedDate    string     `gorm:"type:varchar(20)" json:"qaVerifiedDate,omitempty"`
	OverallStatus     string     `gorm:"type:varchar(30);not null;default:'passed'" json:"overallStatus"` // passed, action_required
	Notes             string     `gorm:"type:text" json:"notes,omitempty"`
}

func (LiquidSugarCoolingLog) TableName() string {
	return "qc_liquid_sugar_cooling_logs"
}

// DrumClosureMonitoringLog records liquid sugar drum closure, seal integrity, and temperature checks (Form QC-052-MPD Rev. 00).
type DrumClosureMonitoringLog struct {
	types.BaseEntity
	types.DocumentLockFields
	CompanyID         *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID          *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	DocumentNo        string     `gorm:"type:varchar(50);uniqueIndex;not null" json:"documentNo"`
	DocumentCode      string     `gorm:"type:varchar(50);default:'QC-052-MPD'" json:"documentCode"`
	RevisionCode      string     `gorm:"type:varchar(20);default:'00'" json:"revisionCode"`
	CheckMonth        string     `gorm:"type:varchar(7);not null;index" json:"checkMonth"`
	CheckDate         string     `gorm:"type:varchar(10);not null;index" json:"checkDate"`
	BatchNo           string     `gorm:"type:varchar(100);not null;index" json:"batchNo"`
	ProductionOrderID *uuid.UUID `gorm:"type:uuid;index" json:"productionOrderId,omitempty"`
	ProductName       string     `gorm:"type:varchar(255);not null" json:"productName"`
	DrumNo            string     `gorm:"type:varchar(100);not null;index" json:"drumNo"`
	PackagingType     string     `gorm:"type:varchar(100);default:'Drum Food Grade'" json:"packagingType"`
	ClosureTime       string     `gorm:"type:varchar(10);not null" json:"closureTime"`
	SealNo            string     `gorm:"type:varchar(100)" json:"sealNo,omitempty"`
	TempAtClosure     float64    `gorm:"type:decimal(6,2);not null;default:0" json:"tempAtClosure"`
	IsSealIntact      bool       `gorm:"not null;default:true" json:"isSealIntact"`
	IsCleanDry        bool       `gorm:"not null;default:true" json:"isCleanDry"`
	IsLabelMatched    bool       `gorm:"not null;default:true" json:"isLabelMatched"`
	PICName           string     `gorm:"type:varchar(150);not null" json:"picName"`
	QCVerifierName    string     `gorm:"type:varchar(150)" json:"qcVerifierName,omitempty"`
	QAVerifiedBy      string     `gorm:"type:varchar(150)" json:"qaVerifiedBy,omitempty"`
	QAVerifiedDate    string     `gorm:"type:varchar(20)" json:"qaVerifiedDate,omitempty"`
	OverallStatus     string     `gorm:"type:varchar(30);not null;default:'passed'" json:"overallStatus"` // passed, action_required
	Notes             string     `gorm:"type:text" json:"notes,omitempty"`
}

func (DrumClosureMonitoringLog) TableName() string {
	return "qc_drum_closure_monitoring_logs"
}

// EquipmentCleaningLog records sanitation & cleaning logbook of production equipment (Form PRO-008-CPA Rev. 00).
type EquipmentCleaningLog struct {
	types.BaseEntity
	types.DocumentLockFields
	CompanyID          *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID           *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	DocumentNo         string     `gorm:"type:varchar(50);uniqueIndex;not null" json:"documentNo"`
	DocumentCode       string     `gorm:"type:varchar(50);default:'PRO-008-CPA'" json:"documentCode"`
	RevisionCode       string     `gorm:"type:varchar(20);default:'00'" json:"revisionCode"`
	CheckMonth         string     `gorm:"type:varchar(7);not null;index" json:"checkMonth"`
	CheckDate          string     `gorm:"type:varchar(10);not null;index" json:"checkDate"`
	Room               string     `gorm:"type:varchar(100);not null;index" json:"room"`
	EquipmentName      string     `gorm:"type:varchar(150);not null;index" json:"equipmentName"`
	MachineNo          string     `gorm:"type:varchar(100)" json:"machineNo,omitempty"`
	CleaningType       string     `gorm:"type:varchar(50);not null;default:'harian'" json:"cleaningType"` // harian, mingguan, pergantian_batch, idle_2_minggu
	CleaningMethod     string     `gorm:"type:varchar(150)" json:"cleaningMethod,omitempty"`
	SanitizerUsed      string     `gorm:"type:varchar(150)" json:"sanitizerUsed,omitempty"`
	StartTime          string     `gorm:"type:varchar(10);not null" json:"startTime"`
	EndTime            string     `gorm:"type:varchar(10);not null" json:"endTime"`
	PreCleanCondition  string     `gorm:"type:varchar(255)" json:"preCleanCondition,omitempty"`
	PostCleanCondition string     `gorm:"type:varchar(255)" json:"postCleanCondition,omitempty"`
	IsCleanVerified    bool       `gorm:"not null;default:true" json:"isCleanVerified"`
	OperatorName       string     `gorm:"type:varchar(150);not null" json:"operatorName"`
	QCVerifierName     string     `gorm:"type:varchar(150)" json:"qcVerifierName,omitempty"`
	QAVerifiedBy       string     `gorm:"type:varchar(150)" json:"qaVerifiedBy,omitempty"`
	QAVerifiedDate     string     `gorm:"type:varchar(20)" json:"qaVerifiedDate,omitempty"`
	OverallStatus      string     `gorm:"type:varchar(30);not null;default:'passed'" json:"overallStatus"` // passed, re_clean
	Notes              string     `gorm:"type:text" json:"notes,omitempty"`
}

func (EquipmentCleaningLog) TableName() string {
	return "qc_equipment_cleaning_logs"
}
