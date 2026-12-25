package system

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var systemManifest = pluginkit.New("system").
	Title("System").
	Description("Tenant provisioning and workspace settings, signup, audit logs, custom fields, document locks and the tenant IP allowlist.").
	Core().
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
		pluginkit.Capability(plugincaps.CapAuthService),
	).
	// Cross-suite rows reached through their owners when those suites run:
	// the owner's employee record and a new company's first operational defaults,
	// payslip recipients, workflow owners and store customer emails.
	Uses(
		pluginkit.Capability(plugincaps.CapHRAccounts),
		pluginkit.Capability(plugincaps.CapInventoryProvisioning),
		pluginkit.Capability(plugincaps.CapPOSProvisioning),
		pluginkit.Capability(plugincaps.CapFinanceProvisioning),
		pluginkit.Capability(plugincaps.CapTaxProvisioning),
		pluginkit.Capability(plugincaps.CapPayrollPayslips),
		pluginkit.Capability(plugincaps.CapWorkflowOwner),
		pluginkit.Capability(plugincaps.CapCustomerSignup),
	).
	Provides(pluginkit.Capability(plugincaps.CapSystemLookup)).
	EntityWithListPolicy("tenant", "tenants", pluginkit.FlagArchivable|pluginkit.FlagDefaultActive, []string{"is_active"}, nil).
	WithEntityReadOnly().
	// A company save keeps the profile and the settings jsonb. It cannot mark the
	// company system or sample, and it cannot invent a status.
	EntityWithRestrictedFields("company", "companies", pluginkit.FlagTenantScoped|pluginkit.FlagArchivable|pluginkit.FlagDefaultActive, []string{
		"is_system", "is_sample",
	}).
	// Plugin sync owns the catalog. A generic save cannot create a module or mark one core or system.
	EntityWithListPolicy("module", "modules", pluginkit.FlagGlobal, []string{"code", "is_active", "is_core"}, []string{"display_order"}).
	WithEntityReadOnly().
	// The module toggle writes the row. A generic save cannot enable it, change
	// what was paid, or invent a status.
	EntityWithListPolicy("tenantmodule", "tenant_modules", pluginkit.FlagTenantScoped, []string{"module_code", "module_id"}, nil).
	WithEntityReadOnly().
	EntityWithListPolicy("auditlog", "audit_logs", pluginkit.FlagStandardIsolation, []string{
		"user_id", "entity_type", "entity_id", "entity_name", "action", "severity",
	}, nil).
	WithEntityReadOnly().
	// Module settings stay editable. A generic save cannot mark a value encrypted,
	// public, or system, and cannot store a secret. updateTenantSsoConfig owns secrets.
	EntityWithRestrictedFieldsAndListPolicy("systemsetting", "system_settings", pluginkit.FlagStandardIsolation, []string{
		"is_encrypted", "is_system", "is_public",
	}, []string{"category", "setting_key", "key"}, nil).
	// Feature flags are read from these rows. A generic write cannot turn one on.
	EntityWithListPolicy("companysettings", "company_settings", pluginkit.FlagStandardIsolation, []string{"key"}, nil).
	WithEntityReadOnly().
	EntityWithPolicy("entityrevisions", "entity_revisions", pluginkit.FlagStandardIsolation).
	WithEntityReadOnly().
	// A request starts pending. The inbox or a POS cancel moves it. A decided
	// request stays decided.
	EntityWithListPolicy("approvalworkflow", "approval_workflows", pluginkit.FlagStandardIsolation, []string{
		"entity_type", "entity_id",
	}, nil).
	WithEntityLifecycle([]string{"pending", "approved", "rejected", "cancelled"}, "pending", []string{"entity_type", "entity_id"}).
	// A chain routes the approval requests of one record type through ordered
	// stages. A save is checked as the whole chain (approvalchain.Normalize).
	EntityWithListPolicy("approvalchain", "approval_chains", pluginkit.FlagStandardIsolation, []string{
		"record_type", "is_active",
	}, nil).
	// A workflow or a mention creates the row unread. The recipient may mark it
	// read or delete it. A save cannot rewrite it or mark someone else's read.
	EntityWithListPolicy("notification", "notifications", pluginkit.FlagStandardIsolation, []string{
		"auth_user_id", "is_read", "priority", "type", "entity_type", "entity_id",
	}, nil).
	// subscriptionplan → subscriptions module; transactionledger → finance module;
	// leavetype → hr module; importhistory → export module; templatepartial → templates module; package → catalog module;
	// document, documentversion, kbbookmark → knowledge module; task, tasktemplate, comment → collaboration module.
	// A sale or return writes the record. A generic write cannot replay one.
	EntityWithPolicy("idempotencyrecord", "idempotency_records", pluginkit.FlagStandardIsolation).
	WithEntityReadOnly().
	PermSet("approvalworkflow", "approve").
	PermSet("customfield", "manage").
	PermSet("settings", "view", "configure").
	PermSet("tenant", "admin").
	PermSet("privacyrequest", "view", "create", "approve", "export", "configure").
	Functions("checkTenantHostAvailability", "createPrivacyRequest", "decideApprovalRequest", "decidePrivacyRequest", "deleteTenantSsoConfig", "deleteTenantWorkspace", "documentLocking", "endApprovalStandIn", "getCompanyMail", "getCompanyText", "getModuleSettings", "getMyApprovalRequests", "getOnlinePayments", "getPendingApprovals", "getPlatformIntegrationStatus", "getPrivacyCopyLink", "getPrivacyRequest", "getPrivacySettings", "getTenantSsoConfig", "getTenantWorkspacePolicies", "getWorkspaceExportLink", "getWorkspaceSignInRules", "getWorkspaceUsage", "listApprovalStandIns", "listCustomFields", "listPrivacyRequests", "listWorkspaceExports", "orderCustomFields", "provisionNewTenant", "publicRegisterCustomer", "removeCompanyMail", "removeCompanyText", "removeOnlinePayments", "requestWorkspaceExport", "retireCustomField", "saveApprovalStandIn", "saveCompanyMail", "saveCompanyText", "saveCustomField", "saveModuleSettings", "saveOnlinePayments", "savePrivacySettings", "updateTenantSsoConfig", "updateTenantWorkspacePolicies", "updateWorkspaceSignInRules").
	Routes("/system").
	PublicRoutes("/payment-webhooks", "/text-replies").
	Publishes("company.provisioned").
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	Build()

func (m *SystemModule) Manifest() pluginkit.Manifest { return systemManifest }

var _ pluginkit.Plugin = (*SystemModule)(nil)
