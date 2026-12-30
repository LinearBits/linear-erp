// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { SlidersHorizontalIcon } from 'lucide-react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlatformCategory } from '@linearbits/sdk';
import { RECORD_AUTOMATION_KEY } from '@erp/hooks/automationSync';
import { ErpConfigurationContext } from '@erp/hooks/useErpConfiguration';

const reads = new Set<string>();
const answers: Record<string, unknown> = {
  'settings:rules:': { rows: [], can_write: true },
  'settings:apps': [
    {
      id: 'inventory',
      title: 'Inventory',
      description: '',
      enabled: true,
      role: 'optional',
      canEnable: true,
      beta: false,
    },
  ],
  'workflow:dependencies:module:inventory': {
    workflows: [
      { workflowId: 'w-1', name: 'Reorder when low', enabled: true },
      { workflowId: 'w-2', name: 'Old reminder', enabled: false },
    ],
  },
};
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key) reads.add(key);
    return {
      data: answers[Object.keys(answers).find((prefix) => key?.startsWith(prefix)) ?? ''],
      error: null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: null,
    };
  },
}));

const AUTOMATION = ['workflowlogic:view', 'workflows:view'];
const refused = new Set<string>();
const allow = (permission?: string) => !permission || !refused.has(permission);
const BOOTSTRAP = {
  data: {
    enabledModules: new Set(['accounting', 'hr', 'inventory', 'pos', 'purchasing', 'sales', 'tax']),
  },
  error: null,
  errorStatus: null,
  loading: false,
  reload: () => undefined,
};
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpBootstrap: () => BOOTSTRAP,
  useErpCan: () => allow,
  useErpCompany: () => ({ id: 'c1', name: 'Acme', currency: 'EGP', timezone: 'Africa/Cairo' }),
  useErpCompanyId: () => 'c1',
  useErpCurrency: () => 'EGP',
}));

import AppConfigurationPage from './AppConfigurationPage';
import AppsPage from './AppsPage';
import FinanceSettingsPage from './FinanceSettingsPage';
import InventorySettingsPage from './InventorySettingsPage';
import ModuleConfigPage from './ModuleConfigPage';
import PosSettingsPage from './PosSettingsPage';
import PurchasingSettingsPage from './PurchasingSettingsPage';
import SettingsHubPage from './SettingsHubPage';

beforeEach(() => {
  localStorage.clear();
  reads.clear();
  refused.clear();
});
afterEach(cleanup);

function renderAt(path: string, pattern: string, page: ReactNode) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path={pattern} element={page} />
      </Routes>
    </MemoryRouter>,
  );
}

const panel = () =>
  screen.queryByRole('button', { name: /^Rules and workflows/ })?.closest('section') ?? null;

describe('the settings of an app', () => {
  it.each([
    ['finance', <FinanceSettingsPage key="finance" />],
    ['inventory', <InventorySettingsPage key="inventory" />],
    ['pos', <PosSettingsPage key="pos" />],
    ['purchasing', <PurchasingSettingsPage key="purchasing" />],
  ])('lead to the rules and workflows of %s, which load nothing by themselves', (app, page) => {
    const path = `/erp/settings/${app}`;
    renderAt(path, path, page);
    const link = within(screen.getByRole('navigation', { name: 'On this page' })).getByRole(
      'link',
      { name: 'Rules and workflows' },
    );
    expect(document.querySelector(link.getAttribute('href') ?? 'none')).toBe(panel());
    expect([...reads].filter((key) => key.startsWith(RECORD_AUTOMATION_KEY))).toEqual([]);
    cleanup();

    for (const permission of AUTOMATION) refused.add(permission);
    renderAt(path, path, page);
    expect(screen.queryByRole('link', { name: 'Rules and workflows' })).toBeNull();
    expect(panel()).toBeNull();
  });

  it.each([
    ['sales', true],
    ['workflow', false],
  ])('made of plain options (%s) have them where rules act on records', (category, shown) => {
    BOOTSTRAP.data.enabledModules.add('workflow');
    renderAt(
      `/erp/settings/configure/${category}`,
      '/erp/settings/configure/:moduleCode',
      <ModuleConfigPage />,
    );
    expect(screen.getByRole('form')).toBeTruthy();
    expect(panel() !== null).toBe(shown);
  });

  it('without options of its own still show what acts on its records', () => {
    const app = (id: string, category: PlatformCategory) => ({
      id,
      title: id,
      href: `/erp/settings/app/${id}`,
      category,
      icon: SlidersHorizontalIcon,
      settings: [],
      records: [],
    });
    const at = (id: string) =>
      renderAt(
        `/erp/settings/app/${id}`,
        '/erp/settings/app/:appId',
        <ErpConfigurationContext.Provider
          value={{
            apps: [app('scheduling', 'People'), app('edge-functions', 'Automation')],
            appPath: () => undefined,
            canOpen: () => true,
          }}
        >
          <AppConfigurationPage />
        </ErpConfigurationContext.Provider>,
      );
    at('scheduling');
    expect(panel()).toBeTruthy();
    cleanup();
    at('edge-functions');
    expect(panel()).toBeNull();
  });
});

describe('browsing configuration', () => {
  const settings = [
    { title: 'Price defaults', href: '/erp/sales/prices', description: 'Wholesale rates' },
  ];
  const sales = {
    title: 'Sales',
    id: 'sales',
    category: 'Sales' as PlatformCategory,
    icon: SlidersHorizontalIcon,
    href: '/erp/settings/app/sales',
    settings,
    records: [
      { title: 'Customer groups', href: '/erp/sales/groups' },
      { title: 'Restricted', href: '/erp/sales/private' },
    ],
  };
  function browse(path: string) {
    renderAt(
      path,
      '/erp/settings/app/:appId?',
      <ErpConfigurationContext.Provider
        value={{
          apps: [
            sales,
            {
              ...sales,
              id: 'hr',
              title: 'HR',
              category: 'People',
              href: '/erp/settings/app/hr',
              records: [],
              settings: [],
            },
          ],
          appPath: () => undefined,
          canOpen: (href) => !href.endsWith('/private'),
        }}
      >
        <AppConfigurationPage />
      </ErpConfigurationContext.Provider>,
    );
  }
  it('filters by category and links directly to setup found by description', () => {
    browse('/erp/settings/app?category=Sales');
    expect(screen.queryByRole('link', { name: 'HR' })).toBeNull();
    fireEvent.change(screen.getByLabelText('Search configuration'), {
      target: { value: 'wholesale rates' },
    });
    expect(screen.getByRole('link', { name: /Price defaults/ }).getAttribute('href')).toBe(
      '/erp/sales/prices',
    );
  });
  it('filters available setup records and clears filters without revealing restricted links', () => {
    browse('/erp/settings/app/sales?kind=Setup+records');
    expect(screen.queryByText('Price defaults')).toBeNull();
    expect(screen.getByText('Customer groups')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Search configuration'), {
      target: { value: 'restricted' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('Price defaults')).toBeTruthy();
    expect(screen.queryByText('Restricted')).toBeNull();
  });
});

describe('turning an app off', () => {
  const ask = () => {
    renderAt('/erp/settings/apps', '/erp/settings/apps', <AppsPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Deactivate Inventory' }));
    return screen.getByRole('alertdialog', { name: 'Deactivate Inventory?' }).textContent;
  };

  it('says which workflows stop with it', () => {
    expect(ask()).toContain(
      'The workflow “Reorder when low” uses it and stops working while it is off. 1 more that is off uses it too.',
    );
  });

  it('neither asks nor tells a person who may not see workflows', () => {
    refused.add('workflows:view');
    expect(ask()).not.toContain('orkflow');
    expect([...reads].filter((key) => key.includes('dependencies'))).toEqual([]);
  });
});

describe('the settings home', () => {
  it.each([
    ['Business rules', '/erp/workflow/logic', 'workflowlogic:view'],
    ['Workflows', '/erp/workflow', 'workflows:view'],
  ])('has %s for the people who may see them', (name, href, permission) => {
    BOOTSTRAP.data.enabledModules.add('workflow');
    const card = () =>
      screen
        .queryAllByRole('link', { name: new RegExp(`^${name}`) })
        .map((link) => link.getAttribute('href'));
    renderAt('/erp/settings', '/erp/settings', <SettingsHubPage />);
    expect(card()).toEqual([href]);
    cleanup();
    refused.add(permission);
    renderAt('/erp/settings', '/erp/settings', <SettingsHubPage />);
    expect(card()).toEqual([]);
  });
});
