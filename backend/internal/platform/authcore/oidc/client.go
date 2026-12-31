package oidc

import (
	"container/list"
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/sync/singleflight"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

const (
	stateTTL         = 10 * time.Minute
	maxPendingLogins = 4096
)

// Config holds OIDC provider settings from environment.
type Config struct {
	Issuer        string
	ClientID      string
	ClientSecret  string
	ProviderLabel string
	// TrustProviderEmail is an admin opt-in for IdPs that never send
	// email_verified (Entra ID / Azure AD): an email without the claim is then
	// treated as verified for account linking.
	TrustProviderEmail bool
}

func (c Config) Enabled() bool {
	return strings.TrimSpace(c.Issuer) != "" &&
		strings.TrimSpace(c.ClientID) != "" &&
		strings.TrimSpace(c.ClientSecret) != ""
}

func (c Config) Label() string {
	if l := strings.TrimSpace(c.ProviderLabel); l != "" {
		return l
	}
	return "SSO"
}

type pendingLogin struct {
	redirectURI     string
	tenantWorkspace string
	issuer          string
	clientID        string
	nonce           string
	expiresAt       time.Time
	elem            *list.Element
}

// Client wraps OIDC discovery, authorization URLs, and code exchange.
type Client struct {
	cfg Config
	// httpClient makes every call to the provider. The issuer is
	// tenant-configured and its discovery document names the token and JWKS
	// endpoints, so all of them go through the SSRF-hardened client.
	httpClient *http.Client
	initGroup  singleflight.Group
	maxStates  int
	stateStore StateStore

	mu         sync.Mutex
	provider   *oidc.Provider
	oauth2     oauth2.Config
	states     map[string]pendingLogin
	stateOrder list.List
}

func NewClient(cfg Config) *Client {
	return &Client{
		cfg:        cfg,
		httpClient: safehttp.NewClient(5 * time.Second),
		maxStates:  maxPendingLogins,
		states:     make(map[string]pendingLogin),
	}
}

// WithStateStore configures a shared store (e.g. Redis) for pending OIDC login
// states so logins survive restarts and work across multiple API instances.
func (c *Client) WithStateStore(store StateStore) *Client {
	if c != nil && store != nil {
		c.stateStore = store
	}
	return c
}

func (c *Client) stateCap() int {
	if c.maxStates > 0 {
		return c.maxStates
	}
	return maxPendingLogins
}

func (c *Client) Enabled() bool {
	return c != nil && c.cfg.Enabled()
}

func (c *Client) Label() string {
	if c == nil {
		return "SSO"
	}
	return c.cfg.Label()
}

// init discovers the provider once and returns it with the OAuth2 config for
// this login's redirect URI. Network discovery runs outside c.mu so slow or
// unreachable IdPs do not stall concurrent state exchanges, and concurrent cold
// callers coalesce via singleflight.
func (c *Client) init(ctx context.Context, redirectURI string) (*oidc.Provider, oauth2.Config, error) {
	c.mu.Lock()
	if c.provider != nil {
		provider := c.provider
		oauth2Cfg := c.oauth2
		c.mu.Unlock()
		oauth2Cfg.RedirectURL = redirectURI
		return provider, oauth2Cfg, nil
	}
	httpClient := c.httpClient
	c.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, oauth2.Config{}, err
	}

	issuer := strings.TrimRight(c.cfg.Issuer, "/")
	ch := c.initGroup.DoChan("init", func() (any, error) {
		c.mu.Lock()
		if c.provider != nil {
			p := c.provider
			c.mu.Unlock()
			return p, nil
		}
		c.mu.Unlock()

		discoverCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		provider, err := oidc.NewProvider(oidc.ClientContext(discoverCtx, httpClient), issuer)
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		c.provider = provider
		c.oauth2 = oauth2.Config{
			ClientID:     c.cfg.ClientID,
			ClientSecret: c.cfg.ClientSecret,
			Endpoint:     provider.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		}
		c.mu.Unlock()
		return provider, nil
	})

	select {
	case <-ctx.Done():
		return nil, oauth2.Config{}, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			err := fmt.Errorf("oidc discovery: %w", res.Err)
			logging.LogInfraFailure(ctx, "auth.oidc.discovery_failed", "auth.oidc.Client.init", "discovery", err)
			return nil, oauth2.Config{}, err
		}
	}

	c.mu.Lock()
	provider := c.provider
	oauth2Cfg := c.oauth2
	c.mu.Unlock()
	oauth2Cfg.RedirectURL = redirectURI
	return provider, oauth2Cfg, nil
}

// BeginLogin returns an authorization URL and opaque state for the browser redirect.
func (c *Client) BeginLogin(
	ctx context.Context,
	redirectURI, tenantWorkspace string,
) (authURL, state string, err error) {
	if !c.Enabled() {
		return "", "", fmt.Errorf("oidc is not configured")
	}
	redirectURI = strings.TrimSpace(redirectURI)
	if redirectURI == "" {
		return "", "", fmt.Errorf("redirect_uri is required")
	}
	_, oauth2Cfg, err := c.init(ctx, redirectURI)
	if err != nil {
		return "", "", err
	}

	state, err = randomState()
	if err != nil {
		logging.LogInfraFailure(ctx, "auth.oidc.random_state_failed", "auth.oidc.Client.BeginLogin", "random_state", err)
		return "", "", err
	}
	// Per-login nonce: bound to this state and verified against the id_token's
	// nonce claim in Exchange to mitigate id_token replay.
	nonce, err := randomState()
	if err != nil {
		logging.LogInfraFailure(ctx, "auth.oidc.random_nonce_failed", "auth.oidc.Client.BeginLogin", "random_nonce", err)
		return "", "", err
	}

	now := time.Now()
	issuer := strings.TrimRight(strings.TrimSpace(c.cfg.Issuer), "/")
	clientID := strings.TrimSpace(c.cfg.ClientID)
	pending := PendingState{
		RedirectURI:     redirectURI,
		TenantWorkspace: strings.TrimSpace(tenantWorkspace),
		Issuer:          issuer,
		ClientID:        clientID,
		Nonce:           nonce,
		ExpiresAt:       now.Add(stateTTL),
	}
	if c.stateStore != nil {
		if err := c.stateStore.Put(ctx, state, pending, stateTTL); err != nil {
			logging.LogInfraFailure(ctx, "auth.oidc.state_store_put_failed", "auth.oidc.Client.BeginLogin", "state_put", err)
			return "", "", err
		}
	} else {
		c.mu.Lock()
		c.putStateLocked(state, pendingLogin{
			redirectURI:     pending.RedirectURI,
			tenantWorkspace: pending.TenantWorkspace,
			issuer:          pending.Issuer,
			clientID:        pending.ClientID,
			nonce:           pending.Nonce,
			expiresAt:       pending.ExpiresAt,
		}, now)
		c.mu.Unlock()
	}

	return oauth2Cfg.AuthCodeURL(
		state,
		oauth2.AccessTypeOffline,
		oauth2.SetAuthURLParam("nonce", nonce),
	), state, nil
}

// ExchangeResult holds verified identity claims from the IdP.
//
// Issuer + Subject form the stable, IdP-verified identity. Callers should prefer
// matching local accounts on (Issuer, Subject) and only fall back to Email when
// the email was verified by the IdP (enforced in Exchange via email_verified).
type ExchangeResult struct {
	Email string
	// EmailVerified is true when the IdP asserted email_verified=true, or when
	// it omitted the claim and the provider is configured with
	// TrustProviderEmail. Linking an existing local account by email requires it.
	EmailVerified   bool
	Subject         string
	Issuer          string
	TenantWorkspace string
}

// Exchange validates state and exchanges an authorization code for verified email/sub.
func (c *Client) Exchange(ctx context.Context, state, code string) (*ExchangeResult, error) {
	return c.exchange(ctx, state, code, "", false)
}

// ExchangeForWorkspace validates state (including exact issuer, client_id, and
// tenant_workspace binding) before exchanging the authorization code.
func (c *Client) ExchangeForWorkspace(ctx context.Context, state, code, tenantWorkspace string) (*ExchangeResult, error) {
	return c.exchange(ctx, state, code, tenantWorkspace, true)
}

func (c *Client) exchange(ctx context.Context, state, code, tenantWorkspace string, checkWorkspace bool) (*ExchangeResult, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("oidc is not configured")
	}
	state = strings.TrimSpace(state)
	code = strings.TrimSpace(code)
	if state == "" || code == "" {
		return nil, fmt.Errorf("state and code are required")
	}

	var pending PendingState
	var ok bool
	if c.stateStore != nil {
		var err error
		pending, ok, err = c.stateStore.Consume(ctx, state)
		if err != nil {
			logging.LogInfraFailure(ctx, "auth.oidc.state_store_consume_failed", "auth.oidc.Client.Exchange", "state_consume", err)
			return nil, err
		}
	} else {
		c.mu.Lock()
		inMem, found := c.states[state]
		if found {
			if inMem.elem != nil {
				c.stateOrder.Remove(inMem.elem)
			}
			delete(c.states, state)
		}
		c.mu.Unlock()
		ok = found && !time.Now().After(inMem.expiresAt)
		pending = PendingState{
			RedirectURI:     inMem.redirectURI,
			TenantWorkspace: inMem.tenantWorkspace,
			Issuer:          inMem.issuer,
			ClientID:        inMem.clientID,
			Nonce:           inMem.nonce,
			ExpiresAt:       inMem.expiresAt,
		}
	}
	if !ok {
		return nil, fmt.Errorf("invalid or expired oidc state")
	}

	expectedIssuer := strings.TrimRight(strings.TrimSpace(c.cfg.Issuer), "/")
	expectedClientID := strings.TrimSpace(c.cfg.ClientID)
	if strings.TrimRight(strings.TrimSpace(pending.Issuer), "/") != expectedIssuer || pending.Issuer == "" {
		return nil, fmt.Errorf("oidc state issuer mismatch")
	}
	if strings.TrimSpace(pending.ClientID) != expectedClientID || pending.ClientID == "" {
		return nil, fmt.Errorf("oidc state client_id mismatch")
	}
	if checkWorkspace && strings.TrimSpace(pending.TenantWorkspace) != strings.TrimSpace(tenantWorkspace) {
		return nil, fmt.Errorf("oidc state tenant_workspace mismatch")
	}

	provider, oauth2Cfg, err := c.init(ctx, pending.RedirectURI)
	if err != nil {
		return nil, err
	}

	// The token endpoint comes from the provider's discovery document.
	token, err := oauth2Cfg.Exchange(oidc.ClientContext(ctx, c.httpClient), code)
	if err != nil {
		err = fmt.Errorf("oidc code exchange: %w", err)
		logging.LogInfraFailure(ctx, "auth.oidc.exchange_failed", "auth.oidc.Client.Exchange", "code_exchange", err)
		return nil, err
	}

	rawID, ok := token.Extra("id_token").(string)
	if !ok || rawID == "" {
		return nil, fmt.Errorf("oidc response missing id_token")
	}

	verifier := provider.Verifier(&oidc.Config{ClientID: c.cfg.ClientID})
	idToken, err := verifier.Verify(ctx, rawID)
	if err != nil {
		err = fmt.Errorf("oidc id_token verify: %w", err)
		logging.LogInfraFailure(ctx, "auth.oidc.verify_failed", "auth.oidc.Client.Exchange", "id_token_verify", err)
		return nil, err
	}

	var claims struct {
		Email         string `json:"email"`
		EmailVerified *bool  `json:"email_verified"`
		Sub           string `json:"sub"`
		Nonce         string `json:"nonce"`
	}
	if err := idToken.Claims(&claims); err != nil {
		err = fmt.Errorf("oidc claims: %w", err)
		logging.LogInfraFailure(ctx, "auth.oidc.claims_failed", "auth.oidc.Client.Exchange", "claims", err)
		return nil, err
	}

	// Replay / code-injection mitigation: the nonce minted in BeginLogin must be
	// echoed back in the id_token. A missing or mismatched nonce means the token
	// was not issued for this login attempt.
	if pending.Nonce != "" && claims.Nonce != pending.Nonce {
		return nil, fmt.Errorf("oidc id_token nonce mismatch")
	}

	// Account-takeover mitigation: never trust an unverified email for local
	// account matching. If the IdP explicitly marks the email unverified, reject.
	// The (issuer, sub) pair is the stable, verified identity; email is only a
	// matching convenience and is trusted when email_verified is true (or absent
	// for a fully trusted internal IdP — trust assumption rests on cfg.Issuer).
	if claims.EmailVerified != nil && !*claims.EmailVerified {
		return nil, fmt.Errorf("oidc email is not verified")
	}

	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if email == "" {
		return nil, fmt.Errorf("oidc token did not include email")
	}

	return &ExchangeResult{
		Email:           email,
		EmailVerified:   emailVerified(claims.EmailVerified, c.cfg.TrustProviderEmail),
		Subject:         strings.TrimSpace(claims.Sub),
		Issuer:          strings.TrimRight(strings.TrimSpace(c.cfg.Issuer), "/"),
		TenantWorkspace: pending.TenantWorkspace,
	}, nil
}

// emailVerified decides whether an id_token email may be used to link an
// existing account. Only an explicit true counts, unless the admin opted in to
// trusting a provider that omits the claim.
func emailVerified(claim *bool, trustProvider bool) bool {
	if claim != nil {
		return *claim
	}
	return trustProvider
}

func (c *Client) putStateLocked(state string, p pendingLogin, now time.Time) {
	c.pruneLocked(now)
	if old, exists := c.states[state]; exists {
		if old.elem != nil {
			c.stateOrder.Remove(old.elem)
		}
		delete(c.states, state)
	}
	capLimit := c.stateCap()
	for len(c.states) >= capLimit {
		front := c.stateOrder.Front()
		if front == nil {
			for k := range c.states {
				delete(c.states, k)
				break
			}
			continue
		}
		evictKey := front.Value.(string)
		c.stateOrder.Remove(front)
		delete(c.states, evictKey)
	}
	p.elem = c.stateOrder.PushBack(state)
	c.states[state] = p
}

func (c *Client) pruneLocked(now time.Time) {
	for front := c.stateOrder.Front(); front != nil; {
		next := front.Next()
		k := front.Value.(string)
		v, ok := c.states[k]
		if !ok {
			c.stateOrder.Remove(front)
			front = next
			continue
		}
		if now.After(v.expiresAt) {
			c.stateOrder.Remove(front)
			delete(c.states, k)
			front = next
			continue
		}
		break
	}
	if len(c.states) > c.stateOrder.Len() {
		for k, v := range c.states {
			if v.elem == nil && now.After(v.expiresAt) {
				delete(c.states, k)
			}
		}
	}
}

func randomState() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
