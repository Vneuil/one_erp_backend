// Package guesthygiene is the digital "Higiene Tamu (HKT)" form (QC-024-HKT):
// before entering production areas a visitor scans a QR code, reads the hygiene
// rules, answers the health questions and signs a declaration, with no sign-in.
package guesthygiene

import (
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// Form is one QR entry point (e.g. the factory gate). Its key is what the
// printed QR code points at.
type Form struct {
	types.BaseEntity
	TenantID       *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Key            string     `gorm:"type:varchar(64);not null;uniqueIndex" json:"key"`
	Name           string     `gorm:"type:varchar(255);not null" json:"name"`
	WelcomeMessage string     `gorm:"type:varchar(500)" json:"welcomeMessage"`
	SuccessMessage string     `gorm:"type:varchar(500)" json:"successMessage"`
	NotifyEmail    string     `gorm:"type:varchar(100)" json:"notifyEmail"`
	// Rules / RulesEN are section 1 of the paper ("Perlu diketahui untuk memasuki ..."); empty means the default.
	Rules    string `gorm:"type:text" json:"rules"`   // Indonesian
	RulesEN  string `gorm:"type:text" json:"rulesEn"` // English
	IsActive bool   `gorm:"not null;default:true" json:"isActive"`
	Entries  int    `gorm:"not null;default:0" json:"entries"`
}

func (Form) TableName() string { return "guesthygiene_forms" }

// Entry is one visitor's completed hygiene declaration.
type Entry struct {
	types.BaseEntity
	TenantID *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	FormID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"formId"`
	FormName string     `gorm:"type:varchar(255)" json:"formName"`
	Number   int        `gorm:"not null;default:0" json:"number"`
	Name     string     `gorm:"type:varchar(255);not null" json:"name"` // Bapak/Ibu
	Company  string     `gorm:"type:varchar(255)" json:"company"`
	// Answers maps question key (q1..q7) to true for "Ya / Yes", false for "Tidak / No".
	Answers map[string]bool `gorm:"type:jsonb;serializer:json" json:"answers"`
	// HasRisk is true when any answer is "Yes", so staff can see it at a glance.
	HasRisk    bool      `gorm:"not null;default:false;index" json:"hasRisk"`
	DeclaredAt time.Time `gorm:"not null" json:"declaredAt"` // "Yang menyatakan, Pengunjung"
	// Signature is the visitor's hand-drawn signature as a PNG data URL.
	Signature  string     `gorm:"type:text" json:"signature"`
	VisitedAt  time.Time  `gorm:"not null;index" json:"visitedAt"`
	VerifiedBy string     `gorm:"type:varchar(255)" json:"verifiedBy"` // "Diverifikasi oleh Management"
	VerifiedAt *time.Time `json:"verifiedAt"`
}

func (Entry) TableName() string { return "guesthygiene_entries" }

// FormIndex maps a public key to its owning company (control-plane database):
// a public submission has no session, so the company must be found before its
// own database can be opened.
type FormIndex struct {
	types.BaseEntity
	FormKey   string     `gorm:"type:varchar(64);uniqueIndex;not null"`
	CompanyID uuid.UUID  `gorm:"type:uuid;not null;index"`
	TenantID  *uuid.UUID `gorm:"type:uuid"`
}

func (FormIndex) TableName() string { return "guesthygiene_form_index" }

// Question is one yes/no health statement from the paper form.
type Question struct {
	Key string `json:"key"`
	ID  string `json:"id"`
	EN  string `json:"en"`
}

// Questions are the seven statements of QC-024-HKT section 2.
var Questions = []Question{
	{"q1", "Apakah Anda memiliki riwayat asma?", "Do you have a history of asthma?"},
	{"q2", "Apakah Anda dalam kondisi flu, batuk?", "Do you currently have a cold, flu or cough?"},
	{"q3", "Apakah Anda memiliki penyakit kulit seperti bisul, bercak-bercak gatal?", "Do you have a skin condition such as boils or itchy patches?"},
	{"q4", "Apakah Anda memiliki alergi debu/serbuk?", "Do you have a dust/powder allergy?"},
	{"q5", "Apakah Anda menderita diare dalam 7 hari?", "Have you had diarrhea in the past 7 days?"},
	{"q6", "Apakah Anda menderita hepatitis?", "Do you have hepatitis?"},
	{"q7", "Apakah Anda menderita TBC?", "Do you have tuberculosis (TB)?"},
}

// DefaultRulesID / DefaultRulesEN are section 1 of the paper form. A form's own
// Rules / RulesEN override them.
const DefaultRulesID = `Untuk memasuki ruang barang jadi / repacking / bahan baku:

Semua Personil:
Memakai pakaian kerja dan perlengkapan kerja seperti masker, sarung tangan, tutup kepala, alas kaki. Perlunya mencuci tangan sebelum bekerja (untuk keperluan tersebut, kami telah menyediakan loker).
Pengunjung tidak diperkenankan merokok di area pabrik.
Pengunjung dilarang membawa barang lain kecuali yang diperkenankan.
Pengunjung dilarang ikut menangani produksi kecuali diperkenankan.
Pengunjung dilarang mengeluarkan sesuatu dari hidung, bersin, dan meludah di area pabrik.
Pengunjung tidak diperkenankan memakai parfum yang menyengat di area pabrik.
Pengunjung wajib mencuci tangan sebelum masuk ke area produksi, khususnya setelah keluar dari toilet.
Pengunjung tidak diperkenankan menggunakan aksesoris seperti anting, cincin, jam tangan, kuku palsu di area produksi.
Pengunjung dilarang membawa alat komunikasi ke dalam ruang produksi kecuali jika diperlukan dan atas izin pihak perusahaan.

Personil yang sakit dan mempunyai luka terbuka tidak diperkenankan bekerja dalam proses repacking / bersentuhan langsung dengan produk (untuk keperluan tersebut, kami telah menyediakan penutup luka/plester).`

const DefaultRulesEN = `For entering the finished goods / repacking / raw material rooms:

All personnel:
Wear work clothes and work equipment such as a mask, gloves, head cover and footwear. Wash hands before working (lockers are provided for this purpose).
Visitors may not smoke in the factory area.
Visitors may not bring other items except those permitted.
Visitors may not take part in production unless permitted.
Visitors may not blow their nose, sneeze or spit in the factory area.
Visitors may not wear strong perfume in the factory area.
Visitors must wash their hands before entering the production area, especially after using the toilet.
Visitors may not wear accessories such as earrings, rings, watches or false nails in the production area.
Visitors may not bring communication devices into the production room unless necessary and with the company's permission.

Personnel who are sick or have open wounds may not work in the repacking process / come into direct contact with the product (wound dressings/plasters are provided for this purpose).`
