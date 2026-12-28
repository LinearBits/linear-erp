package http

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/buildinfo"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

var (
	readinessChecksMu sync.RWMutex
	readinessChecks   = make(map[string]func(ctx context.Context) string)
)

type staticFileServeConfig struct {
	contentType string
	notFoundMsg string
	openErrCode string
	statErrCode string
}

// RegisterReadinessCheck registers a custom readiness check dynamically.
// The check function should return "ok" if healthy, or a description of the failure/degraded state otherwise.
func RegisterReadinessCheck(name string, check func(ctx context.Context) string) {
	readinessChecksMu.Lock()
	defer readinessChecksMu.Unlock()
	readinessChecks[name] = check
}

// healthPGPool is the subset of *pgxpool.Pool used by /healthz and /readyz probes.
type healthPGPool interface {
	Ping(ctx context.Context) error
	Stat() *pgxpool.Stat
}

// poolSnapshotMap returns pgx pool counters for health JSON and logs.
func poolSnapshotMap(db healthPGPool) map[string]any {
	if db == nil {
		return map[string]any{}
	}
	st := db.Stat()
	if st == nil {
		return map[string]any{}
	}
	return map[string]any{
		"total_conns": st.TotalConns(),
		"idle_conns":  st.IdleConns(),
		"acquired":    st.AcquiredConns(),
		"max_conns":   st.MaxConns(),
	}
}

// classifyPingError groups probe failures for logs and JSON (no secrets).
func classifyPingError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return "context_canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "deadline_exceeded"
	}
	low := strings.ToLower(err.Error())
	switch {
	case strings.Contains(low, "connection refused"):
		return "connection_refused"
	case strings.Contains(low, "pool is closed"), strings.Contains(low, "closed pool"):
		return "pool_closed"
	default:
		return string(logging.ClassifyDBError(err))
	}
}

func logHealthDBPingFailure(ctx context.Context, probe string, err error, db healthPGPool) {
	if err == nil {
		return
	}
	lvl := slog.LevelError
	if logging.ClassifyDBError(err) == logging.ErrorKindTransient {
		lvl = slog.LevelWarn
	}
	logCtx := logging.WithOperation(ctx, "health", probe)
	attrs := []slog.Attr{
		slog.String("probe", probe),
		logging.ErrorAttr(err),
		slog.String("probe_error_class", classifyPingError(err)),
		slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
		slog.Any("pool", poolSnapshotMap(db)),
	}
	if rid := logging.RequestIDFromContext(ctx); rid != "" {
		attrs = append(attrs, slog.String("request_id", rid))
	}
	logging.InfraEvent(logCtx, lvl, "health.db_ping_failed", attrs...)
}

// probePingTimeout is the maximum time a health/readiness DB ping is allowed to take.
// Using an independent background context (not r.Context()) prevents a disconnected probe
// client from canceling the ping and causing a false-positive 503.
const probePingTimeout = 5 * time.Second

func pingProbeDB(requestCtx context.Context, probe string, db healthPGPool) (map[string]any, string, error) {
	pool := poolSnapshotMap(db)
	pingCtx, cancel := context.WithTimeout(logging.RootContext("http", "health_probe_ping"), probePingTimeout)
	defer cancel()

	if err := db.Ping(pingCtx); err != nil {
		logHealthDBPingFailure(requestCtx, probe, err, db)
		return pool, classifyPingError(err), err
	}
	return pool, "", nil
}

// HealthHandler answers liveness from process state only. Orchestrators (Railway
// /healthz) must not kill a replica because Postgres is briefly unreachable;
// that check belongs on /readyz.
func HealthHandler(_ healthPGPool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeProbePayload(w, http.StatusOK, "ok", map[string]string{"process": "ok"}, nil)
	}
}

// JobStatuses returns job name -> "ok"|"recent_failure" for readiness. Optional; pass nil to omit.
type (
	JobStatuses         func() map[string]string
	ReadinessChecks     func() map[string]string
	WorkerStatsSnapshot func(ctx context.Context) map[string]any
)

func hasDegradedJobStatus(jobs map[string]string) bool {
	for _, jobStatus := range jobs {
		if jobStatus != "ok" {
			return true
		}
	}
	return false
}

// ReadinessHandler returns 503 when Postgres is down, when a configured Redis
// is down, or when jobs / extra checks (including audit drop ratio) are not ok.
func ReadinessHandler(
	db healthPGPool,
	rdb *redis.Client,
	jobStatuses JobStatuses,
	extraChecks ReadinessChecks,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		checks := map[string]string{}
		status := "ready"
		httpStatus := http.StatusOK

		pool, errClass, err := pingProbeDB(r.Context(), "readyz", db)
		if err != nil {
			checks["database"] = "unavailable"
			writeProbePayload(w, http.StatusServiceUnavailable, "not_ready", checks, map[string]any{
				"probe_error_class": errClass,
			})
			return
		}
		_ = pool // connection counters are for operators: /workerz
		checks["database"] = "ok"

		if rdb != nil {
			if err := rdb.Ping(r.Context()).Err(); err != nil {
				checks["redis"] = "unavailable"
				status = "not_ready"
				httpStatus = http.StatusServiceUnavailable
				observability.SetReadyzRedisStatus(false)
			} else {
				checks["redis"] = "ok"
				observability.SetReadyzRedisStatus(true)
			}
		} else {
			checks["redis"] = "not_configured"
			observability.SetReadyzRedisStatus(false)
		}

		readinessChecksMu.RLock()
		for name, check := range readinessChecks {
			v := check(r.Context())
			checks[name] = v
			if v != "ok" {
				status = "not_ready"
				httpStatus = http.StatusServiceUnavailable
			}
		}
		readinessChecksMu.RUnlock()

		// /readyz is public (the load balancer and the app's status page read
		// it without signing in), so it says whether background work is healthy,
		// not which jobs exist or how the connection pool is used. The per-job
		// statuses and pool counters are on /workerz, behind the ops token.
		payload := buildProbePayload(status, checks, nil)
		if jobStatuses != nil {
			jobs := jobStatuses()
			summary := "ok"
			if hasDegradedJobStatus(jobs) {
				summary = "degraded"
			}
			payload["jobs"] = map[string]string{"background_jobs": summary}
			if hasDegradedJobStatus(jobs) {
				status = "not_ready"
				httpStatus = http.StatusServiceUnavailable
				payload["status"] = status
			}
		}
		if extraChecks != nil {
			extra := extraChecks()
			if len(extra) > 0 {
				for k, v := range extra {
					checks[k] = v
					if v != "ok" {
						status = "not_ready"
						httpStatus = http.StatusServiceUnavailable
						payload["status"] = status
					}
				}
			}
		}
		payload["status"] = status
		WriteJSON(w, httpStatus, payload)
	}
}

func WorkerStatsHandler(snapshot WorkerStatsSnapshot) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data := map[string]any{}
		if snapshot != nil {
			data = snapshot(r.Context())
		}
		RespondJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
			"stats":  data,
		})
	}
}

// StartupHandler verifies the service is initialized: the database is
// reachable and public.schema_migrations records every migration of the
// linear-pad tree in migrations (nil when the tree is unavailable).
func StartupHandler(db *pgxpool.Pool, migrations fs.FS) http.HandlerFunc {
	tree := migrationTree(migrations)
	return func(w http.ResponseWriter, r *http.Request) {
		checks := map[string]string{}

		pool, errClass, err := pingProbeDB(r.Context(), "startupz", db)
		if err != nil {
			checks["database"] = "unavailable"
			writeProbePayload(w, http.StatusServiceUnavailable, "not_started", checks, map[string]any{
				"pool":              pool,
				"probe_error_class": errClass,
			})
			return
		}
		checks["database"] = "ok"

		pending, err := pendingMigrations(r.Context(), db, tree)
		if err != nil {
			checks["migrations"] = "error"
			writeProbePayload(w, http.StatusServiceUnavailable, "not_started", checks, nil)
			return
		}
		if len(pending) > 0 {
			checks["migrations"] = "pending"
			writeProbePayload(w, http.StatusServiceUnavailable, "not_started", checks, map[string]any{
				"pending": pending,
			})
			return
		}
		checks["migrations"] = "ok"

		writeProbePayload(w, http.StatusOK, "started", checks, nil)
	}
}

func VersionHandler() http.HandlerFunc {
	info := buildinfo.Get()
	return func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, info)
	}
}

// OpenAPISpecHandler returns a handler that serves the OpenAPI/Swagger spec at the given path.
// Serves with Content-Type application/json. Returns 404 if the file is missing.
func OpenAPISpecHandler(filePath string) http.HandlerFunc {
	filePath = resolveBackendStaticFile(filePath)
	var (
		once    sync.Once
		cached  []byte
		modTime time.Time
		name    string
		ok      bool
	)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			RespondError(w, r, apperr.MethodNotAllowed("method_not_allowed"))
			return
		}
		once.Do(func() {
			info, err := os.Stat(filePath)
			if err != nil || info.IsDir() {
				return
			}
			data, err := os.ReadFile(filePath) // #nosec G304
			if err != nil {
				return
			}
			cached = data
			modTime = info.ModTime()
			name = info.Name()
			ok = true
		})
		if ok {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "public, max-age=300")
			http.ServeContent(w, r, name, modTime, bytes.NewReader(cached))
			return
		}
		serveStaticFile(w, r, filePath, staticFileServeConfig{
			contentType: "application/json",
			notFoundMsg: "openapi_spec_not_found",
			openErrCode: "openapi_spec_open_failed",
			statErrCode: "openapi_spec_stat_failed",
		})
	}
}

// APIDocsHandler serves the Scalar API reference UI from the given HTML file path.
func APIDocsHandler(filePath string) http.HandlerFunc {
	filePath = resolveBackendStaticFile(filePath)
	return func(w http.ResponseWriter, r *http.Request) {
		serveStaticFile(w, r, filePath, staticFileServeConfig{
			contentType: "text/html; charset=utf-8",
			notFoundMsg: "api_docs_not_found",
			openErrCode: "api_docs_open_failed",
			statErrCode: "api_docs_stat_failed",
		})
	}
}

func resolveBackendStaticFile(filePath string) string {
	if filepath.IsAbs(filePath) {
		return filepath.Clean(filePath)
	}
	if root := strings.TrimSpace(os.Getenv("BACKEND_ROOT")); root != "" {
		if absRoot, err := filepath.Abs(root); err == nil {
			for _, candidate := range []string{
				filepath.Join(absRoot, filePath),
				filepath.Join(absRoot, "erp", filePath),
			} {
				//nolint:gosec // G703: static docs file lookup.
				if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
					return candidate
				}
			}
			return filepath.Join(absRoot, filePath)
		}
	}
	for _, candidate := range []string{filePath, filepath.Join("erp", filePath)} {
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			return candidate
		}
	}
	if executable, err := os.Executable(); err == nil {
		executableDir := filepath.Dir(executable)
		for _, root := range []string{executableDir, filepath.Dir(executableDir)} {
			for _, rel := range []string{filePath, filepath.Join("erp", filePath)} {
				candidate := filepath.Join(root, rel)
				if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
					return candidate
				}
			}
		}
	}
	return filePath
}

func serveStaticFile(w http.ResponseWriter, r *http.Request, filePath string, cfg staticFileServeConfig) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		RespondError(w, r, apperr.MethodNotAllowed("method_not_allowed"))
		return
	}
	f, err := os.Open(filePath) // #nosec G304
	if err != nil {
		respondStaticFileOpenError(w, r, err, cfg)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		RespondError(w, r, apperr.Internal(cfg.statErrCode, err))
		return
	}
	if info.IsDir() {
		RespondError(w, r, apperr.NotFoundMsg(cfg.notFoundMsg))
		return
	}

	w.Header().Set("Content-Type", cfg.contentType)
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func respondStaticFileOpenError(w http.ResponseWriter, r *http.Request, err error, cfg staticFileServeConfig) {
	if os.IsNotExist(err) {
		RespondError(w, r, apperr.NotFoundMsg(cfg.notFoundMsg))
		return
	}
	RespondError(w, r, apperr.Internal(cfg.openErrCode, err))
}

// WriteJSON sets Content-Type, status code, and encodes payload as JSON. Use for all JSON responses.
