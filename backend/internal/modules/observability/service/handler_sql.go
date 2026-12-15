package service

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

type observabilityQueryWindow struct {
	Page       int
	PageSize   int
	Offset     int
	FetchLimit int
}

func observabilityQueryPage(pageStr, pageSizeStr, limitStr string) observabilityQueryWindow {
	page := 1
	if n, err := strconv.Atoi(pageStr); err == nil && n > 0 {
		page = int(pagination.Int32Page(n))
	}
	pageSize := 25
	if n, err := strconv.Atoi(pageSizeStr); err == nil && n > 0 && n <= 200 {
		pageSize = n
	} else if n, err := strconv.Atoi(limitStr); err == nil && n > 0 && n <= 200 {
		pageSize = n
	}
	return observabilityQueryWindow{
		Page:       page,
		PageSize:   pageSize,
		Offset:     int(pagination.Int32Offset(page, pageSize)),
		FetchLimit: pageSize + 1,
	}
}

func trimObservabilityPage[T any](rows []T, pageSize int) (trimmed []T, hasMore bool) {
	hasMore = len(rows) > pageSize
	if hasMore {
		rows = rows[:pageSize]
	}
	return rows, hasMore
}

func parseOptionalRFC3339(value string) *time.Time {
	if value == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil
	}
	return &parsed
}

func appendLastAnalyzeWindow(query string, args []any, from, to *time.Time) (string, []any) {
	if from == nil || to == nil {
		return query, args
	}
	return query + fmt.Sprintf(` AND last_analyze > $%d AND last_analyze < $%d`, len(args)+1, len(args)+2), append(args, from, to)
}

func deadRowPercent(dead, live int64) int64 {
	if live+dead <= 0 {
		return 0
	}
	return dead * 100 / (live + dead)
}

func bloatSeverity(percent int64) string {
	if percent > 30 {
		return "critical"
	}
	return "warning"
}

func pgStatStatementsMissing(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "pg_stat_statements") || strings.Contains(msg, "relation does not exist")
}

const observabilitySQLPreviewLen = 200

func redactObservabilitySQL(query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return ""
	}
	if len(query) <= observabilitySQLPreviewLen {
		return query
	}
	hash := sha256.Sum256([]byte(query))
	return query[:observabilitySQLPreviewLen] + "… [sha256:" + fmt.Sprintf("%x", hash[:4]) + "]"
}
