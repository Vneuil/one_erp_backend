package domain

import "github.com/divinecoid/one-backend/internal/shared/types"

const (
	ChecklistOpen    = "open"
	ChecklistChecked = "checked" // diperiksa Supervisor Produksi
)

// Point is one row of a checklist: what to inspect and the expected condition.
type Point struct {
	Key       string `json:"key"`
	Group     string `json:"group"`
	Name      string `json:"name"`
	Condition string `json:"condition"`
}

// Template is one printed PAM form (one per room).
type Template struct {
	Code     string  `json:"code"`
	Room     string  `json:"room"`
	Revision string  `json:"revision"`
	Points   []Point `json:"points"`
}

// Cell is one week's answer for a point: ticked, or the treatment given when the
// condition was not met.
type Cell struct {
	OK   bool   `json:"ok"`
	Note string `json:"note,omitempty"`
}

// Week is one of the form's four columns.
type Week struct {
	Date      string          `json:"date"`
	Performer string          `json:"performer"`
	Cells     map[string]Cell `json:"cells"`
}

// Checklist is one room's sheet for one month. Points are copied from the
// template so a later form revision does not change sheets already filled in.
type Checklist struct {
	types.BaseEntity
	DocumentNo   string  `gorm:"type:varchar(50);uniqueIndex;not null" json:"documentNo"`
	TemplateCode string  `gorm:"type:varchar(20);not null;index:idx_maintenance_checklist_period" json:"templateCode"`
	Period       string  `gorm:"type:varchar(7);not null;index:idx_maintenance_checklist_period" json:"period"` // YYYY-MM
	Room         string  `gorm:"type:varchar(100);not null" json:"room"`
	Revision     string  `gorm:"type:varchar(10)" json:"revision"`
	PIC          string  `gorm:"type:varchar(200)" json:"pic"`
	Points       []Point `gorm:"serializer:json;type:jsonb" json:"points"`
	Weeks        []Week  `gorm:"serializer:json;type:jsonb" json:"weeks"`
	Notes        string  `gorm:"type:text" json:"notes"`
	Status       string  `gorm:"type:varchar(20);not null" json:"status"`
	Supervisor   string  `gorm:"type:varchar(200)" json:"supervisor"`
	CheckedDate  string  `gorm:"type:varchar(10)" json:"checkedDate"`
}

func (Checklist) TableName() string { return "maintenance_checklists" }

const WeeksPerSheet = 4
