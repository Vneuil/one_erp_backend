package application

import (
	"context"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type stubHRMRepo struct {
	employees map[uuid.UUID]*domain.Employee
}

func newStubHRMRepo() *stubHRMRepo {
	return &stubHRMRepo{employees: make(map[uuid.UUID]*domain.Employee)}
}

func (r *stubHRMRepo) CreateEmployee(_ context.Context, emp *domain.Employee) error {
	if emp.ID == uuid.Nil {
		emp.ID = uuid.New()
	}
	cp := *emp
	r.employees[emp.ID] = &cp
	return nil
}

func (r *stubHRMRepo) GetEmployeeByID(_ context.Context, id uuid.UUID) (*domain.Employee, error) {
	e, ok := r.employees[id]
	if !ok {
		return nil, nil
	}
	cp := *e
	return &cp, nil
}

func (r *stubHRMRepo) UpdateEmployee(_ context.Context, emp *domain.Employee) error {
	cp := *emp
	r.employees[emp.ID] = &cp
	return nil
}

func (r *stubHRMRepo) FindEmployeeByEmail(_ context.Context, email string) (*domain.Employee, error) {
	for _, e := range r.employees {
		if e.Email == email {
			cp := *e
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *stubHRMRepo) DeleteEmployee(_ context.Context, id uuid.UUID) (bool, error) {
	delete(r.employees, id)
	return true, nil
}

func (r *stubHRMRepo) CreateEmployeeIfEmailAbsent(_ context.Context, emp *domain.Employee) (bool, error) {
	return true, r.CreateEmployee(context.Background(), emp)
}

func (r *stubHRMRepo) ListEmployees(_ context.Context, _ types.PaginationQuery) ([]domain.Employee, int64, error) {
	out := make([]domain.Employee, 0, len(r.employees))
	for _, e := range r.employees {
		out = append(out, *e)
	}
	return out, int64(len(out)), nil
}

func (r *stubHRMRepo) CountEmployees(_ context.Context) (int64, error) {
	return int64(len(r.employees)), nil
}

func (r *stubHRMRepo) RecordAttendance(_ context.Context, _ *domain.Attendance) error { return nil }
func (r *stubHRMRepo) ListAttendance(_ context.Context, _ types.PaginationQuery) ([]domain.Attendance, int64, error) {
	return nil, 0, nil
}
func (r *stubHRMRepo) FindAttendanceByNIPAndDate(_ context.Context, _, _ string) (*domain.Attendance, error) {
	return nil, nil
}
func (r *stubHRMRepo) UpdateAttendance(_ context.Context, _ *domain.Attendance) error { return nil }
func (r *stubHRMRepo) ListAttendanceByNIPAndPeriod(_ context.Context, _, _ string) ([]domain.Attendance, error) {
	return nil, nil
}
func (r *stubHRMRepo) CreateAttendanceLocation(_ context.Context, _ *domain.AttendanceLocation) error {
	return nil
}
func (r *stubHRMRepo) ListAttendanceLocations(_ context.Context, _ bool) ([]domain.AttendanceLocation, error) {
	return nil, nil
}
func (r *stubHRMRepo) DeleteAttendanceLocation(_ context.Context, _ uuid.UUID) (bool, error) {
	return true, nil
}

type stubHRISRepo struct {
	hrm        *stubHRMRepo
	acks       []domain.JobdescAcknowledgment
	kpiParams  []domain.KPIParameter
	kpiEvals   []domain.KPIEvaluation
}

func (r *stubHRISRepo) FindEmployeeByUserID(_ context.Context, userID uuid.UUID) (*domain.Employee, error) {
	for _, e := range r.hrm.employees {
		if e.UserID != nil && *e.UserID == userID {
			cp := *e
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *stubHRISRepo) FindEmployeeByEmailOrUser(_ context.Context, userID uuid.UUID, email string) (*domain.Employee, error) {
	for _, e := range r.hrm.employees {
		if (userID != uuid.Nil && e.UserID != nil && *e.UserID == userID) || (email != "" && e.Email == email) {
			cp := *e
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *stubHRISRepo) ListAllActiveEmployees(_ context.Context) ([]domain.Employee, error) {
	return nil, nil
}
func (r *stubHRISRepo) ListAttendanceByDateRange(_ context.Context, _, _, _ string) ([]domain.Attendance, error) {
	return nil, nil
}
func (r *stubHRISRepo) CreateCertificate(_ context.Context, _ *domain.EmployeeCertificate) error {
	return nil
}
func (r *stubHRISRepo) ListCertificatesByEmployee(_ context.Context, _ uuid.UUID) ([]domain.EmployeeCertificate, error) {
	return nil, nil
}
func (r *stubHRISRepo) GetCertificateByID(_ context.Context, _ uuid.UUID) (*domain.EmployeeCertificate, error) {
	return nil, nil
}
func (r *stubHRISRepo) DeleteCertificate(_ context.Context, _ uuid.UUID) error { return nil }
func (r *stubHRISRepo) CreateJobdescAck(_ context.Context, ack *domain.JobdescAcknowledgment) error {
	if ack.ID == uuid.Nil {
		ack.ID = uuid.New()
	}
	r.acks = append(r.acks, *ack)
	return nil
}
func (r *stubHRISRepo) ListJobdescAcksByEmployee(_ context.Context, empID uuid.UUID) ([]domain.JobdescAcknowledgment, error) {
	var out []domain.JobdescAcknowledgment
	for _, a := range r.acks {
		if a.EmployeeID == empID {
			out = append(out, a)
		}
	}
	return out, nil
}
func (r *stubHRISRepo) CountKPIParameters(_ context.Context) (int64, error) {
	return int64(len(r.kpiParams)), nil
}
func (r *stubHRISRepo) CreateKPIParameter(_ context.Context, p *domain.KPIParameter) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	r.kpiParams = append(r.kpiParams, *p)
	return nil
}
func (r *stubHRISRepo) GetKPIParameterByID(_ context.Context, _ uuid.UUID) (*domain.KPIParameter, error) {
	return nil, nil
}
func (r *stubHRISRepo) ListKPIParameters(_ context.Context, _ bool) ([]domain.KPIParameter, error) {
	return append([]domain.KPIParameter(nil), r.kpiParams...), nil
}
func (r *stubHRISRepo) UpdateKPIParameter(_ context.Context, _ *domain.KPIParameter) error { return nil }
func (r *stubHRISRepo) DeleteKPIParameter(_ context.Context, _ uuid.UUID) error            { return nil }
func (r *stubHRISRepo) CreateKPIEvaluation(_ context.Context, ev *domain.KPIEvaluation) error {
	if ev.ID == uuid.Nil {
		ev.ID = uuid.New()
	}
	r.kpiEvals = append(r.kpiEvals, *ev)
	return nil
}
func (r *stubHRISRepo) GetKPIEvaluationByID(_ context.Context, id uuid.UUID) (*domain.KPIEvaluation, error) {
	for i := range r.kpiEvals {
		if r.kpiEvals[i].ID == id {
			cp := r.kpiEvals[i]
			return &cp, nil
		}
	}
	return nil, nil
}
func (r *stubHRISRepo) FindKPIEvaluationByEmpYear(_ context.Context, empID uuid.UUID, year int) (*domain.KPIEvaluation, error) {
	for i := range r.kpiEvals {
		if r.kpiEvals[i].EmployeeID == empID && r.kpiEvals[i].EvaluationYear == year {
			cp := r.kpiEvals[i]
			return &cp, nil
		}
	}
	return nil, nil
}
func (r *stubHRISRepo) ListKPIEvaluations(_ context.Context, _ int, _ *uuid.UUID) ([]domain.KPIEvaluation, error) {
	return r.kpiEvals, nil
}
func (r *stubHRISRepo) UpdateKPIEvaluation(_ context.Context, ev *domain.KPIEvaluation) error {
	for i := range r.kpiEvals {
		if r.kpiEvals[i].ID == ev.ID {
			r.kpiEvals[i] = *ev
		}
	}
	return nil
}
func (r *stubHRISRepo) CreateTrainingSchedule(_ context.Context, _ *domain.TrainingSchedule) error {
	return nil
}
func (r *stubHRISRepo) GetTrainingScheduleByID(_ context.Context, _ uuid.UUID) (*domain.TrainingSchedule, error) {
	return nil, nil
}
func (r *stubHRISRepo) ListTrainingSchedules(_ context.Context, _ int) ([]domain.TrainingSchedule, error) {
	return nil, nil
}
func (r *stubHRISRepo) UpdateTrainingSchedule(_ context.Context, _ *domain.TrainingSchedule) error {
	return nil
}
func (r *stubHRISRepo) DeleteTrainingSchedule(_ context.Context, _ uuid.UUID) error { return nil }
func (r *stubHRISRepo) ReplaceTrainingParticipants(_ context.Context, _ uuid.UUID, _ []domain.TrainingParticipant) error {
	return nil
}
func (r *stubHRISRepo) GetTrainingParticipant(_ context.Context, _, _ uuid.UUID) (*domain.TrainingParticipant, error) {
	return nil, nil
}
func (r *stubHRISRepo) UpdateTrainingParticipant(_ context.Context, _ *domain.TrainingParticipant) error {
	return nil
}
func (r *stubHRISRepo) ListTrainingSchedulesForEmployee(_ context.Context, _ uuid.UUID) ([]domain.TrainingSchedule, error) {
	return nil, nil
}
func (r *stubHRISRepo) CreateTrainingEvaluation(_ context.Context, _ *domain.TrainingEvaluation) error {
	return nil
}
func (r *stubHRISRepo) FindTrainingEvaluation(_ context.Context, _, _ uuid.UUID) (*domain.TrainingEvaluation, error) {
	return nil, nil
}
func (r *stubHRISRepo) ListTrainingEvaluations(_ context.Context, _ *uuid.UUID) ([]domain.TrainingEvaluation, error) {
	return nil, nil
}
func (r *stubHRISRepo) CreateRequisition(_ context.Context, _ *domain.EmployeeRequisition) error {
	return nil
}
func (r *stubHRISRepo) GetRequisitionByID(_ context.Context, _ uuid.UUID) (*domain.EmployeeRequisition, error) {
	return nil, nil
}
func (r *stubHRISRepo) ListRequisitions(_ context.Context, _ string) ([]domain.EmployeeRequisition, error) {
	return nil, nil
}
func (r *stubHRISRepo) UpdateRequisition(_ context.Context, _ *domain.EmployeeRequisition) error {
	return nil
}
func (r *stubHRISRepo) CountRequisitions(_ context.Context) (int64, error) { return 0, nil }

func TestHRISGeneralSalaryMaskingAndWriteGuard(t *testing.T) {
	repo := newStubHRMRepo()
	uc := NewHRMUseCase(repo)

	payrollCtx := actor.WithPayrollAccess(context.Background(), true, true)
	hrGenCtx := actor.WithPayrollAccess(context.Background(), false, false)

	// HRIS_GENERAL must be forbidden from setting baseSalary on create
	if _, err := uc.CreateEmployee(hrGenCtx, CreateEmployeeDTO{
		NIP: "EMP-900", Name: "Budi", BaseSalary: 7_500_000,
	}); err == nil {
		t.Fatal("expected HRIS_GENERAL create with baseSalary to be rejected")
	} else if appErr, ok := err.(*apperrors.AppError); !ok || appErr.StatusCode != 403 {
		t.Fatalf("expected 403 Forbidden, got %v", err)
	}

	// HRIS_PAYROLL creates employee with salary
	created, err := uc.CreateEmployee(payrollCtx, CreateEmployeeDTO{
		NIP: "EMP-901", Name: "Sari", BaseSalary: 9_000_000, ContractStatus: domain.ContractPermanent,
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if created.BaseSalary == nil || *created.BaseSalary != 9_000_000 {
		t.Fatalf("HRIS_PAYROLL should see BaseSalary, got %v", created.BaseSalary)
	}

	// HRIS_GENERAL reading employee must get BaseSalary == nil
	masked, err := uc.GetEmployeeByID(hrGenCtx, created.ID)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if masked.BaseSalary != nil || masked.WeeklyDailyRate != nil {
		t.Fatalf("HRIS_GENERAL must NOT see salary fields, got base=%v weekly=%v", masked.BaseSalary, masked.WeeklyDailyRate)
	}

	// HRIS_GENERAL updating non-salary fields succeeds, updating salary fails 403
	dept := "Operasional"
	if _, err := uc.UpdateEmployee(hrGenCtx, created.ID, UpdateEmployeeDTO{Department: &dept}); err != nil {
		t.Fatalf("HRIS_GENERAL non-salary update should succeed: %v", err)
	}
	sal := 12_000_000.0
	if _, err := uc.UpdateEmployee(hrGenCtx, created.ID, UpdateEmployeeDTO{BaseSalary: &sal}); err == nil {
		t.Fatal("expected HRIS_GENERAL salary update to fail with 403")
	}
}

func TestFirstLoginJobdescGateAndKPIEvaluation(t *testing.T) {
	hrmRepo := newStubHRMRepo()
	hrisRepo := &stubHRISRepo{hrm: hrmRepo}
	svc := NewHRISService(hrmRepo, hrisRepo, nil, nil)

	uid := uuid.New()
	emp := &domain.Employee{
		ID:             uuid.New(),
		UserID:         &uid,
		NIP:            "EMP-101",
		Name:           "Andi",
		Email:          "andi@x.com",
		Department:     "Produksi",
		Role:           "Operator",
		JobDescription: "Mengoperasikan mesin produksi sesuai SOP.",
		JobdescVersion: 1,
	}
	_ = hrmRepo.CreateEmployee(context.Background(), emp)

	empCtx := actor.WithRoles(actor.WithUserID(context.Background(), uid), []string{"staff", "EMPLOYEE"})
	before, err := svc.GetOnboardingStatus(empCtx, uid, "andi@x.com", "")
	if err != nil {
		t.Fatal(err)
	}
	if !before.RequiresJobdescAck || before.IsJobdescAcknowledged {
		t.Fatalf("expected RequiresJobdescAck=true before acknowledgment, got %+v", before)
	}

	after, err := svc.AcknowledgeJobdesc(empCtx, uid, "andi@x.com", "", "127.0.0.1", "TestAgent")
	if err != nil {
		t.Fatal(err)
	}
	if after.RequiresJobdescAck || !after.IsJobdescAcknowledged || after.JobdescAcknowledgedAt == nil {
		t.Fatalf("expected acknowledgment persisted, got %+v", after)
	}
	if len(hrisRepo.acks) != 1 || hrisRepo.acks[0].JobdescSnapshot != emp.JobDescription {
		t.Fatalf("expected immutable jobdesc audit log, got %+v", hrisRepo.acks)
	}

	// KPI one-way evaluation with seeded 5 parameters
	if err := svc.SeedKPIParameters(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(hrisRepo.kpiParams) != 5 {
		t.Fatalf("expected 5 seeded KPI parameters, got %d", len(hrisRepo.kpiParams))
	}
	var inputs []KPIEvaluationItemInput
	for _, p := range hrisRepo.kpiParams {
		inputs = append(inputs, KPIEvaluationItemInput{ParameterID: p.ID, Score: 90})
	}
	ev, err := svc.CreateKPIEvaluation(context.Background(), SaveKPIEvaluationDTO{
		EmployeeID:     emp.ID,
		EvaluationYear: time.Now().Year(),
		Items:          inputs,
	})
	if err != nil {
		t.Fatalf("KPI evaluation failed: %v", err)
	}
	if ev.TotalWeightedScore != 90 || ev.FinalGrade != "A" {
		t.Fatalf("expected score 90 / Grade A, got %.2f / %s", ev.TotalWeightedScore, ev.FinalGrade)
	}
}
