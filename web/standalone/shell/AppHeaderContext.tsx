import type { ReactNode } from 'react';
import {
  AppHeaderProvider,
  COMPACT_HEADER_PRIMARY_IDS,
  useAppHeader as useBaseAppHeader,
  useAppHeaderExtraNotificationHost,
  useAppHeaderState,
  useHeaderSmallScreen,
  type AppHeaderState,
  type AppHeaderVariant,
} from '@linearbits/shell-kit/chrome/AppHeaderContext';

export {
  AppHeaderProvider,
  COMPACT_HEADER_PRIMARY_IDS,
  useAppHeaderExtraNotificationHost,
  useAppHeaderState,
  useHeaderSmallScreen,
  type AppHeaderState,
  type AppHeaderVariant,
};

export function useAppHeaderActionHostRefs() {
  const { setActionsHost } = useBaseAppHeader({ enabled: false });
  return { setActionsHost };
}

export function useAppHeader(
  options?: Partial<AppHeaderState> & { enabled?: boolean },
) {
  return useBaseAppHeader(options);
}

export function AppHeaderActions({ children }: { children: ReactNode }) {
  const { renderActions } = useBaseAppHeader({ enabled: false });
  return renderActions(children);
}
