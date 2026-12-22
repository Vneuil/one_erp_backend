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
	// Rules is the "Petunjuk dan Peraturan Memasuki Lingkungan" text shown to the visitor; empty means the default.
	Rules          string `gorm:"type:text" json:"rules"`   // Indonesian
	RulesEN        string `gorm:"type:text" json:"rulesEn"` // English
	EnableCheckout bool   `gorm:"not null;default:false" json:"enableCheckout"`
	IsActive       bool   `gorm:"not null;default:true" json:"isActive"`
	Entries        int    `gorm:"not null;default:0" json:"entries"`
}

func (Book) TableName() string { return "guestbook_books" }

// Entry is one visitor's check-in, mirroring the paper "Form Kedatangan Tamu (KTM)".
type Entry struct {
	types.BaseEntity
	TenantID *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	BookID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"bookId"`
	BookName string     `gorm:"type:varchar(255)" json:"bookName"`
	// Number is the running "No." of the paper form, per guest book.
	Number         int        `gorm:"not null;default:0" json:"number"`
	Name           string     `gorm:"type:varchar(255);not null" json:"name"`
	IDNumber       string     `gorm:"type:varchar(50)" json:"idNumber"` // No KTP/SIM
	Company        string     `gorm:"type:varchar(255)" json:"company"`
	MeetWho        string     `gorm:"type:varchar(255)" json:"meetWho"` // nama yang ingin dikunjungi
	Purpose        string     `gorm:"type:varchar(500)" json:"purpose"`
	Phone          string     `gorm:"type:varchar(30)" json:"phone"`
	Email          string     `gorm:"type:varchar(255)" json:"email,omitempty"`
	Notes          string     `gorm:"type:varchar(2000)" json:"notes"`
	HasAppointment bool       `gorm:"not null;default:false" json:"hasAppointment"`                // sudah ada janji / belum
	Approval       string     `gorm:"type:varchar(10);not null;default:'pending'" json:"approval"` // pending | approved | rejected
	ApprovedBy     string     `gorm:"type:varchar(255)" json:"approvedBy"`                         // persetujuan dari yang dikunjungi
	ApprovedAt     *time.Time `json:"approvedAt"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt"` // "Diketahui oleh tamu"
	VisitedAt      time.Time  `gorm:"not null;index" json:"visitedAt"`
	CheckedOutAt   *time.Time `json:"checkedOutAt"`
	CheckoutToken  string     `gorm:"type:varchar(64);index" json:"-"`
}

const (
	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
	ApprovalRejected = "rejected"
)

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

// DefaultRulesID / DefaultRulesEN are the house rules from the paper form, in
// both languages. A book's own Rules (Indonesian) / RulesEN override them.
const DefaultRulesID = `Setiap pengunjung wajib melapor ke Security sebelum dan setelah selesai kunjungan.
Tidak diperkenankan memotret selama berada di area perusahaan tanpa izin.
Jagalah kebersihan. Buanglah sampah pada tempatnya.
Dilarang merokok selain di Smoking Area.

Jika memasuki Area Produksi:
Harus didampingi oleh PIC/Staff perusahaan.
Harus menggunakan masker, harus mencuci tangan dengan sabun atau handsanitizer, suhu tubuh <38°C.
Menerapkan protocol kesehatan menjaga jarak, mencuci tangan, dan memakai masker.
Wajib menggunakan Alat Pelindung Diri (masker, hair net, jas lab) dan alat pelindung lain bila diperlukan, kecuali di area-area tertentu.
Dilarang untuk menggunakan aksesoris di area Produksi.
Dilarang memasuki area terbatas atau yang memerlukan ijin khusus.

Tanggap Darurat:
Bila terdengar perintah evakuasi, setiap personel wajib segera menuju titik berkumpul (assembly point) di lokasi yang ditentukan.
Bila Anda menemukan kecelakaan atau kebakaran, segera beritahu karyawan setempat.
Jagalah keselamatan diri Anda dan orang lain selama berada di area perusahaan.`

const DefaultRulesEN = `Every visitor must report to Security before and after the visit.
Photography is not allowed on the premises without permission.
Keep the premises clean and put litter in its place.
No smoking except in the Smoking Area.

If entering the Production Area:
Must be accompanied by a PIC/staff member.
Must wear a mask, wash hands with soap or hand sanitizer, body temperature <38°C.
Follow health protocols: keep distance, wash hands, wear a mask.
Personal protective equipment (mask, hair net, lab coat) and other protection must be worn where required, except in certain areas.
No accessories in the Production Area.
Do not enter restricted areas or areas requiring special permission.

Emergency Response:
On an evacuation order, every person must go immediately to the designated assembly point.
If you find an accident or fire, notify the nearest employee immediately.
Look after your own safety and that of others while on the premises.`
