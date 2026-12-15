package types

type QueryPerformanceRow struct {
	Query   string  `json:"query"`
	AvgMs   float64 `json:"avg_ms"`
	Calls   int64   `json:"calls"`
	TotalMs float64 `json:"total_ms"`
}

type QueryPerformanceResponse struct {
	Data     []QueryPerformanceRow `json:"data"`
	Total    int64                 `json:"total"`
	HasMore  bool                  `json:"has_more"`
	Page     int                   `json:"page"`
	PageSize int                   `json:"page_size"`
}

type QueryInsight struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Severity    string `json:"severity"`
	Remediation string `json:"remediation,omitempty"`
	Category    string `json:"category,omitempty"`
}

type QueryInsightsResponse struct {
	Insights []QueryInsight `json:"insights"`
	Warnings []string       `json:"warnings,omitempty"`
}

type IndexSuggestion struct {
	TableName string `json:"table_name"`
	Columns   string `json:"columns"`
	Reason    string `json:"reason"`
	EstGain   string `json:"est_gain,omitempty"`
}
