import { matchPath } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import { erpModulePath } from '@erp/erpPaths';
import { applicationConfiguration } from './applicationConfiguration';
import { ERP_ALL_MODULES } from './moduleRegistry';
import { resolveModuleScreenHref } from './screens';

const administrator = {
  can: () => true,
  canViewModule: () => true,
  canViewPage: () => true,
  enabled: undefined,
} satisfies Parameters<typeof applicationConfiguration>[1];

describe('applicationConfiguration', () => {
  it('links to routes in the shipped settings and app manifests', () => {
    const configuration = applicationConfiguration(ERP_ALL_MODULES, administrator);
    const routes = ERP_ALL_MODULES.flatMap((module) => [
      ...(module.pages ?? []).map((page) => resolveModuleScreenHref(module, page)),
      ...(module.entities ?? []).map((surface) => erpModulePath(module.id, surface.id)),
    ]);
    expect(configuration.apps.map((app) => app.id)).toEqual(
      expect.arrayContaining(['access', 'finance', 'inventory', 'pos', 'purchasing', 'sales']),
    );
    for (const app of configuration.apps) {
      for (const href of [
        app.href,
        ...[...app.settings, ...app.records].map((link) => link.href),
      ]) {
        const pathname = new URL(href, 'https://erp.example').pathname;
        expect(
          routes.some((route) => matchPath(route, pathname)),
          href,
        ).toBe(true);
      }
    }
    const inventory = configuration.apps.find((app) => app.id === 'inventory');
    expect(inventory?.settings.map((link) => link.href)).toContain('/erp/settings/inventory');
    expect(inventory?.records.map((link) => link.href)).toContain('/erp/inventory/warehouses');
  });

  it.each([
    ['giftcards', '/erp/settings/configure/sales', 'Gift cards expire after'],
    ['returns', '/erp/settings/pos', 'Return window (days)'],
  ])('opens shared settings with the relevant field focused for %s', (id, pathname, field) => {
    const configuration = applicationConfiguration(ERP_ALL_MODULES, administrator);
    const href = configuration.apps.find((app) => app.id === id)?.settings[0]?.href;
    expect(href).toBeDefined();
    const target = new URL(href!, 'https://erp.example');
    expect(target.pathname).toBe(pathname);
    expect(target.searchParams.get('find')).toBe(field);
  });

  it('maps installed plugin aliases to the corresponding app settings', () => {
    const configuration = applicationConfiguration(ERP_ALL_MODULES, administrator);
    expect(configuration.appPath('accounting')).toBe('/erp/settings/app/finance');
    expect(configuration.appPath('finance')).toBe('/erp/settings/app/finance');
    expect(configuration.appPath('receiving')).toBe('/erp/settings/app/inventory');
    expect(configuration.appPath('missing-plugin')).toBeUndefined();
  });

  it('categorizes available apps by their launcher module independently of configuration access', () => {
    const configuration = applicationConfiguration(ERP_ALL_MODULES, {
      ...administrator,
      enabled: new Set(['sales']),
    });
    expect(configuration.appPresentation?.('forecasting')).toMatchObject({
      id: 'budgeting',
      category: 'Finance',
    });
    expect(configuration.appPresentation?.('ticketing')).toMatchObject({
      id: 'events',
      category: 'Operations',
    });
    expect(configuration.appPresentation?.('missing-plugin')).toBeUndefined();
    expect(configuration.appPath('forecasting')).toBeUndefined();
    expect(configuration.appPath('ticketing')).toBeUndefined();
  });

  it.each([
    ['access', 'role-templates'],
    ['catalog', 'attribute-values'],
    ['finance', 'currencies'],
    ['pos', 'devices'],
    ['pos', 'staff'],
    ['pos', 'modifier-options'],
    ['purchasing', 'suppliers'],
    ['purchasing', 'contracts'],
    ['workflow', 'tenant-workflow-templates'],
  ])('shows the %s setup route %s', (id, path) => {
    const configuration = applicationConfiguration(ERP_ALL_MODULES, administrator);
    const app = configuration.apps.find((entry) => entry.id === id);
    expect(app?.records.map((record) => record.href)).toContain(erpModulePath(id, path));
  });

  it('leads to the tables of a rule by its rule alone', () => {
    const configuration = applicationConfiguration(ERP_ALL_MODULES, administrator);
    const automation = configuration.apps.find((entry) => entry.id === 'workflow');
    const paths = automation?.records.map((record) => record.href);
    expect(paths).toContain(erpModulePath('workflow', 'logic'));
    expect(paths).not.toContain(erpModulePath('workflow', 'decision-tables'));
  });

  it('only links shared Sales settings when the target module runs', () => {
    const enabled = new Set(['gift_cards', 'giftcards']);
    const viewer = { ...administrator, enabled };
    expect(applicationConfiguration(ERP_ALL_MODULES, viewer).appPath('giftcards')).toBeUndefined();

    enabled.add('sales');
    expect(applicationConfiguration(ERP_ALL_MODULES, viewer).appPath('giftcards')).toBe(
      '/erp/settings/app/giftcards',
    );
  });

  it('gives an app without setup of its own a page once its rules or workflows may be seen', () => {
    const listed = (viewer: Partial<Parameters<typeof applicationConfiguration>[1]>) =>
      applicationConfiguration(ERP_ALL_MODULES, { ...administrator, ...viewer }).apps.map(
        (app) => app.id,
      );
    const noAutomation = (permission: string | undefined) =>
      permission !== 'workflowlogic:view' && permission !== 'workflows:view';

    expect(listed({})).toEqual(
      expect.arrayContaining(['customers', 'recruitment', 'scheduling', 'support', 'timesheets']),
    );
    expect(listed({})).not.toContain('edge-functions');
    expect(listed({ can: noAutomation })).not.toContain('scheduling');
    expect(
      listed({ can: (permission) => permission === 'workflows:view' || noAutomation(permission) }),
    ).toContain('scheduling');
    expect(listed({ enabled: new Set(['scheduling', 'sales']) })).not.toContain('scheduling');
  });

  it('exposes the destination route gate to the settings finder', () => {
    const configuration = applicationConfiguration(ERP_ALL_MODULES, {
      ...administrator,
      can: (permission) => permission !== 'settings:configure',
    });
    expect(configuration.canOpen?.('/erp/access/security')).toBe(false);
    expect(configuration.canOpen?.('/erp/access/integrations')).toBe(true);
  });

  it('gates typed settings destinations by both the category and installed app', () => {
    const href = '/erp/settings/configure/tax?find=Tax';
    const viewer = { ...administrator, enabled: new Set(['sales']) };
    expect(applicationConfiguration(ERP_ALL_MODULES, viewer).canOpen?.(href)).toBe(false);

    viewer.enabled.add('tax');
    expect(applicationConfiguration(ERP_ALL_MODULES, viewer).canOpen?.(href)).toBe(true);
    expect(
      applicationConfiguration(ERP_ALL_MODULES, {
        ...viewer,
        can: (permission) => permission === undefined,
      }).canOpen?.(href),
    ).toBe(false);
  });

  it('filters disabled apps, excluded modules, denied configuration pages and denied records', () => {
    const permissions = new Set([
      'account:view',
      'inventory:view',
      'pos:view',
      'sales:view',
      'settings:configure',
      'warehouse:view',
    ]);
    const configuration = applicationConfiguration(ERP_ALL_MODULES, {
      enabled: new Set(['accounting', 'hr', 'inventory', 'sales']),
      can: (permission) => permission === undefined || permissions.has(permission),
      canViewModule: (module) => module.id !== 'finance',
      canViewPage: (module, page) => module.id !== 'settings' || page.path !== 'inventory',
    });

    expect(configuration.appPath('pos')).toBeUndefined();
    expect(configuration.appPath('accounting')).toBeUndefined();
    expect(configuration.appPath('hr')).toBeUndefined();
    expect(configuration.appPath('sales')).toBe('/erp/settings/app/sales');
    expect(
      configuration.apps.find((app) => app.id === 'sales')?.settings.map((link) => link.href),
    ).toEqual(['/erp/settings/configure/sales']);
    const inventory = configuration.apps.find((app) => app.id === 'inventory');
    expect(inventory?.settings).toEqual([]);
    expect(inventory?.records.map((link) => link.href)).toEqual(['/erp/inventory/warehouses']);
    expect(configuration.apps.find((app) => app.id === 'sales')?.records).toEqual([]);
  });

  it('hides Sales configuration when the viewer can read sales but cannot configure settings', () => {
    const configuration = applicationConfiguration(ERP_ALL_MODULES, {
      ...administrator,
      enabled: new Set(['sales']),
      can: (permission) => permission === undefined || permission === 'sales:view',
    });
    expect(configuration.appPath('sales')).toBeUndefined();
    expect(configuration.canOpen?.('/erp/settings/configure/sales')).toBe(false);
  });

  it('hides app configuration if the Settings app is unavailable', () => {
    const configuration = applicationConfiguration(ERP_ALL_MODULES, {
      ...administrator,
      canViewModule: (module) => module.id !== 'settings',
    });
    expect(configuration.apps).toEqual([]);
    expect(configuration.appPath('accounting')).toBeUndefined();
  });

  it('requires an enabled Finance app even when the accounting service is available', () => {
    const enabled = new Set(['sales']);
    const viewer = { ...administrator, enabled };
    expect(applicationConfiguration(ERP_ALL_MODULES, viewer).appPath('finance')).toBeUndefined();

    enabled.add('finance').add('accounting');
    const finance = applicationConfiguration(ERP_ALL_MODULES, viewer).apps.find(
      (app) => app.id === 'finance',
    );
    expect(finance?.settings.map((link) => link.href)).toContain('/erp/settings/finance');
  });
});
