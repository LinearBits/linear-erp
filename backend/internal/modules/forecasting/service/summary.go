package service

import (
	"encoding/json"
	"fmt"
	"time"
)

// FitSummary is what training measured, stored on the model (fit_summary):
// the method and settings that produced the predictions, how well they fit
// and replayed, and the history they were fitted on.
type FitSummary struct {
	Method string `json:"method"`
	// Parameters are the settings the method ran with: the model's own, or
	// the ones tuned for an automatic model.
	Parameters      map[string]any     `json:"parameters"`
	CoveragePercent float64            `json:"coverage_percent"`
	Sigma           float64            `json:"sigma"`
	InSample        FitMetrics         `json:"in_sample"`
	Replay          *FitMetrics        `json:"replay"`
	Profile         DemandProfile      `json:"profile"`
	Candidates      []CandidateSummary `json:"candidates"`
	History         []HistoryPeriod    `json:"history"`
}

// CandidateSummary is one method an automatic model compared.
type CandidateSummary struct {
	Method     string         `json:"method"`
	Parameters map[string]any `json:"parameters"`
	Replay     FitMetrics     `json:"replay"`
	Selected   bool           `json:"selected"`
}

// HistoryPeriod is one period the model was fitted on: its demand and the
// forecast the method made for it from the periods before (nil for the
// periods the method needs to start up).
type HistoryPeriod struct {
	PeriodStart string   `json:"period_start"`
	Label       string   `json:"label"`
	Demand      float64  `json:"demand"`
	Fitted      *float64 `json:"fitted"`
}

func summaryOf(proj Projection, cfg modelSettings, history []float64, first time.Time) FitSummary {
	out := FitSummary{
		Method:          proj.Method,
		Parameters:      proj.Params.Used(),
		CoveragePercent: coverageOrDefault(cfg.params.Coverage),
		Sigma:           proj.Sigma,
		InSample:        proj.InSample,
		Replay:          proj.Replay,
		Profile:         proj.Profile,
		Candidates:      make([]CandidateSummary, 0, len(proj.Candidates)),
		History:         make([]HistoryPeriod, 0, len(history)),
	}
	for _, c := range proj.Candidates {
		out.Candidates = append(out.Candidates, CandidateSummary{
			Method: c.Method, Parameters: c.Params.Used(), Replay: c.Replay, Selected: c.Selected,
		})
	}
	for t, demand := range history {
		start := AddPeriods(first, cfg.period, t)
		period := HistoryPeriod{
			PeriodStart: start.Format(dayLayout),
			Label:       PeriodLabel(start, cfg.period),
			Demand:      demand,
		}
		if t >= proj.Warmup {
			fitted := round2(max(0, proj.Fitted[t]))
			period.Fitted = &fitted
		}
		out.History = append(out.History, period)
	}
	return out
}

// asMap is the summary as the JSON object the model stores.
func (f FitSummary) asMap() (map[string]any, error) {
	raw, err := json.Marshal(f)
	if err != nil {
		return nil, fmt.Errorf("encode forecast fit summary: %w", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("encode forecast fit summary: %w", err)
	}
	return out, nil
}
