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
export * from './platformTenantApis';
export * from './platformOpsApi';
export * from './platformGovernanceApi';
export {
  fetchPlatformDeletedWorkspaceContents,
  fetchPlatformDeletedWorkspaces,
  holdPlatformWorkspaceErasure,
  restorePlatformTenant,
} from './deletedWorkspacesApi';
export type { PlatformDeletedWorkspace } from './deletedWorkspacesApi';
