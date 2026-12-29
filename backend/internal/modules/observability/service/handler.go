// Package service implements observability HTTP handlers:
//   - GET  /observability/query-performance  — pg_stat_statements top slow queries
//   - GET  /observability/query-insights     — schema advisor insights
//   - GET  /observability/index-suggestions  — missing index suggestions
package service

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	obstypes "github.com/LinearBits/linear-erp/internal/modules/observability/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ObservabilityHandler mounts performance and insights endpoints.
type ObservabilityHandler struct {
	deps pluginkit.ServiceDeps
}

// NewObservabilityHandler returns a new handler wired to the service deps.
func NewObservabilityHandler(deps pluginkit.ServiceDeps) *ObservabilityHandler {
	return &ObservabilityHandler{deps: deps}
}

func (h *ObservabilityHandler) authorizationPort() plugincaps.AuthorizationPort {
	return pluginkit.AuthorizationFromRegistry(h.deps.Registry)
}

// Routes returns an http.Handler with all observability sub-routes mounted.
func (h *ObservabilityHandler) Routes() http.Handler {
	r := chi.NewRouter()
	// Require platform operator — tenant_admin wildcard satisfies system:view but
	// must not access cluster-wide pg_stat_statements.
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if !tenant.FromContext(req.Context()).IsSuperAdmin() {
				platformhttp.RespondError(w, req, apperr.Forbidden("platform operator access required"))
				return
			}
			if err := h.authorizationPort().CheckPermission(req.Context(), "system", plugincaps.ActionView); err != nil {
				platformhttp.RespondError(w, req, err)
				return
			}
			next.ServeHTTP(w, req)
		})
	})
	r.Get("/query-performance", h.handleQueryPerformance)
	r.Get("/query-insights", h.handleQueryInsights)
	r.Get("/index-suggestions", h.handleIndexSuggestions)
	return r
}

// handleQueryPerformance — GET /observability/query-performance
// Returns one page of the slowest queries from pg_stat_statements with the
// number of statements in all pages (B3-10).
func (h *ObservabilityHandler) handleQueryPerformance(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// B3-10: parse page/page_size for pagination envelope.
	window := observabilityQueryPage(
		r.URL.Query().Get("page"),
		r.URL.Query().Get("page_size"),
		r.URL.Query().Get("limit"),
	)
	page, pageSize, offset, fetchLimit := window.Page, window.PageSize, window.Offset, window.FetchLimit

	var total int64
	if err := h.deps.DB.QueryRow(ctx, `SELECT count(*)`+queryPerformanceSource).Scan(&total); err != nil {
		respondStatementsError(w, r, err)
		return
	}
	rows, err := h.deps.DB.Query(ctx, `
		SELECT
			query,
			mean_exec_time                        AS avg_ms,
			calls,
			total_exec_time                       AS total_ms`+queryPerformanceSource+`
		ORDER BY mean_exec_time DESC
		LIMIT $1 OFFSET $2
	`, fetchLimit, offset)
	if err != nil {
		respondStatementsError(w, r, err)
		return
	}
	defer rows.Close()

	var result []obstypes.QueryPerformanceRow
	for rows.Next() {
		var row obstypes.QueryPerformanceRow
		if err := rows.Scan(&row.Query, &row.AvgMs, &row.Calls, &row.TotalMs); err != nil {
			platformhttp.RespondError(w, r, err)
			return
		}
		row.Query = redactObservabilitySQL(row.Query)
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		respondStatementsError(w, r, err)
		return
	}
	if result == nil {
		result = []obstypes.QueryPerformanceRow{}
	}

	result, hasMore := trimObservabilityPage(result, pageSize)
	platformhttp.RespondJSON(w, http.StatusOK, obstypes.QueryPerformanceResponse{
		Data:     result,
		Total:    total,
		HasMore:  hasMore,
		Page:     page,
		PageSize: pageSize,
	})
}

// queryPerformanceSource is the statements of this database the page and its
// total are read from.
const queryPerformanceSource = `
		FROM pg_stat_statements
		WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
		  AND query NOT LIKE '%pg_stat_statements%'`

// respondStatementsError answers a failed pg_stat_statements read. The
// extension can exist without being loaded (it needs shared_preload_libraries):
// the view then fails when it is read, not when the query is sent, so both
// answer 503.
func respondStatementsError(w http.ResponseWriter, r *http.Request, err error) {
	if pgStatStatementsMissing(err) {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable(
			"pg_stat_statements is not available on this database. Install it (CREATE EXTENSION pg_stat_statements;) and list it in shared_preload_libraries.",
		))
		return
	}
	platformhttp.RespondError(w, r, apperr.Internal("query performance query failed", err))
}

// handleQueryInsights — GET /observability/query-insights
// Returns schema health advisor insights derived from pg_stat_user_tables
// and information_schema. No external extension required.
// B3-09: optionally filters by from/to timestamps on stats_reset.
func (h *ObservabilityHandler) handleQueryInsights(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var insights []obstypes.QueryInsight
	var warningCount int

	// B3-09: parse from/to query params.
	fromTime := parseOptionalRFC3339(r.URL.Query().Get("from"))
	toTime := parseOptionalRFC3339(r.URL.Query().Get("to"))

	// ── 1. Tables with sequential-scan heavy load ──────────────────────────
	seqQuery := `
		SELECT relname, seq_scan, COALESCE(idx_scan, 0)
		FROM pg_stat_user_tables
		WHERE seq_scan > 1000 AND seq_scan > COALESCE(idx_scan, 0) * 5`
	// B3-09: add time range filter when both params are provided.
	seqQuery, seqArgs := appendLastAnalyzeWindow(seqQuery, nil, fromTime, toTime)
	seqQuery += ` ORDER BY seq_scan DESC LIMIT 10`

	seqRows, err := h.deps.DB.Query(ctx, seqQuery, seqArgs...)
	if err == nil {
		defer seqRows.Close()
		for seqRows.Next() {
			var relname string
			var seqScan, idxScan int64
			if err := seqRows.Scan(&relname, &seqScan, &idxScan); err != nil {
				// B3-15: count scan errors rather than silently skipping.
				slog.WarnContext(ctx, "observability: failed to scan sequential-scan insight row", "error", err)
				warningCount++
				continue
			}
			insights = append(insights, obstypes.QueryInsight{
				ID:          "seq-scan-" + relname,
				Title:       "High sequential scan ratio on " + relname,
				Description: "Table-level counters show " + strconv.FormatInt(seqScan, 10) + " sequential scans vs " + strconv.FormatInt(idxScan, 10) + " index scans. They do not identify which queries ran or whether existing indexes match their filters.",
				Severity:    "warning",
				Remediation: "Inspect EXPLAIN plans for the expensive queries on this table, then add a targeted index only when the plan shows one is needed.",
				Category:    "index",
			})
		}
		if err := seqRows.Err(); err != nil {
			slog.WarnContext(ctx, "observability: sequential-scan insights cursor failed", "error", err)
			warningCount++
		}
	} else {
		slog.WarnContext(ctx, "observability: sequential-scan insights query failed", "error", err)
		warningCount++
	}

	// ── 2. Tables with dead-row bloat (vacuum candidates) ─────────────────
	deadQuery := `
		SELECT relname, n_dead_tup, n_live_tup
		FROM pg_stat_user_tables
		WHERE n_dead_tup > 10000 AND n_dead_tup::float / NULLIF(n_live_tup + n_dead_tup, 0) > 0.1`
	deadQuery, deadArgs := appendLastAnalyzeWindow(deadQuery, nil, fromTime, toTime)
	deadQuery += ` ORDER BY n_dead_tup DESC LIMIT 5`

	deadRows, err := h.deps.DB.Query(ctx, deadQuery, deadArgs...)
	if err == nil {
		defer deadRows.Close()
		for deadRows.Next() {
			var relname string
			var dead, live int64
			if err := deadRows.Scan(&relname, &dead, &live); err != nil {
				// B3-15: count scan errors.
				slog.WarnContext(ctx, "observability: failed to scan dead-row bloat insight row", "error", err)
				warningCount++
				continue
			}
			pct := deadRowPercent(dead, live)
			sev := bloatSeverity(pct)
			insights = append(insights, obstypes.QueryInsight{
				ID:          "bloat-" + relname,
				Title:       "Dead row bloat on " + relname,
				Description: strconv.FormatInt(pct, 10) + "% dead rows (" + strconv.FormatInt(dead, 10) + "). Run VACUUM to reclaim space.",
				Severity:    sev,
				Remediation: "VACUUM ANALYZE " + relname + ";",
				Category:    "maintenance",
			})
		}
		if err := deadRows.Err(); err != nil {
			slog.WarnContext(ctx, "observability: dead-row bloat insights cursor failed", "error", err)
			warningCount++
		}
	} else {
		slog.WarnContext(ctx, "observability: dead-row bloat insights query failed", "error", err)
		warningCount++
	}

	if insights == nil {
		insights = []obstypes.QueryInsight{}
	}

	resp := obstypes.QueryInsightsResponse{Insights: insights}
	// B3-15: include warnings when scan errors occurred.
	if warningCount > 0 {
		resp.Warnings = []string{
			strconv.Itoa(warningCount) + " insight queries or rows could not be read",
		}
	}
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

// handleIndexSuggestions — GET /observability/index-suggestions
// Returns concrete unindexed foreign-key columns (ordered by scan and parent
// write pressure) rather than dumping every column of a table.
func (h *ObservabilityHandler) handleIndexSuggestions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rows, err := h.deps.DB.Query(ctx, `
		WITH fk_cols AS (
			SELECT
				c.conrelid,
				c.conname,
				c.conkey,
				string_agg(a.attname, ', ' ORDER BY k.ord) AS columns
			FROM pg_constraint c
			JOIN unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord) ON true
			JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum AND NOT a.attisdropped
			WHERE c.contype = 'f'
			GROUP BY c.conrelid, c.conname, c.conkey
		)
		SELECT
			t.relname                  AS table_name,
			fk.columns                 AS columns,
			COALESCE(t.seq_scan, 0)    AS seq_scan,
			COALESCE(t.idx_scan, 0)    AS idx_scan,
			fk.conname                 AS constraint_name
		FROM fk_cols fk
		JOIN pg_stat_user_tables t ON t.relid = fk.conrelid
		WHERE t.schemaname IN ('erp', 'public')
		  AND NOT EXISTS (
				SELECT 1
				FROM pg_index i
				WHERE i.indrelid = fk.conrelid
				  AND i.indisvalid
				  AND i.indisready
				  AND (i.indkey::smallint[])[0:array_length(fk.conkey, 1) - 1] = fk.conkey
		  )
		ORDER BY (COALESCE(t.seq_scan, 0) + COALESCE(t.n_tup_upd, 0) + COALESCE(t.n_tup_del, 0)) DESC,
		         t.relname, fk.columns
		LIMIT 25
	`)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Internal("index suggestion query failed", err))
		return
	}
	defer rows.Close()

	var suggestions []obstypes.IndexSuggestion
	for rows.Next() {
		var s obstypes.IndexSuggestion
		var seqScan, idxScan int64
		var constraintName string
		if err := rows.Scan(&s.TableName, &s.Columns, &seqScan, &idxScan, &constraintName); err != nil {
			platformhttp.RespondError(w, r, apperr.Internal("index suggestion row scan failed", err))
			return
		}
		s.Reason = "Foreign key " + constraintName + " has no leading valid index (" + strconv.FormatInt(seqScan, 10) + " seq scans, " + strconv.FormatInt(idxScan, 10) + " index scans)."
		if seqScan >= 1000 {
			s.EstGain = "high"
		} else if seqScan >= 100 {
			s.EstGain = "medium"
		} else {
			s.EstGain = "low"
		}
		suggestions = append(suggestions, s)
	}
	if err := rows.Err(); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if suggestions == nil {
		suggestions = []obstypes.IndexSuggestion{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, suggestions)
}
