package http

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	userSignOutChannel        = "auth:user:signout"
	userSignOutPublishTimeout = 2 * time.Second
)

// StartUserSignOutSubscriber carries platformauth.SignOutUserEverywhere to
// every replica: it publishes the user id on a Redis channel, and each replica
// drops that user's cached status and closes their connections on receipt,
// until ctx is cancelled. No-op when rdb is nil (one process: local only).
func StartUserSignOutSubscriber(ctx context.Context, rdb *redis.Client) {
	if rdb == nil {
		return
	}
	platformauth.SetUserSignOutBroadcaster(func(userID string) {
		pubCtx, cancel := context.WithTimeout(logging.RootContext("user_signout", "publish"), userSignOutPublishTimeout)
		defer cancel()
		if err := rdb.Publish(pubCtx, userSignOutChannel, userID).Err(); err != nil {
			logging.InfraEvent(pubCtx, slog.LevelWarn, "user_signout.publish_failed",
				slog.String("user_id", userID),
				logging.ErrorAttr(err),
			)
		}
	})
	StartRedisSubscriber(ctx, rdb, "user_signout", userSignOutChannel, func(userID string) {
		if userID = strings.TrimSpace(userID); userID != "" {
			platformauth.SignOutUserLocally(userID)
		}
	})
}
