package service

import (
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/captcha"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

// DefaultService is the production implementation of the system [types.Service].
type DefaultService struct {
	*crud.CompositeService
	systemRepo repository.Repository
	authSvc    plugincaps.AuthServicePort
	cfg        config.Config
	// linearBitsSignIn: people sign in with their LinearBits account, so the
	// workspace has no second step or identity provider of its own.
	linearBitsSignIn bool
	workspaceSecrets *secretbox.Box
	openAIKey        string
	auditWriter      audit.Writer
	dbPool           db.Pool
	rdb              *redis.Client
	startedAt        time.Time
	txMgr            db.TxManager
	emailSvc         *platformemail.Service
	eventBus         *events.Bus
	outbox           events.OutboxWriter
	smsSvc           *sms.Service
	captcha          *captcha.Turnstile
	// registry resolves the optional cross-suite ports (employee records,
	// provisioning defaults, customer records) per call.
	registry pluginkit.ServiceRegistry
	// workspaces copies, closes and restores whole workspaces.
	workspaces *workspacedata.Service
}

// NewService constructs a system [DefaultService].
func NewService(deps pluginkit.ServiceDeps, authSvc plugincaps.AuthServicePort, sysRepo repository.Repository) types.Service {
	s := &DefaultService{
		CompositeService: crud.NewCompositeServiceFromDeps(crud.EntityConfigFor("AuditLog", "system"), deps),
		systemRepo:       sysRepo,
		authSvc:          authSvc,
		cfg:              deps.Config,
		linearBitsSignIn: deps.Embedded,
		workspaceSecrets: secretbox.NewWithRotation(deps.Config.EncryptionKey, deps.Config.EncryptionKeysPrevious, "workspace-secrets"),
		openAIKey:        deps.Config.OpenAIAPIKey,
		auditWriter:      deps.Audit,
		dbPool:           deps.DB,
		rdb:              deps.Redis,
		startedAt:        time.Now(),
		txMgr:            deps.TxMgr,
		emailSvc:         deps.EmailSvc,
		eventBus:         deps.EventBus,
		outbox:           deps.Outbox,
		registry:         deps.Registry,
		workspaces:       workspacedata.New(deps.Config, deps.DB, deps.TxMgr),
		smsSvc: sms.NewService(sms.Config{
			AccountSID: deps.Config.TwilioAccountSID,
			AuthToken:  deps.Config.TwilioAuthToken,
			FromNumber: deps.Config.TwilioFromNumber,
		}, deps.EgressPort),
		captcha: captcha.NewTurnstile(deps.Config.TurnstileSiteKey, deps.Config.TurnstileSecret).
			WithExpectations(signupCaptchaExpectations(deps.Config)),
	}
	return s
}
