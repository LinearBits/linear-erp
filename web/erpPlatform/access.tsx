import { createContext, useContext, useMemo, type ReactNode } from 'react';

export const ERP_PLATFORM_MANAGE_HINT = 'Requires ERP Platform Ops manage access';
export const ERP_PLATFORM_OWNER_HINT = 'Only the LinearBits platform owner can do this';

/**
 * Whether the viewer may change anything in the ERP platform console. It
 * defaults to read-only, so a tab rendered outside the console never shows a
 * write control the server would refuse.
 */
const ErpPlatformAccessContext = createContext({ canManage: false, isOwner: false });

/**
 * `isOwner` marks the LinearBits platform owner. Plan changes, workspace
 * deletion and cross-workspace record access are owner-only on the server,
 * so delegates with the manage grant see them disabled rather than refused.
 */
export function ErpPlatformAccessProvider({
  canManage,
  isOwner = false,
  children,
}: {
  readonly canManage: boolean;
  readonly isOwner?: boolean | undefined;
  readonly children: ReactNode;
}) {
  const value = useMemo(() => ({ canManage, isOwner }), [canManage, isOwner]);
  return (
    <ErpPlatformAccessContext.Provider value={value}>{children}</ErpPlatformAccessContext.Provider>
  );
}

export function useErpPlatformCanManage(): boolean {
  return useContext(ErpPlatformAccessContext).canManage;
}

export function useErpPlatformIsOwner(): boolean {
  return useContext(ErpPlatformAccessContext).isOwner;
}

/** Props for an owner-only control: disabled, with the reason as its tooltip, for delegates. */
export function ownerControl(
  isOwner: boolean,
  busy = false,
): { readonly disabled: boolean; readonly title: string | undefined } {
  return {
    disabled: busy || !isOwner,
    title: isOwner ? undefined : ERP_PLATFORM_OWNER_HINT,
  };
}

/** Records of the platform's own entities stay open to delegates; workspace records do not. */
export function isPlatformEntityName(name: string): boolean {
  return /^platform/i.test(name.trim());
}

/** Props for a mutating control: disabled, with the reason as its tooltip, for view-only access. */
export function manageControl(
  canManage: boolean,
  busy = false,
): { readonly disabled: boolean; readonly title: string | undefined } {
  return {
    disabled: busy || !canManage,
    title: canManage ? undefined : ERP_PLATFORM_MANAGE_HINT,
  };
}
