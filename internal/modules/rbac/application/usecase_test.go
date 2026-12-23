package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type stubRBACRepo struct {
	roles     map[uuid.UUID]*domain.Role
	perms     map[uuid.UUID][]domain.Permission
	users     []domain.CompanyUserAccessRow
	userRoles map[uuid.UUID][]uuid.UUID
}

func newStubRBACRepo() *stubRBACRepo {
	return &stubRBACRepo{
		roles:     make(map[uuid.UUID]*domain.Role),
		perms:     make(map[uuid.UUID][]domain.Permission),
		userRoles: make(map[uuid.UUID][]uuid.UUID),
	}
}

func (r *stubRBACRepo) CreateRole(_ context.Context, role *domain.Role) error {
	if role.ID == uuid.Nil {
		role.ID = uuid.New()
	}
	copyRole := *role
	r.roles[role.ID] = &copyRole
	return nil
}

func (r *stubRBACRepo) UpdateRole(_ context.Context, role *domain.Role) error {
	copyRole := *role
	r.roles[role.ID] = &copyRole
	return nil
}

func (r *stubRBACRepo) GetRoleByID(_ context.Context, id uuid.UUID) (*domain.Role, error) {
	role, ok := r.roles[id]
	if !ok {
		return nil, nil
	}
	copyRole := *role
	return &copyRole, nil
}

func (r *stubRBACRepo) GetRoleByCompanyAndName(_ context.Context, companyID uuid.UUID, name string) (*domain.Role, error) {
	for _, role := range r.roles {
		if role.CompanyID == companyID && strings.EqualFold(role.Name, strings.TrimSpace(name)) {
			copyRole := *role
			return &copyRole, nil
		}
	}
	return nil, nil
}

func (r *stubRBACRepo) ListRolesByCompany(_ context.Context, companyID uuid.UUID) ([]domain.Role, error) {
	var out []domain.Role
	for _, role := range r.roles {
		if role.CompanyID == companyID {
			out = append(out, *role)
		}
	}
	return out, nil
}

func (r *stubRBACRepo) DeleteRole(_ context.Context, id uuid.UUID) error {
	delete(r.roles, id)
	delete(r.perms, id)
	return nil
}

func (r *stubRBACRepo) ReplacePermissions(_ context.Context, roleID uuid.UUID, perms []domain.Permission) error {
	r.perms[roleID] = append([]domain.Permission(nil), perms...)
	return nil
}

func (r *stubRBACRepo) ListPermissionsByRole(_ context.Context, roleID uuid.UUID) ([]domain.Permission, error) {
	return append([]domain.Permission(nil), r.perms[roleID]...), nil
}

func (r *stubRBACRepo) GetPermission(_ context.Context, roleID uuid.UUID, module string) (*domain.Permission, error) {
	for _, p := range r.perms[roleID] {
		if p.Module == module {
			cp := p
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *stubRBACRepo) ListRolesByIDs(_ context.Context, ids []uuid.UUID) ([]domain.Role, error) {
	var out []domain.Role
	for _, id := range ids {
		if role, ok := r.roles[id]; ok {
			out = append(out, *role)
		}
	}
	return out, nil
}

func (r *stubRBACRepo) ListPermissionsByRoleIDs(_ context.Context, roleIDs []uuid.UUID) ([]domain.Permission, error) {
	var out []domain.Permission
	for _, id := range roleIDs {
		out = append(out, r.perms[id]...)
	}
	return out, nil
}

func (r *stubRBACRepo) ListUserRoleIDs(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
	return []uuid.UUID{}, nil
}

func (r *stubRBACRepo) ListActiveUsersByCompany(_ context.Context, _ uuid.UUID) ([]domain.CompanyUserAccessRow, error) {
	return append([]domain.CompanyUserAccessRow(nil), r.users...), nil
}

func (r *stubRBACRepo) ListUserRoleIDsByUserIDs(_ context.Context, userIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	out := make(map[uuid.UUID][]uuid.UUID, len(userIDs))
	for _, uid := range userIDs {
		if ids, ok := r.userRoles[uid]; ok {
			out[uid] = append([]uuid.UUID(nil), ids...)
		}
	}
	return out, nil
}

func TestCreateRoleRequiresJobDescription(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	uc := NewRBACUseCase(newStubRBACRepo())

	if _, err := uc.CreateRole(ctx, companyID, CreateRoleDTO{
		Name:           "Purchasing",
		Description:    "Procurement team",
		JobDescription: "   \n\t ",
	}); err == nil {
		t.Fatalf("expected error when jobDescription is whitespace-only")
	}

	created, err := uc.CreateRole(ctx, companyID, CreateRoleDTO{
		Name:           "Purchasing",
		Description:    "Procurement team",
		JobDescription: "Mengelola PO dan negosiasi supplier.",
	})
	if err != nil {
		t.Fatalf("expected CreateRole to succeed, got error: %v", err)
	}
	if created.JobDescription != "Mengelola PO dan negosiasi supplier." {
		t.Fatalf("unexpected jobDescription: %q", created.JobDescription)
	}
}

func TestUpdateRoleJobDescriptionAndGuards(t *testing.T) {
	ctx := context.Background()
	companyA := uuid.New()
	companyB := uuid.New()
	repo := newStubRBACRepo()
	uc := NewRBACUseCase(repo)

	customRole := &domain.Role{
		CompanyID:      companyA,
		Name:           "Warehouse Lead",
		Description:    "Old desc",
		JobDescription: "Old job desc",
		IsSystem:       false,
	}
	_ = repo.CreateRole(ctx, customRole)

	systemRole := &domain.Role{
		CompanyID:      companyA,
		Name:           "Staff",
		Description:    "Built-in",
		JobDescription: "Initial staff job desc",
		IsSystem:       true,
	}
	_ = repo.CreateRole(ctx, systemRole)

	// Empty job description fails
	if _, err := uc.UpdateRole(ctx, companyA, customRole.ID, UpdateRoleDTO{
		JobDescription: "   ",
	}); err == nil {
		t.Fatalf("expected error when updating role with empty jobDescription")
	}

	// Custom role updates name, description, and jobDescription
	newName := "Warehouse Supervisor"
	newDesc := "Updated desc"
	updated, err := uc.UpdateRole(ctx, companyA, customRole.ID, UpdateRoleDTO{
		Name:           &newName,
		Description:    &newDesc,
		JobDescription: "Mengawasi penerimaan dan pengeluaran barang gudang.",
	})
	if err != nil {
		t.Fatalf("UpdateRole failed: %v", err)
	}
	if updated.Name != newName || updated.Description != newDesc || updated.JobDescription != "Mengawasi penerimaan dan pengeluaran barang gudang." {
		t.Fatalf("unexpected updated custom role: %+v", updated)
	}

	// System role keeps built-in name while updating jobDescription
	attemptedRename := "SuperStaff"
	updatedSys, err := uc.UpdateRole(ctx, companyA, systemRole.ID, UpdateRoleDTO{
		Name:           &attemptedRename,
		JobDescription: "Job desc staff yang diperbarui.",
	})
	if err != nil {
		t.Fatalf("UpdateRole on system role failed: %v", err)
	}
	if updatedSys.Name != "Staff" {
		t.Fatalf("system role name should stay 'Staff', got %q", updatedSys.Name)
	}
	if updatedSys.JobDescription != "Job desc staff yang diperbarui." {
		t.Fatalf("system role jobDescription not updated: %q", updatedSys.JobDescription)
	}

	// Another company cannot update this role
	_, err = uc.UpdateRole(ctx, companyB, customRole.ID, UpdateRoleDTO{
		JobDescription: "Cross-tenant attempt",
	})
	appErr, ok := err.(*apperrors.AppError)
	if !ok || appErr.StatusCode != 404 {
		t.Fatalf("expected 404 NotFound for cross-company update, got: %v", err)
	}
}

func TestListRolesSeedsAllEightSystemRolesIdempotently(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	repo := newStubRBACRepo()
	uc := NewRBACUseCase(repo)

	roles, err := uc.ListRoles(ctx, companyID)
	if err != nil {
		t.Fatalf("ListRoles failed: %v", err)
	}
	if len(roles) != 12 {
		t.Fatalf("expected 12 system roles, got %d", len(roles))
	}
	names := map[string]uuid.UUID{}
	for _, r := range roles {
		names[r.Name] = r.ID
	}
	for _, want := range []string{"Owner", "Admin", "Manager", "Staff", "Accounting", "Finance", "HRIS_GENERAL", "HRIS_PAYROLL", "EMPLOYEE", "QC Inspector", "QA Supervisor", "Production Operator"} {
		if _, ok := names[want]; !ok {
			t.Fatalf("missing system role %q", want)
		}
	}

	// Second call must not duplicate roles.
	roles2, err := uc.ListRoles(ctx, companyID)
	if err != nil || len(roles2) != 12 {
		t.Fatalf("expected idempotent 8 roles, got %d, err=%v", len(roles2), err)
	}

	accountingID := names["Accounting"]
	finPerm, err := repo.GetPermission(ctx, accountingID, "finance")
	if err != nil || finPerm == nil || !finPerm.CanManage || !finPerm.CanApprove {
		t.Fatalf("Accounting should have full finance permissions, got %+v", finPerm)
	}
	bankPerm, err := repo.GetPermission(ctx, accountingID, "banking")
	if err != nil || bankPerm == nil || !bankPerm.CanManage || !bankPerm.CanApprove {
		t.Fatalf("Accounting should have full banking permissions, got %+v", bankPerm)
	}

	// HRIS_GENERAL must have hrm access and NO payroll access.
	hrGenID := names["HRIS_GENERAL"]
	hrGenHRM, _ := repo.GetPermission(ctx, hrGenID, "hrm")
	hrGenPay, _ := repo.GetPermission(ctx, hrGenID, "payroll")
	if hrGenHRM == nil || !hrGenHRM.CanView || !hrGenHRM.CanCreate || !hrGenHRM.CanEdit {
		t.Fatalf("HRIS_GENERAL should manage hrm, got %+v", hrGenHRM)
	}
	if hrGenPay != nil && (hrGenPay.CanView || hrGenPay.CanCreate || hrGenPay.CanEdit || hrGenPay.CanManage || hrGenPay.CanApprove) {
		t.Fatalf("HRIS_GENERAL must have zero payroll access, got %+v", hrGenPay)
	}

	// HRIS_PAYROLL must have both hrm and payroll full access.
	hrPayID := names["HRIS_PAYROLL"]
	hrPayPay, _ := repo.GetPermission(ctx, hrPayID, "payroll")
	if hrPayPay == nil || !hrPayPay.CanView || !hrPayPay.CanManage || !hrPayPay.CanApprove {
		t.Fatalf("HRIS_PAYROLL should have full payroll access, got %+v", hrPayPay)
	}

	// EMPLOYEE must have zero hrm and payroll admin access.
	empID := names["EMPLOYEE"]
	empHRM, _ := repo.GetPermission(ctx, empID, "hrm")
	empPay, _ := repo.GetPermission(ctx, empID, "payroll")
	if (empHRM != nil && empHRM.CanView) || (empPay != nil && empPay.CanView) {
		t.Fatalf("EMPLOYEE must not access admin hrm/payroll modules, got hrm=%+v pay=%+v", empHRM, empPay)
	}
}

func TestBOMModuleAvailableAndParentFallback(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	repo := newStubRBACRepo()
	uc := NewRBACUseCase(repo)

	foundBom := false
	for _, m := range uc.AvailableModules() {
		if m == "bom" {
			foundBom = true
			break
		}
	}
	if !foundBom {
		t.Fatalf("expected 'bom' in AvailableModules()")
	}
	foundQA := false
	for _, m := range uc.AvailableModules() {
		if m == "qa" {
			foundQA = true
			break
		}
	}
	if !foundQA {
		t.Fatalf("expected 'qa' in AvailableModules()")
	}

	role := &domain.Role{
		CompanyID:      companyID,
		Name:           "Production Lead",
		JobDescription: "Mengelola produksi dan resep BOM",
	}
	if err := repo.CreateRole(ctx, role); err != nil {
		t.Fatalf("CreateRole failed: %v", err)
	}

	// Only manufacturing permission exists (no explicit bom row) -> inherits from manufacturing.
	if err := repo.ReplacePermissions(ctx, role.ID, []domain.Permission{
		{RoleID: role.ID, Module: "manufacturing", CanView: true, CanCreate: true, CanEdit: true, CanManage: true},
	}); err != nil {
		t.Fatalf("ReplacePermissions failed: %v", err)
	}
	res, err := uc.GetRoleWithPermissions(ctx, role.ID)
	if err != nil {
		t.Fatalf("GetRoleWithPermissions failed: %v", err)
	}
	var inheritedBOM *PermissionDTO
	for i := range res.Permissions {
		if res.Permissions[i].Module == "bom" {
			inheritedBOM = &res.Permissions[i]
			break
		}
	}
	if inheritedBOM == nil || !inheritedBOM.CanView || !inheritedBOM.CanEdit {
		t.Fatalf("expected inherited bom permissions from manufacturing, got %+v", inheritedBOM)
	}

	// Explicit bom row with CanEdit=false overrides manufacturing fallback.
	if err := repo.ReplacePermissions(ctx, role.ID, []domain.Permission{
		{RoleID: role.ID, Module: "manufacturing", CanView: true, CanCreate: true, CanEdit: true, CanManage: true},
		{RoleID: role.ID, Module: "bom", CanView: true, CanCreate: true, CanEdit: false, CanManage: false},
	}); err != nil {
		t.Fatalf("ReplacePermissions failed: %v", err)
	}
	res2, err := uc.GetRoleWithPermissions(ctx, role.ID)
	if err != nil {
		t.Fatalf("GetRoleWithPermissions failed: %v", err)
	}
	var explicitBOM *PermissionDTO
	for i := range res2.Permissions {
		if res2.Permissions[i].Module == "bom" {
			explicitBOM = &res2.Permissions[i]
			break
		}
	}
	if explicitBOM == nil || !explicitBOM.CanView || explicitBOM.CanEdit {
		t.Fatalf("expected explicit bom row (CanView=true, CanEdit=false), got %+v", explicitBOM)
	}
}

func TestGetCompanyMenuAccess(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	repo := newStubRBACRepo()
	uc := NewRBACUseCase(repo)

	roleProd := &domain.Role{CompanyID: companyID, Name: "Prod", JobDescription: "Produksi"}
	roleQA := &domain.Role{CompanyID: companyID, Name: "QA", JobDescription: "QA"}
	roleSales := &domain.Role{CompanyID: companyID, Name: "Sales", JobDescription: "Sales"}
	roleEmpty := &domain.Role{CompanyID: companyID, Name: "Employee", JobDescription: "Portal"}
	for _, role := range []*domain.Role{roleProd, roleQA, roleSales, roleEmpty} {
		if err := repo.CreateRole(ctx, role); err != nil {
			t.Fatalf("CreateRole failed: %v", err)
		}
	}

	_ = repo.ReplacePermissions(ctx, roleProd.ID, []domain.Permission{
		{RoleID: roleProd.ID, Module: "manufacturing", CanView: true},
		{RoleID: roleProd.ID, Module: "qc", CanView: true},
		{RoleID: roleProd.ID, Module: "qa", CanView: false}, // explicit denial on qa
	})
	_ = repo.ReplacePermissions(ctx, roleQA.ID, []domain.Permission{
		{RoleID: roleQA.ID, Module: "qc", CanView: true},
	})
	_ = repo.ReplacePermissions(ctx, roleSales.ID, []domain.Permission{
		{RoleID: roleSales.ID, Module: "sales", CanView: true},
		{RoleID: roleSales.ID, Module: "customers", CanView: true},
	})
	_ = repo.ReplacePermissions(ctx, roleEmpty.ID, []domain.Permission{
		{RoleID: roleEmpty.ID, Module: "hrm", CanView: false},
	})

	uAdmin := uuid.New()
	uLegacyNoRole := uuid.New()
	uSingleFallback := uuid.New()
	uMultiRole := uuid.New()
	uLegacyRoleID := uuid.New()
	uNoAccess := uuid.New()
	deletedRoleID := uuid.New()
	uDeletedRole := uuid.New()

	repo.users = []domain.CompanyUserAccessRow{
		{ID: uNoAccess, Name: "Zaki", Role: "staff"},
		{ID: uAdmin, Name: "Steven", Role: "admin"},
		{ID: uLegacyNoRole, Name: "mario", Role: "manager"},
		{ID: uSingleFallback, Name: "Budi", Role: "staff"},
		{ID: uMultiRole, Name: "Mimin", Role: "staff"},
		{ID: uLegacyRoleID, Name: "Andi", Role: "staff", RoleID: &roleSales.ID},
		{ID: uDeletedRole, Name: "Cici", Role: "staff"},
		{ID: uuid.New(), Name: "   ", Role: "staff"}, // blank name skipped
	}
	repo.userRoles[uSingleFallback] = []uuid.UUID{roleProd.ID}
	repo.userRoles[uMultiRole] = []uuid.UUID{roleQA.ID, roleSales.ID}
	repo.userRoles[uNoAccess] = []uuid.UUID{roleEmpty.ID}
	repo.userRoles[uDeletedRole] = []uuid.UUID{deletedRoleID}

	res, err := uc.GetCompanyMenuAccess(ctx, companyID)
	if err != nil {
		t.Fatalf("GetCompanyMenuAccess failed: %v", err)
	}
	if len(res.Users) != 7 {
		t.Fatalf("expected 7 users (blank skipped), got %d: %+v", len(res.Users), res.Users)
	}

	// Verify case-insensitive alphabetical ordering.
	wantOrder := []string{"Andi", "Budi", "Cici", "mario", "Mimin", "Steven", "Zaki"}
	for i, want := range wantOrder {
		if res.Users[i].Name != want {
			t.Fatalf("position %d: got %q, want %q", i, res.Users[i].Name, want)
		}
	}

	byID := make(map[uuid.UUID]UserMenuAccessDTO, len(res.Users))
	for _, u := range res.Users {
		byID[u.ID] = u
	}

	hasMod := func(mods []string, target string) bool {
		for _, m := range mods {
			if m == target {
				return true
			}
		}
		return false
	}

	if !byID[uAdmin].IsFullAccess || byID[uAdmin].ViewableModules == nil {
		t.Fatalf("expected admin full access with non-nil slice, got %+v", byID[uAdmin])
	}
	if !byID[uLegacyNoRole].IsFullAccess {
		t.Fatalf("expected 0-role user full access, got %+v", byID[uLegacyNoRole])
	}
	if !byID[uDeletedRole].IsFullAccess {
		t.Fatalf("expected user with only deleted role to fall back to full access, got %+v", byID[uDeletedRole])
	}

	// uSingleFallback inherits bom from manufacturing, respects explicit qa=false denial.
	budi := byID[uSingleFallback]
	if budi.IsFullAccess || !hasMod(budi.ViewableModules, "manufacturing") || !hasMod(budi.ViewableModules, "bom") || !hasMod(budi.ViewableModules, "qc") || hasMod(budi.ViewableModules, "qa") {
		t.Fatalf("unexpected modules for Budi: %+v", budi)
	}

	// uMultiRole unions QA (qc + inherited qa) and Sales (sales, customers).
	mimin := byID[uMultiRole]
	if mimin.IsFullAccess || !hasMod(mimin.ViewableModules, "qc") || !hasMod(mimin.ViewableModules, "qa") || !hasMod(mimin.ViewableModules, "sales") || !hasMod(mimin.ViewableModules, "customers") {
		t.Fatalf("unexpected modules for Mimin: %+v", mimin)
	}

	// uLegacyRoleID uses RoleID fallback when user_roles has no row.
	andi := byID[uLegacyRoleID]
	if andi.IsFullAccess || !hasMod(andi.ViewableModules, "sales") || !hasMod(andi.ViewableModules, "customers") {
		t.Fatalf("unexpected modules for Andi: %+v", andi)
	}

	// uNoAccess has empty non-nil ViewableModules and IsFullAccess=false.
	zaki := byID[uNoAccess]
	if zaki.IsFullAccess || zaki.ViewableModules == nil || len(zaki.ViewableModules) != 0 {
		t.Fatalf("unexpected modules for Zaki: %+v", zaki)
	}
}
