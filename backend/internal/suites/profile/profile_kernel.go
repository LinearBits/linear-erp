// Package profile selects which ERP suites are linked into the binary via
// Go build tags. Default builds (without erp_custom) link the kernel plus all
// 7 suites; custom builds pass -tags "erp_custom erp_<suite>..." to include
// only the kernel plus selected suites.
package profile

import (
	"slices"
	"sync"

	"github.com/LinearBits/linear-erp/internal/suites"
	_ "github.com/LinearBits/linear-erp/internal/suites/kernel"
)

var (
	mu           sync.Mutex
	activeSuites = []suites.SuiteID{suites.SuiteKernel}
)

func registerSuite(id suites.SuiteID) {
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(activeSuites, id) {
		activeSuites = append(activeSuites, id)
	}
}

// ActiveSuites returns the suites compiled into the current binary.
func ActiveSuites() []suites.SuiteID {
	mu.Lock()
	defer mu.Unlock()
	out := make([]suites.SuiteID, len(activeSuites))
	copy(out, activeSuites)
	return out
}

// HasSuite reports whether id is compiled into the current binary.
func HasSuite(id suites.SuiteID) bool {
	mu.Lock()
	defer mu.Unlock()
	return slices.Contains(activeSuites, id)
}

// HasAllSuites reports whether the binary links the complete catalog (kernel + all 7 suites).
func HasAllSuites() bool {
	mu.Lock()
	defer mu.Unlock()
	return len(activeSuites) == len(suites.Catalog())
}
