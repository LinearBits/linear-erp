import type { ReactNode } from 'react';
import {
  AppHeaderContextPortal,
  AppHeaderProvider,
  COMPACT_HEADER_PRIMARY_IDS,
  SidebarPulsePortal,
  useAppHeader as useBaseAppHeader,
  useAppHeaderContextMounted,
  useAppHeaderExtraNotificationHost,
  useAppHeaderState,
  useHeaderSmallScreen,
  useSidebarPulseHostSetter,
  type AppHeaderState,
  type AppHeaderVariant,
} from '@linearbits/shell-kit/chrome/AppHeaderContext';

export {
  AppHeaderContextPortal,
  AppHeaderProvider,
  COMPACT_HEADER_PRIMARY_IDS,
  SidebarPulsePortal,
  useAppHeaderContextMounted,
  useAppHeaderExtraNotificationHost,
  useAppHeaderState,
  useHeaderSmallScreen,
  useSidebarPulseHostSetter,
  type AppHeaderState,
  type AppHeaderVariant,
};

export function useAppHeaderActionHostRefs() {
  const { setActionsHost } = useBaseAppHeader({ enabled: false });
  return { setActionsHost };
}

export function useAppHeader(options?: Partial<AppHeaderState> & { enabled?: boolean }) {
  return useBaseAppHeader(options);
}

export function AppHeaderActions({ children }: { children: ReactNode }) {
  const { renderActions } = useBaseAppHeader({ enabled: false });
  return renderActions(children);
}
