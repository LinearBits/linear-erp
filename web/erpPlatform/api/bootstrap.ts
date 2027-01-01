import type { PermissionMap } from '@linearbits/sdk';
import { readCustomFields, type ErpCustomField } from './customFields';

export interface ErpBootstrapCompany {
  readonly id: string;
  readonly name: string;
  readonly currency?: string | undefined;
  /** IANA zone the company keeps its books in. */
  readonly timezone?: string | undefined;
  readonly isDefault: boolean;
}

export interface ErpBootstrapRole {
  readonly role: string;
  /** A custom role's own name; empty for a built-in role. */
  readonly name: string;
  /** The locations the role is limited to; empty is the whole company. */
  readonly warehouseIds: readonly string[];
}

export interface ErpBootstrap {
  /** Backend module codes enabled for this tenant (lowercase). */
  readonly enabledModules: ReadonlySet<string>;
  readonly companies: readonly ErpBootstrapCompany[];
  /** The company the server works in for this session: the one opened, else the role's own. */
  readonly companyId?: string | undefined;
  readonly permissions: PermissionMap | null;
  /** The role this session acts as in its workspace and company (`tenant_admin`, `manager`, …). */
  readonly role: string | undefined;
  /** Every role this session acts under, strongest first; their permissions add up. */
  readonly roles?: readonly ErpBootstrapRole[] | undefined;
  /** Fields the session's roles hide, by record type. */
  readonly hiddenFields?: Readonly<Record<string, readonly string[]>> | undefined;
  /** Fields they show and do not let change, by record type. */
  readonly readOnlyFields?: Readonly<Record<string, readonly string[]>> | undefined;
  /** The company's own fields in use, of every record type, in order. */
  readonly customFields?: readonly ErpCustomField[] | undefined;
  /** `linearbits` when the LinearBits session signs people in; `erp` on a standalone ERP. */
  readonly authMode?: string | undefined;
  /** Sent to the administrator of a shop's own install while its backups have stopped. */
  readonly lateBackup?: ErpLateBackup | undefined;
  /** True when the signed-in LinearBits Platform Owner opened this workspace. */
  readonly isPlatformOwner?: boolean | undefined;
  /** True when the open workspace is the internal LinearBits Platform system workspace. */
  readonly isSystemWorkspace?: boolean | undefined;
}

export interface ErpLateBackup {
  /** Missing when no good backup was ever made. */
  readonly lastGoodAt?: string | undefined;
  readonly lastError?: string | undefined;
}

/**
 * Plugin ids whose `modules.code` differs (backend/erp/internal/platform/pluginkit/module_codes.go).
 * The enabled set holds both spellings so a manifest may name either.
 */
const PLUGIN_MODULE_CODES: Readonly<Record<string, string>> = {
  finance: 'accounting',
  dashboard: 'core_dashboard',
  platform_admin_entities: 'platform_admin',
  platformadmin: 'platform_admin',
  knowledge: 'knowledge_management',
};

function asText(value: unknown): string | undefined {
  return typeof value === 'string' && value.trim() ? value.trim() : undefined;
}

function bootstrapRoles(value: unknown): readonly ErpBootstrapRole[] {
  if (!Array.isArray(value)) return [];
  return (value as Record<string, unknown>[]).flatMap((entry) => {
    const role = asText(entry?.['role']);
    if (!role) return [];
    const limits = entry['warehouseIds'];
    return [
      {
        role,
        name: asText(entry['name']) ?? '',
        warehouseIds: Array.isArray(limits) ? limits.filter((id) => typeof id === 'string') : [],
      },
    ];
  });
}

function bootstrapFields(value: unknown): Readonly<Record<string, readonly string[]>> {
  if (!value || typeof value !== 'object') return {};
  return Object.fromEntries(
    Object.entries(value).map(([entity, fields]) => [entity, Array.isArray(fields) ? fields : []]),
  );
}

function lateBackup(value: unknown): ErpLateBackup | undefined {
  if (!value || typeof value !== 'object') return undefined;
  const raw = value as Record<string, unknown>;
  return { lastGoodAt: asText(raw['lastGoodAt']), lastError: asText(raw['lastError']) };
}

/** Reads the answer of `/api/v1/bootstrap/context`. */
export function readBootstrap(raw: Record<string, unknown> | null): ErpBootstrap {
  const enabled = new Set<string>();
  const plugins = raw?.['plugins'];
  if (Array.isArray(plugins)) {
    for (const entry of plugins as Record<string, unknown>[]) {
      const code = asText(entry?.['id'])?.toLowerCase();
      if (!code || entry['enabled'] === false) continue;
      enabled.add(code);
      const alias = PLUGIN_MODULE_CODES[code];
      if (alias) enabled.add(alias);
    }
  }
  const companies: ErpBootstrapCompany[] = [];
  if (Array.isArray(raw?.['companies'])) {
    for (const entry of raw['companies'] as Record<string, unknown>[]) {
      const id = asText(entry['company_id']) ?? asText(entry['id']);
      if (!id || entry['archived'] === true || entry['is_active'] === false) continue;
      companies.push({
        id,
        name: asText(entry['company_name']) ?? asText(entry['name']) ?? 'Company',
        currency: asText(entry['currency']),
        timezone: asText(entry['timezone']),
        isDefault: entry['is_default'] === true,
      });
    }
  }
  const perms = raw?.['effectivePermissions'];
  return {
    enabledModules: enabled,
    companies,
    companyId: asText(raw?.['companyId']),
    permissions: perms && typeof perms === 'object' ? (perms as PermissionMap) : null,
    role: asText(raw?.['role']),
    roles: bootstrapRoles(raw?.['roles']),
    hiddenFields: bootstrapFields(raw?.['hiddenFields']),
    readOnlyFields: bootstrapFields(raw?.['readOnlyFields']),
    customFields: readCustomFields(raw?.['customFields']),
    authMode: asText(raw?.['authMode']),
    lateBackup: lateBackup(raw?.['lateBackup']),
    isPlatformOwner: raw?.['isPlatformOwner'] === true,
    isSystemWorkspace: raw?.['isSystemWorkspace'] === true,
  };
}
