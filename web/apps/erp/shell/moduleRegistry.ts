import type { ComponentType } from 'react';
import { moduleNeedsWorkspace, type PlatformModule } from '@linearbits/sdk';
import type { LogicFlowDialogProps } from '@erp/components/logicFlowContext';
import { NATIVE_PLATFORM_MODULES } from '@/lib/navigation/platformModules';
import { installedErpModules } from '@/lib/extensions/erpContributions';
import { ACTIVE_ERP_SUITES, filterErpModulesBySuites, mergeErpModules } from './moduleMenu';

/**
 * Every platform module is a folder with a `module.ts` manifest exporting
 * `defineModule(...)`. Manifests are eager here, entity definitions included,
 * so only ERP routes import this file; menus read `moduleMenu.ts`. Pages stay
 * lazy behind `load()`.
 */
const manifests = import.meta.glob<{ default: PlatformModule }>(
  ['../../../modules/*/*/module.ts', '!../../../modules/*/_*/module.ts'],
  {
    eager: true,
  },
);

export const ERP_ALL_MODULES: readonly PlatformModule[] = mergeErpModules(
  [...NATIVE_PLATFORM_MODULES, ...Object.values(manifests).map((m) => m.default)],
  installedErpModules,
);

export const ERP_MODULES: readonly PlatformModule[] = filterErpModulesBySuites(
  ERP_ALL_MODULES,
  ACTIVE_ERP_SUITES,
);

/**
 * True when the module talks to the embedded ERP runtime (`/api/v1`): a
 * workspace-only module, or one that names backend modules or entity tables.
 */
export function moduleNeedsErpRuntime(module: PlatformModule): boolean {
  return moduleNeedsWorkspace(module);
}

const guestWorkflowLoaders = import.meta.glob<{ default: ComponentType }>(
  '../../../modules/*/*/pages/SharedWorkflowPage.tsx',
);
const posTerminalLoaders = import.meta.glob<{ default: ComponentType }>(
  '../../../modules/sales/pos/pages/PosTerminalPage.tsx',
);
const posCustomerScreenLoaders = import.meta.glob<{ default: ComponentType }>(
  '../../../modules/sales/pos/pages/CustomerScreenPage.tsx',
);
const logicFlowDialogLoaders = import.meta.glob<{ default: ComponentType<LogicFlowDialogProps> }>(
  '../../../modules/automation/workflow/components/LogicFlowDialog.tsx',
);

/**
 * Resolves the shared Logic Flow & Decision Tree canvas dialog registered by
 * the active workflow module through glob discovery so `apps/erp` never imports
 * `modules/` directly.
 */
export async function loadLogicFlowDialog(): Promise<{
  default: ComponentType<LogicFlowDialogProps>;
}> {
  const loader = Object.values(logicFlowDialogLoaders)[0];
  if (!ERP_MODULES.some((m) => m.id === 'workflow')) {
    return { default: () => null };
  }
  if (!loader) {
    throw new Error('The Logic Flow dialog could not be loaded. Reload or restart the dev server.');
  }
  return loader();
}

/**
 * Resolves the guest shared-workflow page registered by the active workflow
 * module through glob discovery so shell routing avoids direct module imports.
 */
export async function loadSharedWorkflowPage(): Promise<{ default: ComponentType }> {
  const loader = Object.values(guestWorkflowLoaders)[0];
  if (!loader || !ERP_MODULES.some((m) => m.id === 'workflow')) {
    return { default: () => null };
  }
  return loader();
}

/**
 * Resolves the standalone shop POS terminal page registered by the active POS
 * module through glob discovery so shell routing avoids direct module imports.
 */
export async function loadPosTerminalPage(): Promise<{ default: ComponentType }> {
  const loader = Object.values(posTerminalLoaders)[0];
  if (!loader || !ERP_MODULES.some((m) => m.id === 'pos')) {
    return { default: () => null };
  }
  return loader();
}

/** The screen a shopper reads: no account, no app around it. */
export async function loadPosCustomerScreenPage(): Promise<{ default: ComponentType }> {
  const loader = Object.values(posCustomerScreenLoaders)[0];
  if (!loader || !ERP_MODULES.some((m) => m.id === 'pos')) {
    return { default: () => null };
  }
  return loader();
}
