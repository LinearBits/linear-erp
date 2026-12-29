/**
 * Unscoped platform-operator and specialized ERP backend APIs:
 * `/api/platform/*`, `/api/v1/platform/*`, `/api/v1/observability/*`,
 * `/api/v1/export/*`, `/api/v1/ai/chat`, `/openapi.json`, `/api/v1/templates/*`,
 * `/api/v1/billing/*`, `/api/v1/giftcards/*`, `/api/v1/loyalty/*`, and
 * `/api/v1/code-revisions/*`.
 */
export {
  fetchPlatformEnablementMatrix,
  setPlatformTenantModuleEnabled,
  togglePlatformPlugin,
} from './platformPlugins';
export {
  askErpAi,
  exportErpEntities,
  fetchErpOpenApiSpec,
  fetchTenantBillingOverview,
  fetchTenantIpAllowlist,
  openBillingPortal,
  previewErpTemplate,
  saveTemplatePartial,
  startBillingCheckout,
  updateTenantIpAllowlist,
  validateErpTemplate,
} from './platformTenantApis';
export type {
  BillingCheckoutRequest,
  ErpAiChatRequest,
  ErpAiChatResponse,
  ErpExportRequest,
  TenantIpAllowlistSettings,
} from './platformTenantApis';
export {
  assignPlatformTenantAdmin,
  deletePlatformAnnouncement,
  deletePlatformDlqEntry,
  deletePlatformLogicTemplate,
  deletePlatformTenant,
  deletePlatformWorkflowTemplate,
  fetchActiveAnnouncements,
  fetchObservabilityInsights,
  fetchPlatformAccessRows,
  fetchPlatformAnnouncements,
  fetchPlatformAuditLogs,
  fetchPlatformDemoRequests,
  fetchPlatformDlq,
  fetchPlatformLogLevel,
  fetchPlatformLogicTemplates,
  fetchPlatformMetricsSummary,
  fetchPlatformPlans,
  fetchPlatformSystemHealth,
  fetchPlatformSystemSettings,
  fetchPlatformTenantSummaries,
  fetchPlatformTenants,
  fetchPlatformWorkflowTemplates,
  replayPlatformDlqEntry,
  savePlatformAnnouncement,
  savePlatformLogicTemplate,
  savePlatformPlan,
  savePlatformSystemSetting,
  savePlatformWorkflowTemplate,
  setDemoRequestHandled,
  setPlatformTenantActive,
  updatePlatformLogLevel,
} from './platformOpsApi';
export type {
  PlatformAnnouncement,
  PlatformAuditLogRow,
  PlatformMetricsSummary,
  PlatformPlan,
  PlatformTenantSummary,
  RouteLatencySummary,
} from './platformOpsApi';
export {
  browsePlatformEntity,
  checkTenantHostAvailability,
  decidePlatformFeatureFlagRevision,
  deletePlatformUser,
  fetchPlatformFeatureFlagRevisions,
  fetchPlatformUsers,
  provisionNewTenant,
  resetPlatformUserMfa,
  submitPlatformFeatureFlags,
  updatePlatformUser,
} from './platformGovernanceApi';
export type {
  HostAvailabilityResult,
  PlatformFeatureFlagRevision,
  PlatformUserRow,
  ProvisionTenantPayload,
} from './platformGovernanceApi';
export {
  fetchPlatformDeletedWorkspaceContents,
  fetchPlatformDeletedWorkspaces,
  holdPlatformWorkspaceErasure,
  restorePlatformTenant,
} from './deletedWorkspacesApi';
export type { PlatformDeletedWorkspace } from './deletedWorkspacesApi';
