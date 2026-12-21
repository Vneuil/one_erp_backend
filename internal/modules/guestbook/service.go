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
	Name, WelcomeMessage, SuccessMessage string
	NotifyEmail                          *string // nil = leave unchanged
	IsActive, EnableCheckout             *bool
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
		WelcomeMessage: strings.TrimSpace(in.WelcomeMessage), SuccessMessage: strings.TrimSpace(in.SuccessMessage),
		NotifyEmail: notify}
	if v.WelcomeMessage == "" {
		v.WelcomeMessage = "Selamat datang! Silakan isi buku tamu berikut."
	}
	if v.SuccessMessage == "" {
		v.SuccessMessage = "Terima kasih, kedatangan Anda sudah tercatat."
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

// Submission is what a visitor sends to the public form.
type Submission struct {
	Name, Company, Phone, Email, Purpose, MeetWho, Notes string
	// Honeypot is a field real visitors never see; bots fill it in.
	Honeypot string
}

var phoneRe = regexp.MustCompile(`^[0-9+()\-\s]{6,30}$`)

func validate(in *Submission) error {
	in.Name, in.Company, in.Phone, in.Email = strings.TrimSpace(in.Name), strings.TrimSpace(in.Company), strings.TrimSpace(in.Phone), strings.TrimSpace(in.Email)
	in.Purpose, in.MeetWho, in.Notes = strings.TrimSpace(in.Purpose), strings.TrimSpace(in.MeetWho), strings.TrimSpace(in.Notes)
	if in.Name == "" {
		return apperrors.NewBadRequest("Nama wajib diisi")
	}
	if len(in.Name) > 255 || len(in.Company) > 255 || len(in.MeetWho) > 255 || len(in.Purpose) > 100 || len(in.Notes) > 2000 || len(in.Email) > 255 {
		return apperrors.NewBadRequest("Ada isian yang terlalu panjang")
	}
	if in.Phone == "" {
		return apperrors.NewBadRequest("Nomor telepon / WhatsApp wajib diisi")
	}
	if !phoneRe.MatchString(in.Phone) {
		return apperrors.NewBadRequest("Nomor telepon tidak valid")
	}
	if in.Email != "" {
		if _, err := mail.ParseAddress(in.Email); err != nil {
			return apperrors.NewBadRequest("Alamat email tidak valid")
		}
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
		return "", apperrors.NewNotFound("This guest book is not accepting entries")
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
	e := &Entry{BookID: book.ID, BookName: book.Name, Name: in.Name, Company: in.Company, Phone: in.Phone, Email: in.Email,
		Purpose: in.Purpose, MeetWho: in.MeetWho, Notes: in.Notes, VisitedAt: s.now(), CheckoutToken: token}
	if err := s.repo.createEntry(ctx, e); err != nil {
		return "", apperrors.NewInternal(err, "Failed to save your entry")
	}
	_ = s.repo.countEntry(ctx, book.ID)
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
