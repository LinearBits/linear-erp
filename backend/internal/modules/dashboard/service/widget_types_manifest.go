package service

import (
	_ "embed"
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
)

// platform_widget_types.json is the catalog of platform widget types listWidgetTypes returns.

//go:embed platform_widget_types.json
var widgetTypesManifestJSON []byte

type manifestEntry struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
	DefaultSize string `json:"default_size"`
	ModuleCode  string `json:"module_code,omitempty"`
}

func loadPlatformWidgetTypes() []types.WidgetTypeDTO {
	var entries []manifestEntry
	if err := json.Unmarshal(widgetTypesManifestJSON, &entries); err != nil {
		panic("dashboard: invalid platform_widget_types.json: " + err.Error())
	}
	out := make([]types.WidgetTypeDTO, len(entries))
	for i, e := range entries {
		out[i] = types.WidgetTypeDTO(e)
	}
	return out
}
