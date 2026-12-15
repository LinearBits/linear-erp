package openapicontract

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// GateZeroSkipped fails when any operation was intentionally skipped. The
// in-process contract suite expects full coverage with safe probes instead of
// blanket skips.
func (r *Report) GateZeroSkipped() error {
	skipped := r.TotalSkipped()
	if skipped == 0 {
		return nil
	}
	return fmt.Errorf("expected zero skipped operations, got %d:\n%s",
		skipped, strings.Join(r.SkippedOperations(), "\n"))
}

// GateAuthenticatedEntityAccess prevents a valid authenticated sweep from
// passing while entity routes are hidden behind an expired bearer token.
// A 403 remains valid for intentionally restricted entities such as AuditLog.
func (r *Report) GateAuthenticatedEntityAccess() error {
	const sampleLimit = 20
	count := 0
	samples := make([]string, 0, sampleLimit)
	for _, module := range r.sortedModules() {
		for _, op := range r.Modules[module].Operations {
			if !strings.Contains(op.Operation, "/entities/") || op.StatusCode != 401 {
				continue
			}
			count++
			if len(samples) < sampleLimit {
				samples = append(samples, fmt.Sprintf("[%s] %s -> %d", module, op.Operation, op.StatusCode))
			}
		}
	}
	if count == 0 {
		return nil
	}
	return fmt.Errorf("authenticated entity sweep had %d authorization failure(s); first %d:\n%s",
		count, len(samples), strings.Join(samples, "\n"))
}

// GateEntityPersistenceRoundTrip requires every successful generic create to
// be readable through the matching scoped item endpoint in the same sweep.
func (r *Report) GateEntityPersistenceRoundTrip() error {
	statusByOperation := make(map[string]int)
	for _, module := range r.sortedModules() {
		for _, op := range r.Modules[module].Operations {
			statusByOperation[op.Operation] = op.StatusCode
		}
	}
	var gaps []string
	for _, module := range r.sortedModules() {
		for _, op := range r.Modules[module].Operations {
			if op.StatusCode != 201 || !strings.HasPrefix(op.Operation, "POST ") {
				continue
			}
			path := strings.TrimPrefix(op.Operation, "POST ")
			entityIndex := strings.LastIndex(path, "/entities/")
			if entityIndex < 0 || strings.Contains(path[entityIndex+len("/entities/"):], "/") {
				continue
			}
			readOperation := "GET " + path + "/{id}"
			if statusByOperation[readOperation] != 200 {
				gaps = append(gaps, fmt.Sprintf("[%s] %s -> %s returned %d", module, op.Operation, readOperation, statusByOperation[readOperation]))
			}
		}
	}
	if len(gaps) == 0 {
		return nil
	}
	sort.Strings(gaps)
	return fmt.Errorf("entity persistence round-trip gaps (%d):\n%s", len(gaps), strings.Join(gaps, "\n"))
}

var actionOwnedEntityCreates = map[string]struct {
	status int
	reason string
}{
	"approvalworkflow":    {http.StatusForbidden, "an approval request is opened by submitting its record for approval"},
	"batch":               {http.StatusUnprocessableEntity, "batches are recorded by goods receipts"},
	"customerinteraction": {http.StatusForbidden, "an interaction is recorded by logInteraction"},
	"role":                {http.StatusForbidden, "createCustomRole creates a role"},
	"serialnumber":        {http.StatusUnprocessableEntity, "serial numbers are recorded by goods receipts"},
	"stockcount":          {http.StatusUnprocessableEntity, "record a stock count with createStockCount"},
	"stockreservation":    {http.StatusUnprocessableEntity, "stock holds are created through reserveStock"},
	"stocktransfer":       {http.StatusUnprocessableEntity, "create a stock transfer with createStockTransfer"},
}

// GateTenantEntityCreateCoverage verifies persistence and write guards for
// requests from a tenant actor.
func (r *Report) GateTenantEntityCreateCoverage() error {
	const prefix = "POST /api/v1/entities/"
	var gaps []string
	for _, module := range r.sortedModules() {
		for _, op := range r.Modules[module].Operations {
			if !strings.HasPrefix(op.Operation, prefix) {
				continue
			}
			entity := strings.TrimSuffix(strings.TrimPrefix(op.Operation, prefix), "/")
			if entity == "" || strings.Contains(entity, "/") {
				continue
			}
			if entitypolicy.IsPlatformOnly(entity) {
				if op.StatusCode != http.StatusForbidden {
					gaps = append(gaps, fmt.Sprintf("[%s] %s returned %d to a tenant, want 403 for a platform-only entity", module, op.Operation, op.StatusCode))
				}
				continue
			}
			if guard, guarded := actionOwnedEntityCreates[entity]; guarded {
				if op.StatusCode != guard.status || !strings.Contains(op.Detail, guard.reason) {
					gaps = append(gaps, fmt.Sprintf("[%s] %s returned %d (%s), want %d with %q", module, op.Operation, op.StatusCode, op.Detail, guard.status, guard.reason))
				}
				continue
			}
			if op.ReadOnlyEntity {
				if op.StatusCode != 405 {
					gaps = append(gaps, fmt.Sprintf("[%s] %s is read-only but returned %d instead of 405", module, op.Operation, op.StatusCode))
				}
				continue
			}
			if op.StatusCode != 201 {
				gap := fmt.Sprintf("[%s] %s returned %d instead of persisting", module, op.Operation, op.StatusCode)
				if op.Detail != "" {
					gap += ": " + op.Detail
				}
				gaps = append(gaps, gap)
			}
		}
	}
	if len(gaps) == 0 {
		return nil
	}
	sort.Strings(gaps)
	return fmt.Errorf("entity create coverage gaps (%d):\n%s", len(gaps), strings.Join(gaps, "\n"))
}

// GateContract runs the standard CI gate chain: required-module coverage, hard
// failures, optional soft ceiling, and zero skipped operations.
func (r *Report) GateContract(requiredModuleIDs []string, maxSoftPct float64, softCeilingModules []string) error {
	if err := r.GateWithRequiredModules(requiredModuleIDs); err != nil {
		return err
	}
	if err := r.GateWithRequiredModulesAndSoftCeilingFor(requiredModuleIDs, maxSoftPct, softCeilingModules); err != nil {
		return err
	}
	return r.GateZeroSkipped()
}
