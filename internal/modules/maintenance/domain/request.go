// Package domain holds the maintenance records: repair requests (MNT-001-PMP)
// and the weekly room checklists (MNT-003-PAM).
package domain

import (
	"errors"
	"strings"

	"github.com/divinecoid/one-backend/internal/shared/types"
)

// Repair request statuses, in the order the paper form is filled in.
const (
	RequestSubmitted = "submitted" // diajukan oleh bagian pemohon
	RequestAccepted  = "accepted"  // diterima maintenance
	RequestRepaired  = "repaired"  // selesai diperbaiki, menunggu verifikasi SPV
	RequestVerified  = "verified"  // diverifikasi SPV produksi
)

const (
	RepairPreventive = "preventive"
	RepairBreakdown  = "breakdown"

	ServiceInternal = "internal"
	ServiceExternal = "external"
)

// Verification is the hand-back checklist printed on the form. A true value is a
// tick (sesuai), false is a cross.
type Verification struct {
	ToolsAccounted bool `json:"toolsAccounted"` // part & tools sesuai kondisi awal
	DamageFixed    bool `json:"damageFixed"`    // kerusakan sudah diperbaiki
	AreaClean      bool `json:"areaClean"`      // area rapih & bebas kontaminasi
	MachineClean   bool `json:"machineClean"`   // mesin/alat bersih
	NoOilSpill     bool `json:"noOilSpill"`     // tidak ada ceceran oli
}

func (v Verification) Passed() bool {
	return v.ToolsAccounted && v.DamageFixed && v.AreaClean && v.MachineClean && v.NoOilSpill
}

// Request is one "Permintaan Perbaikan Mesin Produksi" form.
type Request struct {
	types.BaseEntity
	DocumentNo   string `gorm:"type:varchar(50);uniqueIndex;not null" json:"documentNo"`
	RequestDate  string `gorm:"type:varchar(10);not null;index" json:"requestDate"`
	RequestTime  string `gorm:"type:varchar(5)" json:"requestTime"`
	MachineName  string `gorm:"type:varchar(150);not null" json:"machineName"`
	Location     string `gorm:"type:varchar(150);not null" json:"location"`
	MachineNo    string `gorm:"type:varchar(100)" json:"machineNo"`
	Department   string `gorm:"type:varchar(150);not null" json:"department"`
	RepairType   string `gorm:"type:varchar(20);not null" json:"repairType"`
	Problem      string `gorm:"type:text;not null" json:"problem"`
	Requester    string `gorm:"type:varchar(200);not null" json:"requester"`
	Status       string `gorm:"type:varchar(20);not null;index" json:"status"`
	ServiceType  string `gorm:"type:varchar(20)" json:"serviceType"`
	Target       string `gorm:"type:varchar(150)" json:"target"`
	Receiver     string `gorm:"type:varchar(200)" json:"receiver"`
	ReceivedDate string `gorm:"type:varchar(10)" json:"receivedDate"`
	ReceivedTime string `gorm:"type:varchar(5)" json:"receivedTime"`

	RepairDetail string `gorm:"type:text" json:"repairDetail"`
	RepairDate   string `gorm:"type:varchar(10)" json:"repairDate"`
	RepairTime   string `gorm:"type:varchar(5)" json:"repairTime"`
	RepairPlace  string `gorm:"type:varchar(150)" json:"repairPlace"`
	Engineer     string `gorm:"type:varchar(200)" json:"engineer"`

	Verification     Verification `gorm:"serializer:json;type:jsonb" json:"verification"`
	VerificationNote string       `gorm:"type:text" json:"verificationNote"`
	Verifier         string       `gorm:"type:varchar(200)" json:"verifier"`
	VerifiedDate     string       `gorm:"type:varchar(10)" json:"verifiedDate"`
}

func (Request) TableName() string { return "maintenance_requests" }

var (
	ErrNotSubmitted = errors.New("permintaan ini sudah diterima maintenance")
	ErrNotAccepted  = errors.New("perbaikan hanya bisa dicatat setelah permintaan diterima maintenance")
	ErrNotRepaired  = errors.New("verifikasi hanya bisa dilakukan setelah perbaikan selesai")
	ErrNoteRequired = errors.New("keterangan wajib diisi jika ada poin verifikasi yang tidak sesuai")
)

// Accept records that maintenance took the request and how it will be handled.
func (r *Request) Accept(serviceType, target, receiver, date, clock string) error {
	if r.Status != RequestSubmitted {
		return ErrNotSubmitted
	}
	if serviceType != ServiceInternal && serviceType != ServiceExternal {
		return errors.New("keputusan harus service internal atau service luar")
	}
	if strings.TrimSpace(receiver) == "" || date == "" {
		return errors.New("penerima dan tanggal terima wajib diisi")
	}
	r.ServiceType, r.Target, r.Receiver = serviceType, strings.TrimSpace(target), strings.TrimSpace(receiver)
	r.ReceivedDate, r.ReceivedTime = date, clock
	r.Status = RequestAccepted
	return nil
}

// Complete records the repair. A repair awaiting verification may be revised.
func (r *Request) Complete(detail, date, clock, place, engineer string) error {
	if r.Status != RequestAccepted && r.Status != RequestRepaired {
		return ErrNotAccepted
	}
	if strings.TrimSpace(detail) == "" || strings.TrimSpace(engineer) == "" || date == "" {
		return errors.New("detail perbaikan, tanggal, dan nama engineer wajib diisi")
	}
	r.RepairDetail, r.RepairDate, r.RepairTime = strings.TrimSpace(detail), date, clock
	r.RepairPlace, r.Engineer = strings.TrimSpace(place), strings.TrimSpace(engineer)
	r.Status = RequestRepaired
	return nil
}

// Verify closes the request when every point passes; otherwise it goes back to
// maintenance with the note explaining what is still wrong.
func (r *Request) Verify(v Verification, note, verifier, date string) error {
	if r.Status != RequestRepaired {
		return ErrNotRepaired
	}
	note = strings.TrimSpace(note)
	if !v.Passed() && note == "" {
		return ErrNoteRequired
	}
	r.Verification, r.VerificationNote = v, note
	r.Verifier, r.VerifiedDate = strings.TrimSpace(verifier), date
	if v.Passed() {
		r.Status = RequestVerified
	} else {
		r.Status = RequestAccepted
	}
	return nil
}
