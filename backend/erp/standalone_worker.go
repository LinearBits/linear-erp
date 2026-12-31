package erp

import (
	"context"
	"log/slog"
	"time"

	erphttpport "github.com/LinearBits/linear-bits/shared/erpcontract/httpport"
	"github.com/LinearBits/linear-bits/shared/safe"
)

const defaultRevenuePollInterval = 30 * time.Second

func startRevenueWorker(ctx context.Context, cfg StandalonePortsConfig, rt *Runtime, client *erphttpport.Client) {
	if client == nil || rt == nil {
		return
	}
	interval := cfg.RevenuePollInterval
	if interval <= 0 {
		interval = defaultRevenuePollInterval
	}
	safe.Go(ctx, "erp.standalone.revenue_worker", func(runCtx context.Context) {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			_ = pollAndBookRevenueBatch(runCtx, rt, client, "linear-erp-standalone", 50)
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

func pollAndBookRevenueBatch(ctx context.Context, rt *Runtime, client *erphttpport.Client, consumerID string, limit int) error {
	if rt == nil || client == nil {
		return nil
	}
	batch, err := client.ClaimPlatformRevenuePostings(ctx, consumerID, limit)
	if err != nil {
		slog.WarnContext(ctx, "erp revenue worker: claim failed", "error", err)
		return err
	}
	if len(batch.Jobs) == 0 {
		return nil
	}
	acks := make([]erphttpport.RevenuePostingAck, 0, len(batch.Jobs))
	for _, job := range batch.Jobs {
		posting, postErr := rt.PostPlatformRevenue(ctx, job.Event)
		if postErr != nil {
			acks = append(acks, erphttpport.RevenuePostingAck{
				ID:     job.ID,
				Status: "failed",
				Error:  postErr.Error(),
			})
			continue
		}
		acks = append(acks, erphttpport.RevenuePostingAck{
			ID:      job.ID,
			Status:  "posted",
			Posting: posting,
		})
	}
	if err := client.AckPlatformRevenuePostings(ctx, batch.LeaseToken, acks); err != nil {
		slog.WarnContext(ctx, "erp revenue worker: ack failed", "error", err)
		return err
	}
	return nil
}
