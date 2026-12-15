package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/seed"
)

// stringList is a repeatable flag.
type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

// refresh rewrites a shared tenant bundle from a source database:
//
//	go run ./cmd/seed refresh --bundle db/seed/data/tenants/LINEARBITS \
//	  --tenant-name LinearBits --tenant-code LINEARBITS [--dry-run]
//
// The source DSN comes from --source or SEED_REFRESH_SOURCE_URL, the
// optional current-schema DSN from --target or SEED_REFRESH_TARGET_URL.
func refresh(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("refresh", flag.ContinueOnError)
	sourceDSN := fs.String("source", os.Getenv("SEED_REFRESH_SOURCE_URL"), "source database URL (default SEED_REFRESH_SOURCE_URL)")
	targetDSN := fs.String("target", os.Getenv("SEED_REFRESH_TARGET_URL"), "database migrated to the current schema, to fill or leave out new rows missing required columns (default SEED_REFRESH_TARGET_URL)")
	bundle := fs.String("bundle", "", "tenant bundle directory, db/seed/data/tenants/<CODE>")
	tenantName := fs.String("tenant-name", "", "name written on the tenant row")
	tenantCode := fs.String("tenant-code", "", "code written on the tenant row")
	sourceWins := fs.Bool("source-wins", false, "update every differing value, cleared ones included, not only rows the source changed later")
	dryRun := fs.Bool("dry-run", false, "print the summary without writing files")
	var keep stringList
	fs.Var(&keep, "keep", "bundle-relative file left as it is (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("refresh: unexpected argument %q", fs.Arg(0))
	}
	if strings.TrimSpace(*sourceDSN) == "" || strings.TrimSpace(*bundle) == "" {
		return fmt.Errorf("refresh: --source (or SEED_REFRESH_SOURCE_URL) and --bundle are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	source, closeSource, err := seed.NewPGRefreshSource(ctx, *sourceDSN)
	if err != nil {
		return err
	}
	defer closeSource()
	opts := seed.RefreshOptions{
		TenantName: *tenantName, TenantCode: *tenantCode, Keep: keep, SourceWins: *sourceWins, DryRun: *dryRun,
		Validate: true,
	}
	if strings.TrimSpace(*targetDSN) != "" {
		target, closeTarget, err := seed.NewPGRefreshTarget(ctx, *targetDSN)
		if err != nil {
			return err
		}
		defer closeTarget()
		opts.Target = target
	}
	results, err := seed.RefreshTenantBundle(ctx, source, *bundle, opts)
	if err != nil {
		return err
	}
	printRefreshSummary(out, results)
	return nil
}

func printRefreshSummary(out io.Writer, results []seed.RefreshFileResult) {
	var total seed.RefreshFileResult
	_, _ = fmt.Fprintf(out, "%-62s %7s %7s %7s %7s %8s %8s  %s\n", "file", "kept", "updated", "added", "removed", "retained", "unmapped", "note")
	for _, r := range results {
		_, _ = fmt.Fprintf(out, "%-62s %7d %7d %7d %7d %8d %8d  %s\n", r.File, r.Kept, r.Updated, r.Added, r.Removed, r.Retained, r.Unmapped, r.Note)
		total.Kept += r.Kept
		total.Updated += r.Updated
		total.Added += r.Added
		total.Removed += r.Removed
		total.Retained += r.Retained
		total.Unmapped += r.Unmapped
	}
	_, _ = fmt.Fprintf(out, "%-62s %7d %7d %7d %7d %8d %8d\n", fmt.Sprintf("total (%d files)", len(results)),
		total.Kept, total.Updated, total.Added, total.Removed, total.Retained, total.Unmapped)
}
