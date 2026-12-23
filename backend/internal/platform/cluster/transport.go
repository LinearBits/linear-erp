package cluster

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// channelName is the one PostgreSQL or Redis channel every message uses. In
// PostgreSQL it is the database's own.
const channelName = "erp_cluster"

var errSilent = errors.New("nothing was received, not even this process's own greeting")

// postgresTransport listens on a connection of its own: LISTEN belongs to a
// connection, and one from the pool would be taken from the requests. It needs a
// direct connection, not a pooler that hands out a server connection per
// transaction.
type postgresTransport struct{ pool *pgxpool.Pool }

func (t postgresTransport) send(ctx context.Context, messages []string) error {
	if _, err := t.pool.Exec(ctx, `
		SELECT pg_notify($1, m) FROM unnest($2::text[]) WITH ORDINALITY AS q(m, n) ORDER BY n`, channelName, messages); err != nil {
		return fmt.Errorf("cluster: notify: %w", err)
	}
	return nil
}

func (t postgresTransport) receive(ctx context.Context, silence time.Duration, ready func(), deliver func(string)) error {
	config := t.pool.Config().ConnConfig.Copy()
	config.Tracer = nil
	config.RuntimeParams["application_name"] = "linear-erp-cluster"
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return fmt.Errorf("cluster: connect: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()
	if _, err := conn.Exec(ctx, `LISTEN `+channelName); err != nil {
		return fmt.Errorf("cluster: listen: %w", err)
	}
	ready()
	for {
		waitCtx, cancel := context.WithTimeout(ctx, silence)
		n, err := conn.WaitForNotification(waitCtx)
		cancel()
		switch {
		case err == nil:
			deliver(n.Payload)
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, context.DeadlineExceeded):
			return errSilent
		default:
			return fmt.Errorf("cluster: wait: %w", err)
		}
	}
}

type redisTransport struct{ rdb *redis.Client }

func (t redisTransport) send(ctx context.Context, messages []string) error {
	_, err := t.rdb.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		for _, m := range messages {
			pipe.Publish(ctx, channelName, m)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("cluster: publish: %w", err)
	}
	return nil
}

func (t redisTransport) receive(ctx context.Context, silence time.Duration, ready func(), deliver func(string)) error {
	sub := t.rdb.Subscribe(ctx, channelName)
	defer func() { _ = sub.Close() }()
	if _, err := sub.Receive(ctx); err != nil {
		return fmt.Errorf("cluster: subscribe: %w", err)
	}
	ready()
	messages := sub.Channel()
	timer := time.NewTimer(silence)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return errSilent
		case m, ok := <-messages:
			if !ok {
				return errors.New("cluster: the subscription closed")
			}
			timer.Reset(silence)
			deliver(m.Payload)
		}
	}
}
