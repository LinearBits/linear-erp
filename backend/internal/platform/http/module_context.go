package http

import (
	"net/http"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// ModuleContextMiddleware tags request logs with the owning backend module.
func ModuleContextMiddleware(moduleName string) func(http.Handler) http.Handler {
	moduleName = strings.TrimSpace(moduleName)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			if moduleName != "" {
				ctx = logging.WithModule(ctx, moduleName)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
