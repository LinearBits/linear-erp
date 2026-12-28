package online

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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

// How the browsers are told: every one gets webpush's own few seconds, a few at
// a time, so that slow ones do not use up the time of the others.
const (
	pushTime       = 30 * time.Second
	pushesAtOnce   = 20
	maxPushedAtAll = 100
)

// dispatchOrderPushAsync tells the staff's browsers about an order in the
// background: after the commit when ctx is in a transaction, which is over by
// the time they are told, and never for one that is rolled back.
func (s *Service) dispatchOrderPushAsync(ctx context.Context, orderID, number, orderType string) {
	if s == nil || s.deps.DB == nil {
		return
	}
	detached := context.WithoutCancel(db.ContextWithTx(ctx, nil))
	send := func() {
		safe.Go(detached, "pos.online_order.push", func(goCtx context.Context) {
			runCtx, cancel := context.WithTimeout(goCtx, pushTime)
			defer cancel()
			s.dispatchOrderPush(runCtx, orderID, number, orderType)
		})
	}
	if !db.AfterCommit(ctx, send) {
		send()
	}
}

type pushTarget struct {
	id, registerID string
	webpush.Subscription
}

// pushTargets are the browsers to tell about the order: those of staff who may
// still see it, switched on at a till of its branch.
func (s *Service) pushTargets(ctx context.Context, orderID string) ([]pushTarget, error) {
	o, err := s.load(ctx, orderID, false)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	holders, err := plugincaps.PermissionHolders(ctx, s.auth, plugincaps.AuthorizeRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Resource: pluginID, Action: plugincaps.ActionView,
	})
	if err != nil {
		return nil, fmt.Errorf("list who sees online orders: %w", err)
	}
	var users []string
	for _, h := range holders {
		branches, limited := plugincaps.StrictBranchLimit(h.Ctx, s.auth, pluginID, plugincaps.ActionView)
		if o.warehouseID == "" || !limited || slices.Contains(branches, o.warehouseID) {
			users = append(users, h.UserID)
		}
	}
	if len(users) == 0 {
		return nil, nil
	}
	rows, err := s.deps.DB.Query(ctx, `SELECT id, COALESCE(register_id, ''), endpoint, p256dh, auth
		FROM pos_push_subscriptions
		WHERE tenant_id = $1 AND company_id = $2 AND revoked_at IS NULL AND user_id = ANY($3)
		ORDER BY updated_at DESC, id`, scope.TenantID, scope.CompanyID, users)
	if err != nil {
		return nil, fmt.Errorf("list push subscriptions: %w", err)
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (pushTarget, error) {
		var t pushTarget
		err := row.Scan(&t.id, &t.registerID, &t.Endpoint, &t.P256DH, &t.Auth)
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("list push subscriptions: %w", err)
	}
	here := map[string]bool{"": true}
	var out []pushTarget
	for _, t := range all {
		in, known := here[t.registerID]
		if !known {
			in = o.warehouseID == ""
			if !in {
				branch, err := s.branchOf(ctx, t.registerID)
				if err != nil && !apperr.IsClientStatus(err) {
					return nil, err
				}
				in = err == nil && branch == o.warehouseID
			}
			here[t.registerID] = in
		}
		if in {
			out = append(out, t)
		}
		if len(out) == maxPushedAtAll {
			break
		}
	}
	return out, nil
}

func (s *Service) dispatchOrderPush(ctx context.Context, orderID, number, orderType string) {
	keys, err := s.vapidKeys()
	if err != nil || keys == nil {
		return
	}
	targets, err := s.pushTargets(ctx, orderID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "pos.online_order.push_list_failed", logging.ErrorAttr(err))
		return
	}
	if len(targets) == 0 {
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
	scope := tenant.FromContext(ctx)
	group, _ := safe.NewErrGroup(ctx)
	group.SetLimit(pushesAtOnce)
	for _, to := range targets {
		group.Go("pos.online.webpush_send", func(gctx context.Context) error {
			err := webpush.Send(gctx, s.pushClient, keys, subject, to.Subscription, msg)
			if errors.Is(err, webpush.ErrSubscriptionGone) {
				_, err = s.deps.DB.Exec(gctx, `UPDATE pos_push_subscriptions SET revoked_at = now(), updated_at = now()
					WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, to.id)
			}
			if err != nil {
				logging.InfraEvent(gctx, slog.LevelWarn, "pos.online_order.push_send_failed",
					slog.String("sub_id", to.id), logging.ErrorAttr(err))
			}
			return nil
		})
	}
	_ = group.Wait()
}

// UsePushClient sends the alerts to staff's browsers through client; nil is the
// guarded one webpush makes itself.
func (s *Service) UsePushClient(client *http.Client) { s.pushClient = client }
