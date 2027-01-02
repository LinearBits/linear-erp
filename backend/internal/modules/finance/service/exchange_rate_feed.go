package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	quoteHistoryDays = 7
	maxRateFeedBytes = 1 << 20
)

type dailyQuotes map[time.Time]map[string]float64

// One public USD series serves every workspace. A short history covers weekends,
// different publishing days and companies still on yesterday's calendar date.
func fetchDailyQuotes(ctx context.Context, client pluginkit.EgressPort, today time.Time) (dailyQuotes, error) {
	first := today.AddDate(0, 0, -quoteHistoryDays)
	endpoint := "https://api.frankfurter.dev/v2/rates?base=USD&from=" + first.Format(time.DateOnly) + "&to=" + today.Format(time.DateOnly)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("prepare exchange rate request: %w", err)
	}
	res, err := client.Do(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("fetch exchange rates: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("exchange rate feed returned HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxRateFeedBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read exchange rates: %w", err)
	}
	if len(body) > maxRateFeedBytes {
		return nil, errors.New("exchange rate feed exceeded size limit")
	}
	var rows []struct {
		Date, Base, Quote string
		Rate              float64
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("decode exchange rates: %w", err)
	}
	quotes := make(dailyQuotes)
	for _, row := range rows {
		// The feed also includes assets outside the ERP currency catalog.
		if !currencyCodePattern.MatchString(row.Quote) {
			continue
		}
		date, err := time.Parse(time.DateOnly, row.Date)
		if err != nil || date.After(today) || row.Base != "USD" || row.Rate <= 0 {
			return nil, errors.New("invalid exchange rate quote")
		}
		if date.Before(first) || row.Quote == "USD" {
			continue
		}
		if quotes[date] == nil {
			quotes[date] = map[string]float64{"USD": 1}
		}
		if _, duplicate := quotes[date][row.Quote]; duplicate {
			return nil, errors.New("duplicate exchange rate quote")
		}
		quotes[date][row.Quote] = row.Rate
	}
	if len(quotes) == 0 {
		return nil, errors.New("exchange rate feed has no recent quotes")
	}
	return quotes, nil
}

// rate uses the last common publication date. Mixing two days would backdate
// one leg or make an older quote look current.
func (q dailyQuotes) rate(from, base string, today time.Time) (financerepo.DailyRate, bool) {
	for i := 0; i <= quoteHistoryDays; i++ {
		date := today.AddDate(0, 0, -i)
		day := q[date]
		if day[from] == 0 || day[base] == 0 {
			continue
		}
		rate := day[base] / day[from]
		if math.Round(rate*1e10) < 1 || rate >= 1e10 { // exchange_rates.rate is numeric(20,10).
			return financerepo.DailyRate{}, false
		}
		return financerepo.DailyRate{From: from, Rate: rate, Date: date}, true
	}
	return financerepo.DailyRate{}, false
}
