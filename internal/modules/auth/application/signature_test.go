package application

import (
	"context"
	"testing"
	"time"

	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type membershipMapRepo struct {
	items map[string]*tenantDomain.CompanyMembership
}

func (m *membershipMapRepo) Create(_ context.Context, cm *tenantDomain.CompanyMembership) error {
	if m.items == nil {
		m.items = make(map[string]*tenantDomain.CompanyMembership)
	}
	m.items[cm.UserID.String()+":"+cm.CompanyID.String()] = cm
	return nil
}

func (m *membershipMapRepo) GetByUserAndCompany(_ context.Context, userID, companyID uuid.UUID) (*tenantDomain.CompanyMembership, error) {
	if m.items == nil {
		return nil, nil
	}
	return m.items[userID.String()+":"+companyID.String()], nil
}

func (m *membershipMapRepo) ListByUser(_ context.Context, _ uuid.UUID) ([]tenantDomain.CompanyMembership, error) {
	return nil, nil
}

func (m *membershipMapRepo) ListByCompany(_ context.Context, companyID uuid.UUID) ([]tenantDomain.CompanyMembership, error) {
	out := make([]tenantDomain.CompanyMembership, 0)
	for _, cm := range m.items {
		if cm.CompanyID == companyID {
			out = append(out, *cm)
		}
	}
	return out, nil
}

func TestUserSignatureSetAndViewerAuthz(t *testing.T) {
	ctx := context.Background()
	compA := uuid.New()
	compB := uuid.New()
	ownerID := uuid.New()
	peerID := uuid.New()
	outsiderID := uuid.New()
	memberID := uuid.New()

	users := &stubUserRepo{
		users: map[uuid.UUID]*userDomain.User{
			ownerID: {
				BaseEntity: types.BaseEntity{ID: ownerID},
				CompanyID:  &compA,
				Name:       "Owner",
				Email:      "owner@a.test",
				Role:       userDomain.RoleManager,
				IsActive:   true,
			},
			peerID: {
				BaseEntity: types.BaseEntity{ID: peerID},
				CompanyID:  &compA,
				Name:       "Peer",
				Email:      "peer@a.test",
				Role:       userDomain.RoleStaff,
				IsActive:   true,
			},
			outsiderID: {
				BaseEntity: types.BaseEntity{ID: outsiderID},
				CompanyID:  &compB,
				Name:       "Outsider",
				Email:      "out@b.test",
				Role:       userDomain.RoleStaff,
				IsActive:   true,
			},
			memberID: {
				BaseEntity: types.BaseEntity{ID: memberID},
				CompanyID:  &compB,
				Name:       "MultiCompanyMember",
				Email:      "member@multi.test",
				Role:       userDomain.RoleStaff,
				IsActive:   true,
			},
		},
	}
	memberships := &membershipMapRepo{
		items: map[string]*tenantDomain.CompanyMembership{
			memberID.String() + ":" + compA.String(): {
				UserID:    memberID,
				CompanyID: compA,
				Role:      "manager",
			},
		},
	}

	uc := NewAuthUseCase(users, nil, memberships, nil, nil, nil, "http://localhost:3001", "secret", time.Hour)

	updated, err := uc.SetSignatureKey(ctx, ownerID, "user-assets/owner/signature/sig.png")
	if err != nil {
		t.Fatalf("SetSignatureKey failed: %v", err)
	}
	if updated.SignatureKey != "user-assets/owner/signature/sig.png" {
		t.Fatalf("expected signatureKey saved, got %q", updated.SignatureKey)
	}

	// Self viewer allowed
	key, err := uc.GetSignatureKeyForViewer(ctx, ownerID, &compA, false, ownerID)
	if err != nil || key != "user-assets/owner/signature/sig.png" {
		t.Fatalf("expected self view allowed, got key=%q err=%v", key, err)
	}

	// Same company peer allowed
	key, err = uc.GetSignatureKeyForViewer(ctx, peerID, &compA, false, ownerID)
	if err != nil || key != "user-assets/owner/signature/sig.png" {
		t.Fatalf("expected same-company peer view allowed, got key=%q err=%v", key, err)
	}

	// Consultant allowed across companies
	key, err = uc.GetSignatureKeyForViewer(ctx, outsiderID, &compB, true, ownerID)
	if err != nil || key != "user-assets/owner/signature/sig.png" {
		t.Fatalf("expected consultant view allowed, got key=%q err=%v", key, err)
	}

	// Cross-company outsider forbidden
	if _, err := uc.GetSignatureKeyForViewer(ctx, outsiderID, &compB, false, ownerID); err == nil {
		t.Fatal("expected cross-company viewer to be forbidden")
	}

	// Multi-company member viewing target belonging to compA via membership
	if _, err := uc.SetSignatureKey(ctx, memberID, "user-assets/member/signature/sig.png"); err != nil {
		t.Fatalf("SetSignatureKey member failed: %v", err)
	}
	key, err = uc.GetSignatureKeyForViewer(ctx, peerID, &compA, false, memberID)
	if err != nil || key != "user-assets/member/signature/sig.png" {
		t.Fatalf("expected same-company viewer via membership allowed, got key=%q err=%v", key, err)
	}

	// Delete signature clears key
	cleared, err := uc.SetSignatureKey(ctx, ownerID, "")
	if err != nil || cleared.SignatureKey != "" {
		t.Fatalf("expected cleared signatureKey, got %q err=%v", cleared.SignatureKey, err)
	}
}

func TestListCompanySigners(t *testing.T) {
	ctx := context.Background()
	compA := uuid.New()
	compB := uuid.New()
	activeSigned := uuid.New()
	activeUnsigned := uuid.New()
	inactiveSigned := uuid.New()
	memberSigned := uuid.New()
	outsiderSigned := uuid.New()

	users := &stubUserRepo{
		users: map[uuid.UUID]*userDomain.User{
			activeSigned: {
				BaseEntity:   types.BaseEntity{ID: activeSigned},
				CompanyID:    &compA,
				Name:         "Budi QC",
				Email:        "budi@a.test",
				IsActive:     true,
				SignatureKey: "user-assets/budi/signature/sig.png",
			},
			activeUnsigned: {
				BaseEntity: types.BaseEntity{ID: activeUnsigned},
				CompanyID:  &compA,
				Name:       "Siti QA",
				Email:      "siti@a.test",
				IsActive:   true,
			},
			inactiveSigned: {
				BaseEntity:   types.BaseEntity{ID: inactiveSigned},
				CompanyID:    &compA,
				Name:         "Old Staff",
				Email:        "old@a.test",
				IsActive:     false,
				SignatureKey: "user-assets/old/signature/sig.png",
			},
			memberSigned: {
				BaseEntity:   types.BaseEntity{ID: memberSigned},
				CompanyID:    &compB,
				Name:         "Multi QA",
				Email:        "multi@b.test",
				IsActive:     true,
				SignatureKey: "user-assets/multi/signature/sig.png",
			},
			outsiderSigned: {
				BaseEntity:   types.BaseEntity{ID: outsiderSigned},
				CompanyID:    &compB,
				Name:         "Outsider",
				Email:        "out@b.test",
				IsActive:     true,
				SignatureKey: "user-assets/out/signature/sig.png",
			},
		},
	}
	memberships := &membershipMapRepo{
		items: map[string]*tenantDomain.CompanyMembership{
			memberSigned.String() + ":" + compA.String(): {
				UserID:    memberSigned,
				CompanyID: compA,
				Role:      "manager",
			},
		},
	}

	uc := NewAuthUseCase(users, nil, memberships, nil, nil, nil, "http://localhost:3001", "secret", time.Hour)
	signers, err := uc.ListCompanySigners(ctx, compA)
	if err != nil {
		t.Fatalf("ListCompanySigners failed: %v", err)
	}
	got := make(map[uuid.UUID]bool, len(signers))
	for _, s := range signers {
		got[s.ID] = s.HasSignature
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 active signers in compA, got %d (%+v)", len(got), signers)
	}
	if !got[activeSigned] || got[activeUnsigned] || !got[memberSigned] {
		t.Fatalf("unexpected HasSignature flags: %+v", signers)
	}
	if _, exists := got[inactiveSigned]; exists {
		t.Fatalf("inactive user should not be included: %+v", signers)
	}
	if _, exists := got[outsiderSigned]; exists {
		t.Fatalf("outsider user should not be included: %+v", signers)
	}
}
