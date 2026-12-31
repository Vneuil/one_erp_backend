package application

import (
	"context"
	"sort"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// allModules is the canonical list of module keys permissions can be
// granted against - kept here (not derived dynamically) so the
// permission matrix has a stable, predictable shape for the frontend.
// Matches the moduleFromPath() segments used by modules/activitylog and
// this package's own Enforce middleware.
var allModules = []string{
	"sales", "trade-invoices", "packing-lists", "pos", "procurement", "loyalty", "crm", "guestbook", "guesthygiene", "omnichannel", "marketplace",
	"inventory", "warehouse", "manufacturing", "bom", "maintenance", "qc", "qa", "product", "customers", "suppliers",
	"salesmen", "shipping-methods", "product-categories", "units-of-measure",
	"payment-terms", "customer-types", "tax-rates", "delivery-terms",
	"finance", "banking", "assets", "commission", "contracts",
	"hrm", "payroll", "recruitment", "lms", "project", "goals", "support", "device",
	"collaboration", "docflow", "integration", "report",
	"users", "rbac", "activity-logs", "system-logs", "backup", "ai-assistant", "final-doc-override",
	"tenant", "company",
}

// moduleParentFallback mirrors domain.ModuleParentFallback.
var moduleParentFallback = domain.ModuleParentFallback

type RoleWithPermissionsDTO struct {
	Role        RoleResponseDTO `json:"role"`
	Permissions []PermissionDTO `json:"permissions"`
}

type RBACUseCase interface {
	ListRoles(ctx context.Context, companyID uuid.UUID) ([]RoleResponseDTO, error)
	CreateRole(ctx context.Context, companyID uuid.UUID, dto CreateRoleDTO) (*RoleResponseDTO, error)
	UpdateRole(ctx context.Context, companyID uuid.UUID, id uuid.UUID, dto UpdateRoleDTO) (*RoleResponseDTO, error)
	DeleteRole(ctx context.Context, id uuid.UUID) error

	GetRoleWithPermissions(ctx context.Context, id uuid.UUID) (*RoleWithPermissionsDTO, error)
	SetPermissions(ctx context.Context, roleID uuid.UUID, dto SetPermissionsDTO) ([]PermissionDTO, error)
	GetUserEffectivePermissions(ctx context.Context, userID uuid.UUID, legacyRole string) (*MyPermissionsResponseDTO, error)
	GetCompanyMenuAccess(ctx context.Context, companyID uuid.UUID) (*CompanyMenuAccessResponseDTO, error)
	ListCompanyPeople(ctx context.Context, companyID uuid.UUID) ([]PersonDTO, error)

	AvailableModules() []string
}

type rbacUseCase struct {
	repo domain.RBACRepository
}

func NewRBACUseCase(repo domain.RBACRepository) RBACUseCase {
	return &rbacUseCase{repo: repo}
}

func (uc *rbacUseCase) AvailableModules() []string {
	return allModules
}

// ensureSystemRoles lazily creates the built-in roles for a company if any of
// them are missing, so both new and existing companies receive them cleanly.
func (uc *rbacUseCase) ensureSystemRoles(ctx context.Context, companyID uuid.UUID) error {
	restricted := map[string]bool{
		"users": true, "rbac": true, "tenant": true, "company": true,
		"backup": true, "system-logs": true, "final-doc-override": true,
	}
	financeModules := map[string]bool{"finance": true, "banking": true, "trade-invoices": true}
	financeReadModules := map[string]bool{
		"sales": true, "procurement": true, "customers": true, "suppliers": true,
		"report": true, "hrm": true, "payroll": true, "assets": true,
		"payment-terms": true, "tax-rates": true,
	}
	hrGeneralModules := map[string]bool{
		"hrm": true, "lms": true, "recruitment": true, "goals": true,
	}
	hrPayrollModules := map[string]bool{
		"hrm": true, "payroll": true, "lms": true, "recruitment": true, "goals": true,
	}

	fullGrant := func(m string) PermissionDTO {
		return PermissionDTO{
			Module:        m,
			CanView:       true,
			CanCreate:     true,
			CanEdit:       true,
			CanDelete:     true,
			CanSubmit:     true,
			CanManage:     true,
			CanApprove:    true,
			CanViewPrices: true,
			CanEditPrices: true,
		}
	}

	seed := []struct {
		name           string
		description    string
		jobDescription string
		build          func(module string) PermissionDTO
	}{
		{
			"Admin",
			"Full access to every module",
			"Mengelola seluruh operasional sistem, pengaturan perusahaan, manajemen akun pengguna, peran (RBAC), serta pengawasan dan persetujuan penuh atas seluruh modul bisnis.",
			fullGrant,
		},
		{
			"Owner",
			"Pemilik usaha: semua akses, termasuk memantau Todo seluruh karyawan",
			"Memimpin dan mengawasi seluruh operasional perusahaan, termasuk memantau pekerjaan setiap karyawan, memberi tugas, dan melakukan persetujuan akhir.",
			fullGrant,
		},
		{
			"Manager",
			"View and manage business modules; no user/role administration",
			"Mengelola operasional harian pada modul bisnis terkait, memantau transaksi dan laporan tim, serta melakukan peninjauan dan persetujuan dokumen operasional sesuai kewenangan.",
			func(m string) PermissionDTO {
				if m == "ai-assistant" {
					return PermissionDTO{Module: m, CanView: true}
				}
				if restricted[m] {
					return PermissionDTO{Module: m, CanView: false}
				}
				return fullGrant(m)
			},
		},
		{
			"Staff",
			"View-only access to non-payroll business modules",
			"Menjalankan tugas operasional harian, mencatat dan memantau data sesuai modul yang ditugaskan, serta memastikan kepatuhan terhadap prosedur dan standar kerja perusahaan.",
			func(m string) PermissionDTO {
				if m == "ai-assistant" {
					return PermissionDTO{Module: m, CanView: true}
				}
				if restricted[m] || m == "payroll" || m == "trade-invoices" || m == "packing-lists" {
					return PermissionDTO{Module: m}
				}
				return PermissionDTO{Module: m, CanView: true}
			},
		},
		{
			"Accounting",
			"Full access to accounting, banking, journal, period closing and financial reports",
			"Mengelola pembukuan akuntansi, daftar akun, kas dan bank, jurnal umum dan memorial, nota debit/kredit, rekonsiliasi, laporan keuangan, serta tutup buku dan buka periode.",
			func(m string) PermissionDTO {
				if m == "ai-assistant" {
					return PermissionDTO{Module: m, CanView: true}
				}
				if financeModules[m] {
					return fullGrant(m)
				}
				if financeReadModules[m] {
					return PermissionDTO{Module: m, CanView: true, CanViewPrices: true}
				}
				return PermissionDTO{Module: m}
			},
		},
		{
			"Finance",
			"Full access to treasury, banking, cash vouchers, receivables/payables and period controls",
			"Mengelola operasional keuangan, master bank dan rekening, penerimaan dan pengeluaran kas/bank, pelunasan piutang/hutang, rekap rekening/bank, serta tutup buku dan buka periode.",
			func(m string) PermissionDTO {
				if m == "ai-assistant" {
					return PermissionDTO{Module: m, CanView: true}
				}
				if financeModules[m] {
					return fullGrant(m)
				}
				if financeReadModules[m] {
					return PermissionDTO{Module: m, CanView: true, CanViewPrices: true}
				}
				return PermissionDTO{Module: m}
			},
		},
		{
			"HRIS_GENERAL",
			"Admin/Staf HR Umum: akses administratif karyawan, KPI, training, dan rekrutmen tanpa akses gaji/payroll",
			"Mengelola data administratif karyawan, kontrak & fasilitas non-nominal, jadwal dan evaluasi training, penilaian KPI tahunan, serta permohonan karyawan baru tanpa mengakses data penggajian.",
			func(m string) PermissionDTO {
				if m == "payroll" {
					return PermissionDTO{Module: m}
				}
				if m == "ai-assistant" {
					return PermissionDTO{Module: m, CanView: true}
				}
				if hrGeneralModules[m] {
					g := fullGrant(m)
					g.CanViewPrices = false
					g.CanEditPrices = false
					return g
				}
				return PermissionDTO{Module: m}
			},
		},
		{
			"HRIS_PAYROLL",
			"Owner & Finance Cross-Check: akses penuh HRIS General dan manajemen gaji, bonus, tunjangan, & payroll",
			"Mengelola seluruh fitur HRIS General serta manajemen gaji pokok, tunjangan, potongan kehadiran, bonus pengiriman, reward karyawan teladan, konfigurasi rumus, peraturan perusahaan, dan rekap payroll.",
			func(m string) PermissionDTO {
				if m == "ai-assistant" {
					return PermissionDTO{Module: m, CanView: true}
				}
				if hrPayrollModules[m] {
					return fullGrant(m)
				}
				return PermissionDTO{Module: m}
			},
		},
		{
			"EMPLOYEE",
			"Akun Karyawan: akses portal mandiri karyawan (Jobdesc Gate, notifikasi Teladan, & evaluasi training)",
			"Menjalankan tugas sesuai Job Description yang telah disetujui, mengikuti program pelatihan perusahaan, serta mengisi kuesioner evaluasi pasca-training melalui portal mandiri karyawan.",
			func(m string) PermissionDTO {
				return PermissionDTO{Module: m}
			},
		},
		{
			"QC Inspector",
			"Inspektor Kontrol Mutu harian (CPH, SSO, PBD, PBK, CAS, MNA, MNO, MNC, MPN, PJD, VMD, CPA) tanpa akses harga atau approval QA final",
			"Melaksanakan inspeksi mutu operasional harian dan pencatatan form QC tanpa hak approval QA final maupun akses nominal harga.",
			func(m string) PermissionDTO {
				if m == "qc" {
					return PermissionDTO{Module: m, CanView: true, CanCreate: true, CanEdit: true, CanSubmit: true}
				}
				if m == "qa" || m == "manufacturing" || m == "inventory" || m == "suppliers" || m == "product" || m == "ai-assistant" {
					return PermissionDTO{Module: m, CanView: true}
				}
				return PermissionDTO{Module: m}
			},
		},
		{
			"QA Supervisor",
			"Supervisor Quality Assurance: verifikasi QA, approval, void inspeksi, traceability QA-044-LST, dan manajemen sertifikasi",
			"Melakukan verifikasi dokumen QA, approval pelepasan mutu, investigasi Brontol/Retur, serta audit ketertelusuran dan sertifikasi supplier/produk.",
			func(m string) PermissionDTO {
				if m == "qa" || m == "qc" {
					return PermissionDTO{Module: m, CanView: true, CanCreate: true, CanEdit: true, CanDelete: true, CanSubmit: true, CanManage: true, CanApprove: true}
				}
				if m == "suppliers" || m == "product" || m == "manufacturing" || m == "inventory" || m == "sales" || m == "report" {
					return PermissionDTO{Module: m, CanView: true, CanCreate: true, CanEdit: true}
				}
				if m == "ai-assistant" {
					return PermissionDTO{Module: m, CanView: true}
				}
				return PermissionDTO{Module: m}
			},
		},
		{
			"Production Operator",
			"Operator & Admin Lantai Produksi (Order Produksi, BOM, LHO, LHP, LST) tanpa akses harga",
			"Menjalankan operasional lantai produksi, pencatatan LHO, LHP, dan pengajuan LST tanpa akses nominal harga.",
			func(m string) PermissionDTO {
				if m == "manufacturing" || m == "bom" {
					return PermissionDTO{Module: m, CanView: true, CanCreate: true, CanEdit: true, CanSubmit: true}
				}
				if m == "qc" || m == "inventory" || m == "warehouse" || m == "product" || m == "ai-assistant" {
					return PermissionDTO{Module: m, CanView: true}
				}
				return PermissionDTO{Module: m}
			},
		},
	}

	for _, s := range seed {
		existing, err := uc.repo.GetRoleByCompanyAndName(ctx, companyID, s.name)
		if err != nil {
			return err
		}
		if existing != nil {
			continue
		}
		role := &domain.Role{
			CompanyID:      companyID,
			Name:           s.name,
			Description:    s.description,
			JobDescription: s.jobDescription,
			IsSystem:       true,
		}
		if err := uc.repo.CreateRole(ctx, role); err != nil {
			return err
		}
		perms := make([]domain.Permission, 0, len(allModules))
		for _, m := range allModules {
			dto := s.build(m)
			canManage := dto.CanManage || (dto.CanCreate && dto.CanEdit)
			perms = append(perms, domain.Permission{
				RoleID:        role.ID,
				Module:        dto.Module,
				CanView:       dto.CanView,
				CanCreate:     dto.CanCreate,
				CanEdit:       dto.CanEdit,
				CanDelete:     dto.CanDelete,
				CanSubmit:     dto.CanSubmit,
				CanManage:     canManage,
				CanApprove:    dto.CanApprove,
				CanViewPrices: dto.CanViewPrices,
				CanEditPrices: dto.CanEditPrices,
			})
		}
		if err := uc.repo.ReplacePermissions(ctx, role.ID, perms); err != nil {
			return err
		}
	}
	return nil
}

func (uc *rbacUseCase) ListRoles(ctx context.Context, companyID uuid.UUID) ([]RoleResponseDTO, error) {
	if err := uc.ensureSystemRoles(ctx, companyID); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to seed default roles")
	}
	roles, err := uc.repo.ListRolesByCompany(ctx, companyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list roles")
	}
	return ToRoleResponseList(roles), nil
}

func (uc *rbacUseCase) CreateRole(ctx context.Context, companyID uuid.UUID, dto CreateRoleDTO) (*RoleResponseDTO, error) {
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Role name is required")
	}
	if strings.EqualFold(name, "owner") {
		return nil, apperrors.NewBadRequest("Nama role Owner sudah dipakai oleh role bawaan")
	}
	jobDesc := strings.TrimSpace(dto.JobDescription)
	if jobDesc == "" {
		return nil, apperrors.NewBadRequest("Job description is required")
	}
	role := &domain.Role{
		CompanyID:      companyID,
		Name:           name,
		Description:    strings.TrimSpace(dto.Description),
		JobDescription: jobDesc,
	}
	if err := uc.repo.CreateRole(ctx, role); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create role")
	}
	res := ToRoleResponse(role)
	return &res, nil
}

func (uc *rbacUseCase) UpdateRole(ctx context.Context, companyID uuid.UUID, id uuid.UUID, dto UpdateRoleDTO) (*RoleResponseDTO, error) {
	role, err := uc.repo.GetRoleByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve role")
	}
	if role == nil || role.CompanyID != companyID {
		return nil, apperrors.NewNotFound("Role not found")
	}

	jobDesc := strings.TrimSpace(dto.JobDescription)
	if jobDesc == "" {
		return nil, apperrors.NewBadRequest("Job description is required")
	}

	if dto.Name != nil && !role.IsSystem {
		name := strings.TrimSpace(*dto.Name)
		if name == "" {
			return nil, apperrors.NewBadRequest("Role name is required")
		}
		if strings.EqualFold(name, "owner") && !strings.EqualFold(role.Name, "owner") {
			return nil, apperrors.NewBadRequest("Nama role Owner sudah dipakai oleh role bawaan")
		}
		role.Name = name
	}
	if dto.Description != nil {
		role.Description = strings.TrimSpace(*dto.Description)
	}
	role.JobDescription = jobDesc

	if err := uc.repo.UpdateRole(ctx, role); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update role")
	}
	res := ToRoleResponse(role)
	return &res, nil
}

func (uc *rbacUseCase) DeleteRole(ctx context.Context, id uuid.UUID) error {
	role, err := uc.repo.GetRoleByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to retrieve role")
	}
	if role == nil {
		return apperrors.NewNotFound("Role not found")
	}
	if role.IsSystem {
		return apperrors.NewBadRequest("Built-in roles cannot be deleted")
	}
	if err := uc.repo.DeleteRole(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete role")
	}
	return nil
}

func (uc *rbacUseCase) GetRoleWithPermissions(ctx context.Context, id uuid.UUID) (*RoleWithPermissionsDTO, error) {
	role, err := uc.repo.GetRoleByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve role")
	}
	if role == nil {
		return nil, apperrors.NewNotFound("Role not found")
	}
	perms, err := uc.repo.ListPermissionsByRole(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list permissions")
	}
	dtos := applyParentModuleFallback(ToPermissionDTOList(perms))
	return &RoleWithPermissionsDTO{Role: ToRoleResponse(role), Permissions: dtos}, nil
}

func (uc *rbacUseCase) GetUserEffectivePermissions(ctx context.Context, userID uuid.UUID, legacyRole string) (*MyPermissionsResponseDTO, error) {
	roleIDs, err := uc.repo.ListUserRoleIDs(ctx, userID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load user roles")
	}

	roles, err := uc.repo.ListRolesByIDs(ctx, roleIDs)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load role details")
	}

	roleDTOs := ToRoleResponseList(roles)
	roleNames := make([]string, 0, len(roles))
	validIDs := make([]uuid.UUID, 0, len(roles))
	for _, r := range roles {
		validIDs = append(validIDs, r.ID)
		roleNames = append(roleNames, r.Name)
	}

	// Legacy root admin bypass: always gets full access.
	if strings.EqualFold(strings.TrimSpace(legacyRole), "admin") {
		return &MyPermissionsResponseDTO{
			Roles:        roleDTOs,
			RoleIDs:      validIDs,
			RoleNames:    roleNames,
			Permissions:  []PermissionDTO{},
			IsFullAccess: true,
		}, nil
	}

	// No custom roles assigned -> opt-in legacy mode (full access except restricted modules handled by frontend/backend).
	if len(validIDs) == 0 {
		return &MyPermissionsResponseDTO{
			Roles:        []RoleResponseDTO{},
			RoleIDs:      []uuid.UUID{},
			RoleNames:    []string{},
			Permissions:  []PermissionDTO{},
			IsFullAccess: true,
		}, nil
	}

	rawPerms, err := uc.repo.ListPermissionsByRoleIDs(ctx, validIDs)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load role permissions")
	}
	merged := domain.MergeRolePermissions(domain.GroupPermissionsByRole(rawPerms))
	return &MyPermissionsResponseDTO{
		Roles:        roleDTOs,
		RoleIDs:      validIDs,
		RoleNames:    roleNames,
		Permissions:  MergedPermissionsToDTOList(merged),
		IsFullAccess: false,
	}, nil
}

func (uc *rbacUseCase) GetCompanyMenuAccess(ctx context.Context, companyID uuid.UUID) (*CompanyMenuAccessResponseDTO, error) {
	users, err := uc.repo.ListActiveUsersByCompany(ctx, companyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load company users")
	}
	if len(users) == 0 {
		return &CompanyMenuAccessResponseDTO{Users: []UserMenuAccessDTO{}}, nil
	}

	nonAdminIDs := make([]uuid.UUID, 0, len(users))
	for _, u := range users {
		if !strings.EqualFold(strings.TrimSpace(u.Role), "admin") {
			nonAdminIDs = append(nonAdminIDs, u.ID)
		}
	}

	userRolesMap, err := uc.repo.ListUserRoleIDsByUserIDs(ctx, nonAdminIDs)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load user role assignments")
	}

	candidateByUser := make(map[uuid.UUID][]uuid.UUID, len(users))
	seenRole := make(map[uuid.UUID]bool)
	allCandidateRoleIDs := make([]uuid.UUID, 0)

	for _, u := range users {
		if strings.EqualFold(strings.TrimSpace(u.Role), "admin") {
			continue
		}
		rawIDs := userRolesMap[u.ID]
		if len(rawIDs) == 0 && u.RoleID != nil && *u.RoleID != uuid.Nil {
			rawIDs = []uuid.UUID{*u.RoleID}
		}
		if len(rawIDs) == 0 {
			continue
		}
		userSeen := make(map[uuid.UUID]bool, len(rawIDs))
		deduped := make([]uuid.UUID, 0, len(rawIDs))
		for _, rid := range rawIDs {
			if rid == uuid.Nil || userSeen[rid] {
				continue
			}
			userSeen[rid] = true
			deduped = append(deduped, rid)
			if !seenRole[rid] {
				seenRole[rid] = true
				allCandidateRoleIDs = append(allCandidateRoleIDs, rid)
			}
		}
		candidateByUser[u.ID] = deduped
	}

	validRoleSet := make(map[uuid.UUID]bool, len(allCandidateRoleIDs))
	allValidRoleIDs := make([]uuid.UUID, 0, len(allCandidateRoleIDs))
	if len(allCandidateRoleIDs) > 0 {
		roles, err := uc.repo.ListRolesByIDs(ctx, allCandidateRoleIDs)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to load role details")
		}
		for _, r := range roles {
			if !validRoleSet[r.ID] {
				validRoleSet[r.ID] = true
				allValidRoleIDs = append(allValidRoleIDs, r.ID)
			}
		}
	}

	permsByRoleAll := make(map[uuid.UUID][]domain.Permission)
	if len(allValidRoleIDs) > 0 {
		rawPerms, err := uc.repo.ListPermissionsByRoleIDs(ctx, allValidRoleIDs)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to load role permissions")
		}
		permsByRoleAll = domain.GroupPermissionsByRole(rawPerms)
	}

	result := make([]UserMenuAccessDTO, 0, len(users))
	for _, u := range users {
		name := strings.TrimSpace(u.Name)
		if name == "" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(u.Role), "admin") {
			result = append(result, UserMenuAccessDTO{
				ID:              u.ID,
				Name:            name,
				IsFullAccess:    true,
				ViewableModules: []string{},
			})
			continue
		}

		validUserRoleIDs := make([]uuid.UUID, 0, len(candidateByUser[u.ID]))
		for _, rid := range candidateByUser[u.ID] {
			if validRoleSet[rid] {
				validUserRoleIDs = append(validUserRoleIDs, rid)
			}
		}
		if len(validUserRoleIDs) == 0 {
			result = append(result, UserMenuAccessDTO{
				ID:              u.ID,
				Name:            name,
				IsFullAccess:    true,
				ViewableModules: []string{},
			})
			continue
		}

		userPermsByRole := make(map[uuid.UUID][]domain.Permission, len(validUserRoleIDs))
		for _, rid := range validUserRoleIDs {
			userPermsByRole[rid] = permsByRoleAll[rid]
		}
		merged := domain.MergeRolePermissions(userPermsByRole)
		viewable := make([]string, 0, len(merged))
		for mod, perm := range merged {
			if perm.CanView {
				viewable = append(viewable, mod)
			}
		}
		sort.Strings(viewable)
		result = append(result, UserMenuAccessDTO{
			ID:              u.ID,
			Name:            name,
			IsFullAccess:    false,
			ViewableModules: viewable,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		li := strings.ToLower(result[i].Name)
		lj := strings.ToLower(result[j].Name)
		if li != lj {
			return li < lj
		}
		return result[i].Name < result[j].Name
	})

	return &CompanyMenuAccessResponseDTO{Users: result}, nil
}

func applyParentModuleFallback(dtos []PermissionDTO) []PermissionDTO {
	byModule := make(map[string]PermissionDTO, len(dtos))
	for _, p := range dtos {
		byModule[p.Module] = p
	}
	for child, parent := range moduleParentFallback {
		if _, hasChild := byModule[child]; hasChild {
			continue
		}
		if parentPerm, hasParent := byModule[parent]; hasParent {
			inherited := parentPerm
			inherited.Module = child
			dtos = append(dtos, inherited)
		}
	}
	return dtos
}

func (uc *rbacUseCase) SetPermissions(ctx context.Context, roleID uuid.UUID, dto SetPermissionsDTO) ([]PermissionDTO, error) {
	role, err := uc.repo.GetRoleByID(ctx, roleID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve role")
	}
	if role == nil {
		return nil, apperrors.NewNotFound("Role not found")
	}

	perms := make([]domain.Permission, 0, len(dto.Permissions))
	for _, p := range dto.Permissions {
		if p.Module == "" {
			continue
		}
		canCreate := p.CanCreate || p.CanManage
		canEdit := p.CanEdit || p.CanManage
		canSubmit := p.CanSubmit || p.CanManage
		canManage := p.CanManage || (canCreate && canEdit)
		perms = append(perms, domain.Permission{
			RoleID:        roleID,
			Module:        p.Module,
			CanView:       p.CanView,
			CanCreate:     canCreate,
			CanEdit:       canEdit,
			CanDelete:     p.CanDelete,
			CanSubmit:     canSubmit,
			CanManage:     canManage,
			CanApprove:    p.CanApprove,
			CanViewPrices: p.CanViewPrices,
			CanEditPrices: p.CanEditPrices,
		})
	}
	if err := uc.repo.ReplacePermissions(ctx, roleID, perms); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to save permissions")
	}

	saved, err := uc.repo.ListPermissionsByRole(ctx, roleID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list permissions")
	}
	return ToPermissionDTOList(saved), nil
}

// PersonDTO is a colleague as shown next to documents and approval steps.
type PersonDTO struct {
	Name      string      `json:"name"`
	Email     string      `json:"email"`
	Role      string      `json:"role"`
	RoleIDs   []uuid.UUID `json:"roleIds"`
	RoleNames []string    `json:"roleNames"`
}

func (uc *rbacUseCase) ListCompanyPeople(ctx context.Context, companyID uuid.UUID) ([]PersonDTO, error) {
	users, err := uc.repo.ListActiveUsersByCompany(ctx, companyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load company users")
	}
	ids := make([]uuid.UUID, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	assigned, err := uc.repo.ListUserRoleIDsByUserIDs(ctx, ids)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load user role assignments")
	}
	roles, err := uc.repo.ListRolesByCompany(ctx, companyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load roles")
	}
	roleName := make(map[uuid.UUID]string, len(roles))
	for _, r := range roles {
		roleName[r.ID] = r.Name
	}
	people := make([]PersonDTO, 0, len(users))
	for _, u := range users {
		p := PersonDTO{Name: strings.TrimSpace(u.Name), Email: u.Email, Role: u.Role, RoleIDs: assigned[u.ID], RoleNames: []string{}}
		if len(p.RoleIDs) == 0 && u.RoleID != nil {
			p.RoleIDs = []uuid.UUID{*u.RoleID}
		}
		for _, id := range p.RoleIDs {
			if n := roleName[id]; n != "" {
				p.RoleNames = append(p.RoleNames, n)
			}
		}
		if p.RoleIDs == nil {
			p.RoleIDs = []uuid.UUID{}
		}
		people = append(people, p)
	}
	return people, nil
}
