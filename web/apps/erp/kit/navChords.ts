import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';

export interface ErpNavChord {
  /** Second key pressed after `g` (lowercase single letter). */
  readonly key: string;
  readonly label: string;
  readonly href: string;
  /** Optional module id required to be enabled & visible; omit for universal ERP routes. */
  readonly moduleId?: string | undefined;
}

/**
 * Global two-key navigation chords (`g` then second key), ported from archived
 * linear-erp's `shortcutRegistry.ts` and aligned with unified ERP routes.
 */
export const ERP_NAV_CHORDS: readonly ErpNavChord[] = [
  { key: 'h', label: 'ERP Home', href: ERP_PATHS.home },
  { key: 'a', label: 'Apps', href: ERP_PATHS.apps },
  { key: 's', label: 'Sales', href: erpModulePath('sales'), moduleId: 'sales' },
  { key: 'c', label: 'Customers', href: erpModulePath('customers'), moduleId: 'customers' },
  { key: 'f', label: 'Finance', href: erpModulePath('finance'), moduleId: 'finance' },
  { key: 'i', label: 'Inventory', href: erpModulePath('inventory'), moduleId: 'inventory' },
  { key: 'p', label: 'People', href: erpModulePath('hr'), moduleId: 'hr' },
  { key: 'o', label: 'Operations', href: erpModulePath('operations'), moduleId: 'operations' },
  { key: 'w', label: 'Workflows', href: erpModulePath('workflow'), moduleId: 'workflow' },
  { key: 'r', label: 'Reports', href: erpModulePath('reports'), moduleId: 'reports' },
  {
    key: 'k',
    label: 'Collaboration',
    href: erpModulePath('collaboration'),
    moduleId: 'collaboration',
  },
  { key: 't', label: 'Settings', href: erpModulePath('settings'), moduleId: 'settings' },
];

/**
 * Filters chords to those the viewer can actually open (universal routes plus
 * modules present in `visibleModuleIds`).
 */
export function availableNavChords(
  visibleModuleIds: ReadonlySet<string> | null,
): readonly ErpNavChord[] {
  if (visibleModuleIds === null) return ERP_NAV_CHORDS;
  return ERP_NAV_CHORDS.filter(
    (chord) => chord.moduleId === undefined || visibleModuleIds.has(chord.moduleId),
  );
}

export function resolveNavChord(
  secondKey: string,
  chords: readonly ErpNavChord[],
): ErpNavChord | null {
  const lower = secondKey.toLowerCase();
  return chords.find((chord) => chord.key === lower) ?? null;
}
