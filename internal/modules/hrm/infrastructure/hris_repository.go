package infrastructure

import (
	"context"
	"errors"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type hrisRepository struct {
	db *gorm.DB
}

func NewHRISRepository(db *gorm.DB) domain.HRISRepository {
	return &hrisRepository{db: db}
}

func (r *hrisRepository) FindEmployeeByUserID(ctx context.Context, userID uuid.UUID) (*domain.Employee, error) {
	var emp domain.Employee
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.Employee{})).
		Where("user_id = ?", userID).First(&emp).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &emp, nil
}

func (r *hrisRepository) FindEmployeeByEmailOrUser(ctx context.Context, userID uuid.UUID, email string) (*domain.Employee, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var emp domain.Employee
	q := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.Employee{}))
	if userID != uuid.Nil && email != "" {
		q = q.Where("user_id = ? OR LOWER(email) = ?", userID, email)
	} else if userID != uuid.Nil {
		q = q.Where("user_id = ?", userID)
	} else if email != "" {
		q = q.Where("LOWER(email) = ?", email)
	} else {
		return nil, nil
	}
	err := q.Order("created_at asc").First(&emp).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &emp, nil
}

func (r *hrisRepository) ListAllActiveEmployees(ctx context.Context) ([]domain.Employee, error) {
	var emps []domain.Employee
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.Employee{})).
		Where("LOWER(status) = ?", "active").
		Order("name asc").
		Find(&emps).Error
	return emps, err
}

func (r *hrisRepository) ListAttendanceByDateRange(ctx context.Context, nip, startDate, endDate string) ([]domain.Attendance, error) {
	var recs []domain.Attendance
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.Attendance{})).
		Where("date >= ? AND date <= ?", startDate, endDate)
	if nip != "" {
		db = db.Where(&domain.Attendance{NIP: nip})
	}
	err := db.Order("date asc, created_at asc").Find(&recs).Error
	return recs, err
}

// ── Certificates ─────────────────────────────────────────────────────────────

func (r *hrisRepository) CreateCertificate(ctx context.Context, cert *domain.EmployeeCertificate) error {
	tenantctx.SetTenantID(ctx, &cert.TenantID)
	return r.db.WithContext(ctx).Create(cert).Error
}

func (r *hrisRepository) ListCertificatesByEmployee(ctx context.Context, employeeID uuid.UUID) ([]domain.EmployeeCertificate, error) {
	var out []domain.EmployeeCertificate
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.EmployeeCertificate{})).
		Where("employee_id = ?", employeeID).
		Order("created_at desc").
		Find(&out).Error
	return out, err
}

func (r *hrisRepository) GetCertificateByID(ctx context.Context, id uuid.UUID) (*domain.EmployeeCertificate, error) {
	var cert domain.EmployeeCertificate
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.EmployeeCertificate{})).
		Where("id = ?", id).First(&cert).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &cert, nil
}

func (r *hrisRepository) DeleteCertificate(ctx context.Context, id uuid.UUID) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.EmployeeCertificate{})).
		Where("id = ?", id).Delete(&domain.EmployeeCertificate{}).Error
}

// ── Jobdesc Audit ────────────────────────────────────────────────────────────

func (r *hrisRepository) CreateJobdescAck(ctx context.Context, ack *domain.JobdescAcknowledgment) error {
	tenantctx.SetTenantID(ctx, &ack.TenantID)
	return r.db.WithContext(ctx).Create(ack).Error
}

func (r *hrisRepository) ListJobdescAcksByEmployee(ctx context.Context, employeeID uuid.UUID) ([]domain.JobdescAcknowledgment, error) {
	var out []domain.JobdescAcknowledgment
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.JobdescAcknowledgment{})).
		Where("employee_id = ?", employeeID).
		Order("acknowledged_at desc").
		Find(&out).Error
	return out, err
}

// ── KPI Parameters & Evaluations ─────────────────────────────────────────────

func (r *hrisRepository) CountKPIParameters(ctx context.Context) (int64, error) {
	var count int64
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.KPIParameter{})).Count(&count).Error
	return count, err
}

func (r *hrisRepository) CreateKPIParameter(ctx context.Context, p *domain.KPIParameter) error {
	tenantctx.SetTenantID(ctx, &p.TenantID)
	return r.db.WithContext(ctx).Create(p).Error
}

func (r *hrisRepository) GetKPIParameterByID(ctx context.Context, id uuid.UUID) (*domain.KPIParameter, error) {
	var p domain.KPIParameter
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.KPIParameter{})).
		Where("id = ?", id).First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func (r *hrisRepository) ListKPIParameters(ctx context.Context, activeOnly bool) ([]domain.KPIParameter, error) {
	var out []domain.KPIParameter
	q := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.KPIParameter{}))
	if activeOnly {
		q = q.Where("is_active = ?", true)
	}
	err := q.Order("sort_order asc, created_at asc").Find(&out).Error
	return out, err
}

func (r *hrisRepository) UpdateKPIParameter(ctx context.Context, p *domain.KPIParameter) error {
	return r.db.WithContext(ctx).Save(p).Error
}

func (r *hrisRepository) DeleteKPIParameter(ctx context.Context, id uuid.UUID) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.KPIParameter{})).
		Where("id = ?", id).Delete(&domain.KPIParameter{}).Error
}

func (r *hrisRepository) CreateKPIEvaluation(ctx context.Context, ev *domain.KPIEvaluation) error {
	tenantctx.SetTenantID(ctx, &ev.TenantID)
	return r.db.WithContext(ctx).Create(ev).Error
}

func (r *hrisRepository) GetKPIEvaluationByID(ctx context.Context, id uuid.UUID) (*domain.KPIEvaluation, error) {
	var ev domain.KPIEvaluation
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.KPIEvaluation{})).
		Preload("Items").
		Where("id = ?", id).First(&ev).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &ev, nil
}

func (r *hrisRepository) FindKPIEvaluationByEmpYear(ctx context.Context, employeeID uuid.UUID, year int) (*domain.KPIEvaluation, error) {
	var ev domain.KPIEvaluation
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.KPIEvaluation{})).
		Preload("Items").
		Where("employee_id = ? AND evaluation_year = ?", employeeID, year).First(&ev).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &ev, nil
}

func (r *hrisRepository) ListKPIEvaluations(ctx context.Context, year int, employeeID *uuid.UUID) ([]domain.KPIEvaluation, error) {
	var out []domain.KPIEvaluation
	q := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.KPIEvaluation{})).Preload("Items")
	if year > 0 {
		q = q.Where("evaluation_year = ?", year)
	}
	if employeeID != nil {
		q = q.Where("employee_id = ?", *employeeID)
	}
	err := q.Order("evaluation_year desc, created_at desc").Find(&out).Error
	return out, err
}

func (r *hrisRepository) UpdateKPIEvaluation(ctx context.Context, ev *domain.KPIEvaluation) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("evaluation_id = ?", ev.ID).Delete(&domain.KPIEvaluationItem{}).Error; err != nil {
			return err
		}
		for i := range ev.Items {
			ev.Items[i].EvaluationID = ev.ID
		}
		return tx.Session(&gorm.Session{FullSaveAssociations: true}).Save(ev).Error
	})
}

// ── Training Schedules, Participants, Evaluations ────────────────────────────

func (r *hrisRepository) CreateTrainingSchedule(ctx context.Context, s *domain.TrainingSchedule) error {
	tenantctx.SetTenantID(ctx, &s.TenantID)
	return r.db.WithContext(ctx).Create(s).Error
}

func (r *hrisRepository) GetTrainingScheduleByID(ctx context.Context, id uuid.UUID) (*domain.TrainingSchedule, error) {
	var s domain.TrainingSchedule
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.TrainingSchedule{})).
		Preload("Participants").
		Where("id = ?", id).First(&s).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *hrisRepository) ListTrainingSchedules(ctx context.Context, year int) ([]domain.TrainingSchedule, error) {
	var out []domain.TrainingSchedule
	q := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.TrainingSchedule{})).Preload("Participants")
	if year > 0 {
		q = q.Where("year = ?", year)
	}
	err := q.Order("start_date asc, created_at desc").Find(&out).Error
	return out, err
}

func (r *hrisRepository) UpdateTrainingSchedule(ctx context.Context, s *domain.TrainingSchedule) error {
	return r.db.WithContext(ctx).Save(s).Error
}

func (r *hrisRepository) DeleteTrainingSchedule(ctx context.Context, id uuid.UUID) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.TrainingSchedule{})).
		Where("id = ?", id).Delete(&domain.TrainingSchedule{}).Error
}

func (r *hrisRepository) ReplaceTrainingParticipants(ctx context.Context, scheduleID uuid.UUID, participants []domain.TrainingParticipant) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing []domain.TrainingParticipant
		if err := tx.Where("training_schedule_id = ?", scheduleID).Find(&existing).Error; err != nil {
			return err
		}
		byEmp := make(map[uuid.UUID]domain.TrainingParticipant, len(existing))
		for _, p := range existing {
			byEmp[p.EmployeeID] = p
		}
		if err := tx.Unscoped().Where("training_schedule_id = ?", scheduleID).Delete(&domain.TrainingParticipant{}).Error; err != nil {
			return err
		}
		for i := range participants {
			participants[i].TrainingScheduleID = scheduleID
			if prev, ok := byEmp[participants[i].EmployeeID]; ok {
				participants[i].EvaluationSubmitted = prev.EvaluationSubmitted
				participants[i].EvaluationSubmittedAt = prev.EvaluationSubmittedAt
				if participants[i].AttendanceStatus == "" {
					participants[i].AttendanceStatus = prev.AttendanceStatus
				}
			}
			if err := tx.Create(&participants[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *hrisRepository) GetTrainingParticipant(ctx context.Context, scheduleID, employeeID uuid.UUID) (*domain.TrainingParticipant, error) {
	var p domain.TrainingParticipant
	err := r.db.WithContext(ctx).
		Where("training_schedule_id = ? AND employee_id = ?", scheduleID, employeeID).First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func (r *hrisRepository) UpdateTrainingParticipant(ctx context.Context, p *domain.TrainingParticipant) error {
	return r.db.WithContext(ctx).Save(p).Error
}

func (r *hrisRepository) ListTrainingSchedulesForEmployee(ctx context.Context, employeeID uuid.UUID) ([]domain.TrainingSchedule, error) {
	var scheduleIDs []uuid.UUID
	if err := r.db.WithContext(ctx).Model(&domain.TrainingParticipant{}).
		Where("employee_id = ?", employeeID).
		Pluck("training_schedule_id", &scheduleIDs).Error; err != nil {
		return nil, err
	}
	if len(scheduleIDs) == 0 {
		return []domain.TrainingSchedule{}, nil
	}
	var out []domain.TrainingSchedule
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.TrainingSchedule{})).
		Preload("Participants", "employee_id = ?", employeeID).
		Where("id IN ?", scheduleIDs).
		Order("start_date desc").
		Find(&out).Error
	return out, err
}

func (r *hrisRepository) CreateTrainingEvaluation(ctx context.Context, ev *domain.TrainingEvaluation) error {
	tenantctx.SetTenantID(ctx, &ev.TenantID)
	return r.db.WithContext(ctx).Create(ev).Error
}

func (r *hrisRepository) FindTrainingEvaluation(ctx context.Context, scheduleID, employeeID uuid.UUID) (*domain.TrainingEvaluation, error) {
	var ev domain.TrainingEvaluation
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.TrainingEvaluation{})).
		Where("training_schedule_id = ? AND employee_id = ?", scheduleID, employeeID).First(&ev).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &ev, nil
}

func (r *hrisRepository) ListTrainingEvaluations(ctx context.Context, scheduleID *uuid.UUID) ([]domain.TrainingEvaluation, error) {
	var out []domain.TrainingEvaluation
	q := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.TrainingEvaluation{}))
	if scheduleID != nil {
		q = q.Where("training_schedule_id = ?", *scheduleID)
	}
	err := q.Order("submitted_at desc").Find(&out).Error
	return out, err
}

// ── Employee Requisitions ────────────────────────────────────────────────────

func (r *hrisRepository) CreateRequisition(ctx context.Context, req *domain.EmployeeRequisition) error {
	tenantctx.SetTenantID(ctx, &req.TenantID)
	return r.db.WithContext(ctx).Create(req).Error
}

func (r *hrisRepository) GetRequisitionByID(ctx context.Context, id uuid.UUID) (*domain.EmployeeRequisition, error) {
	var req domain.EmployeeRequisition
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.EmployeeRequisition{})).
		Where("id = ?", id).First(&req).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &req, nil
}

func (r *hrisRepository) ListRequisitions(ctx context.Context, status string) ([]domain.EmployeeRequisition, error) {
	var out []domain.EmployeeRequisition
	q := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.EmployeeRequisition{}))
	if status != "" {
		q = q.Where("status = ?", status)
	}
	err := q.Order("created_at desc").Find(&out).Error
	return out, err
}

func (r *hrisRepository) UpdateRequisition(ctx context.Context, req *domain.EmployeeRequisition) error {
	return r.db.WithContext(ctx).Save(req).Error
}

func (r *hrisRepository) CountRequisitions(ctx context.Context) (int64, error) {
	var count int64
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.EmployeeRequisition{})).Count(&count).Error
	return count, err
}
