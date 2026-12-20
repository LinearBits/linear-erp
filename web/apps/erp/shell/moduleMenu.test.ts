import { describe, expect, it } from 'vitest';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { launcherApps, lockedLauncherApps } from './launcherApps';
import { ERP_MENU } from './moduleMenu';
import { ERP_MODULE_MENUS } from './moduleMenu.generated';
import { ERP_MODULES } from './moduleRegistry';
import { searchScreens } from './screens';

const VIEWERS = {
  owner: () => true,
  'view-only member': (permission: string | undefined) =>
    !permission || permission.endsWith(':view'),
  'sales clerk': (permission: string | undefined) => !permission || permission.startsWith('sale'),
};

describe('ERP menu', () => {
  it('matches the modules it is generated from (run `make menu` in linear-erp)', async () => {
    const { menuOf } = await import('../../../../scripts/generators/erpMenu.mjs');
    const ids = new Set(ERP_MODULE_MENUS.map((menu) => menu.id));
    expect(ERP_MENU.map((menu) => menu.id)).toEqual(ERP_MODULES.map((module) => module.id));
    for (const module of ERP_MODULES.filter((m) => ids.has(m.id))) {
      expect(
        ERP_MENU.find((menu) => menu.id === module.id),
        module.id,
      ).toEqual(menuOf(module));
    }
  });

  it('rejects a module whose contributions it would drop', async () => {
    const { menuOf } = await import('../../../../scripts/generators/erpMenu.mjs');
    const module = ERP_MODULES[0]!;
    const command = { id: 'x', title: 'X', run: () => undefined };
    expect(() => menuOf({ ...module, commands: [command] })).toThrow(/commands/);
    const badged = { path: 'x', title: 'X', badge: 'New' };
    expect(() => menuOf({ ...module, pages: [badged] })).toThrow(/page badge/);
    const lazy = { path: 'x', title: 'X', load: async () => ({ default: () => null }) };
    expect(menuOf({ ...module, pages: [lazy] }).pages).toEqual([{ path: 'x', title: 'X' }]);
  });

  it.each(Object.entries(VIEWERS))('lists the same screens and apps for a %s', (_, can) => {
    const screens = (modules: readonly ErpModuleMenu[], query: string) =>
      searchScreens(modules, can, undefined, query).map((screen) => ({
        to: screen.to,
        href: screen.href,
        label: screen.label,
        hint: screen.hint,
        hue: screen.hue,
        module: screen.module.id,
        create: screen.surface?.allowCreate && `${screen.surface.resource} ${screen.surface.noun}`,
      }));
    for (const query of ['', 'invoice', 'stock', 'settings']) {
      expect(screens(ERP_MENU, query)).toEqual(screens(ERP_MODULES, query));
    }
    expect(screens(ERP_MENU, '').length).toBeGreaterThan(20);

    const viewer = {
      can,
      enabled: undefined,
      canViewModule: () => true,
      canViewPage: () => true,
      isGuest: false,
    };
    expect(launcherApps(ERP_MENU, viewer)).toEqual(launcherApps(ERP_MODULES, viewer));
    const locked = { ...viewer, needsCompanyWorkspace: () => true };
    expect(lockedLauncherApps(ERP_MENU, locked)).toEqual(lockedLauncherApps(ERP_MODULES, locked));
  });
});
