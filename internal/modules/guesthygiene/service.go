package guesthygiene

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net/mail"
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

// FormInput: nil pointers / empty strings leave the stored value unchanged.
type FormInput struct {
	Name, WelcomeMessage, SuccessMessage, Rules, RulesEN string
	NotifyEmail                                          *string
	IsActive                                             *bool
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

func (s *service) createForm(ctx context.Context, companyID uuid.UUID, tenantID *uuid.UUID, in FormInput) (*Form, error) {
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
	v := &Form{Key: key, Name: name, IsActive: true, NotifyEmail: notify,
		WelcomeMessage: strings.TrimSpace(in.WelcomeMessage), SuccessMessage: strings.TrimSpace(in.SuccessMessage),
		Rules: strings.TrimSpace(in.Rules), RulesEN: strings.TrimSpace(in.RulesEN)}
	if v.WelcomeMessage == "" {
		v.WelcomeMessage = "Please complete this hygiene declaration before entering the production area. / Mohon lengkapi pernyataan higiene ini sebelum memasuki area produksi."
	}
	if v.SuccessMessage == "" {
		v.SuccessMessage = "Thank you, your hygiene declaration has been recorded. / Terima kasih, pernyataan higiene Anda sudah tercatat."
	}
	if err := s.repo.createForm(ctx, v); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to save form")
	}
	if err := s.reg.upsert(ctx, key, companyID, tenantID); err != nil {
		_ = s.repo.deleteForm(ctx, v.ID)
		return nil, apperrors.NewInternal(err, "Failed to register form")
	}
	return v, nil
}

func (s *service) updateForm(ctx context.Context, id uuid.UUID, in FormInput) (*Form, error) {
	v, err := s.repo.getForm(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load form")
	}
	if v == nil {
		return nil, apperrors.NewNotFound("Form not found")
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
	if r := strings.TrimSpace(in.Rules); r != "" {
		v.Rules = r
	}
	if r := strings.TrimSpace(in.RulesEN); r != "" {
		v.RulesEN = r
	}
	if in.IsActive != nil {
		v.IsActive = *in.IsActive
	}
	if err := s.repo.saveForm(ctx, v); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update form")
	}
	return v, nil
}

func (s *service) deleteForm(ctx context.Context, id uuid.UUID) error {
	v, err := s.repo.getForm(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to load form")
	}
	if v == nil {
		return apperrors.NewNotFound("Form not found")
	}
	// Unregister first: once the key is gone the public form stops accepting entries.
	if err := s.reg.delete(ctx, v.Key); err != nil {
		return apperrors.NewInternal(err, "Failed to unregister form")
	}
	if err := s.repo.deleteForm(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete form")
	}
	return nil
}

// Submission is what a visitor sends to the public form.
type Submission struct {
	Name, Company string
	Answers       map[string]bool
	Declared      bool
	Signature     string // PNG data URL drawn by the visitor
	// Honeypot is a field real visitors never see; bots fill it in.
	Honeypot string
}

func validate(in *Submission) error {
	in.Name, in.Company = strings.TrimSpace(in.Name), strings.TrimSpace(in.Company)
	switch {
	case in.Name == "":
		return apperrors.NewBadRequest("Name is required / Nama wajib diisi")
	case len(in.Name) > 255 || len(in.Company) > 255:
		return apperrors.NewBadRequest("A field is too long / Ada isian yang terlalu panjang")
	}
	for _, q := range Questions {
		if _, ok := in.Answers[q.Key]; !ok {
			return apperrors.NewBadRequest("Please answer every question / Mohon jawab semua pertanyaan")
		}
	}
	if err := validateSignature(in.Signature); err != nil {
		return err
	}
	if !in.Declared {
		return apperrors.NewBadRequest("You must confirm the declaration / Anda harus menyetujui pernyataan")
	}
	return nil
}

// accept stores one declaration. A filled honeypot is silently accepted and
// dropped, so bots get no signal that they were detected.
func (s *service) accept(ctx context.Context, f *Form, in Submission) error {
	if strings.TrimSpace(in.Honeypot) != "" {
		return nil
	}
	if !f.IsActive {
		return apperrors.NewNotFound("This form is not accepting entries / Formulir ini tidak menerima isian")
	}
	if err := validate(&in); err != nil {
		return err
	}
	answers := make(map[string]bool, len(Questions))
	risk := false
	for _, q := range Questions { // keep only the known keys
		answers[q.Key] = in.Answers[q.Key]
		risk = risk || answers[q.Key]
	}
	now := s.now()
	e := &Entry{FormID: f.ID, FormName: f.Name, Name: in.Name, Company: in.Company, Answers: answers, Signature: in.Signature, HasRisk: risk, DeclaredAt: now, VisitedAt: now}
	if err := s.repo.createEntry(ctx, e); err != nil {
		return apperrors.NewInternal(err, "Failed to save your declaration")
	}
	if f.NotifyEmail != "" {
		title, body := "Higiene tamu: "+f.Name, in.Name
		if risk {
			title, body = "Higiene tamu PERLU PERHATIAN: "+f.Name, in.Name+" menjawab \"Ya\" pada pertanyaan kesehatan"
		}
		_ = s.repo.db.WithContext(ctx).Create(&hropsdomain.Notification{RecipientEmail: f.NotifyEmail, Title: title, Body: body, Link: "/guesthygiene"}).Error
	}
	return nil
}

// verify records management's verification ("Diverifikasi oleh").
func (s *service) verify(ctx context.Context, id uuid.UUID, verified bool, by string) error {
	by = strings.TrimSpace(by)
	if len(by) > 255 {
		return apperrors.NewBadRequest("verifier is too long")
	}
	e, err := s.repo.getEntry(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to load entry")
	}
	if e == nil {
		return apperrors.NewNotFound("Entry not found")
	}
	var at any
	if verified {
		at = s.now()
	} else {
		by = ""
	}
	if err := s.repo.db.WithContext(ctx).Model(&Entry{}).Where("id = ?", id).Updates(map[string]any{"verified_by": by, "verified_at": at}).Error; err != nil {
		return apperrors.NewInternal(err, "Failed to save verification")
	}
	return nil
}

const (
	signaturePrefix = "data:image/png;base64,"
	maxSignatureLen = 300_000 // characters of the data URL; a drawn signature is a few KB
)

var pngMagic = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}

// validateSignature accepts only a reasonably sized, real PNG, so the field
// cannot be used to store arbitrary content.
func validateSignature(sig string) error {
	if sig == "" {
		return apperrors.NewBadRequest("Signature is required / Tanda tangan wajib diisi")
	}
	if !strings.HasPrefix(sig, signaturePrefix) || len(sig) > maxSignatureLen {
		return apperrors.NewBadRequest("Invalid signature / Tanda tangan tidak valid")
	}
	raw, err := base64.StdEncoding.DecodeString(sig[len(signaturePrefix):])
	if err != nil || len(raw) < len(pngMagic) || !bytes.Equal(raw[:len(pngMagic)], pngMagic) {
		return apperrors.NewBadRequest("Invalid signature / Tanda tangan tidak valid")
	}
	return nil
}
