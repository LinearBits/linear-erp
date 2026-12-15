package http

import (
	"net/http"
	"strings"
)

func inferEntityAction(r *http.Request) string {
	path := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	for i := 0; i < len(parts)-1; i++ {
		if parts[i] == "entities" && i+1 < len(parts) {
			entity := parts[i+1]
			if entity == "" || entity == "{" {
				break
			}
			if i+2 < len(parts) {
				seg := parts[i+2]
				switch seg {
				case "list", "schema", "lifecycle", "filter", "search", "bulk-create", "bulk-update", "bulk-delete":
					return seg
				}
			}
			switch r.Method {
			case http.MethodGet:
				if i+2 < len(parts) {
					return "get"
				}
				return "list"
			case http.MethodPost:
				return "create"
			case http.MethodPut, http.MethodPatch:
				return "update"
			case http.MethodDelete:
				return "delete"
			}
			break
		}
	}
	return ""
}
