package service

import (
	"math"
	"sort"
	"strconv"
	"time"
)

// DigitShare is how often a first digit leads the amounts, against how often
// Benford's law says it should, both 0 to 100.
type DigitShare struct {
	Digit    int     `json:"digit"`
	Count    int     `json:"count"`
	Share    float64 `json:"share"`
	Expected float64 `json:"expected"`
}

// Benford conformity bands (Nigrini's mean absolute deviation ranges for the
// first digit).
const (
	BenfordClose      = "close"
	BenfordAcceptable = "acceptable"
	BenfordMarginal   = "marginal"
	BenfordOff        = "nonconforming"
)

// BenfordTest holds the first digits of the window's amounts against
// Benford's law. Amounts that grow out of ordinary trade follow it; invented
// or capped ones tend not to. It says where to look, not that anything is
// wrong.
type BenfordTest struct {
	Lines int `json:"lines"`
	// Deviation is the mean absolute difference between the shares observed
	// and expected, as a fraction (0.006 is close).
	Deviation  float64      `json:"deviation"`
	Conformity string       `json:"conformity"`
	Digits     []DigitShare `json:"digits"`
}

func medianFloat(sorted []float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// spread is the centre and the spread of an account's amounts on the scale of
// their logarithms: the median and the median absolute deviation from it
// (and the mean one, for a history where most amounts are the same). Amounts
// range over orders of magnitude; their logarithms do not. largest is the
// greatest amount itself.
type spread struct {
	n                   int
	median, mad, meanAD float64
	largest             float64
}

func spreadOf(amounts []float64) spread {
	logs := make([]float64, 0, len(amounts))
	var largest float64
	for _, a := range amounts {
		if a > 0 {
			logs = append(logs, math.Log10(a))
			largest = math.Max(largest, a)
		}
	}
	sort.Float64s(logs)
	s := spread{n: len(logs), median: medianFloat(logs), largest: largest}
	deviations := make([]float64, len(logs))
	for i, v := range logs {
		deviations[i] = math.Abs(v - s.median)
		s.meanAD += deviations[i]
	}
	if len(logs) > 0 {
		s.meanAD /= float64(len(logs))
	}
	sort.Float64s(deviations)
	s.mad = medianFloat(deviations)
	return s
}

// unusual reports whether amount stands far above the account's history, and
// the account's typical amount. It must be at least three times the typical
// amount, above anything the account has taken before, and an outlier by the
// modified z-score.
func (s spread) unusual(amount float64) (typical float64, far bool) {
	typical = math.Pow(10, s.median)
	if s.n < anomalyMinHistory || amount <= s.largest || amount < typical*anomalyAmountFactor {
		return typical, false
	}
	scale := s.mad
	if scale == 0 {
		// More than half the amounts are the same amount, so the median
		// deviation is nothing while the account may still vary (a
		// subscription billed at two prices). The mean deviation sees the
		// rest; for a normal spread it is 1.18 times the median one.
		scale = s.meanAD / 1.18
	}
	// Amounts that never vary at all have no spread to measure against: the
	// two tests above are the whole test.
	if scale == 0 {
		return typical, true
	}
	return typical, 0.6745*(math.Log10(amount)-s.median)/scale > anomalyAmountScore
}

// leadingDigit is the first significant digit of a positive amount, read off
// its shortest decimal form: dividing by a power of ten gives 2.9999 for 0.3.
func leadingDigit(amount float64) int {
	if amount <= 0 || math.IsInf(amount, 0) || math.IsNaN(amount) {
		return 0
	}
	text := strconv.FormatFloat(amount, 'e', -1, 64)
	if text == "" || text[0] < '1' || text[0] > '9' {
		return 0
	}
	return int(text[0] - '0')
}

// BenfordOf holds the first digits of the line amounts of the window's
// journals against Benford's law. nil with fewer than a thousand amounts: too few to
// say anything. Each journal counts once per debit line, so a journal's two
// sides are not counted twice.
func BenfordOf(journals []LedgerJournal, from, today time.Time) *BenfordTest {
	counts := make([]int, 10)
	total := 0
	for _, j := range journals {
		if j.Date.Before(from) || j.Date.After(today) || j.Reversal {
			continue
		}
		for _, l := range j.Lines {
			if digit := leadingDigit(l.Debit); digit > 0 {
				counts[digit]++
				total++
			}
		}
	}
	if total < benfordMinLines {
		return nil
	}
	test := &BenfordTest{Lines: total, Digits: make([]DigitShare, 0, 9)}
	for digit := 1; digit <= 9; digit++ {
		expected := math.Log10(1 + 1/float64(digit))
		share := float64(counts[digit]) / float64(total)
		test.Deviation += math.Abs(share - expected)
		test.Digits = append(test.Digits, DigitShare{
			Digit: digit, Count: counts[digit],
			Share: math.Round(share*1000) / 10, Expected: math.Round(expected*1000) / 10,
		})
	}
	test.Deviation = math.Round(test.Deviation/9*10000) / 10000
	switch {
	case test.Deviation <= 0.006:
		test.Conformity = BenfordClose
	case test.Deviation <= 0.012:
		test.Conformity = BenfordAcceptable
	case test.Deviation <= 0.015:
		test.Conformity = BenfordMarginal
	default:
		test.Conformity = BenfordOff
	}
	return test
}
