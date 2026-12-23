// Command rekey-secrets seals the ERP's stored secrets under the current
// APP_ENCRYPTION_KEY after it was replaced. Without --apply it only counts.
//
// linear-bits/docs/SECRETS_ENCRYPTION_KEY_ROTATION.md is the runbook.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/secretrekey"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "rekey-secrets: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("rekey-secrets", flag.ContinueOnError)
	apply := flags.Bool("apply", false, "seal the values again; without it nothing is changed")
	batch := flags.Int("batch-size", 100, "rows per transaction (1-1000)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	job, err := config.LoadRekeySecretsJob()
	if err != nil {
		return err
	}
	conn, err := secretrekey.Connect(ctx, job.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()

	verb := "to-reseal"
	if *apply {
		verb = "resealed"
	} else {
		_, _ = fmt.Fprintln(out, "Dry run: nothing is changed. Add --apply to seal the values again.")
	}
	var unreadable, resealed int64
	_, err = secretrekey.Run(ctx, conn, secretrekey.Options{
		Current: job.Current, Previous: job.Previous, TillStaff: identity.PINRekeyStore{Conn: conn}, Apply: *apply, BatchSize: *batch,
		Progress: func(s secretrekey.Summary) {
			unreadable += s.Unreadable
			resealed += s.Resealed
			_, _ = fmt.Fprintf(out, "%s checked=%d %s=%d current=%d unreadable=%d\n", s.Target, s.Checked, verb, s.Resealed, s.Current, s.Unreadable)
		},
	})
	if err != nil {
		return err
	}
	if unreadable > 0 {
		return fmt.Errorf("%d values open with none of the keys given and were left as they are; find the key they need before you take a key away", unreadable)
	}
	switch {
	case !*apply && resealed > 0:
		_, _ = fmt.Fprintf(out, "%d values need a previous key. Run again with --apply.\n", resealed)
	case *apply && resealed > 0:
		_, _ = fmt.Fprintln(out, "Run it once more: every line must then say resealed=0 before you take the previous key away.")
	default:
		_, _ = fmt.Fprintln(out, "Every value is under the current key.")
	}
	return nil
}
