// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { within, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { erpRequest } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { TenantApp } from '../lib/apps';

const failing = new Set<string>();
const refused = new Set<string>();
const loadingKeys = new Set<string>();
let canManageApps = true;
let seesWorkflows = false;
vi.mock('@erp/components/automationAccess', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/components/automationAccess')>()),
  useAutomationAccess: () => ({ workflows: seesWorkflows }),
}));
const APPS: TenantApp[] = [
  {
    id: 'loyalty',
    title: 'Loyalty',
    description: 'Points and tiers.',
    enabled: false,
    role: 'optional',
    canEnable: true,
    beta: true,
  },
  {
    id: 'pos',
    title: 'Point of sale',
    description: 'Sell at the till.',
    enabled: true,
    role: 'optional',
    canEnable: true,
    beta: false,
  },
  {
    id: 'sales',
    title: 'Sales',
    description: 'Invoices and quotations.',
    enabled: true,
    role: 'essential',
    canEnable: true,
    beta: false,
  },
  {
    id: 'payroll',
    title: 'Payroll',
    description: 'Run payroll.',
    enabled: false,
    role: 'optional',
    canEnable: false,
    beta: false,
  },
];
const ANSWERS: Record<string, unknown> = {
  'settings:company:': { id: 'c1', name: 'Acme', currency: 'EGP', timezone: 'Africa/Cairo' },
  'settings:apps': APPS,
  'settings:posting': [
    { symbol: 'AR', label: 'Receivables', accountType: 'asset', accountId: 'a1' },
    { symbol: 'REV', label: 'Sales revenue', accountType: 'revenue', accountId: '' },
  ],
  'entity:Product:setup:': 3,
  'entity:StockAdjustment:setup:posted-opening': 0,
  'entity:OpeningBalance:setup:': 0,
  'entity:Customer:setup:': 0,
  'entity:Sale:setup:': 0,
  'entity:Invoice:setup:': 0,
  'access:people:setup': 2,
  'access:invitations:c1:setup': 0,
  'settings:rules:': { rows: [], can_write: true },
  'settings:me': { full_name: 'Ana Silva', email: 'ana@example.com', app_settings: {} },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const name = Object.keys(ANSWERS).find((prefix) => key?.startsWith(prefix));
    const failed = name !== undefined && (failing.has(name) || refused.has(name));
    return {
      data: name && !failed ? ANSWERS[name] : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: name !== undefined && refused.has(name) ? 403 : null,
      loading: name !== undefined && loadingKeys.has(name),
      reload: vi.fn(),
      updatedAt: name && !failed ? Date.now() - 180_000 : null,
    };
  },
}));

const BOOTSTRAP = {
  data: {
    enabledModules: new Set([
      'accounting',
      'finance',
      'catalog',
      'customers',
      'invitations',
      'inventory',
      'pos',
      'sales',
      'purchasing',
    ]),
  },
  error: null,
  errorStatus: null,
  loading: false,
  reload: () => undefined,
};
const COMPANY = { id: 'c1', name: 'Acme', currency: 'EGP', timezone: 'Africa/Cairo' };
const allow = (permission?: string) => permission !== 'platform:manage' || canManageApps;

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpBootstrap: () => BOOTSTRAP,
  useErpCan: () => allow,
  useErpCompany: () => COMPANY,
  useErpCurrency: () => 'EGP',
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
  erpRequest: vi.fn(),
}));
const inaccessibleSettingsRoutes = new Set<string>();
let configurationApps: readonly unknown[] = [];

vi.mock('@erp/hooks/useErpConfiguration', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpConfiguration')>()),
  useErpConfiguration: () => ({
    apps: configurationApps,
    appPresentation: (id: string) => {
      if (id === 'sales' || id === 'pos') return { id, category: 'Sales' };
      if (id === 'loyalty') return { id, category: 'Customers' };
      return undefined;
    },
    appPath: (id: string) => `/erp/settings/configure/${id}`,
    canOpen: (href: string) => !inaccessibleSettingsRoutes.has(href),
  }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    description,
    actions,
    children,
  }: {
    readonly title: string;
    readonly description?: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <p>{description}</p>
      {actions}
      {children}
    </section>
  ),
}));

import AppsPage from './AppsPage';
import GettingStartedPage from './GettingStartedPage';
import SettingsHubPage from './SettingsHubPage';
import SettingsIndexPage from './SettingsIndexPage';

afterEach(() => {
  cleanup();
  failing.clear();
  refused.clear();
  loadingKeys.clear();
  inaccessibleSettingsRoutes.clear();
  configurationApps = [];
  canManageApps = true;
  seesWorkflows = false;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderAt(path: string, page: ReactNode) {
  render(
    <MemoryRouter initialEntries={[path]}>
      {page}
      <Search />
    </MemoryRouter>,
  );
}

describe('SettingsHubPage', () => {
  it('limits both cards and keyboard results to the selected area and accessible destinations', () => {
    inaccessibleSettingsRoutes.add('/erp/settings/finance');
    renderAt('/erp/settings?group=operations', <SettingsHubPage />);
    expect(screen.queryByRole('link', { name: /^Finance/ })).toBeNull();
    expect(screen.queryByRole('link', { name: /Getting started/ })).toBeNull();
    expect(screen.getByRole('link', { name: /Point of sale/ })).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Search settings' }), {
      target: { value: 'two-step sign-in' },
    });
    expect(screen.queryByRole('option', { name: /Two-step sign-in/ })).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Settings area' }), {
      target: { value: '' },
    });
    expect(screen.getByRole('listbox').textContent).toContain('Two-step sign-in');
  });

  it('sorts cards within the selected area and copies a link to that view', () => {
    renderAt('/erp/settings?group=you', <SettingsHubPage />);
    fireEvent.change(screen.getByRole('combobox', { name: 'Card order' }), {
      target: { value: 'name' },
    });
    const cards = within(screen.getByRole('list', { name: 'You' })).getAllByRole('link');
    expect(cards[0]?.textContent).toContain('My profile');
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    try {
      fireEvent.click(screen.getByRole('button', { name: 'Copy settings link' }));
      expect(write).toHaveBeenCalledWith(
        `${window.location.origin}/erp/settings?group=you&order=name`,
      );
    } finally {
      write.mockRestore();
    }
  });

  it('omits a setting when the destination route is unreachable', () => {
    inaccessibleSettingsRoutes.add('/erp/access/security');
    renderAt('/erp/settings?q=two-step%20sign-in', <SettingsHubPage />);
    expect(screen.queryByRole('option', { name: /Two-step sign-in/ })).toBeNull();
    expect(screen.getByText('No settings match “two-step sign-in”')).toBeTruthy();
  });

  it('shows every area with its current values and the summary tiles', () => {
    renderAt('/erp/settings', <SettingsHubPage />);
    expect(screen.getByRole('list', { name: 'Your business' })).toBeTruthy();
    expect(screen.getByRole('list', { name: 'Money, stock and the till' })).toBeTruthy();
    expect(screen.getByRole('link', { name: /Getting started/ }).textContent).toContain(
      '1 of 5 steps done',
    );
    expect(screen.getByRole('link', { name: /Point of sale/ }).textContent).toContain(
      'Takes cash, card',
    );
    expect(screen.getByLabelText('Settings summary').textContent).toContain('1 / 2');
  });

  it('says a search matched nothing and clears it', () => {
    renderAt('/erp/settings?q=zzqx', <SettingsHubPage />);
    expect(screen.getByText('No settings match “zzqx”')).toBeTruthy();
    expect(screen.getByText('Try another word, like currency, till or payroll.')).toBeTruthy();
    expect(screen.queryByRole('list', { name: 'Your business' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.getByRole('list', { name: 'Your business' })).toBeTruthy();
    expect(screen.getByTestId('search').textContent).toBe('');
    expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Search settings' }));
  });

  it('keeps the arrow-key cursor on the matches it shows', () => {
    renderAt('/erp/settings?q=a', <SettingsHubPage />);
    const input = screen.getByRole('combobox', { name: 'Search settings' });
    const options = within(screen.getByRole('listbox')).getAllByRole('option');
    expect(options).toHaveLength(8);
    expect(screen.getByRole('link', { name: /^See all/ })).toBeTruthy();
    fireEvent.keyDown(input, { key: 'ArrowUp' });
    expect(input.getAttribute('aria-activedescendant')).toBe(options[7]!.id);
    expect(options[7]!.getAttribute('aria-selected')).toBe('true');
    fireEvent.keyDown(input, { key: 'ArrowDown' });
    expect(input.getAttribute('aria-activedescendant')).toBe(options[0]!.id);
  });
});

describe('SettingsIndexPage', () => {
  it('limits matches by section and copies the current search before the URL debounce', async () => {
    renderAt('/erp/settings/all?area=Finance', <SettingsIndexPage />);
    fireEvent.change(screen.getByRole('combobox', { name: 'Settings section' }), {
      target: { value: 'Fiscal year and currency' },
    });
    expect(screen.queryByRole('link', { name: /Default accounts/ })).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Find a setting' }), {
      target: { value: 'currency' },
    });
    const page = screen.getByRole('combobox', { name: 'Settings page' });
    expect(within(page).getByRole('option', { name: /^Finance \(\d+\)$/ })).toBeTruthy();
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    try {
      fireEvent.click(screen.getByRole('button', { name: 'Copy settings link' }));
      await waitFor(() =>
        expect(write).toHaveBeenCalledWith(
          `${window.location.origin}/erp/settings/all?area=Finance&section=Fiscal+year+and+currency&q=currency`,
        ),
      );
    } finally {
      write.mockRestore();
    }
    fireEvent.change(page, { target: { value: '' } });
    expect(screen.getByTestId('search').textContent).not.toContain('section=');
  });

  it('deduplicates dynamic app settings and hides inaccessible child routes', () => {
    const link = { title: 'Ticket options', href: '/erp/support/ticket-options' };
    configurationApps = [
      {
        id: 'support',
        title: 'Support',
        href: '/erp/support',
        settings: [link, { title: 'Private setup', href: '/erp/support/private' }],
        records: [link],
      },
    ];
    inaccessibleSettingsRoutes.add('/erp/support/private');
    renderAt('/erp/settings/all', <SettingsIndexPage />);
    expect(screen.getAllByText('Ticket options')).toHaveLength(1);
    expect(screen.queryByText('Private setup')).toBeNull();
  });

  it('lists every setting the viewer can open, by page', () => {
    renderAt('/erp/settings/all', <SettingsIndexPage />);
    expect(screen.getByRole('link', { name: 'Open Finance' })).toBeTruthy();
    expect(screen.getByRole('combobox', { name: 'Find a setting' })).toBeTruthy();
  });

  it('limits both browsing and search to the chosen page, preserving the term on reset', () => {
    renderAt('/erp/settings/all', <SettingsIndexPage />);
    const scope = screen.getByRole('combobox', { name: 'Settings page' });
    fireEvent.change(scope, { target: { value: 'Finance' } });
    expect(screen.getByTestId('search').textContent).toContain('area=Finance');
    expect(screen.getByRole('link', { name: 'Open Finance' })).toBeTruthy();
    expect(screen.getAllByRole('link', { name: /^Open / })).toHaveLength(1);
    const input = screen.getByRole<HTMLInputElement>('combobox', { name: 'Find a setting' });
    expect(input.hasAttribute('aria-controls')).toBe(false);
    fireEvent.change(input, { target: { value: 'account' } });
    expect(screen.getByRole('listbox', { name: 'Matching settings' })).toBeTruthy();
    fireEvent.keyDown(input, { key: 'ArrowDown' });
    fireEvent.change(scope, { target: { value: '' } });
    expect(input.value).toBe('account');
    const first = screen
      .getAllByRole('option')
      .find((item) => item.getAttribute('aria-selected') === 'true');
    expect(input.getAttribute('aria-activedescendant')).toBe(first?.id);
  });

  it('ignores an area outside the visible settings directory', () => {
    renderAt('/erp/settings/all?area=unavailable', <SettingsIndexPage />);
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Settings page' }).value).toBe(
      '',
    );
    expect(screen.getByRole('link', { name: 'Open Finance' })).toBeTruthy();
  });

  it('narrows to the matching settings with a live count', () => {
    renderAt('/erp/settings/all?q=currency', <SettingsIndexPage />);
    const list = screen.getByRole('listbox', { name: 'Matching settings' });
    expect(list.querySelectorAll('[role="option"]').length).toBeGreaterThan(0);
    expect(screen.getByText(/match(es)?\.$/)).toBeTruthy();
  });

  it('says a search matched nothing and clears it', () => {
    renderAt('/erp/settings/all?q=zzqx', <SettingsIndexPage />);
    expect(screen.getByText('No setting matches “zzqx”')).toBeTruthy();
    expect(screen.getByText('Try a shorter word, like tax, till or leave.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.getByRole('link', { name: 'Open Finance' })).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Find a setting' }));
  });
});

describe('GettingStartedPage', () => {
  it('shows optional and unchecked steps without changing essential progress', () => {
    failing.add('entity:StockAdjustment:setup:posted-opening');
    renderAt('/erp/settings/getting-started?steps=optional', <GettingStartedPage />);
    const steps = within(screen.getByRole('list', { name: 'Set-up steps' }));
    expect(steps.queryByText(/Add your first product/)).toBeNull();
    expect(steps.getByText(/Record your opening stock/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Unchecked/ }));
    expect(screen.getByTestId('search').textContent).toContain('steps=unchecked');
    expect(steps.getByRole('button', { name: 'Retry Record your opening stock' })).toBeTruthy();
    expect(steps.queryByText(/Invite your team/)).toBeNull();
    expect(screen.getByLabelText('Set-up progress').textContent).toContain('1 of 5');
  });

  it('offers a direct next step but suppresses unavailable settings links', () => {
    inaccessibleSettingsRoutes.add('/erp/inventory/adjust?type=opening');
    renderAt('/erp/settings/getting-started', <GettingStartedPage />);
    expect(screen.queryByRole('link', { name: 'Adjust stock' })).toBeNull();
    const next = screen.getByLabelText('Set-up progress').querySelector('a');
    expect(next?.getAttribute('href')).toBe('/erp/settings/companies?record=c1');
  });

  it('ticks the steps from live data and says when it last checked', () => {
    renderAt('/erp/settings/getting-started', <GettingStartedPage />);
    const steps = screen.getByRole('list', { name: 'Set-up steps' });
    expect(steps.textContent).toContain('Done');
    expect(steps.textContent).toContain('To do');
    expect(screen.getByText(/Updated/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Refresh' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Add a customer' }).getAttribute('href')).toBe(
      '/erp/customers/directory?new=1',
    );
    expect(screen.getByRole('link', { name: 'Adjust stock' }).getAttribute('href')).toBe(
      '/erp/inventory/adjust?type=opening',
    );
    expect(screen.getByRole('link', { name: 'Open opening balances' }).getAttribute('href')).toBe(
      '/erp/finance/opening-balances',
    );
    expect(screen.getByRole('link', { name: 'Start selling' }).getAttribute('href')).toBe(
      '/erp/sales/compose?type=invoice',
    );
  });

  it('keeps the time when a read is refused but waits for one that failed', () => {
    refused.add('settings:posting');
    renderAt('/erp/settings/getting-started', <GettingStartedPage />);
    expect(screen.getByText(/Updated/)).toBeTruthy();
    cleanup();
    refused.clear();
    failing.add('settings:posting');
    renderAt('/erp/settings/getting-started', <GettingStartedPage />);
    expect(screen.queryByText(/Updated/)).toBeNull();
  });

  it('offers a retry while keeping the steps whose data loaded', () => {
    failing.add('entity:StockAdjustment:setup:posted-opening');
    renderAt('/erp/settings/getting-started', <GettingStartedPage />);
    expect(screen.getByRole('alert').textContent).toContain('Some steps could not be checked');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Add a customer' })).toBeTruthy();
  });
});

describe('AppsPage', () => {
  it('groups cards by category inside each status and keeps uncategorized apps accessible', () => {
    renderAt('/erp/settings/apps', <AppsPage />);
    const installed = within(screen.getByRole('list', { name: 'Installed' }));
    const sales = within(installed.getByRole('list', { name: 'Sales' }));
    expect(sales.getAllByRole('listitem')).toHaveLength(2);
    const customers = within(screen.getByRole('list', { name: 'Customers' }));
    expect(customers.getByRole('button', { name: 'Activate Loyalty' })).toBeTruthy();
    const other = within(screen.getByRole('list', { name: 'Other' }));
    expect(other.getByText('Payroll')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    expect(screen.queryByRole('list', { name: 'Customers' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Activate Loyalty' })).toBeTruthy();
  });

  it('filters beta and configurable apps using only accessible configuration links', () => {
    inaccessibleSettingsRoutes.add('/erp/settings/configure/pos');
    renderAt('/erp/settings/apps?kind=beta', <AppsPage />);
    expect(screen.getByText('Loyalty')).toBeTruthy();
    expect(screen.queryByText('Point of sale')).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'App type' }), {
      target: { value: 'configure' },
    });
    expect(screen.queryByText('Point of sale')).toBeNull();
    expect(screen.getByRole('link', { name: 'Configure Sales' })).toBeTruthy();
  });

  it('previews workflows without posting an app change', () => {
    seesWorkflows = true;
    ANSWERS['workflow:dependencies:module:pos'] = {
      workflows: [{ workflowId: 'w1', name: 'Low stock', enabled: true, inDraft: false }],
    };
    try {
      renderAt('/erp/settings/apps', <AppsPage />);
      fireEvent.click(screen.getByRole('button', { name: 'Review workflows for Point of sale' }));
      const sheet = within(screen.getByRole('dialog', { name: 'Workflows using Point of sale' }));
      expect(sheet.getByText('Low stock')).toBeTruthy();
      expect(sheet.getByRole('link', { name: 'Open workflow' }).getAttribute('href')).toBe(
        '/erp/workflow/canvas/w1',
      );
      expect(erpRequest).not.toHaveBeenCalled();
    } finally {
      delete ANSWERS['workflow:dependencies:module:pos'];
    }
  });

  it('does not deactivate an app while a workflow check is unavailable', () => {
    seesWorkflows = true;
    ANSWERS['workflow:dependencies:module:pos'] = {};
    failing.add('workflow:dependencies:module:pos');
    try {
      renderAt('/erp/settings/apps', <AppsPage />);
      fireEvent.click(screen.getByRole('button', { name: 'Deactivate Point of sale' }));
      fireEvent.click(screen.getByRole('button', { name: 'Retry workflow check' }));
      expect(erpRequest).not.toHaveBeenCalled();
    } finally {
      delete ANSWERS['workflow:dependencies:module:pos'];
    }
  });

  it('groups installed and available apps and exposes actions for their lifecycle state', () => {
    renderAt('/erp/settings/apps', <AppsPage />);
    const installed = within(screen.getByRole('list', { name: 'Installed' }));
    const available = within(screen.getByRole('list', { name: 'Available' }));
    const excluded = within(screen.getByRole('list', { name: 'Outside plan' }));
    expect(
      installed.getByRole('link', { name: 'Configure Point of sale' }).getAttribute('href'),
    ).toBe('/erp/settings/configure/pos');
    expect(installed.getByRole('button', { name: 'Deactivate Point of sale' })).toBeTruthy();
    expect(installed.queryByRole('button', { name: 'Deactivate Sales' })).toBeNull();
    expect(installed.getByText('Built in')).toBeTruthy();
    expect(available.getByRole('button', { name: 'Activate Loyalty' })).toBeTruthy();
    expect(available.queryByRole('link', { name: 'Configure Loyalty' })).toBeNull();
    expect(excluded.getByText('Payroll')).toBeTruthy();
    expect(excluded.queryByRole('button', { name: 'Activate Payroll' })).toBeNull();
  });

  it('filters the visible app catalog by status and keeps search when resetting a group', () => {
    renderAt('/erp/settings/apps', <AppsPage />);
    const status = within(screen.getByRole('group', { name: 'App status' }));
    expect(status.getByRole('button', { name: 'All 4' })).toBeTruthy();
    expect(status.getByRole('button', { name: 'Installed 2' })).toBeTruthy();
    fireEvent.click(status.getByRole('button', { name: 'Available 1' }));
    expect(screen.getByTestId('search').textContent).toContain('state=available');
    expect(screen.queryByRole('button', { name: 'Deactivate Point of sale' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Activate Loyalty' })).toBeTruthy();
    const search = screen.getByRole<HTMLInputElement>('searchbox', {
      name: 'Search apps',
    });
    fireEvent.change(search, { target: { value: 'till point' } });
    fireEvent.click(screen.getByRole('button', { name: 'Show all statuses' }));
    expect(search.value).toBe('till point');
    expect(screen.getByRole('button', { name: 'Deactivate Point of sale' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Activate Loyalty' })).toBeNull();
  });

  it('keeps the search in the URL and clears a search that matched nothing', () => {
    renderAt('/erp/settings/apps?q=zzqx', <AppsPage />);
    expect(screen.getByText('No app matches “zzqx”')).toBeTruthy();
    expect(screen.getByRole('searchbox', { name: 'Search apps' })).toBeTruthy();
    const clears = screen.getAllByRole('button', { name: 'Clear search' });
    expect(clears).toHaveLength(2);
    fireEvent.click(clears[1]!);
    expect(screen.getByRole('button', { name: 'Deactivate Point of sale' })).toBeTruthy();
    expect(screen.getByTestId('search').textContent).toBe('');
    expect(document.activeElement).toBe(screen.getByRole('searchbox', { name: 'Search apps' }));
  });

  it('activates directly and confirms deactivation before posting a change', async () => {
    const request = vi.mocked(erpRequest).mockClear();
    const invalidate = vi.mocked(invalidateErpResources).mockClear();
    renderAt('/erp/settings/apps', <AppsPage />);

    fireEvent.click(screen.getByRole('button', { name: 'Activate Loyalty' }));
    expect(request).toHaveBeenCalledWith('/api/v1/plugins/toggle/loyalty', {
      method: 'POST',
      body: { enabled: true },
    });
    await waitFor(() => expect(invalidate).toHaveBeenCalledWith('bootstrap'));

    fireEvent.click(screen.getByRole('button', { name: 'Deactivate Point of sale' }));
    const dialog = within(screen.getByRole('alertdialog', { name: 'Deactivate Point of sale?' }));
    expect(request).toHaveBeenCalledTimes(1);
    fireEvent.click(dialog.getByRole('button', { name: 'Deactivate' }));
    expect(request).toHaveBeenCalledWith('/api/v1/plugins/toggle/pos', {
      method: 'POST',
      body: { enabled: false },
    });
    await waitFor(() => expect(invalidate).toHaveBeenCalledTimes(4));
  });

  it('lets viewers configure accessible apps without showing lifecycle actions', () => {
    canManageApps = false;
    renderAt('/erp/settings/apps', <AppsPage />);
    expect(screen.getByRole('link', { name: 'Configure Point of sale' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Deactivate Point of sale' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Activate Loyalty' })).toBeNull();
  });

  it('keeps deactivation confirmation open across background refreshes but closes on error', () => {
    const view = render(
      <MemoryRouter initialEntries={['/erp/settings/apps']}>
        <AppsPage />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Deactivate Point of sale' }));
    expect(screen.getByRole('alertdialog', { name: 'Deactivate Point of sale?' })).toBeTruthy();

    loadingKeys.add('settings:apps');
    view.rerender(
      <MemoryRouter initialEntries={['/erp/settings/apps']}>
        <AppsPage />
      </MemoryRouter>,
    );
    expect(screen.getByRole('alertdialog', { name: 'Deactivate Point of sale?' })).toBeTruthy();

    loadingKeys.delete('settings:apps');
    failing.add('settings:apps');
    view.rerender(
      <MemoryRouter initialEntries={['/erp/settings/apps']}>
        <AppsPage />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('alertdialog', { name: 'Deactivate Point of sale?' })).toBeNull();
  });
});
