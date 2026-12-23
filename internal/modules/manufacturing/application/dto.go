package application

import (
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/manufacturing/domain"
	"github.com/google/uuid"
)

// BOM

type BOMLineDTO struct {
	ComponentProductID uuid.UUID `json:"componentProductId"`
	QuantityRequired   float64   `json:"quantityRequired"`
	Unit               string    `json:"unit"`
}

// BOMProcessDTO is one routing step; steps run in the order given.
type BOMProcessDTO struct {
	Name                string  `json:"name"`
	LaborRatePerHour    float64 `json:"laborRatePerHour"`
	OverheadRatePerHour float64 `json:"overheadRatePerHour"`
	StandardMinutes     float64 `json:"standardMinutes"`
	Notes               string  `json:"notes"`
	IsConditional       bool    `json:"isConditional"`
	ConditionField      string  `json:"conditionField,omitempty"`
	ConditionOperator   string  `json:"conditionOperator,omitempty"`
	ConditionValue      float64 `json:"conditionValue,omitempty"`
	ActionOnCondition   string  `json:"actionOnCondition,omitempty"`
	RequiresQCPass      bool    `json:"requiresQcPass"`
	QCProcessCode       string  `json:"qcProcessCode,omitempty"`
}

type BOMProcessResponseDTO struct {
	ID                  uuid.UUID `json:"id"`
	Sequence            int       `json:"sequence"`
	Name                string    `json:"name"`
	StandardMinutes     float64   `json:"standardMinutes"`
	LaborRatePerHour    float64   `json:"laborRatePerHour"`
	OverheadRatePerHour float64   `json:"overheadRatePerHour"`
	Notes               string    `json:"notes,omitempty"`
	IsConditional       bool      `json:"isConditional"`
	ConditionField      string    `json:"conditionField,omitempty"`
	ConditionOperator   string    `json:"conditionOperator,omitempty"`
	ConditionValue      float64   `json:"conditionValue,omitempty"`
	ActionOnCondition   string    `json:"actionOnCondition,omitempty"`
	RequiresQCPass      bool      `json:"requiresQcPass"`
	QCProcessCode       string    `json:"qcProcessCode,omitempty"`
}

type CreateBOMDTO struct {
	ProductID uuid.UUID       `json:"productId"`
	Name      string          `json:"name"`
	Version   string          `json:"version"`
	IsActive  *bool           `json:"isActive,omitempty"`
	Lines     []BOMLineDTO    `json:"lines"`
	Processes []BOMProcessDTO `json:"processes,omitempty"`
}

type UpdateBOMDTO struct {
	ProductID *uuid.UUID       `json:"productId,omitempty"`
	Name      *string          `json:"name,omitempty"`
	Version   *string          `json:"version,omitempty"`
	IsActive  *bool            `json:"isActive,omitempty"`
	Lines     *[]BOMLineDTO    `json:"lines,omitempty"`
	Processes *[]BOMProcessDTO `json:"processes,omitempty"`
}

type BOMLineResponseDTO struct {
	ID                 uuid.UUID `json:"id"`
	ComponentProductID uuid.UUID `json:"componentProductId"`
	ComponentSKU       string    `json:"componentSku"`
	ComponentName      string    `json:"componentName"`
	QuantityRequired   float64   `json:"quantityRequired"`
	Unit               string    `json:"unit"`
}

type BOMResponseDTO struct {
	ID          uuid.UUID               `json:"id"`
	ProductID   uuid.UUID               `json:"productId"`
	ProductSKU  string                  `json:"productSku"`
	ProductName string                  `json:"productName"`
	Name        string                  `json:"name"`
	Version     string                  `json:"version"`
	IsActive    bool                    `json:"isActive"`
	Lines       []BOMLineResponseDTO    `json:"lines"`
	Processes   []BOMProcessResponseDTO `json:"processes"`
	CreatedAt   time.Time               `json:"createdAt"`
	CreatedBy   string                  `json:"createdBy,omitempty"`
	UpdatedAt   time.Time               `json:"updatedAt"`
	UpdatedBy   string                  `json:"updatedBy,omitempty"`
}

func ToBOMLineResponse(l *domain.BOMLine, sku, name string) BOMLineResponseDTO {
	return BOMLineResponseDTO{
		ID:                 l.ID,
		ComponentProductID: l.ComponentProductID,
		ComponentSKU:       sku,
		ComponentName:      name,
		QuantityRequired:   l.QuantityRequired,
		Unit:               l.Unit,
	}
}

// Production orders

type CreateProductionOrderDTO struct {
	BOMID             uuid.UUID `json:"bomId"`
	QuantityToProduce int       `json:"quantityToProduce"`
	WarehouseID       uuid.UUID `json:"warehouseId"`
	PlannedDate       string    `json:"plannedDate"`
	// MaterialMode is "backflush" (default: materials are consumed when a batch is completed)
	// or "issued" (materials are issued to the order beforehand with a stock document).
	MaterialMode string `json:"materialMode"`
}

type StepResponseDTO struct {
	ID                  uuid.UUID `json:"id"`
	Sequence            int       `json:"sequence"`
	Name                string    `json:"name"`
	StandardMinutes     float64   `json:"standardMinutes"`
	LaborRatePerHour    float64   `json:"laborRatePerHour"`
	OverheadRatePerHour float64   `json:"overheadRatePerHour"`
	QuantityDone        int       `json:"quantityDone"`
	// WaitingQuantity is how many units have reached this step but not finished it yet.
	WaitingQuantity int        `json:"waitingQuantity"`
	Status          string     `json:"status"`
	StartedDate     string     `json:"startedDate,omitempty"`
	CompletedDate   string     `json:"completedDate,omitempty"`
	IsSkipped       bool       `json:"isSkipped"`
	SkipReason      string     `json:"skipReason,omitempty"`
	RequiresQCPass  bool       `json:"requiresQcPass"`
	QCProcessCode   string     `json:"qcProcessCode,omitempty"`
	QCPassed        bool       `json:"qcPassed"`
	QCInspectionID  *uuid.UUID `json:"qcInspectionId,omitempty"`
}

type LogStepDTO struct {
	Quantity int    `json:"quantity"`
	Date     string `json:"date"`
	Notes    string `json:"notes"`
}

type ProductionOrderResponseDTO struct {
	ID                   uuid.UUID         `json:"id"`
	OrderNumber          string            `json:"orderNumber"`
	MaterialMode         string            `json:"materialMode"`
	Steps                []StepResponseDTO `json:"steps"`
	BOMID                uuid.UUID         `json:"bomId"`
	BOMName              string            `json:"bomName"`
	ProductID            uuid.UUID         `json:"productId"`
	ProductSKU           string            `json:"productSku"`
	ProductName          string            `json:"productName"`
	WarehouseID          uuid.UUID         `json:"warehouseId"`
	WarehouseName        string            `json:"warehouseName"`
	QuantityToProduce    int               `json:"quantityToProduce"`
	QuantityCompleted    int               `json:"quantityCompleted"`
	RemainingQuantity    int               `json:"remainingQuantity"`
	Status               string            `json:"status"`
	PlannedDate          string            `json:"plannedDate"`
	ActualCompletionDate string            `json:"actualCompletionDate"`
	CreatedAt            time.Time         `json:"createdAt"`
}

func ToProductionOrderResponse(o *domain.ProductionOrder, bomName string, productID uuid.UUID, productSKU, productName, warehouseName string) *ProductionOrderResponseDTO {
	if o == nil {
		return nil
	}
	mode := o.MaterialMode
	if mode == "" {
		mode = domain.MaterialBackflush
	}
	return &ProductionOrderResponseDTO{
		ID:                   o.ID,
		OrderNumber:          OrderLabel(o),
		MaterialMode:         mode,
		Steps:                stepResponses(o),
		BOMID:                o.BOMID,
		BOMName:              bomName,
		ProductID:            productID,
		ProductSKU:           productSKU,
		ProductName:          productName,
		WarehouseID:          o.WarehouseID,
		WarehouseName:        warehouseName,
		QuantityToProduce:    o.QuantityToProduce,
		QuantityCompleted:    o.QuantityCompleted,
		RemainingQuantity:    o.RemainingQuantity(),
		Status:               o.Status,
		PlannedDate:          o.PlannedDate,
		ActualCompletionDate: o.ActualCompletionDate,
		CreatedAt:            o.CreatedAt,
	}
}

// Production batches

type CompleteBatchDTO struct {
	QuantityCompleted int    `json:"quantityCompleted"`
	CompletionDate    string `json:"completionDate"`
	Notes             string `json:"notes"`
}

type ProductionBatchResponseDTO struct {
	ID                uuid.UUID `json:"id"`
	ProductionOrderID uuid.UUID `json:"productionOrderId"`
	QuantityCompleted int       `json:"quantityCompleted"`
	CompletionDate    string    `json:"completionDate"`
	Notes             string    `json:"notes"`
	CreatedAt         time.Time `json:"createdAt"`
}

func ToBatchResponse(b *domain.ProductionBatch) *ProductionBatchResponseDTO {
	if b == nil {
		return nil
	}
	return &ProductionBatchResponseDTO{
		ID:                b.ID,
		ProductionOrderID: b.ProductionOrderID,
		QuantityCompleted: b.QuantityCompleted,
		CompletionDate:    b.CompletionDate,
		Notes:             b.Notes,
		CreatedAt:         b.CreatedAt,
	}
}

// Dashboard

type DashboardSummaryDTO struct {
	ActiveBOMs              int64                        `json:"activeBoms"`
	OrdersByStatus          map[string]int64             `json:"ordersByStatus"`
	UnitsCompletedThisMonth int64                        `json:"unitsCompletedThisMonth"`
	UpcomingOrders          []ProductionOrderResponseDTO `json:"upcomingOrders"`
}

// OrderLabel is the order number, or a number derived from the id for orders created before numbering.
func OrderLabel(o *domain.ProductionOrder) string {
	if o.OrderNumber != "" {
		return o.OrderNumber
	}
	return "MO-" + strings.ToUpper(o.ID.String()[:8])
}

func stepResponses(o *domain.ProductionOrder) []StepResponseDTO {
	out := make([]StepResponseDTO, len(o.Steps))
	for i, s := range o.Steps {
		prev := o.QuantityToProduce
		for prevIdx := i - 1; prevIdx >= 0; prevIdx-- {
			if !o.Steps[prevIdx].IsSkipped && o.Steps[prevIdx].Status != domain.StepSkipped {
				prev = o.Steps[prevIdx].QuantityDone
				break
			}
		}
		waiting := prev - s.QuantityDone
		if waiting < 0 || s.IsSkipped {
			waiting = 0
		}
		out[i] = StepResponseDTO{
			ID:                  s.ID,
			Sequence:            s.Sequence,
			Name:                s.Name,
			StandardMinutes:     s.StandardMinutes,
			LaborRatePerHour:    s.LaborRatePerHour,
			OverheadRatePerHour: s.OverheadRatePerHour,
			QuantityDone:        s.QuantityDone,
			WaitingQuantity:     waiting,
			Status:              s.Status,
			StartedDate:         s.StartedDate,
			CompletedDate:       s.CompletedDate,
			IsSkipped:           s.IsSkipped,
			SkipReason:          s.SkipReason,
			RequiresQCPass:      s.RequiresQCPass,
			QCProcessCode:       s.QCProcessCode,
			QCPassed:            s.QCPassed,
			QCInspectionID:      s.QCInspectionID,
		}
	}
	return out
}

// Requisitions (BPB, PBPK, LPC)

type MaterialRequisitionLineDTO struct {
	RawMaterialStockID    *uuid.UUID `json:"rawMaterialStockId,omitempty"`
	SBBEntryNo            string     `json:"sbbEntryNo,omitempty"`
	ProductID             uuid.UUID  `json:"productId"`
	ProductSKU            string     `json:"productSku,omitempty"`
	MaterialCode          string     `json:"materialCode,omitempty"`
	ProductName           string     `json:"productName"`
	BatchNo               string     `json:"batchNo,omitempty"`
	SupplierName          string     `json:"supplierName,omitempty"`
	ArrivalDateRef        string     `json:"arrivalDateRef,omitempty"`
	RackLocation          string     `json:"rackLocation,omitempty"`
	PalletNo              string     `json:"palletNo,omitempty"`
	MoistureContent       *float64   `json:"moistureContent,omitempty"`
	QuantityRequested     float64    `json:"quantityRequested"`
	QuantityIssued        float64    `json:"quantityIssued"`
	QuantityUsed          float64    `json:"quantityUsed"`
	QuantityReject        float64    `json:"quantityReject"`
	QuantityReturned      float64    `json:"quantityReturned"`
	PackageCountRequested int        `json:"packageCountRequested,omitempty"`
	PackageCountIssued    int        `json:"packageCountIssued,omitempty"`
	PackageUnit           string     `json:"packageUnit,omitempty"`
	UoM                   string     `json:"uom"`
	Notes                 string     `json:"notes,omitempty"`
}

type LiquidSugarDispensingDTO struct {
	JerryCanNo  int     `json:"jerryCanNo"`
	GrossWeight float64 `json:"grossWeight"`
	TareWeight  float64 `json:"tareWeight"`
	NetWeight   float64 `json:"netWeight"`
	Brix        float64 `json:"brix"`
	AromaColor  string  `json:"aromaColor,omitempty"`
	Notes       string  `json:"notes,omitempty"`
}

type CreateMaterialRequisitionDTO struct {
	RequisitionType   string                       `json:"requisitionType"`
	DocumentCode      string                       `json:"documentCode,omitempty"`
	RevisionCode      string                       `json:"revisionCode,omitempty"`
	MaterialCategory  string                       `json:"materialCategory,omitempty"` // GSKN, GCKN, NVCO
	FairtradeStatus   string                       `json:"fairtradeStatus,omitempty"` // Fairtrade, Non-Fairtrade
	WarehouseID       *uuid.UUID                   `json:"warehouseId,omitempty"`
	ProductionOrderID *uuid.UUID                   `json:"productionOrderId,omitempty"`
	OrderNumber       string                       `json:"orderNumber,omitempty"`
	RequestDate       string                       `json:"requestDate"`
	Department        string                       `json:"department"`
	RequestedBy       string                       `json:"requestedBy"`
	Notes             string                       `json:"notes,omitempty"`
	Lines             []MaterialRequisitionLineDTO `json:"lines,omitempty"`
	DispensingItems   []LiquidSugarDispensingDTO   `json:"dispensingItems,omitempty"`
}

type UpdateRequisitionStatusDTO struct {
	Status   string `json:"status"`
	IssuedBy string `json:"issuedBy,omitempty"`
}

type UpdateMaterialRequisitionDTO struct {
	DocumentCode     string                       `json:"documentCode,omitempty"`
	RevisionCode     string                       `json:"revisionCode,omitempty"`
	OrderNumber      string                       `json:"orderNumber,omitempty"`
	MaterialCategory string                       `json:"materialCategory,omitempty"`
	FairtradeStatus  string                       `json:"fairtradeStatus,omitempty"`
	RequestDate      string                       `json:"requestDate,omitempty"`
	Department       string                       `json:"department,omitempty"`
	RequestedBy      string                       `json:"requestedBy,omitempty"`
	Notes            string                       `json:"notes,omitempty"`
	Lines            []MaterialRequisitionLineDTO `json:"lines,omitempty"`
}

type ApproveRequisitionByWarehouseDTO struct {
	WarehouseApprovedBy string `json:"warehouseApprovedBy"`
	Notes               string `json:"notes,omitempty"`
}

type EnterProductionDTO struct {
	EnteredProductionBy string `json:"enteredProductionBy"`
	Notes               string `json:"notes,omitempty"`
}

type RejectRequisitionDTO struct {
	RejectionReason string `json:"rejectionReason"`
}

type CreateLBBBagEntryDTO struct {
	RowNumber   int      `json:"rowNumber"`
	ColumnGroup int      `json:"columnGroup,omitempty"`
	LotCode     string   `json:"lotCode,omitempty"`
	WeightValue *float64 `json:"weightValue,omitempty"`
}

type CreateLBBReportDTO struct {
	DocumentCode       string                 `json:"documentCode,omitempty"`
	RevisionCode       string                 `json:"revisionCode,omitempty"`
	RequisitionID      *uuid.UUID             `json:"requisitionId,omitempty"`
	RequisitionLineID  *uuid.UUID             `json:"requisitionLineId,omitempty"`
	BPBNo              string                 `json:"bpbNo,omitempty"`
	RawMaterialStockID *uuid.UUID             `json:"rawMaterialStockId,omitempty"`
	SBBEntryNo         string                 `json:"sbbEntryNo,omitempty"`
	ProductionOrderID  *uuid.UUID             `json:"productionOrderId,omitempty"`
	OrderNumber        string                 `json:"orderNumber,omitempty"`
	ReportDate         string                 `json:"reportDate"`
	VariantType        string                 `json:"variantType"` // GSKN | VCO
	FairtradeStatus    string                 `json:"fairtradeStatus,omitempty"`
	ProductID          uuid.UUID              `json:"productId"`
	MaterialCode       string                 `json:"materialCode"`
	ProductName        string                 `json:"productName"`
	SupplierName       string                 `json:"supplierName,omitempty"`
	CustomerName       string                 `json:"customerName,omitempty"`
	MachineNo          string                 `json:"machineNo,omitempty"`
	MeshSize           string                 `json:"meshSize,omitempty"`
	UoM                string                 `json:"uom,omitempty"`
	PlasticTarePerBag  float64                `json:"plasticTarePerBag,omitempty"`
	OperatorRole       string                 `json:"operatorRole,omitempty"`
	PreparedBy         string                 `json:"preparedBy,omitempty"`
	PreparedDate       string                 `json:"preparedDate,omitempty"`
	AcknowledgedBy     string                 `json:"acknowledgedBy,omitempty"`
	AcknowledgedDate   string                 `json:"acknowledgedDate,omitempty"`
	Notes              string                 `json:"notes,omitempty"`
	BagEntries         []CreateLBBBagEntryDTO `json:"bagEntries,omitempty"`
}

type UpdateLBBReportDTO struct {
	DocumentCode      string                 `json:"documentCode,omitempty"`
	RevisionCode      string                 `json:"revisionCode,omitempty"`
	ReportDate        string                 `json:"reportDate,omitempty"`
	VariantType       string                 `json:"variantType,omitempty"`
	FairtradeStatus   string                 `json:"fairtradeStatus,omitempty"`
	MaterialCode      string                 `json:"materialCode,omitempty"`
	ProductName       string                 `json:"productName,omitempty"`
	SupplierName      string                 `json:"supplierName,omitempty"`
	CustomerName      string                 `json:"customerName,omitempty"`
	MachineNo         string                 `json:"machineNo,omitempty"`
	MeshSize          string                 `json:"meshSize,omitempty"`
	UoM               string                 `json:"uom,omitempty"`
	PlasticTarePerBag *float64               `json:"plasticTarePerBag,omitempty"`
	OperatorRole      string                 `json:"operatorRole,omitempty"`
	PreparedBy        string                 `json:"preparedBy,omitempty"`
	PreparedDate      string                 `json:"preparedDate,omitempty"`
	AcknowledgedBy    string                 `json:"acknowledgedBy,omitempty"`
	AcknowledgedDate  string                 `json:"acknowledgedDate,omitempty"`
	Notes             string                 `json:"notes,omitempty"`
	BagEntries        []CreateLBBBagEntryDTO `json:"bagEntries,omitempty"`
}

// Oven Logs (LHO)

type OvenCycleLineDTO struct {
	CycleNumber         int     `json:"cycleNumber"`
	TimeIn              string  `json:"timeIn"`
	TimeOut             string  `json:"timeOut"`
	Temperature         float64 `json:"temperature"`
	FinalTemperature    float64 `json:"finalTemperature,omitempty"`
	TrayCount           int     `json:"trayCount,omitempty"`
	TrayWeight          float64 `json:"trayWeight"`
	PaperWeight         float64 `json:"paperWeight"`
	GrossInWeight       float64 `json:"grossInWeight"`
	GrossOutWeight      float64 `json:"grossOutWeight"`
	NetWetWeight        float64 `json:"netWetWeight"`
	NetDryWeight        float64 `json:"netDryWeight"`
	MoistureLossPercent float64 `json:"moistureLossPercent"`
	MoistureContent     float64 `json:"moistureContent"`
	Notes               string  `json:"notes,omitempty"`

	Trays []domain.OvenTray `json:"trays,omitempty"`
}

type CreateOvenLogDTO struct {
	ProductionOrderID *uuid.UUID         `json:"productionOrderId,omitempty"`
	OrderNumber       string             `json:"orderNumber,omitempty"`
	ProductCode       string             `json:"productCode,omitempty"`
	Date              string             `json:"date"`
	OvenNumber        string             `json:"ovenNumber"`
	OperatorName      string             `json:"operatorName"`
	Shift             string             `json:"shift"`
	Notes             string             `json:"notes,omitempty"`
	Cycles            []OvenCycleLineDTO `json:"cycles,omitempty"`
}

type UpdateOvenLogDTO struct {
	OrderNumber  string             `json:"orderNumber,omitempty"`
	ProductCode  string             `json:"productCode,omitempty"`
	Date         string             `json:"date,omitempty"`
	OvenNumber   string             `json:"ovenNumber,omitempty"`
	OperatorName string             `json:"operatorName,omitempty"`
	Shift        string             `json:"shift,omitempty"`
	Notes        string             `json:"notes,omitempty"`
	Cycles       []OvenCycleLineDTO `json:"cycles,omitempty"`
}

// Serial Numbers Generation
type GenerateSerialNumbersDTO struct {
	BatchNo      string `json:"batchNo"`
	SupplierCode string `json:"supplierCode"`
	Quantity     int    `json:"quantity"`
	Format       string `json:"format"`
}

type SerialNumbersResponseDTO struct {
	BatchNo string   `json:"batchNo"`
	Serials []string `json:"serials"`
	Count   int      `json:"count"`
}
