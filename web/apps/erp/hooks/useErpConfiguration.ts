import { createContext, useContext, useEffect } from 'react';
import type { PlatformModule } from '@linearbits/sdk';

export interface ConfigurationLink {
  readonly href: string;
  readonly title: string;
  readonly description?: string | undefined;
}

export interface ConfigurationApp {
  readonly id: string;
  readonly title: string;
  readonly category: PlatformModule['category'];
  readonly icon: PlatformModule['icon'];
  readonly href: string;
  readonly settings: readonly ConfigurationLink[];
  readonly records: readonly ConfigurationLink[];
}

type NavigationGuard = (leave: () => void) => void;

export type AppPresentation = Pick<ConfigurationApp, 'id' | 'category' | 'icon'>;

export interface ErpConfiguration {
  readonly apps: readonly ConfigurationApp[];
  readonly appPresentation?: (id: string) => AppPresentation | undefined;
  readonly appPath: (id: string) => string | undefined;
  readonly canOpen?: ((href: string) => boolean) | undefined;
}

const EMPTY: ErpConfiguration = { apps: [], appPath: () => undefined };
export const ErpConfigurationContext = createContext(EMPTY);
export const SettingsNavigationContext = createContext<{
  readonly register: (guard: NavigationGuard) => () => void;
  readonly navigate: NavigationGuard;
} | null>(null);

export function useErpConfiguration(): ErpConfiguration {
  return useContext(ErpConfigurationContext);
}

const runImmediately: NavigationGuard = (leave) => leave();

export function useSettingsNavigation(): NavigationGuard {
  return useContext(SettingsNavigationContext)?.navigate ?? runImmediately;
}

export function useSettingsNavigationGuard(guard: NavigationGuard | undefined): void {
  const navigation = useContext(SettingsNavigationContext);
  useEffect(() => guard && navigation?.register(guard), [navigation, guard]);
}
