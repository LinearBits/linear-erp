package core

import (
	"hash/fnv"
	"net/http"
	"strings"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func toWSState(wf *wftypes.Workflow) wsState {
	return wsState{
		ID: wf.ID, Name: wf.Name, Description: &wf.Description,
		Trigger: wf.Trigger, Runtime: wf.Runtime, Enabled: wf.Enabled,
		Nodes: wf.Nodes, Edges: wf.Edges, Timestamp: wf.UpdatedAt.UnixMilli(),
	}
}

var presenceColors = []string{
	"#6366f1",
	"#10b981",
	"#f59e0b",
	"#ef4444",
	"#8b5cf6",
	"#ec4899",
	"#06b6d4",
	"#f97316",
}

func presenceColorForUser(userID string) string {
	h := fnv.New32a()
	h.Write([]byte(userID))
	return presenceColors[h.Sum32()%uint32(len(presenceColors))]
}

func negotiateWSSub(header string) bool {
	for _, p := range strings.Split(header, ",") {
		if strings.TrimSpace(p) == wsSubprotocol {
			return true
		}
	}
	return false
}

// wsCheckOrigin admits a WebSocket upgrade only from an origin on the
// configured CORS allow-list: an exact entry, a "https://*.domain" wildcard
// entry, or a loopback host standing in for another loopback entry with the
// same scheme and port (localhost vs 127.0.0.1 in local development). The
// origin is compared whole, so a look-alike such as
// https://localhost.attacker.example matches nothing.
func (h *HTTP) wsCheckOrigin(r *http.Request) bool {
	return platformhttp.IsAllowedCORSOrigin(r.Header.Get("Origin"), h.deps.CORSOrigins)
}
