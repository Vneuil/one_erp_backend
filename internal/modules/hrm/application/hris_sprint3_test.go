package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	rbacDomain "github.com/divinecoid/one-backend/internal/modules/rbac/domain"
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

func (r *stubHRMRepo) EmployeeNIPExists(_ context.Context, nip string) (bool, error) {
	for _, e := range r.employees {
		if strings.EqualFold(e.NIP, nip) {
			return true, nil
		}
	}
	return false, nil
}

func (r *stubHRMRepo) EmployeeNameByUserID(_ context.Context, userID uuid.UUID) (string, error) {
	for _, e := range r.employees {
		if e.UserID != nil && *e.UserID == userID {
			return e.Name, nil
		}
	}
	return "", nil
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
	hrm       *stubHRMRepo
	acks      []domain.JobdescAcknowledgment
	kpiParams []domain.KPIParameter
	kpiEvals  []domain.KPIEvaluation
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
func (r *stubHRISRepo) UpdateKPIParameter(_ context.Context, _ *domain.KPIParameter) error {
	return nil
}
func (r *stubHRISRepo) DeleteKPIParameter(_ context.Context, _ uuid.UUID) error { return nil }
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

type stubAccountProvisioner struct {
	accounts          map[uuid.UUID]LinkedAccountInfo
	lastRoleID        *uuid.UUID
	lastSyncPatch     *SyncUserAccountPatch
	deactivatedUserID uuid.UUID
	roleJobDesc       string
}

func (s *stubAccountProvisioner) ProvisionEmployeeAccount(
	_ context.Context,
	_ uuid.UUID,
	name, email string,
	roleID *uuid.UUID,
) (*ProvisionedAccountDTO, error) {
	s.lastRoleID = roleID
	uid := uuid.New()
	roleName := "EMPLOYEE"
	if roleID != nil {
		roleName = "CUSTOM_ROLE"
	}
	s.accounts[uid] = LinkedAccountInfo{
		UserID:             uid,
		Email:              email,
		LegacyRole:         "staff",
		RbacRoleID:         roleID,
		RbacRoleName:       roleName,
		RoleJobDescription: s.roleJobDesc,
		IsActive:           true,
		HasLoggedIn:        false,
	}
	return &ProvisionedAccountDTO{
		UserID:             uid,
		Email:              email,
		TemporaryPassword:  "OneErp!TEST",
		IsNewAccount:       true,
		RbacRoleID:         roleID,
		RbacRoleName:       roleName,
		RoleJobDescription: s.roleJobDesc,
	}, nil
}

func (s *stubAccountProvisioner) FindUserIDByEmail(_ context.Context, email string) (*uuid.UUID, error) {
	for id, a := range s.accounts {
		if strings.EqualFold(a.Email, email) {
			return &id, nil
		}
	}
	return nil, nil
}

func (s *stubAccountProvisioner) SyncEmployeeAccount(
	_ context.Context,
	_ uuid.UUID,
	userID uuid.UUID,
	patch SyncUserAccountPatch,
) (*LinkedAccountInfo, error) {
	s.lastSyncPatch = &patch
	info := s.accounts[userID]
	info.UserID = userID
	if patch.Name != nil {
		// reflected on user side
	}
	if patch.Email != nil {
		info.Email = *patch.Email
	}
	if patch.HasRoleID {
		info.RbacRoleID = patch.RbacRoleID
		info.RbacRoleName = "UPDATED_ROLE"
	}
	if patch.IsActive != nil {
		info.IsActive = *patch.IsActive
	}
	s.accounts[userID] = info
	cp := info
	return &cp, nil
}

func (s *stubAccountProvisioner) DeactivateEmployeeAccount(_ context.Context, userID uuid.UUID) error {
	s.deactivatedUserID = userID
	if info, ok := s.accounts[userID]; ok {
		info.IsActive = false
		s.accounts[userID] = info
	}
	return nil
}

func (s *stubAccountProvisioner) LookupAccountsByUserIDs(_ context.Context, userIDs []uuid.UUID) (map[uuid.UUID]LinkedAccountInfo, error) {
	out := make(map[uuid.UUID]LinkedAccountInfo)
	for _, id := range userIDs {
		if info, ok := s.accounts[id]; ok {
			out[id] = info
		}
	}
	return out, nil
}

func (s *stubAccountProvisioner) ResetEmployeePassword(_ context.Context, _ uuid.UUID) (string, error) {
	return "OneErp!RESET", nil
}

func TestUnifiedEmployeeUserSyncAndPrivilegeGuard(t *testing.T) {
	repo := newStubHRMRepo()
	prov := &stubAccountProvisioner{
		accounts:    make(map[uuid.UUID]LinkedAccountInfo),
		roleJobDesc: "Template jobdesc dari Role RBAC.",
	}
	companyID := uuid.New()
	uc := NewHRMUseCaseWithProvisioner(repo, prov, &companyID)

	roleID := uuid.New()
	ctx := actor.WithPayrollAccess(context.Background(), true, true)

	// 1. CreateEmployee with empty JobDescription auto-fills from role template and passes RbacRoleID
	created, err := uc.CreateEmployee(ctx, CreateEmployeeDTO{
		NIP:        "EMP-501",
		Name:       "Hendra Saputra",
		Email:      "hendra@one-erp.com",
		Department: "Warehouse",
		Role:       "Staff Gudang WMS",
		RbacRoleID: &roleID,
	})
	if err != nil {
		t.Fatalf("CreateEmployee failed: %v", err)
	}
	if prov.lastRoleID == nil || *prov.lastRoleID != roleID {
		t.Fatalf("expected RbacRoleID %v forwarded, got %v", roleID, prov.lastRoleID)
	}
	if created.JobDescription != "Template jobdesc dari Role RBAC." {
		t.Fatalf("expected JobDescription auto-filled from RBAC template, got %q", created.JobDescription)
	}
	if created.RbacRoleName != "CUSTOM_ROLE" || created.AccountActive == nil || !*created.AccountActive {
		t.Fatalf("expected enriched role and active account on create, got %+v", created)
	}

	// 2. GetEmployeeByID & ListEmployees enrich account metadata
	fetched, err := uc.GetEmployeeByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetEmployeeByID failed: %v", err)
	}
	if fetched.RbacRoleName != "CUSTOM_ROLE" || fetched.AccountActive == nil || !*fetched.AccountActive {
		t.Fatalf("expected LookupAccountsByUserIDs enrichment, got %+v", fetched)
	}

	// 3. UpdateEmployee status=Terminated syncs IsActive=false to control-plane user
	term := "Terminated"
	newRoleID := uuid.New()
	updated, err := uc.UpdateEmployee(ctx, created.ID, UpdateEmployeeDTO{
		Status:     &term,
		RbacRoleID: &newRoleID,
	})
	if err != nil {
		t.Fatalf("UpdateEmployee failed: %v", err)
	}
	if prov.lastSyncPatch == nil || prov.lastSyncPatch.IsActive == nil || *prov.lastSyncPatch.IsActive {
		t.Fatalf("expected SyncEmployeeAccount IsActive=false on Terminated, got %+v", prov.lastSyncPatch)
	}
	if updated.RbacRoleName != "UPDATED_ROLE" || updated.AccountActive == nil || *updated.AccountActive {
		t.Fatalf("expected updated role and AccountActive=false, got %+v", updated)
	}

	// 4. DeleteEmployee deactivates linked user account
	if err := uc.DeleteEmployee(ctx, created.ID); err != nil {
		t.Fatalf("DeleteEmployee failed: %v", err)
	}
	if created.UserID == nil || prov.deactivatedUserID != *created.UserID {
		t.Fatalf("expected DeactivateEmployeeAccount called for user %v, got %v", created.UserID, prov.deactivatedUserID)
	}

	// 5. Privilege escalation guard: HRIS_GENERAL cannot assign Admin or HRIS_PAYROLL
	hrGenCtx := actor.WithRoles(actor.WithPayrollAccess(context.Background(), false, false), []string{"HRIS_GENERAL"})
	if err := checkRoleAssignmentPrivilege(hrGenCtx, "EMPLOYEE", []rbacDomain.Permission{{Module: "hrm", CanView: true}}); err != nil {
		t.Fatalf("HRIS_GENERAL should be allowed to assign EMPLOYEE: %v", err)
	}
	if err := checkRoleAssignmentPrivilege(hrGenCtx, "Admin", nil); err == nil {
		t.Fatal("expected HRIS_GENERAL assigning Admin to fail")
	}
	if err := checkRoleAssignmentPrivilege(hrGenCtx, "HRIS_PAYROLL", []rbacDomain.Permission{{Module: "payroll", CanView: true}}); err == nil {
		t.Fatal("expected HRIS_GENERAL assigning HRIS_PAYROLL to fail")
	}
	if err := checkRoleAssignmentPrivilege(hrGenCtx, "CustomFinance", []rbacDomain.Permission{{Module: "finance", CanView: true}}); err == nil {
		t.Fatal("expected HRIS_GENERAL assigning role with finance access to fail")
	}

	adminCtx := actor.WithRoles(context.Background(), []string{"Admin"})
	if err := checkRoleAssignmentPrivilege(adminCtx, "HRIS_PAYROLL", []rbacDomain.Permission{{Module: "payroll", CanView: true}}); err != nil {
		t.Fatalf("Admin should be allowed to assign HRIS_PAYROLL: %v", err)
	}
}

func TestCreateEmployee_RejectsDuplicateCode(t *testing.T) {
	uc := NewHRMUseCase(newStubHRMRepo())
	ctx := context.Background()

	_, err := uc.CreateEmployee(ctx, CreateEmployeeDTO{NIP: "EMP-021", Name: "Sajiman"})
	if err != nil {
		t.Fatalf("first employee: %v", err)
	}
	_, err = uc.CreateEmployee(ctx, CreateEmployeeDTO{NIP: "emp-021", Name: "Afif"})
	if err == nil || !strings.Contains(err.Error(), "sudah dipakai") {
		t.Fatalf("expected duplicate code to be rejected, got %v", err)
	}
}

func TestCreateEmployee_RejectsAccountOfAnotherEmployee(t *testing.T) {
	repo := newStubHRMRepo()
	prov := &stubAccountProvisioner{accounts: map[uuid.UUID]LinkedAccountInfo{}}
	companyID := uuid.New()
	uc := NewHRMUseCaseWithProvisioner(repo, prov, &companyID)
	ctx := context.Background()

	_, err := uc.CreateEmployee(ctx, CreateEmployeeDTO{NIP: "EMP-021", Name: "Sajiman", Email: "sajiman@example.com"})
	if err != nil {
		t.Fatalf("first employee: %v", err)
	}
	_, err = uc.CreateEmployee(ctx, CreateEmployeeDTO{NIP: "EMP-027", Name: "Afif", Email: "Sajiman@example.com"})
	if err == nil || !strings.Contains(err.Error(), "karyawan Sajiman") {
		t.Fatalf("expected the shared account to be rejected, got %v", err)
	}
	if len(repo.employees) != 1 || len(prov.accounts) != 1 {
		t.Fatalf("rejected request left data behind: %d employees, %d accounts", len(repo.employees), len(prov.accounts))
	}
}
