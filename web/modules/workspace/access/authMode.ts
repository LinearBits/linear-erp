import { useErpBootstrap } from '@erp/hooks/useErpSession';

/**
 * How people sign in to the workspace. `linearbits`: each person's LinearBits
 * account (this app always embeds ERP, so that is the default). `workspace`:
 * a standalone ERP build's own passwords, single sign-on, two-step policy and
 * sessions.
 */
type ErpAuthMode = 'linearbits' | 'workspace';

const WORKSPACE_MODES = new Set(['workspace', 'standalone', 'password', 'erp', 'local']);

/** Reads `authMode` off the bootstrap; missing or unknown values mean LinearBits sign-in. */
export function erpAuthModeOf(bootstrap: unknown): ErpAuthMode {
  const raw =
    bootstrap && typeof bootstrap === 'object'
      ? (bootstrap as { readonly authMode?: unknown }).authMode
      : undefined;
  return typeof raw === 'string' && WORKSPACE_MODES.has(raw.trim().toLowerCase())
    ? 'workspace'
    : 'linearbits';
}

export function useErpAuthMode(): ErpAuthMode {
  return erpAuthModeOf(useErpBootstrap().data);
}
