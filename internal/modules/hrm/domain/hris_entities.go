package domain

import (
	"context"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// ContractStatus values defined in Sprint 3 MoM.
const (
	ContractProbation3M = "PROBATION_3M"
	Contract1Y          = "CONTRACT_1Y"
	ContractPermanent   = "PERMANENT"
	ContractFreelance   = "FREELANCE"
)

// PayCycle values.
const (
	PayCycleMonthly = "MONTHLY"
	PayCycleWeekly  = "WEEKLY"
)

// EmployeeCertificate stores uploaded competency certificates (PDF/JPG/PNG)
// linked to an employee profile.
type EmployeeCertificate struct {
	types.BaseEntity
	TenantID         *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	EmployeeID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"employeeId"`
	CompetencyName   string     `gorm:"type:varchar(150);not null" json:"competencyName"`
	CertificateTitle string     `gorm:"type:varchar(255);not null" json:"certificateTitle"`
	Issuer           string     `gorm:"type:varchar(200)" json:"issuer,omitempty"`
	IssueDate        string     `gorm:"type:varchar(20)" json:"issueDate,omitempty"`
	ExpiryDate       string     `gorm:"type:varchar(20)" json:"expiryDate,omitempty"`
	Notes            string     `gorm:"type:text" json:"notes,omitempty"`
	FileName         string     `gorm:"type:varchar(255);not null" json:"fileName"`
	ContentType      string     `gorm:"type:varchar(100)" json:"contentType"`
	FileSize         int64      `json:"fileSize"`
	StorageKey       string     `gorm:"type:varchar(500);not null" json:"-"`
	UploadedBy       string     `gorm:"type:varchar(255)" json:"uploadedBy,omitempty"`
}

func (EmployeeCertificate) TableName() string { return "employee_certificates" }

// JobdescAcknowledgment records immutable proof that a newly onboarded
// employee acknowledged their Job Description at first login.
type JobdescAcknowledgment struct {
	types.BaseEntity
	TenantID        *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	EmployeeID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"employeeId"`
	UserID          *uuid.UUID `gorm:"type:uuid;index" json:"userId,omitempty"`
	JobdescSnapshot string     `gorm:"type:text;not null" json:"jobdescSnapshot"`
	JobdescVersion  int        `gorm:"not null;default:1" json:"jobdescVersion"`
	AcknowledgedAt  time.Time  `gorm:"not null" json:"acknowledgedAt"`
	IPAddress       string     `gorm:"type:varchar(100)" json:"ipAddress,omitempty"`
	UserAgent       string     `gorm:"type:varchar(500)" json:"userAgent,omitempty"`
}

func (JobdescAcknowledgment) TableName() string { return "jobdesc_acknowledgments" }

// KPIParameter is a configurable competency evaluation criterion shared across
// all employees (Attitude, Wawasan, Pendidikan, Pelatihan, Pelaksanaan Kerja).
type KPIParameter struct {
	types.BaseEntity
	TenantID    *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Code        string     `gorm:"type:varchar(60);not null;index" json:"code"`
	Name        string     `gorm:"type:varchar(150);not null" json:"name"`
	Description string     `gorm:"type:text" json:"description,omitempty"`
	Weight      float64    `gorm:"type:decimal(6,2);not null;default:20" json:"weight"`
	MinScore    float64    `gorm:"type:decimal(6,2);not null;default:1" json:"minScore"`
	MaxScore    float64    `gorm:"type:decimal(6,2);not null;default:100" json:"maxScore"`
	RubricJSON  string     `gorm:"type:text;not null;default:'{}'" json:"rubricJson"`
	SortOrder   int        `gorm:"not null;default:0" json:"sortOrder"`
	IsActive    bool       `gorm:"not null;default:true" json:"isActive"`
}

func (KPIParameter) TableName() string { return "kpi_parameters" }

// KPIEvaluation is an annual, one-way supervisor/HR competency assessment.
type KPIEvaluation struct {
	types.BaseEntity
	TenantID           *uuid.UUID          `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	EmployeeID         uuid.UUID           `gorm:"type:uuid;not null;index:idx_kpi_eval_emp_year,unique" json:"employeeId"`
	EmployeeName       string              `gorm:"type:varchar(255);not null" json:"employeeName"`
	Department         string              `gorm:"type:varchar(100)" json:"department"`
	EvaluationYear     int                 `gorm:"not null;index:idx_kpi_eval_emp_year,unique" json:"evaluationYear"`
	EvaluationDate     string              `gorm:"type:varchar(20)" json:"evaluationDate"`
	EvaluatorUserID    *uuid.UUID          `gorm:"type:uuid" json:"evaluatorUserId,omitempty"`
	EvaluatorName      string              `gorm:"type:varchar(255)" json:"evaluatorName"`
	TotalWeightedScore float64             `gorm:"type:decimal(8,2);not null;default:0" json:"totalWeightedScore"`
	FinalGrade         string              `gorm:"type:varchar(10)" json:"finalGrade"`
	StrengthsNote      string              `gorm:"type:text" json:"strengthsNote,omitempty"`
	ImprovementNote    string              `gorm:"type:text" json:"improvementNote,omitempty"`
	Recommendation     string              `gorm:"type:text" json:"recommendation,omitempty"`
	Status             string              `gorm:"type:varchar(20);not null;default:'DRAFT'" json:"status"` // DRAFT | FINALIZED
	FinalizedAt        *time.Time          `json:"finalizedAt,omitempty"`
	Items              []KPIEvaluationItem `gorm:"foreignKey:EvaluationID" json:"items,omitempty"`
}

func (KPIEvaluation) TableName() string { return "kpi_evaluations" }

type KPIEvaluationItem struct {
	types.BaseEntity
	EvaluationID      uuid.UUID `gorm:"type:uuid;not null;index" json:"evaluationId"`
	ParameterID       uuid.UUID `gorm:"type:uuid;not null;index" json:"parameterId"`
	ParameterName     string    `gorm:"type:varchar(150);not null" json:"parameterName"`
	WeightSnapshot    float64   `gorm:"type:decimal(6,2);not null" json:"weightSnapshot"`
	MaxScoreSnapshot  float64   `gorm:"type:decimal(6,2);not null" json:"maxScoreSnapshot"`
	Score             float64   `gorm:"type:decimal(8,2);not null" json:"score"`
	WeightedScore     float64   `gorm:"type:decimal(8,2);not null" json:"weightedScore"`
	Notes             string    `gorm:"type:text" json:"notes,omitempty"`
}

func (KPIEvaluationItem) TableName() string { return "kpi_evaluation_items" }

// TrainingSchedule represents an entry on the annual training calendar.
type TrainingSchedule struct {
	types.BaseEntity
	TenantID                  *uuid.UUID            `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Year                      int                   `gorm:"not null;index" json:"year"`
	Title                     string                `gorm:"type:varchar(255);not null" json:"title"`
	Category                  string                `gorm:"type:varchar(100)" json:"category"`
	TrainerName               string                `gorm:"type:varchar(200)" json:"trainerName"`
	Organizer                 string                `gorm:"type:varchar(200)" json:"organizer"`
	StartDate                 string                `gorm:"type:varchar(20);not null" json:"startDate"`
	EndDate                   string                `gorm:"type:varchar(20);not null" json:"endDate"`
	Location                  string                `gorm:"type:varchar(255)" json:"location"`
	TargetDepartment          string                `gorm:"type:varchar(100)" json:"targetDepartment"`
	Description               string                `gorm:"type:text" json:"description,omitempty"`
	QuestionnaireTemplateJSON string                `gorm:"type:text;not null;default:'[]'" json:"questionnaireTemplateJson"`
	Status                    string                `gorm:"type:varchar(20);not null;default:'PLANNED'" json:"status"` // PLANNED | ONGOING | COMPLETED | CANCELLED
	Participants              []TrainingParticipant `gorm:"foreignKey:TrainingScheduleID" json:"participants,omitempty"`
}

func (TrainingSchedule) TableName() string { return "training_schedules" }

type TrainingParticipant struct {
	types.BaseEntity
	TrainingScheduleID    uuid.UUID  `gorm:"type:uuid;not null;index:idx_tr_part_unique,unique" json:"trainingScheduleId"`
	EmployeeID            uuid.UUID  `gorm:"type:uuid;not null;index:idx_tr_part_unique,unique" json:"employeeId"`
	EmployeeName          string     `gorm:"type:varchar(255)" json:"employeeName"`
	Department            string     `gorm:"type:varchar(100)" json:"department"`
	AttendanceStatus      string     `gorm:"type:varchar(20);not null;default:'REGISTERED'" json:"attendanceStatus"` // REGISTERED | ATTENDED | ABSENT
	EvaluationSubmitted   bool       `gorm:"not null;default:false" json:"evaluationSubmitted"`
	EvaluationSubmittedAt *time.Time `json:"evaluationSubmittedAt,omitempty"`
}

func (TrainingParticipant) TableName() string { return "training_participants" }

// TrainingEvaluation stores post-training questionnaire feedback from an employee.
type TrainingEvaluation struct {
	types.BaseEntity
	TenantID           *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	TrainingScheduleID uuid.UUID  `gorm:"type:uuid;not null;index:idx_tr_eval_unique,unique" json:"trainingScheduleId"`
	EmployeeID         uuid.UUID  `gorm:"type:uuid;not null;index:idx_tr_eval_unique,unique" json:"employeeId"`
	EmployeeName       string     `gorm:"type:varchar(255)" json:"employeeName"`
	SubmittedAt        time.Time  `gorm:"not null" json:"submittedAt"`
	ContentScore       float64    `gorm:"type:decimal(5,2);not null;default:0" json:"contentScore"`
	TrainerScore       float64    `gorm:"type:decimal(5,2);not null;default:0" json:"trainerScore"`
	FacilityScore      float64    `gorm:"type:decimal(5,2);not null;default:0" json:"facilityScore"`
	ApplicabilityScore float64    `gorm:"type:decimal(5,2);not null;default:0" json:"applicabilityScore"`
	AverageScore       float64    `gorm:"type:decimal(5,2);not null;default:0" json:"averageScore"`
	AnswersJSON        string     `gorm:"type:text;not null;default:'{}'" json:"answersJson"`
	KeyTakeaways       string     `gorm:"type:text" json:"keyTakeaways,omitempty"`
	Suggestions        string     `gorm:"type:text" json:"suggestions,omitempty"`
}

func (TrainingEvaluation) TableName() string { return "training_evaluations" }

// EmployeeRequisition is the headcount request form (Permohonan Karyawan Baru).
type EmployeeRequisition struct {
	types.BaseEntity
	TenantID                *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	RequisitionNumber       string     `gorm:"type:varchar(60);not null;index" json:"requisitionNumber"`
	RequesterUserID         *uuid.UUID `gorm:"type:uuid" json:"requesterUserId,omitempty"`
	RequesterName           string     `gorm:"type:varchar(255)" json:"requesterName"`
	Department              string     `gorm:"type:varchar(100);not null" json:"department"`
	PositionTitle           string     `gorm:"type:varchar(150);not null" json:"positionTitle"`
	HeadcountNeeded         int        `gorm:"not null;default:1" json:"headcountNeeded"`
	ContractStatusRequested string     `gorm:"type:varchar(30);not null;default:'PROBATION_3M'" json:"contractStatusRequested"`
	ReasonType              string     `gorm:"type:varchar(40);not null;default:'NEW_POSITION'" json:"reasonType"` // REPLACEMENT | EXPANSION | NEW_POSITION
	ReasonDetail            string     `gorm:"type:text" json:"reasonDetail,omitempty"`
	MinEducation            string     `gorm:"type:varchar(100)" json:"minEducation,omitempty"`
	RequiredSkills          string     `gorm:"type:text" json:"requiredSkills,omitempty"`
	ProposedJobdesc         string     `gorm:"type:text" json:"proposedJobdesc,omitempty"`
	TargetJoinDate          string     `gorm:"type:varchar(20)" json:"targetJoinDate,omitempty"`
	Priority                string     `gorm:"type:varchar(20);not null;default:'NORMAL'" json:"priority"` // URGENT | HIGH | NORMAL
	Status                  string     `gorm:"type:varchar(20);not null;default:'SUBMITTED'" json:"status"` // DRAFT | SUBMITTED | APPROVED | REJECTED | FULFILLED
	ReviewedBy              string     `gorm:"type:varchar(255)" json:"reviewedBy,omitempty"`
	ReviewedAt              *time.Time `json:"reviewedAt,omitempty"`
	ReviewNotes             string     `gorm:"type:text" json:"reviewNotes,omitempty"`
}

func (EmployeeRequisition) TableName() string { return "employee_requisitions" }

// HRISRepository persists Sprint 3 HRIS General entities without breaking
// existing HRMRepository stubs across other modules.
type HRISRepository interface {
	FindEmployeeByUserID(ctx context.Context, userID uuid.UUID) (*Employee, error)
	FindEmployeeByEmailOrUser(ctx context.Context, userID uuid.UUID, email string) (*Employee, error)
	ListAllActiveEmployees(ctx context.Context) ([]Employee, error)
	ListAttendanceByDateRange(ctx context.Context, nip, startDate, endDate string) ([]Attendance, error)

	// Certificates
	CreateCertificate(ctx context.Context, cert *EmployeeCertificate) error
	ListCertificatesByEmployee(ctx context.Context, employeeID uuid.UUID) ([]EmployeeCertificate, error)
	GetCertificateByID(ctx context.Context, id uuid.UUID) (*EmployeeCertificate, error)
	DeleteCertificate(ctx context.Context, id uuid.UUID) error

	// Jobdesc Audit
	CreateJobdescAck(ctx context.Context, ack *JobdescAcknowledgment) error
	ListJobdescAcksByEmployee(ctx context.Context, employeeID uuid.UUID) ([]JobdescAcknowledgment, error)

	// KPI Parameters & Evaluations
	CountKPIParameters(ctx context.Context) (int64, error)
	CreateKPIParameter(ctx context.Context, p *KPIParameter) error
	GetKPIParameterByID(ctx context.Context, id uuid.UUID) (*KPIParameter, error)
	ListKPIParameters(ctx context.Context, activeOnly bool) ([]KPIParameter, error)
	UpdateKPIParameter(ctx context.Context, p *KPIParameter) error
	DeleteKPIParameter(ctx context.Context, id uuid.UUID) error

	CreateKPIEvaluation(ctx context.Context, ev *KPIEvaluation) error
	GetKPIEvaluationByID(ctx context.Context, id uuid.UUID) (*KPIEvaluation, error)
	FindKPIEvaluationByEmpYear(ctx context.Context, employeeID uuid.UUID, year int) (*KPIEvaluation, error)
	ListKPIEvaluations(ctx context.Context, year int, employeeID *uuid.UUID) ([]KPIEvaluation, error)
	UpdateKPIEvaluation(ctx context.Context, ev *KPIEvaluation) error

	// Training Schedules, Participants, Evaluations
	CreateTrainingSchedule(ctx context.Context, s *TrainingSchedule) error
	GetTrainingScheduleByID(ctx context.Context, id uuid.UUID) (*TrainingSchedule, error)
	ListTrainingSchedules(ctx context.Context, year int) ([]TrainingSchedule, error)
	UpdateTrainingSchedule(ctx context.Context, s *TrainingSchedule) error
	DeleteTrainingSchedule(ctx context.Context, id uuid.UUID) error
	ReplaceTrainingParticipants(ctx context.Context, scheduleID uuid.UUID, participants []TrainingParticipant) error
	GetTrainingParticipant(ctx context.Context, scheduleID, employeeID uuid.UUID) (*TrainingParticipant, error)
	UpdateTrainingParticipant(ctx context.Context, p *TrainingParticipant) error
	ListTrainingSchedulesForEmployee(ctx context.Context, employeeID uuid.UUID) ([]TrainingSchedule, error)

	CreateTrainingEvaluation(ctx context.Context, ev *TrainingEvaluation) error
	FindTrainingEvaluation(ctx context.Context, scheduleID, employeeID uuid.UUID) (*TrainingEvaluation, error)
	ListTrainingEvaluations(ctx context.Context, scheduleID *uuid.UUID) ([]TrainingEvaluation, error)

	// Employee Requisitions
	CreateRequisition(ctx context.Context, r *EmployeeRequisition) error
	GetRequisitionByID(ctx context.Context, id uuid.UUID) (*EmployeeRequisition, error)
	ListRequisitions(ctx context.Context, status string) ([]EmployeeRequisition, error)
	UpdateRequisition(ctx context.Context, r *EmployeeRequisition) error
	CountRequisitions(ctx context.Context) (int64, error)
}
