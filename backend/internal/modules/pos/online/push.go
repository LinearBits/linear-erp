package online

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/webpush"
)

// PushConfig reports whether background Web Push alerts are available and
// returns the VAPID public key for PushManager.subscribe.
type PushConfig struct {
	Enabled    bool   `json:"enabled"`
	PublicKey  string `json:"public_key,omitempty"`
	Subscribed bool   `json:"subscribed"`
}

// PushConfigRequest optionally checks a specific browser endpoint.
type PushConfigRequest struct {
	Endpoint string `json:"endpoint"`
}

// PushSubscribeRequest registers one browser's Web Push subscription.
type PushSubscribeRequest struct {
	RegisterID string `json:"register_id"`
	Endpoint   string `json:"endpoint"`
	P256DH     string `json:"p256dh"`
	Auth       string `json:"auth"`
	UserAgent  string `json:"user_agent"`
}

// PushUnsubscribeRequest removes one browser's Web Push subscription.
type PushUnsubscribeRequest struct {
	Endpoint string `json:"endpoint"`
}

func (s *Service) vapidKeys() (*webpush.VAPIDKeys, error) {
	if s == nil {
		return nil, nil //nolint:nilnil // Service unset.
	}
	return webpush.ResolveVAPIDKeys(s.deps.Config.EncryptionKey)
}

// PushConfig returns the VAPID public key and whether endpoint is registered
// for the signed-in staff member.
func (s *Service) PushConfig(ctx context.Context, req PushConfigRequest) (*PushConfig, error) {
	keys, err := s.vapidKeys()
	if err != nil {
		return &PushConfig{Enabled: false}, nil //nolint:nilerr // Misconfigured optional push stays disabled.
	}
	if keys == nil {
		return &PushConfig{Enabled: false}, nil
	}
	out := &PushConfig{Enabled: true, PublicKey: keys.PublicKey()}
	endpoint := strings.TrimSpace(req.Endpoint)
	if endpoint != "" && s.deps.DB != nil {
		scope := tenant.FromContext(ctx)
		_ = db.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM pos_push_subscriptions
			WHERE tenant_id = $1 AND company_id = $2 AND user_id = $3 AND endpoint = $4 AND revoked_at IS NULL
		)`, scope.TenantID, scope.CompanyID, scope.UserID, endpoint).Scan(&out.Subscribed)
	}
	return out, nil
}

// SubscribePush stores or refreshes the caller's Web Push subscription.
func (s *Service) SubscribePush(ctx context.Context, req PushSubscribeRequest) (*PushConfig, error) {
	keys, err := s.vapidKeys()
	if err != nil || keys == nil {
		return nil, apperr.ServiceUnavailable("Background push notifications are not configured on this server.")
	}
	endpoint := strings.TrimSpace(req.Endpoint)
	p256dh := strings.TrimSpace(req.P256DH)
	auth := strings.TrimSpace(req.Auth)
	if err := webpush.ValidateEndpoint(endpoint); err != nil {
		return nil, apperr.Validation("Push endpoint must be a valid https URL.")
	}
	if p256dh == "" || len(p256dh) > 256 || auth == "" || len(auth) > 128 {
		return nil, apperr.Validation("Push subscription encryption keys are invalid.")
	}
	ua := strings.TrimSpace(req.UserAgent)
	if len(ua) > 300 {
		ua = ua[:300]
	}
	scope := tenant.FromContext(ctx)
	if scope.UserID == "" {
		return nil, apperr.Unauthorized("Sign in to enable background alerts.")
	}
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `INSERT INTO pos_push_subscriptions (
			tenant_id, company_id, user_id, register_id, endpoint, p256dh, auth, user_agent, revoked_at, updated_at
		) VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, NULL, now())
		ON CONFLICT (tenant_id, company_id, user_id, endpoint)
		DO UPDATE SET register_id = EXCLUDED.register_id, p256dh = EXCLUDED.p256dh,
			auth = EXCLUDED.auth, user_agent = EXCLUDED.user_agent, revoked_at = NULL, updated_at = now()`,
		scope.TenantID, scope.CompanyID, scope.UserID, strings.TrimSpace(req.RegisterID),
		endpoint, p256dh, auth, ua); err != nil {
		return nil, fmt.Errorf("save push subscription: %w", err)
	}
	return &PushConfig{Enabled: true, PublicKey: keys.PublicKey(), Subscribed: true}, nil
}

// UnsubscribePush revokes a staff member's Web Push subscription.
func (s *Service) UnsubscribePush(ctx context.Context, req PushUnsubscribeRequest) (map[string]any, error) {
	endpoint := strings.TrimSpace(req.Endpoint)
	if endpoint == "" {
		return nil, apperr.Validation("endpoint is required")
	}
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE pos_push_subscriptions
		SET revoked_at = now(), updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND user_id = $3 AND endpoint = $4`,
		scope.TenantID, scope.CompanyID, scope.UserID, endpoint); err != nil {
		return nil, fmt.Errorf("revoke push subscription: %w", err)
	}
	return map[string]any{"unsubscribed": true}, nil
}

func (s *Service) dispatchOrderPushAsync(ctx context.Context, orderID, number, orderType string) {
	if s == nil || s.deps.DB == nil {
		return
	}
	scope := tenant.FromContext(ctx)
	detached := tenant.WithScope(context.WithoutCancel(ctx), scope)
	safe.Go(detached, "pos.online_order.push", func(goCtx context.Context) {
		runCtx, cancel := context.WithTimeout(goCtx, 10*time.Second)
		defer cancel()
		s.dispatchOrderPush(runCtx, orderID, number, orderType)
	})
}

func (s *Service) dispatchOrderPush(ctx context.Context, orderID, number, orderType string) {
	keys, err := s.vapidKeys()
	if err != nil || keys == nil {
		return
	}
	scope := tenant.FromContext(ctx)
	rows, err := s.deps.DB.Query(ctx, `SELECT id, endpoint, p256dh, auth
		FROM pos_push_subscriptions
		WHERE tenant_id = $1 AND company_id = $2 AND revoked_at IS NULL
		LIMIT 100`, scope.TenantID, scope.CompanyID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "pos.online_order.push_list_failed", logging.ErrorAttr(err))
		return
	}
	type subRow struct {
		id, endpoint, p256dh, auth string
	}
	var subs []subRow
	for rows.Next() {
		var r subRow
		if scanErr := rows.Scan(&r.id, &r.endpoint, &r.p256dh, &r.auth); scanErr != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "pos.online_order.push_scan_failed", logging.ErrorAttr(scanErr))
			continue
		}
		subs = append(subs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "pos.online_order.push_rows_failed", logging.ErrorAttr(err))
		return
	}
	if len(subs) == 0 {
		return
	}
	kindLabel := "Collection"
	if orderType == possettings.OrderDelivery {
		kindLabel = "Delivery"
	}
	msg := webpush.Message{
		Title: "New online order " + number,
		Body:  kindLabel + " order is waiting at the till.",
		URL:   "/erp/pos/sell",
		Tag:   "online-order-" + orderID,
	}
	subject := "mailto:notifications@linearbits.local"
	for _, sub := range subs {
		err := webpush.Send(ctx, nil, keys, subject, webpush.Subscription{
			Endpoint: sub.endpoint, P256DH: sub.p256dh, Auth: sub.auth,
		}, msg)
		if errors.Is(err, webpush.ErrSubscriptionGone) {
			_, _ = s.deps.DB.Exec(ctx, `UPDATE pos_push_subscriptions SET revoked_at = now(), updated_at = now()
				WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, sub.id)
		} else if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "pos.online_order.push_send_failed",
				slog.String("sub_id", sub.id), logging.ErrorAttr(err))
		}
	}
}
