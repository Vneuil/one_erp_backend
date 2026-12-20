package application

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	"github.com/google/uuid"
)

type ActivityLogResponseDTO struct {
	ID            uuid.UUID           `json:"id"`
	UserEmail     string              `json:"userEmail"`
	UserName      string              `json:"userName,omitempty"`
	Method        string              `json:"method"`
	Path          string              `json:"path"`
	Module        string              `json:"module"`
	StatusCode    int                 `json:"statusCode"`
	IPAddress     string              `json:"ipAddress,omitempty"`
	Action        string              `json:"action"`
	EntityTable   string              `json:"entityTable,omitempty"`
	EntityID      string              `json:"entityId,omitempty"`
	EntityLabel   string              `json:"entityLabel,omitempty"`
	Summary       string              `json:"summary,omitempty"`
	Changes       []audit.FieldChange `json:"changes,omitempty"`
	ChangedCount  int                 `json:"changedCount"`
	NotifiedCount int                 `json:"notifiedCount"`
	CreatedAt     time.Time           `json:"createdAt"`
}

type ActivityLogDetailDTO struct {
	ActivityLogResponseDTO
	BeforeData map[string]any `json:"beforeData,omitempty"`
	AfterData  map[string]any `json:"afterData,omitempty"`
}

type NotificationRuleDTO struct {
	ID             uuid.UUID `json:"id"`
	Module         string    `json:"module"`
	IsEnabled      bool      `json:"isEnabled"`
	NotifyCreate   bool      `json:"notifyCreate"`
	NotifyUpdate   bool      `json:"notifyUpdate"`
	NotifyDelete   bool      `json:"notifyDelete"`
	TargetRoles    []string  `json:"targetRoles"`
	TargetEmails   []string  `json:"targetEmails"`
	ExcludeSelf    bool      `json:"excludeSelf"`
	UpdatedByEmail string    `json:"updatedByEmail,omitempty"`
	UpdatedAt      time.Time `json:"updatedAt,omitempty"`
}

type UpsertNotificationRuleDTO struct {
	Module       string   `json:"module"`
	IsEnabled    bool     `json:"isEnabled"`
	NotifyCreate bool     `json:"notifyCreate"`
	NotifyUpdate bool     `json:"notifyUpdate"`
	NotifyDelete bool     `json:"notifyDelete"`
	TargetRoles  []string `json:"targetRoles"`
	TargetEmails []string `json:"targetEmails"`
	ExcludeSelf  bool     `json:"excludeSelf"`
}

type NotificationRulesResponseDTO struct {
	Rules            []NotificationRuleDTO `json:"rules"`
	AvailableRoles   []string              `json:"availableRoles"`
	AvailableModules []string              `json:"availableModules"`
}

func inferAction(l *domain.ActivityLog) string {
	if strings.TrimSpace(l.Action) != "" {
		return strings.ToUpper(strings.TrimSpace(l.Action))
	}
	switch strings.ToUpper(strings.TrimSpace(l.Method)) {
	case "POST":
		return audit.ActionCreate
	case "DELETE":
		return audit.ActionDelete
	default:
		return audit.ActionUpdate
	}
}

func parseFieldChanges(raw string) []audit.FieldChange {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []audit.FieldChange
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func parseMapJSON(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func parseStringList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func ToActivityLogResponse(l *domain.ActivityLog) ActivityLogResponseDTO {
	return ActivityLogResponseDTO{
		ID:            l.ID,
		UserEmail:     l.UserEmail,
		UserName:      l.UserName,
		Method:        l.Method,
		Path:          l.Path,
		Module:        l.Module,
		StatusCode:    l.StatusCode,
		IPAddress:     l.IPAddress,
		Action:        inferAction(l),
		EntityTable:   l.EntityTable,
		EntityID:      l.EntityID,
		EntityLabel:   l.EntityLabel,
		Summary:       l.Summary,
		Changes:       parseFieldChanges(l.ChangesJSON),
		ChangedCount:  l.ChangedCount,
		NotifiedCount: l.NotifiedCount,
		CreatedAt:     l.CreatedAt,
	}
}

func ToActivityLogDetail(l *domain.ActivityLog) ActivityLogDetailDTO {
	return ActivityLogDetailDTO{
		ActivityLogResponseDTO: ToActivityLogResponse(l),
		BeforeData:             parseMapJSON(l.BeforeData),
		AfterData:              parseMapJSON(l.AfterData),
	}
}

func ToActivityLogResponseList(items []domain.ActivityLog) []ActivityLogResponseDTO {
	result := make([]ActivityLogResponseDTO, len(items))
	for i := range items {
		result[i] = ToActivityLogResponse(&items[i])
	}
	return result
}

func ToNotificationRuleDTO(r *domain.DataChangeNotificationRule) NotificationRuleDTO {
	return NotificationRuleDTO{
		ID:             r.ID,
		Module:         r.Module,
		IsEnabled:      r.IsEnabled,
		NotifyCreate:   r.NotifyCreate,
		NotifyUpdate:   r.NotifyUpdate,
		NotifyDelete:   r.NotifyDelete,
		TargetRoles:    parseStringList(r.TargetRolesJSON),
		TargetEmails:   parseStringList(r.TargetEmailsJSON),
		ExcludeSelf:    r.ExcludeSelf,
		UpdatedByEmail: r.UpdatedByEmail,
		UpdatedAt:      r.UpdatedAt,
	}
}
