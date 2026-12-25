package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/notify"
	authDomain "github.com/divinecoid/one-backend/internal/modules/auth/domain"
	companyDomain "github.com/divinecoid/one-backend/internal/modules/company/domain"
	rbacDomain "github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	userApp "github.com/divinecoid/one-backend/internal/modules/user/application"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/google/uuid"
)

// passwordResetTokenTTL is how long a forgot-password link stays redeemable.
const passwordResetTokenTTL = 30 * time.Minute

type AuthUseCase interface {
	Register(ctx context.Context, dto RegisterDTO) (*TokenResponseDTO, error)
	Login(ctx context.Context, dto LoginDTO) (*TokenResponseDTO, error)
	GetMe(ctx context.Context, userID uuid.UUID) (*MeResponseDTO, error)
	ListCompanies(ctx context.Context, userID uuid.UUID) ([]CompanyMembershipDTO, error)
	SwitchCompany(ctx context.Context, userID uuid.UUID, companyID uuid.UUID) (*TokenResponseDTO, error)
	ForgotPassword(ctx context.Context, dto ForgotPasswordDTO) error
	ResetPassword(ctx context.Context, dto ResetPasswordDTO) error
	ChangePassword(ctx context.Context, userID uuid.UUID, dto ChangePasswordDTO) error
	UpdateThemePreferences(ctx context.Context, userID uuid.UUID, dto UpdateThemePreferencesDTO) (*UpdateThemePreferencesDTO, error)
	SetSignatureKey(ctx context.Context, userID uuid.UUID, key string) (*userApp.UserResponseDTO, error)
	GetBackgroundKey(ctx context.Context, userID uuid.UUID) (string, error)
	SetBackgroundKey(ctx context.Context, userID uuid.UUID, key string) (*userApp.UserResponseDTO, error)
	GetSignatureKeyForViewer(ctx context.Context, viewerUserID uuid.UUID, viewerCompanyID *uuid.UUID, viewerIsConsultant bool, targetUserID uuid.UUID) (string, error)
	ListCompanySigners(ctx context.Context, companyID uuid.UUID) ([]CompanySignerDTO, error)
	SetTenantResolver(resolve TenantResolver)
}

// TenantResolver picks the business unit a new session starts in (nil = none).
type TenantResolver func(ctx context.Context, companyID, userID uuid.UUID) *uuid.UUID

type companyMembershipLister interface {
	ListByCompany(ctx context.Context, companyID uuid.UUID) ([]tenantDomain.CompanyMembership, error)
}

type authUseCase struct {
	userRepo        userDomain.UserRepository
	companyRepo     companyDomain.CompanyRepository
	membershipRepo  tenantDomain.CompanyMembershipRepository
	rbacRepo        rbacDomain.RBACRepository
	resetTokenRepo  authDomain.PasswordResetTokenRepository
	notifier        notify.Notifier
	frontendBaseURL string
	jwtSecret       string
	jwtExpiry       time.Duration
	tenantResolver  TenantResolver
}

func (uc *authUseCase) SetTenantResolver(resolve TenantResolver) { uc.tenantResolver = resolve }

// sessionToken signs a user into a company, opening their usual business unit.
func (uc *authUseCase) sessionToken(ctx context.Context, user *userDomain.User, companyID *uuid.UUID) (string, error) {
	var tenantID *uuid.UUID
	if uc.tenantResolver != nil && companyID != nil {
		tenantID = uc.tenantResolver(ctx, *companyID, user.ID)
	}
	return utils.GenerateJWTWithTenant(user.ID, companyID, tenantID, user.Email, string(user.Role), utils.TokenTypeUser, uc.jwtSecret, uc.jwtExpiry)
}

func NewAuthUseCase(
	userRepo userDomain.UserRepository,
	companyRepo companyDomain.CompanyRepository,
	membershipRepo tenantDomain.CompanyMembershipRepository,
	rbacRepo rbacDomain.RBACRepository,
	resetTokenRepo authDomain.PasswordResetTokenRepository,
	notifier notify.Notifier,
	frontendBaseURL string,
	jwtSecret string,
	jwtExpiry time.Duration,
) AuthUseCase {
	return &authUseCase{
		userRepo:        userRepo,
		companyRepo:     companyRepo,
		membershipRepo:  membershipRepo,
		rbacRepo:        rbacRepo,
		resetTokenRepo:  resetTokenRepo,
		notifier:        notifier,
		frontendBaseURL: frontendBaseURL,
		jwtSecret:       jwtSecret,
		jwtExpiry:       jwtExpiry,
	}
}

func (uc *authUseCase) Register(ctx context.Context, dto RegisterDTO) (*TokenResponseDTO, error) {
	email := strings.ToLower(strings.TrimSpace(dto.Email))
	name := strings.TrimSpace(dto.Name)
	companyName := strings.TrimSpace(dto.CompanyName)
	companyCode := strings.ToUpper(strings.TrimSpace(dto.CompanyCode))

	validationErrors := make(map[string]string)
	if email == "" {
		validationErrors["email"] = "Email is required"
	}
	if name == "" {
		validationErrors["name"] = "Name is required"
	}
	if len(dto.Password) < 6 {
		validationErrors["password"] = "Password must be at least 6 characters"
	}
	if len(validationErrors) > 0 {
		return nil, apperrors.NewValidation(validationErrors)
	}

	// Check existing user
	existingUser, err := uc.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing email")
	}
	if existingUser != nil {
		return nil, apperrors.NewConflict("User with this email already exists")
	}

	var companyID *uuid.UUID

	// If company details provided, create company
	if companyName != "" && companyCode != "" {
		existingCompany, err := uc.companyRepo.GetByCode(ctx, companyCode)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check company code")
		}
		if existingCompany != nil {
			return nil, apperrors.NewConflict("Company with this code already exists")
		}

		newCompany := &companyDomain.Company{
			Code:     companyCode,
			Name:     companyName,
			Currency: "IDR",
			IsActive: true,
		}
		if err := uc.companyRepo.Create(ctx, newCompany); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to create company")
		}
		companyID = &newCompany.ID
	}

	// Hash password
	passwordHash, err := utils.HashPassword(dto.Password)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to hash password")
	}

	// First user registered with company is admin
	role := userDomain.RoleAdmin
	if companyID == nil {
		role = userDomain.RoleStaff
	}

	newUser := &userDomain.User{
		CompanyID:    companyID,
		Name:         name,
		Email:        email,
		PasswordHash: passwordHash,
		Role:         role,
		IsActive:     true,
	}

	if err := uc.userRepo.Create(ctx, newUser); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create user account")
	}

	if companyID != nil {
		membership := &tenantDomain.CompanyMembership{
			UserID:    newUser.ID,
			CompanyID: *companyID,
			Role:      string(role),
			Status:    tenantDomain.MembershipStatusActive,
		}
		if err := uc.membershipRepo.Create(ctx, membership); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to create company membership")
		}
	}

	// Generate JWT
	token, err := utils.GenerateJWT(
		newUser.ID,
		newUser.CompanyID,
		newUser.Email,
		string(newUser.Role),
		uc.jwtSecret,
		uc.jwtExpiry,
	)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate authentication token")
	}

	return &TokenResponseDTO{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int64(uc.jwtExpiry.Seconds()),
		User:        uc.enrichUserDTO(ctx, newUser),
		Company:     uc.loadCompanySummary(ctx, newUser.CompanyID),
	}, nil
}

func (uc *authUseCase) Login(ctx context.Context, dto LoginDTO) (*TokenResponseDTO, error) {
	email := strings.ToLower(strings.TrimSpace(dto.Email))

	if email == "" || dto.Password == "" {
		return nil, apperrors.NewBadRequest("Email and password are required")
	}

	user, err := uc.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to find user")
	}
	if user == nil {
		return nil, apperrors.NewUnauthorized("Invalid email or password")
	}

	if !user.IsActive {
		return nil, apperrors.NewForbidden("User account is inactive")
	}

	if !utils.CheckPasswordHash(dto.Password, user.PasswordHash) {
		return nil, apperrors.NewUnauthorized("Invalid email or password")
	}

	isFirstLogin, err := uc.userRepo.MarkHasLoggedIn(ctx, user.ID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update login status")
	}
	user.HasLoggedIn = true

	token, err := uc.sessionToken(ctx, user, user.CompanyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate authentication token")
	}

	return &TokenResponseDTO{
		AccessToken:    token,
		TokenType:      "Bearer",
		ExpiresIn:      int64(uc.jwtExpiry.Seconds()),
		User:           uc.enrichUserDTO(ctx, user),
		Company:        uc.loadCompanySummary(ctx, user.CompanyID),
		IsFirstLogin:   isFirstLogin,
		JobDescription: uc.resolveRoleJobDescription(ctx, user),
	}, nil
}

func (uc *authUseCase) enrichUserDTO(ctx context.Context, user *userDomain.User) userApp.UserResponseDTO {
	dto := userApp.ToUserResponse(user)
	if user == nil {
		return dto
	}
	roleIDs, err := uc.userRepo.GetRoleIDsByUserID(ctx, user.ID)
	if err != nil {
		return dto
	}
	if len(roleIDs) > 0 {
		dto.RoleIDs = roleIDs
		primary := roleIDs[0]
		dto.RoleID = &primary
		if uc.rbacRepo != nil {
			if roles, err := uc.rbacRepo.ListRolesByIDs(ctx, roleIDs); err == nil && len(roles) > 0 {
				namesByID := make(map[uuid.UUID]string, len(roles))
				for _, r := range roles {
					namesByID[r.ID] = r.Name
				}
				names := make([]string, 0, len(roleIDs))
				for _, id := range roleIDs {
					if n, ok := namesByID[id]; ok && n != "" {
						names = append(names, n)
					}
				}
				if len(names) > 0 {
					dto.RoleNames = names
					dto.RoleName = names[0]
				}
			}
		}
	}
	return dto
}

func (uc *authUseCase) resolveRoleJobDescription(ctx context.Context, user *userDomain.User) *RoleJobDescriptionDTO {
	if uc.rbacRepo == nil || user == nil {
		return nil
	}
	roleIDs, _ := uc.userRepo.GetRoleIDsByUserID(ctx, user.ID)
	if len(roleIDs) == 0 && user.RoleID != nil {
		roleIDs = []uuid.UUID{*user.RoleID}
	}
	if len(roleIDs) > 0 {
		roles, err := uc.rbacRepo.ListRolesByIDs(ctx, roleIDs)
		if err == nil && len(roles) > 0 {
			byID := make(map[uuid.UUID]rbacDomain.Role, len(roles))
			for _, r := range roles {
				byID[r.ID] = r
			}
			var parts []string
			var names []string
			var firstID uuid.UUID
			for _, id := range roleIDs {
				r, ok := byID[id]
				if !ok {
					continue
				}
				jd := strings.TrimSpace(r.JobDescription)
				if jd == "" {
					continue
				}
				if firstID == uuid.Nil {
					firstID = r.ID
				}
				names = append(names, r.Name)
				parts = append(parts, jd)
			}
			if len(parts) == 1 {
				return &RoleJobDescriptionDTO{
					RoleID:         firstID,
					RoleName:       names[0],
					JobDescription: parts[0],
				}
			}
			if len(parts) > 1 {
				combined := make([]string, 0, len(parts))
				for i := range parts {
					combined = append(combined, fmt.Sprintf("[%s]\n%s", names[i], parts[i]))
				}
				return &RoleJobDescriptionDTO{
					RoleID:         firstID,
					RoleName:       strings.Join(names, ", "),
					JobDescription: strings.Join(combined, "\n\n"),
				}
			}
		}
	}
	if user.CompanyID != nil {
		role, err := uc.rbacRepo.GetRoleByCompanyAndName(ctx, *user.CompanyID, string(user.Role))
		if err == nil && role != nil && strings.TrimSpace(role.JobDescription) != "" {
			return &RoleJobDescriptionDTO{
				RoleID:         role.ID,
				RoleName:       role.Name,
				JobDescription: role.JobDescription,
			}
		}
	}
	return nil
}

// loadCompanySummary fetches the company for a token response, mirroring the
// lookup GetMe already does - Register/Login/SwitchCompany all mint a JWT
// scoped to a company and must return that same company so the frontend
// never has to fall back to a stale or hardcoded value.
func (uc *authUseCase) loadCompanySummary(ctx context.Context, companyID *uuid.UUID) *CompanySummaryDTO {
	if companyID == nil {
		return nil
	}
	comp, err := uc.companyRepo.GetByID(ctx, *companyID)
	if err != nil || comp == nil {
		return nil
	}
	return &CompanySummaryDTO{
		ID:       comp.ID,
		Code:     comp.Code,
		Name:     comp.Name,
		Currency: comp.Currency,
	}
}

func (uc *authUseCase) GetMe(ctx context.Context, userID uuid.UUID) (*MeResponseDTO, error) {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve user profile")
	}
	if user == nil {
		return nil, apperrors.NewNotFound("User not found")
	}

	response := &MeResponseDTO{
		User:           uc.enrichUserDTO(ctx, user),
		JobDescription: uc.resolveRoleJobDescription(ctx, user),
	}

	if user.CompanyID != nil {
		comp, err := uc.companyRepo.GetByID(ctx, *user.CompanyID)
		if err == nil && comp != nil {
			response.Company = &CompanySummaryDTO{
				ID:       comp.ID,
				Code:     comp.Code,
				Name:     comp.Name,
				Currency: comp.Currency,
			}
		}
	}

	return response, nil
}

func pickAllowed(val, fallback string, allowed map[string]bool) string {
	v := strings.ToLower(strings.TrimSpace(val))
	if allowed[v] {
		return v
	}
	return fallback
}

func normalizeThemePreferences(dto UpdateThemePreferencesDTO) UpdateThemePreferencesDTO {
	showHub := true
	if dto.ShowDashboardHub != nil {
		showHub = *dto.ShowDashboardHub
	}
	return UpdateThemePreferencesDTO{
		ColorPreset: pickAllowed(dto.ColorPreset, "manna", map[string]bool{
			"manna": true, "ocean": true, "indigo": true, "violet": true,
			"rose": true, "amber": true, "teal": true, "slate": true,
		}),
		Appearance: pickAllowed(dto.Appearance, "light", map[string]bool{
			"light": true, "soft": true, "dark": true,
		}),
		SidebarStyle: pickAllowed(dto.SidebarStyle, "light", map[string]bool{
			"light": true, "tinted": true, "dark": true,
		}),
		NavViewMode: pickAllowed(dto.NavViewMode, "list", map[string]bool{
			"list": true, "tiles": true, "icons": true, "compact": true,
		}),
		LauncherViewMode: pickAllowed(dto.LauncherViewMode, "tiles", map[string]bool{
			"tiles": true, "icons": true, "list": true, "compact": true,
		}),
		Density: pickAllowed(dto.Density, "comfortable", map[string]bool{
			"comfortable": true, "compact": true, "spacious": true,
		}),
		Radius: pickAllowed(dto.Radius, "default", map[string]bool{
			"default": true, "sharp": true, "rounded": true,
		}),
		ShowDashboardHub: &showHub,
		BackgroundDim: pickAllowed(dto.BackgroundDim, "medium", map[string]bool{
			"soft": true, "medium": true, "clear": true,
		}),
	}
}

func (uc *authUseCase) UpdateThemePreferences(ctx context.Context, userID uuid.UUID, dto UpdateThemePreferencesDTO) (*UpdateThemePreferencesDTO, error) {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve user profile")
	}
	if user == nil {
		return nil, apperrors.NewNotFound("User not found")
	}
	normalized := normalizeThemePreferences(dto)
	raw, err := json.Marshal(normalized)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to encode theme preferences")
	}
	user.ThemePreferences = string(raw)
	if err := uc.userRepo.Update(ctx, user); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to save theme preferences")
	}
	return &normalized, nil
}

func (uc *authUseCase) ListCompanies(ctx context.Context, userID uuid.UUID) ([]CompanyMembershipDTO, error) {
	memberships, err := uc.membershipRepo.ListByUser(ctx, userID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list company memberships")
	}

	dtos := make([]CompanyMembershipDTO, 0, len(memberships))
	for _, m := range memberships {
		comp, err := uc.companyRepo.GetByID(ctx, m.CompanyID)
		if err != nil || comp == nil {
			continue
		}
		dtos = append(dtos, CompanyMembershipDTO{
			ID:   comp.ID,
			Code: comp.Code,
			Name: comp.Name,
			Role: m.Role,
		})
	}
	return dtos, nil
}

// SwitchCompany issues a new JWT with companyID as the active company claim.
// The company_id from the request is never trusted directly - membership is
// always verified server-side first ("jangan percaya company_id dari frontend").
func (uc *authUseCase) SwitchCompany(ctx context.Context, userID uuid.UUID, companyID uuid.UUID) (*TokenResponseDTO, error) {
	membership, err := uc.membershipRepo.GetByUserAndCompany(ctx, userID, companyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to verify company membership")
	}
	if membership == nil || membership.Status != tenantDomain.MembershipStatusActive {
		return nil, apperrors.NewForbidden("You are not a member of this company")
	}

	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load user")
	}
	if user == nil {
		return nil, apperrors.NewNotFound("User not found")
	}

	activeCompanyID := companyID
	token, err := uc.sessionToken(ctx, user, &activeCompanyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate authentication token")
	}

	return &TokenResponseDTO{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int64(uc.jwtExpiry.Seconds()),
		User:        uc.enrichUserDTO(ctx, user),
		Company:     uc.loadCompanySummary(ctx, &activeCompanyID),
	}, nil
}

// ForgotPassword always returns nil (a generic "if that email exists"
// response is what the handler sends either way) so the caller can never
// distinguish "no such account" from "email sent" - the classic user
// enumeration hole. Internal failures (DB, SMTP) are logged, not returned,
// for the same reason.
func (uc *authUseCase) ForgotPassword(ctx context.Context, dto ForgotPasswordDTO) error {
	email := strings.ToLower(strings.TrimSpace(dto.Email))
	if email == "" {
		return nil
	}

	user, err := uc.userRepo.GetByEmail(ctx, email)
	if err != nil {
		slog.Error("forgot-password: failed to look up user", "error", err)
		return nil
	}
	if user == nil || !user.IsActive {
		// Unknown or deactivated account: say nothing that would let a
		// caller distinguish this from "email sent".
		return nil
	}

	rawToken, err := generateResetToken()
	if err != nil {
		slog.Error("forgot-password: failed to generate token", "error", err)
		return nil
	}

	now := time.Now()

	// Invalidate any still-valid tokens from a previous request so tokens
	// can't pile up and only the newest link works. This also stands in for
	// proper per-email rate limiting, which this codebase has no existing
	// pattern for - see NOTE below.
	if err := uc.resetTokenRepo.InvalidateActiveForUser(ctx, user.ID, now); err != nil {
		slog.Error("forgot-password: failed to invalidate previous tokens", "error", err)
		return nil
	}

	resetToken := &authDomain.PasswordResetToken{
		UserID:    user.ID,
		TokenHash: hashResetToken(rawToken),
		ExpiresAt: now.Add(passwordResetTokenTTL),
	}
	if err := uc.resetTokenRepo.Create(ctx, resetToken); err != nil {
		slog.Error("forgot-password: failed to store token", "error", err)
		return nil
	}

	// NOTE: no rate limiting on this endpoint yet (no existing simple
	// rate-limit middleware/pattern found in this codebase to reuse -
	// building one from scratch was judged out of scope here). The
	// single-active-token invalidation above prevents unbounded token
	// pile-up, but does not stop repeated email sends; add real per-email/IP
	// rate limiting as a follow-up.

	resetLink := fmt.Sprintf("%s/reset-password?token=%s", strings.TrimRight(uc.frontendBaseURL, "/"), rawToken)
	subject := "Reset your ONE ERP password"
	body := fmt.Sprintf(
		`<p>Hi %s,</p><p>We received a request to reset your ONE ERP password. Click the link below to choose a new one:</p><p><a href="%s">%s</a></p><p>This link expires in 30 minutes. If you didn't request this, you can safely ignore this email.</p>`,
		user.Name, resetLink, resetLink,
	)
	if err := uc.notifier.SendEmail(ctx, user.Email, user.Name, subject, body); err != nil {
		slog.Error("forgot-password: failed to send reset email", "error", err)
	}

	return nil
}

func (uc *authUseCase) SetSignatureKey(ctx context.Context, userID uuid.UUID, key string) (*userApp.UserResponseDTO, error) {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve user")
	}
	if user == nil {
		return nil, apperrors.NewNotFound("User not found")
	}
	user.SignatureKey = strings.TrimSpace(key)
	if err := uc.userRepo.Update(ctx, user); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update signature")
	}
	dto := uc.enrichUserDTO(ctx, user)
	return &dto, nil
}

func (uc *authUseCase) GetSignatureKeyForViewer(ctx context.Context, viewerUserID uuid.UUID, viewerCompanyID *uuid.UUID, viewerIsConsultant bool, targetUserID uuid.UUID) (string, error) {
	target, err := uc.userRepo.GetByID(ctx, targetUserID)
	if err != nil {
		return "", apperrors.NewInternal(err, "Failed to retrieve user")
	}
	if target == nil {
		return "", apperrors.NewNotFound("User not found")
	}
	allowed := viewerUserID == targetUserID || viewerIsConsultant
	if !allowed && viewerCompanyID != nil && *viewerCompanyID != uuid.Nil {
		if target.CompanyID != nil && *target.CompanyID == *viewerCompanyID {
			allowed = true
		} else if uc.membershipRepo != nil {
			m, err := uc.membershipRepo.GetByUserAndCompany(ctx, targetUserID, *viewerCompanyID)
			if err != nil {
				return "", apperrors.NewInternal(err, "Failed to verify user membership")
			}
			if m != nil {
				allowed = true
			}
		}
	}
	if !allowed {
		return "", apperrors.NewForbidden("Anda tidak memiliki akses ke tanda tangan pengguna ini")
	}
	return target.SignatureKey, nil
}

func (uc *authUseCase) ListCompanySigners(ctx context.Context, companyID uuid.UUID) ([]CompanySignerDTO, error) {
	if companyID == uuid.Nil {
		return []CompanySignerDTO{}, nil
	}
	seen := make(map[uuid.UUID]bool)
	out := make([]CompanySignerDTO, 0)
	addUser := func(u *userDomain.User) {
		if u == nil || !u.IsActive || seen[u.ID] {
			return
		}
		seen[u.ID] = true
		out = append(out, CompanySignerDTO{
			ID:           u.ID,
			Name:         u.Name,
			Email:        u.Email,
			HasSignature: strings.TrimSpace(u.SignatureKey) != "",
		})
	}

	users, _, err := uc.userRepo.List(ctx, types.PaginationQuery{Page: 1, PerPage: 1000}, &companyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list company users")
	}
	for i := range users {
		addUser(&users[i])
	}

	if lister, ok := uc.membershipRepo.(companyMembershipLister); ok && uc.membershipRepo != nil {
		memberships, err := lister.ListByCompany(ctx, companyID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to list company memberships")
		}
		for _, m := range memberships {
			if seen[m.UserID] {
				continue
			}
			u, err := uc.userRepo.GetByID(ctx, m.UserID)
			if err != nil {
				continue
			}
			addUser(u)
		}
	}

	return out, nil
}

// ResetPassword redeems a single-use reset token. Every failure path
// (unknown token, expired, already used) returns the same generic
// unauthorized error so a caller cannot probe for which tokens exist.
func (uc *authUseCase) ResetPassword(ctx context.Context, dto ResetPasswordDTO) error {
	genericErr := apperrors.NewUnauthorized("Invalid or expired reset link")

	rawToken := strings.TrimSpace(dto.Token)
	if rawToken == "" {
		return genericErr
	}
	if len(dto.NewPassword) < 6 {
		return apperrors.NewValidation(map[string]string{"newPassword": "Password must be at least 6 characters"})
	}

	tokenHash := hashResetToken(rawToken)
	resetToken, err := uc.resetTokenRepo.GetByTokenHash(ctx, tokenHash)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to verify reset token")
	}
	if resetToken == nil || !resetToken.IsValid(time.Now()) {
		return genericErr
	}

	user, err := uc.userRepo.GetByID(ctx, resetToken.UserID)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to load user")
	}
	if user == nil || !user.IsActive {
		return genericErr
	}

	passwordHash, err := utils.HashPassword(dto.NewPassword)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to hash password")
	}
	user.PasswordHash = passwordHash
	if err := uc.userRepo.Update(ctx, user); err != nil {
		return apperrors.NewInternal(err, "Failed to update password")
	}

	now := time.Now()
	if err := uc.resetTokenRepo.MarkUsed(ctx, resetToken.ID, now); err != nil {
		slog.Error("reset-password: failed to mark token used", "error", err)
	}
	// Single-use, and also invalidate any other still-valid tokens for this
	// user (e.g. several forgot-password requests in a row).
	if err := uc.resetTokenRepo.InvalidateActiveForUser(ctx, user.ID, now); err != nil {
		slog.Error("reset-password: failed to invalidate other tokens", "error", err)
	}

	return nil
}

// ChangePassword lets a logged-in user replace their own password. Failures
// are validation errors, not 401: the session is still valid, and the
// frontend treats 401 as a reason to log out.
func (uc *authUseCase) ChangePassword(ctx context.Context, userID uuid.UUID, dto ChangePasswordDTO) error {
	invalid := func(field, msg string) error {
		return apperrors.NewValidation(map[string]string{field: msg}, msg)
	}
	if len(dto.NewPassword) < 6 {
		return invalid("newPassword", "Password baru minimal 6 karakter")
	}
	// bcrypt rejects anything longer than 72 bytes.
	if len(dto.NewPassword) > 72 {
		return invalid("newPassword", "Password baru maksimal 72 karakter")
	}

	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to load user")
	}
	if user == nil || !user.IsActive {
		return apperrors.NewNotFound("User not found")
	}
	if !utils.CheckPasswordHash(dto.CurrentPassword, user.PasswordHash) {
		return invalid("currentPassword", "Password lama salah")
	}
	if dto.NewPassword == dto.CurrentPassword {
		return invalid("newPassword", "Password baru harus berbeda dari password lama")
	}

	passwordHash, err := utils.HashPassword(dto.NewPassword)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to hash password")
	}
	user.PasswordHash = passwordHash
	if err := uc.userRepo.Update(ctx, user); err != nil {
		return apperrors.NewInternal(err, "Failed to update password")
	}

	// A forgot-password link requested earlier must not outlive the change.
	if err := uc.resetTokenRepo.InvalidateActiveForUser(ctx, user.ID, time.Now()); err != nil {
		slog.Error("change-password: failed to invalidate reset tokens", "error", err)
	}
	return nil
}

// generateResetToken returns a random, high-entropy raw token (32 bytes of
// crypto/rand, hex-encoded). Only its SHA-256 hash is ever persisted.
func generateResetToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// hashResetToken hashes a raw reset token with SHA-256. Unlike a user
// password, a reset token is already 256 bits of random entropy generated
// server-side (not a low-entropy secret a human chose), so a fast
// general-purpose hash is the appropriate comparison here - the same
// reasoning that makes bcrypt/argon2 unnecessary for API keys or session
// tokens, only for human-chosen passwords.
func hashResetToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}
