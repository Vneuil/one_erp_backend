// Package guestbook is a digital guest book: visitors scan a QR code, fill a
// public form (no sign-in) and the entry lands in the company's guest list.
package guestbook

import (
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// Book is one QR entry point (a reception desk, a gate, an event). Its key is
// what the printed QR code points at.
type Book struct {
	types.BaseEntity
	TenantID       *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Key            string     `gorm:"type:varchar(64);not null;uniqueIndex" json:"key"`
	Name           string     `gorm:"type:varchar(255);not null" json:"name"`
	WelcomeMessage string     `gorm:"type:varchar(500)" json:"welcomeMessage"`
	SuccessMessage string     `gorm:"type:varchar(500)" json:"successMessage"`
	NotifyEmail    string     `gorm:"type:varchar(100)" json:"notifyEmail"`
	// EnableCheckout lets visitors check themselves out; it is optional, and staff can always check a guest out.
	EnableCheckout bool `gorm:"not null;default:false" json:"enableCheckout"`
	IsActive       bool `gorm:"not null;default:true" json:"isActive"`
	Entries        int  `gorm:"not null;default:0" json:"entries"`
}

func (Book) TableName() string { return "guestbook_books" }

// Entry is one visitor's check-in.
type Entry struct {
	types.BaseEntity
	TenantID      *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	BookID        uuid.UUID  `gorm:"type:uuid;not null;index" json:"bookId"`
	BookName      string     `gorm:"type:varchar(255)" json:"bookName"`
	Name          string     `gorm:"type:varchar(255);not null" json:"name"`
	Company       string     `gorm:"type:varchar(255)" json:"company"`
	Phone         string     `gorm:"type:varchar(30)" json:"phone"`
	Email         string     `gorm:"type:varchar(255)" json:"email"`
	Purpose       string     `gorm:"type:varchar(100)" json:"purpose"`
	MeetWho       string     `gorm:"type:varchar(255)" json:"meetWho"`
	Notes         string     `gorm:"type:varchar(2000)" json:"notes"`
	VisitedAt     time.Time  `gorm:"not null;index" json:"visitedAt"`
	CheckedOutAt  *time.Time `json:"checkedOutAt"`
	CheckoutToken string     `gorm:"type:varchar(64);index" json:"-"`
}

func (Entry) TableName() string { return "guestbook_entries" }

// BookIndex maps a public key to its owning company. It lives in the
// control-plane database: a public submission has no session, so the company
// must be found before its own database can be opened.
type BookIndex struct {
	types.BaseEntity
	BookKey   string     `gorm:"type:varchar(64);uniqueIndex;not null"`
	CompanyID uuid.UUID  `gorm:"type:uuid;not null;index"`
	TenantID  *uuid.UUID `gorm:"type:uuid"`
}

func (BookIndex) TableName() string { return "guestbook_book_index" }
