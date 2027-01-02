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
	ID                uuid.UUID           `json:"id"`
	RequestID         *uuid.UUID          `json:"requestId,omitempty"`
	UserEmail         string              `json:"userEmail"`
	UserName          string              `json:"userName,omitempty"`
	ActorType         string              `json:"actorType,omitempty"`
	Method            string              `json:"method"`
	Path              string              `json:"path"`
	QueryParams       string              `json:"queryParams,omitempty"`
	Module            string              `json:"module"`
	StatusCode        int                 `json:"statusCode"`
	DurationMs        int64               `json:"durationMs"`
	IPAddress         string              `json:"ipAddress,omitempty"`
	UserAgent         string              `json:"userAgent,omitempty"`
	Action            string              `json:"action"`
	SubAction         string              `json:"subAction,omitempty"`
	EntityTable       string              `json:"entityTable,omitempty"`
	EntityID          string              `json:"entityId,omitempty"`
	EntityLabel       string              `json:"entityLabel,omitempty"`
	ParentEntityTable string              `json:"parentEntityTable,omitempty"`
	ParentEntityID    string              `json:"parentEntityId,omitempty"`
	Summary           string              `json:"summary,omitempty"`
	Changes           []audit.FieldChange `json:"changes,omitempty"`
	ChangedCount      int                 `json:"changedCount"`
	NotifiedCount     int                 `json:"notifiedCount"`
	ViaAI             bool                `json:"viaAi"`
	AIActionID        string              `json:"aiActionId,omitempty"`
	AIChannel         string              `json:"aiChannel,omitempty"`
	CreatedAt         time.Time           `json:"createdAt"`
}

type ActivityLogDetailDTO struct {
	ActivityLogResponseDTO
	BeforeData  map[string]any           `json:"beforeData,omitempty"`
	AfterData   map[string]any           `json:"afterData,omitempty"`
	RelatedLogs []ActivityLogResponseDTO `json:"relatedLogs,omitempty"`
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
	case "GET", "HEAD", "CLIENT":
		return audit.ActionRead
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
	actorType := l.ActorType
	if actorType == "" {
		if l.ViaAI {
			actorType = "ai"
		} else {
			actorType = "user"
		}
	}
	return ActivityLogResponseDTO{
		ID:                l.ID,
		RequestID:         l.RequestID,
		UserEmail:         l.UserEmail,
		UserName:          l.UserName,
		ActorType:         actorType,
		Method:            l.Method,
		Path:              l.Path,
		QueryParams:       l.QueryParams,
		Module:            l.Module,
		StatusCode:        l.StatusCode,
		DurationMs:        l.DurationMs,
		IPAddress:         l.IPAddress,
		UserAgent:         l.UserAgent,
		Action:            inferAction(l),
		SubAction:         l.SubAction,
		EntityTable:       l.EntityTable,
		EntityID:          l.EntityID,
		EntityLabel:       l.EntityLabel,
		ParentEntityTable: l.ParentEntityTable,
		ParentEntityID:    l.ParentEntityID,
		Summary:           l.Summary,
		Changes:           parseFieldChanges(l.ChangesJSON),
		ChangedCount:      l.ChangedCount,
		NotifiedCount:     l.NotifiedCount,
		ViaAI:             l.ViaAI,
		AIActionID:        l.AIActionID,
		AIChannel:         l.AIChannel,
		CreatedAt:         l.CreatedAt,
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
