package domain

import (
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// PackagingLabelCheckLog represents PLK (Form Pemeriksaan Label Kemasan QC — QC-016-PLK. 01 Revisi 01)
type PackagingLabelCheckLog struct {
	types.BaseEntity
	types.DocumentLockFields
	DocumentNo            string                    `gorm:"type:varchar(50);uniqueIndex;not null" json:"documentNo"`
	DocumentCode          string                    `gorm:"type:varchar(30);default:'QC-016-PLK'" json:"documentCode"`
	RevisionCode          string                    `gorm:"type:varchar(20);default:'01'" json:"revisionCode"`
	CheckDate             string                    `gorm:"type:varchar(10);not null;index" json:"checkDate"`
	CheckMonth            string                    `gorm:"type:varchar(7);not null;index" json:"checkMonth"`
	HandoverReportID      *uuid.UUID                `gorm:"type:uuid;index" json:"handoverReportId,omitempty"`
	HandoverReportNo      string                    `gorm:"type:varchar(50)" json:"handoverReportNo,omitempty"`
	BatchNo               string                    `gorm:"type:varchar(100);index" json:"batchNo,omitempty"`
	FairtradeStatus       string                    `gorm:"type:varchar(50);not null;default:'NON FAIRTRADE'" json:"fairtradeStatus"`
	Certification         string                    `gorm:"type:varchar(100);default:'NATURAL'" json:"certification"`
	QCInspectorName       string                    `gorm:"type:varchar(150);not null" json:"qcInspectorName"`
	QCInspectorSignDate   *string                   `gorm:"type:varchar(20)" json:"qcInspectorSignDate,omitempty"`
	QCSupervisorName      string                    `gorm:"type:varchar(150)" json:"qcSupervisorName,omitempty"`
	QCSupervisorSignDate  *string                   `gorm:"type:varchar(20)" json:"qcSupervisorSignDate,omitempty"`
	OverallDecision       string                    `gorm:"type:varchar(20);not null;default:'lolos'" json:"overallDecision"` // lolos, ditolak
	Notes                 string                    `gorm:"type:text" json:"notes,omitempty"`
	Items                 []PackagingLabelCheckItem `gorm:"foreignKey:LogID;constraint:OnDelete:CASCADE" json:"items,omitempty"`
}

func (PackagingLabelCheckLog) TableName() string { return "qc_packaging_label_checks" }

// PackagingLabelCheckItem represents one product item line inspected for labels (QC-016-PLK Rev. 01)
type PackagingLabelCheckItem struct {
	types.BaseEntity
	LogID                 uuid.UUID `gorm:"type:uuid;not null;index" json:"logId"`
	ItemNo                int       `gorm:"not null" json:"itemNo"`
	ItemCheckDate         string    `gorm:"type:varchar(20)" json:"itemCheckDate,omitempty"`       // Kolom Tanggal per baris
	ItemName              string    `gorm:"type:varchar(255);not null" json:"itemName"`            // Nama Produk
	ItemCode              string    `gorm:"type:varchar(100)" json:"itemCode,omitempty"`           // Kode Barang (opsional)
	BatchNo               string    `gorm:"type:varchar(100);not null;index" json:"batchNo"`       // Batch Number
	BuyerName             string    `gorm:"type:varchar(255)" json:"buyerName,omitempty"`          // Customer
	ProductionDate        string    `gorm:"type:varchar(20)" json:"productionDate,omitempty"`      // Production Date
	ExpiredDate           string    `gorm:"type:varchar(20)" json:"expiredDate,omitempty"`         // Expired Date / Best Before
	OriginCountry         string    `gorm:"type:varchar(100)" json:"originCountry,omitempty"`      // Negara Asal
	WeightLabel           string    `gorm:"type:varchar(50)" json:"weightLabel,omitempty"`         // Berat pada label
	PackagingType         string    `gorm:"type:varchar(100)" json:"packagingType,omitempty"`      // Kemasan
	StickerNo             string    `gorm:"type:varchar(100)" json:"stickerNo,omitempty"`          // No Sticker
	AllergenInfo          string    `gorm:"type:varchar(150)" json:"allergenInfo,omitempty"`       // Allergen Information
	// 9 parameter Kesesuaian Label & Kemasan* + Line Check (Rev. 01)
	IsProductNameMatch    bool      `gorm:"not null;default:true" json:"isProductNameMatch"`
	IsBatchMatch          bool      `gorm:"not null;default:true" json:"isBatchMatch"`
	IsProductionDateMatch bool      `gorm:"not null;default:true" json:"isProductionDateMatch"`
	IsExpiryMatch         bool      `gorm:"not null;default:true" json:"isExpiryMatch"`          // Best Before Date
	IsOriginCountryMatch  bool      `gorm:"not null;default:true" json:"isOriginCountryMatch"`
	IsWeightMatch         bool      `gorm:"not null;default:true" json:"isWeightMatch"`
	IsPackagingMatch      bool      `gorm:"not null;default:true" json:"isPackagingMatch"`
	IsStickerNoMatch      bool      `gorm:"not null;default:true" json:"isStickerNoMatch"`
	IsAllergenInfoMatch   bool      `gorm:"not null;default:true" json:"isAllergenInfoMatch"`
	IsLineCheckPassed     bool      `gorm:"not null;default:true" json:"isLineCheckPassed"`      // Line Check (Rev 01)
	// Legacy checklist & qty fields (preserved for backward compatibility)
	IsCertLogoMatch       bool      `gorm:"not null;default:true" json:"isCertLogoMatch"`
	IsPrintQualityGood    bool      `gorm:"not null;default:true" json:"isPrintQualityGood"`
	IsPositionAligned     bool      `gorm:"not null;default:true" json:"isPositionAligned"`
	InspectedQty          int       `gorm:"not null;default:0" json:"inspectedQty"`
	PassedQty             int       `gorm:"not null;default:0" json:"passedQty"`
	RejectedQty           int       `gorm:"not null;default:0" json:"rejectedQty"`
	ItemDecision          string    `gorm:"type:varchar(20);not null;default:'lolos'" json:"itemDecision"` // lolos, ditolak
	CorrectiveAction      string    `gorm:"type:varchar(255)" json:"correctiveAction,omitempty"`
	QCPICName             string    `gorm:"type:varchar(150)" json:"qcPicName,omitempty"`                // Paraf QC per baris
	Notes                 string    `gorm:"type:varchar(255)" json:"notes,omitempty"`                    // Keterangan
}

func (PackagingLabelCheckItem) TableName() string { return "qc_packaging_label_check_items" }

// ContainerChecklistLog represents CCO (Checklist Container QC — QC-008-CCO.02)
type ContainerChecklistLog struct {
	types.BaseEntity
	types.DocumentLockFields
	DocumentNo            string  `gorm:"type:varchar(50);uniqueIndex;not null" json:"documentNo"`
	CheckDate             string  `gorm:"type:varchar(10);not null;index" json:"checkDate"`
	CheckMonth            string  `gorm:"type:varchar(7);not null;index" json:"checkMonth"`

	// Driver Identity
	IDCardType            string  `gorm:"type:varchar(20);not null;default:'KTP'" json:"idCardType"` // KTP or SIM
	IDCardNumber          string  `gorm:"type:varchar(100);not null" json:"idCardNumber"`
	DriverName            string  `gorm:"type:varchar(150);not null" json:"driverName"`
	BirthDetails          string  `gorm:"type:varchar(150)" json:"birthDetails,omitempty"` // Tempat Tanggal Lahir (TTL)
	Gender                string  `gorm:"type:varchar(20)" json:"gender,omitempty"`
	Address               string  `gorm:"type:text" json:"address,omitempty"`
	Religion              string  `gorm:"type:varchar(50)" json:"religion,omitempty"`
	MaritalStatus         string  `gorm:"type:varchar(50)" json:"maritalStatus,omitempty"`
	CardValidity          string  `gorm:"type:varchar(50)" json:"cardValidity,omitempty"`
	TransporterCompany    string  `gorm:"type:varchar(150);not null" json:"transporterCompany"`
	VehicleLicensePlate   string  `gorm:"type:varchar(50);not null" json:"vehicleLicensePlate"` // Nopol

	// Container Identity
	ContainerName         string  `gorm:"type:varchar(100);not null" json:"containerName"`
	ContainerNumber       string  `gorm:"type:varchar(100);not null;index" json:"containerNumber"`
	ContainerSize         string  `gorm:"type:varchar(50);not null;default:'20ft'" json:"containerSize"` // 20ft, 40ft, 40ft HC
	SealNumber            string  `gorm:"type:varchar(100);not null" json:"sealNumber"` // Nomor seal / CAP
	ShippingInstructionNo string  `gorm:"type:varchar(100)" json:"shippingInstructionNo,omitempty"`
	EIRNumber             string  `gorm:"type:varchar(100)" json:"eirNumber,omitempty"`
	ERNumber              string  `gorm:"type:varchar(100)" json:"erNumber,omitempty"`

	// Suspicious Items Check (Barang / Bahan Mencurigakan)
	CabinAreaStatus       string  `gorm:"type:varchar(50);not null;default:'aman'" json:"cabinAreaStatus"`       // aman, mencurigakan
	UnderVehicleStatus    string  `gorm:"type:varchar(50);not null;default:'aman'" json:"underVehicleStatus"`    // aman, mencurigakan
	InsideContainerStatus string  `gorm:"type:varchar(50);not null;default:'aman'" json:"insideContainerStatus"` // aman, mencurigakan
	SuspiciousNotes       string  `gorm:"type:text" json:"suspiciousNotes,omitempty"`

	// Cleanliness Check (Kebersihan Ruang Dalam Kontainer - Bebas cairan/padatan/noda)
	FloorCleanliness      string  `gorm:"type:varchar(50);not null;default:'bersih'" json:"floorCleanliness"`      // bersih, kotor
	RightWallCleanliness  string  `gorm:"type:varchar(50);not null;default:'bersih'" json:"rightWallCleanliness"`  // bersih, kotor
	LeftWallCleanliness   string  `gorm:"type:varchar(50);not null;default:'bersih'" json:"leftWallCleanliness"`   // bersih, kotor
	RoofCleanliness       string  `gorm:"type:varchar(50);not null;default:'bersih'" json:"roofCleanliness"`       // bersih, kotor
	DoorCleanliness       string  `gorm:"type:varchar(50);not null;default:'bersih'" json:"doorCleanliness"`       // bersih, kotor
	TarpCleanliness       string  `gorm:"type:varchar(10)" json:"tarpCleanliness,omitempty"`                       // bersih, kotor, na (terpal)
	CleanlinessNotes      string  `gorm:"type:text" json:"cleanlinessNotes,omitempty"`

	// Leak / Hole Check (Posisi Dua Pintu Tertutup Rapat - Bebas bocor cahaya/air)
	FloorHoleStatus       string  `gorm:"type:varchar(50);not null;default:'rapat'" json:"floorHoleStatus"`      // rapat, bocor
	RightWallHoleStatus   string  `gorm:"type:varchar(50);not null;default:'rapat'" json:"rightWallHoleStatus"`  // rapat, bocor
	LeftWallHoleStatus    string  `gorm:"type:varchar(50);not null;default:'rapat'" json:"leftWallHoleStatus"`   // rapat, bocor
	RoofHoleStatus        string  `gorm:"type:varchar(50);not null;default:'rapat'" json:"roofHoleStatus"`       // rapat, bocor
	DoorHoleStatus        string  `gorm:"type:varchar(50);not null;default:'rapat'" json:"doorHoleStatus"`       // rapat, bocor
	HoleNotes             string  `gorm:"type:text" json:"holeNotes,omitempty"`

	// Timestamps & Pallet
	SealTime              string  `gorm:"type:varchar(20)" json:"sealTime,omitempty"`      // Jam Kontainer disegel
	CapTime               string  `gorm:"type:varchar(20)" json:"capTime,omitempty"`       // Jam Kontainer dipasang CAP
	DepartureTime         string  `gorm:"type:varchar(20)" json:"departureTime,omitempty"` // Jam Berangkat
	PalletDetails         string  `gorm:"type:varchar(150)" json:"palletDetails,omitempty"`
	ShipmentDestination   string  `gorm:"type:varchar(255);not null" json:"shipmentDestination"` // Kiriman Ke

	// Verification & Approval
	InspectorQC           string  `gorm:"type:varchar(150);not null" json:"inspectorQc"` // Dibuat Oleh QC
	QCSignDate            *string `gorm:"type:varchar(20)" json:"qcSignDate,omitempty"`
	VerifierQA            string  `gorm:"type:varchar(150);not null" json:"verifierQa"` // Diverifikasi Oleh QA
	QASignDate            *string `gorm:"type:varchar(20)" json:"qaSignDate,omitempty"`
	OverallDecision       string  `gorm:"type:varchar(20);not null;default:'lolos'" json:"overallDecision"` // lolos, ditolak
	Notes                 string  `gorm:"type:text" json:"notes,omitempty"`
}

func (ContainerChecklistLog) TableName() string { return "qc_container_checklists" }
