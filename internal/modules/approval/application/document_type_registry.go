package application

import (
	"sort"
	"strings"
	"sync"
)

// DocumentTypeDescriptor describes one approval-enabled document type registered
// dynamically by its owning module at startup. The frontend Settings ->
// Hierarki Approval page, Approval Center, and Dashboard read these descriptors
// from GET /api/v1/approval/document-types instead of hardcoding document types.
type DocumentTypeDescriptor struct {
	Code                string `json:"code"`
	Module              string `json:"module"`
	Label               string `json:"label"`
	ShortCode           string `json:"shortCode"`
	RequiresAmountRange bool   `json:"requiresAmountRange"`
	BadgeTone           string `json:"badgeTone"`
	DetailRoute         string `json:"detailRoute,omitempty"`
}

var (
	docTypeMu       sync.RWMutex
	docTypeRegistry = map[string]DocumentTypeDescriptor{}
)

// RegisterDocumentType registers or updates an approval-enabled document type.
// Called once per module at startup (alongside RegisterCallbackFactory).
func RegisterDocumentType(desc DocumentTypeDescriptor) {
	code := strings.TrimSpace(desc.Code)
	if code == "" {
		return
	}
	desc.Code = code
	docTypeMu.Lock()
	defer docTypeMu.Unlock()
	docTypeRegistry[code] = desc
}

// GetDocumentType returns the descriptor for code if registered.
func GetDocumentType(code string) (DocumentTypeDescriptor, bool) {
	docTypeMu.RLock()
	defer docTypeMu.RUnlock()
	desc, ok := docTypeRegistry[strings.TrimSpace(code)]
	return desc, ok
}

// ListDocumentTypes returns all registered document types sorted by Module then Code.
func ListDocumentTypes() []DocumentTypeDescriptor {
	docTypeMu.RLock()
	defer docTypeMu.RUnlock()
	out := make([]DocumentTypeDescriptor, 0, len(docTypeRegistry))
	for _, d := range docTypeRegistry {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Module != out[j].Module {
			return out[i].Module < out[j].Module
		}
		return out[i].Code < out[j].Code
	})
	return out
}
