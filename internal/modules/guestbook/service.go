package guestbook

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/mail"
	"regexp"
	"strings"
	"time"

	hropsdomain "github.com/divinecoid/one-backend/internal/modules/hrops/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type service struct {
	repo *repository
	reg  *registry
	now  func() time.Time
}

func newKey() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

type BookInput struct {
	Name, WelcomeMessage, SuccessMessage, Rules, RulesEN string
	NotifyEmail                                          *string // nil = leave unchanged
	IsActive, EnableCheckout                             *bool
}

func (s *service) createBook(ctx context.Context, companyID uuid.UUID, tenantID *uuid.UUID, in BookInput) (*Book, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 255 {
		return nil, apperrors.NewBadRequest("name is required (max 255 characters)")
	}
	notify := ""
	if in.NotifyEmail != nil {
		notify = strings.TrimSpace(*in.NotifyEmail)
	}
	if err := validateNotifyEmail(notify); err != nil {
		return nil, err
	}
	key, err := newKey()
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate key")
	}
	v := &Book{Key: key, Name: name, IsActive: true, EnableCheckout: in.EnableCheckout != nil && *in.EnableCheckout,
		WelcomeMessage: strings.TrimSpace(in.WelcomeMessage), SuccessMessage: strings.TrimSpace(in.SuccessMessage), Rules: strings.TrimSpace(in.Rules), RulesEN: strings.TrimSpace(in.RulesEN),
		NotifyEmail: notify}
	if v.WelcomeMessage == "" {
		v.WelcomeMessage = "Welcome! Please fill in the guest book. / Selamat datang! Silakan isi buku tamu berikut."
	}
	if v.SuccessMessage == "" {
		v.SuccessMessage = "Thank you, your visit has been recorded. / Terima kasih, kedatangan Anda sudah tercatat."
	}
	if err := s.repo.createBook(ctx, v); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to save guest book")
	}
	if err := s.reg.upsert(ctx, key, companyID, tenantID); err != nil {
		_ = s.repo.deleteBook(ctx, v.ID)
		return nil, apperrors.NewInternal(err, "Failed to register guest book")
	}
	return v, nil
}

func validateNotifyEmail(e string) error {
	e = strings.TrimSpace(e)
	if e == "" {
		return nil
	}
	if _, err := mail.ParseAddress(e); err != nil {
		return apperrors.NewBadRequest("notifyEmail is not a valid email address")
	}
	return nil
}

func (s *service) updateBook(ctx context.Context, id uuid.UUID, in BookInput) (*Book, error) {
	v, err := s.repo.getBook(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load guest book")
	}
	if v == nil {
		return nil, apperrors.NewNotFound("Guest book not found")
	}
	if n := strings.TrimSpace(in.Name); n != "" {
		v.Name = n
	}
	if in.NotifyEmail != nil {
		if err := validateNotifyEmail(*in.NotifyEmail); err != nil {
			return nil, err
		}
		v.NotifyEmail = strings.TrimSpace(*in.NotifyEmail)
	}
	if m := strings.TrimSpace(in.WelcomeMessage); m != "" {
		v.WelcomeMessage = m
	}
	if m := strings.TrimSpace(in.SuccessMessage); m != "" {
		v.SuccessMessage = m
	}
	if in.IsActive != nil {
		v.IsActive = *in.IsActive
	}
	if r := strings.TrimSpace(in.Rules); r != "" {
		v.Rules = r
	}
	if r := strings.TrimSpace(in.RulesEN); r != "" {
		v.RulesEN = r
	}
	if in.EnableCheckout != nil {
		v.EnableCheckout = *in.EnableCheckout
	}
	if err := s.repo.saveBook(ctx, v); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update guest book")
	}
	return v, nil
}

func (s *service) deleteBook(ctx context.Context, id uuid.UUID) error {
	v, err := s.repo.getBook(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to load guest book")
	}
	if v == nil {
		return apperrors.NewNotFound("Guest book not found")
	}
	// Unregister first: once the key is gone the public form stops accepting entries.
	if err := s.reg.delete(ctx, v.Key); err != nil {
		return apperrors.NewInternal(err, "Failed to unregister guest book")
	}
	if err := s.repo.deleteBook(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete guest book")
	}
	return nil
}

// Submission is what a visitor sends to the public form (the paper KTM form).
type Submission struct {
	Name, IDNumber, Company, MeetWho, Purpose, Phone, Email, Notes string
	HasAppointment, Acknowledged                                   bool
	// Honeypot is a field real visitors never see; bots fill it in.
	Honeypot string
}

var phoneRe = regexp.MustCompile(`^[0-9+()\-\s]{6,30}$`)

var idRe = regexp.MustCompile(`^[0-9A-Za-z./\- ]{5,50}$`)

func validate(in *Submission) error {
	in.Name, in.IDNumber, in.Company = strings.TrimSpace(in.Name), strings.TrimSpace(in.IDNumber), strings.TrimSpace(in.Company)
	in.MeetWho, in.Purpose = strings.TrimSpace(in.MeetWho), strings.TrimSpace(in.Purpose)
	in.Phone, in.Email, in.Notes = strings.TrimSpace(in.Phone), strings.TrimSpace(in.Email), strings.TrimSpace(in.Notes)
	switch {
	case in.Name == "":
		return apperrors.NewBadRequest("Visitor name is required / Nama pengunjung wajib diisi")
	case in.Phone == "":
		return apperrors.NewBadRequest("Phone number is required / No. Telepon wajib diisi")
	case !phoneRe.MatchString(in.Phone):
		return apperrors.NewBadRequest("Invalid phone number / Nomor telepon tidak valid")
	case in.Email != "":
		if _, err := mail.ParseAddress(in.Email); err != nil {
			return apperrors.NewBadRequest("Invalid email address / Alamat email tidak valid")
		}
	}
	switch {
	case len(in.Name) > 255 || len(in.Company) > 255 || len(in.Email) > 255 || len(in.MeetWho) > 255 || len(in.Purpose) > 500:
		return apperrors.NewBadRequest("A field is too long / Ada isian yang terlalu panjang")
	case len(in.Notes) > 2000:
		return apperrors.NewBadRequest("Notes are too long / Catatan terlalu panjang")
	case in.IDNumber != "" && !idRe.MatchString(in.IDNumber):
		return apperrors.NewBadRequest("Invalid ID number / No KTP/SIM tidak valid")
	case !in.Acknowledged:
		return apperrors.NewBadRequest("You must acknowledge the rules first / Anda harus menyetujui petunjuk dan peraturan terlebih dahulu")
	}
	return nil
}

// accept stores one visit. A filled honeypot is silently accepted and dropped,
// so bots get no signal that they were detected.
func (s *service) accept(ctx context.Context, book *Book, in Submission) (string, error) {
	if strings.TrimSpace(in.Honeypot) != "" {
		return "", nil
	}
	if !book.IsActive {
		return "", apperrors.NewNotFound("This guest book is not accepting entries / Buku tamu ini tidak menerima isian")
	}
	if err := validate(&in); err != nil {
		return "", err
	}
	token := ""
	if book.EnableCheckout {
		t, err := newKey()
		if err != nil {
			return "", apperrors.NewInternal(err, "Failed to create check-out token")
		}
		token = t
	}
	now := s.now()
	e := &Entry{BookID: book.ID, BookName: book.Name, Name: in.Name, IDNumber: in.IDNumber, Company: in.Company, MeetWho: in.MeetWho,
		Purpose: in.Purpose, Phone: in.Phone, Email: in.Email, Notes: in.Notes, HasAppointment: in.HasAppointment, Approval: ApprovalPending, AcknowledgedAt: &now, VisitedAt: now, CheckoutToken: token}
	if err := s.repo.createEntry(ctx, e); err != nil {
		return "", apperrors.NewInternal(err, "Failed to save your entry")
	}
	if book.NotifyEmail != "" {
		who := in.Name
		if in.Company != "" {
			who += " (" + in.Company + ")"
		}
		if in.MeetWho != "" {
			who += " ingin bertemu " + in.MeetWho
		}
		_ = s.repo.db.WithContext(ctx).Create(&hropsdomain.Notification{RecipientEmail: book.NotifyEmail,
			Title: "Tamu baru: " + book.Name, Body: who, Link: "/guestbook"}).Error
	}
	return token, nil
}

// decide records the visited person's approval ("Disetujui / Tidak setuju ditemui").
func (s *service) decide(ctx context.Context, id uuid.UUID, decision, approver string) error {
	approver = strings.TrimSpace(approver)
	if decision != ApprovalApproved && decision != ApprovalRejected && decision != ApprovalPending {
		return apperrors.NewBadRequest("decision must be approved, rejected or pending")
	}
	if len(approver) > 255 {
		return apperrors.NewBadRequest("approver is too long")
	}
	e, err := s.repo.getEntry(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to load guest entry")
	}
	if e == nil {
		return apperrors.NewNotFound("Guest entry not found")
	}
	var at any
	if decision != ApprovalPending {
		at = s.now()
	} else {
		approver = ""
	}
	if err := s.repo.db.WithContext(ctx).Model(&Entry{}).Where("id = ?", id).Updates(map[string]any{"approval": decision, "approved_by": approver, "approved_at": at}).Error; err != nil {
		return apperrors.NewInternal(err, "Failed to save approval")
	}
	return nil
}

// checkout marks a guest as left. Idempotent: the first check-out time wins.
func (s *service) checkout(ctx context.Context, id uuid.UUID) error {
	e, err := s.repo.getEntry(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to load guest entry")
	}
	if e == nil {
		return apperrors.NewNotFound("Guest entry not found")
	}
	return s.markOut(ctx, e)
}

// checkoutByToken is the visitor's own check-out; the token is only handed out when the book enables it.
func (s *service) checkoutByToken(ctx context.Context, book *Book, token string) error {
	if !book.EnableCheckout || token == "" {
		return apperrors.NewNotFound("Check-out is not available")
	}
	e, err := s.repo.getEntryByToken(ctx, book.ID, token)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to load guest entry")
	}
	if e == nil {
		return apperrors.NewNotFound("Check-out is not available")
	}
	return s.markOut(ctx, e)
}

func (s *service) markOut(ctx context.Context, e *Entry) error {
	if e.CheckedOutAt != nil {
		return nil
	}
	now := s.now()
	e.CheckedOutAt = &now
	if err := s.repo.db.WithContext(ctx).Model(&Entry{}).Where("id = ?", e.ID).Update("checked_out_at", now).Error; err != nil {
		return apperrors.NewInternal(err, "Failed to check out")
	}
	return nil
}
