// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ErpConfigurationContext } from '@erp/hooks/useErpConfiguration';
import { callErpFunction, getEntity, updateEntity } from '@erp-platform/api/client';
import { readTerminalConfig } from '../lib/posSettings';

const ANSWERS: Record<string, unknown> = {
  'settings:company:': {
    id: 'c1',
    name: 'Acme',
    currency: 'EGP',
    fiscal_year_start: 7,
    fx_rate_max_age_days: 7,
    updated_at: '2026-11-01T09:00:00Z',
  },
  'settings:posting': [
    { symbol: 'AR', label: 'Receivables', accountType: 'asset', accountId: 'a1' },
    { symbol: 'REV', label: 'Sales revenue', accountType: 'revenue', accountId: '' },
  ],
  'settings:accounts': [
    { id: 'a1', code: '1100', name: 'Receivables', type: 'asset', active: true },
    { id: 'a2', code: '4000', name: 'Sales', type: 'revenue', active: true },
    { id: 'a3', code: '5000', name: 'Cost of goods', type: 'expense', active: true },
  ],
  'settings:rules:': { rows: [], can_write: true },
  'settings:warehouse-count': 2,
  'settings:low-stock-count': 4,
  'settings:registers': {
    total: 2,
    items: [
      { id: 'r1', name: 'Front', code: 'F1' },
      { id: 'r2', name: 'Back', code: 'B1' },
    ],
  },
  'settings:pos-features': { gift_cards: true, returns: false, discounts: true },
  'settings:terminal:': readTerminalConfig({
    company_settings: { accepted_tenders: { cash: true, card: true } },
  }),
};

const stale = new Set<string>();
const moduleSettingsReads = new Set<string>();
const terminalSettingsReads = new Set<string>();
const reloadResource = vi.fn();

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key?.startsWith('settings:rules:')) moduleSettingsReads.add(key);
    if (key?.startsWith('settings:terminal:')) terminalSettingsReads.add(key);
    const name =
      Object.keys(ANSWERS).find((prefix) => key === prefix) ??
      Object.keys(ANSWERS).find((prefix) => key?.startsWith(prefix));
    return {
      data: name ? ANSWERS[name] : undefined,
      error: name !== undefined && stale.has(name) ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      reload: reloadResource,
      updatedAt: name ? Date.now() - 120_000 : null,
    };
  },
}));

const BOOTSTRAP = {
  data: {
    enabledModules: new Set([
      'accounting',
      'inventory',
      'pos',
      'purchasing',
      'sales',
      'tax',
      'hr',
      'payroll',
    ]),
  },
  error: null,
  errorStatus: null,
  loading: false,
  reload: () => undefined,
};
const COMPANY = { id: 'c1', name: 'Acme', currency: 'EGP', timezone: 'Africa/Cairo' };
let activeCompanyId: string | undefined = COMPANY.id;
let permissions: ReadonlySet<string> | undefined;
const allow = (permission?: string) => !permission || !permissions || permissions.has(permission);

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpBootstrap: () => BOOTSTRAP,
  useErpCan: () => allow,
  useErpCompany: () => COMPANY,
  useErpCompanyId: () => activeCompanyId,
  useErpCurrency: () => 'EGP',
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
  erpRequest: vi.fn(),
  getEntity: vi.fn(),
  updateEntity: vi.fn(),
  listEntities: vi.fn(async () => ({ items: [], total: 0 })),
  fetchEntitiesById: vi.fn(async () => []),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));

import FinanceSettingsPage from './FinanceSettingsPage';
import InventorySettingsPage from './InventorySettingsPage';
import ModuleConfigPage from './ModuleConfigPage';
import PosSettingsPage from './PosSettingsPage';
import PurchasingSettingsPage from './PurchasingSettingsPage';

afterEach(() => {
  cleanup();
  stale.clear();
  moduleSettingsReads.clear();
  terminalSettingsReads.clear();
  reloadResource.mockClear();
  activeCompanyId = COMPANY.id;
  permissions = undefined;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Where() {
  const location = useLocation();
  return <output data-testid="where">{`${location.pathname}${location.search}`}</output>;
}

function renderAt(path: string, pattern: string, page: ReactNode) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path={pattern} element={page} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
}

function leaving(): boolean {
  const event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
}

describe('FinanceSettingsPage', () => {
  it('finds postings by account code and isolates unavailable assignments', () => {
    const accounts = ANSWERS['settings:accounts'];
    ANSWERS['settings:accounts'] = [
      { id: 'a1', code: '1100', name: 'Receivables', type: 'asset', active: false },
    ];
    try {
      renderAt('/erp/settings/finance', '/erp/settings/finance', <FinanceSettingsPage />);
      fireEvent.change(screen.getByLabelText('Search posting accounts'), {
        target: { value: '1100' },
      });
      expect(screen.queryByLabelText('Account for Sales revenue')).toBeNull();
      expect(screen.getByRole('option', { name: /1100.*inactive/ })).toHaveProperty(
        'disabled',
        true,
      );
      fireEvent.click(screen.getByRole('switch', { name: 'Only unavailable' }));
      expect(screen.getByText('Unavailable')).toBeTruthy();
    } finally {
      ANSWERS['settings:accounts'] = accounts;
    }
  });

  it('previews the fiscal year and preserves a draft when another administrator changed it', async () => {
    vi.mocked(updateEntity).mockClear();
    vi.mocked(getEntity).mockResolvedValueOnce({ id: 'c1', currency: 'EGP', fiscal_year_start: 9 });
    renderAt('/erp/settings/finance', '/erp/settings/finance', <FinanceSettingsPage />);
    const form = screen.getByRole('form', { name: 'Fiscal defaults' });
    fireEvent.change(within(form).getByLabelText('Fiscal year starts in'), {
      target: { value: '4' },
    });
    expect(screen.getByText(/April through March/)).toBeTruthy();
    await act(async () => fireEvent.submit(form));
    expect(screen.getByText(/Finance settings changed elsewhere/)).toBeTruthy();
    expect(updateEntity).not.toHaveBeenCalled();
    expect(leaving()).toBe(true);
  });

  it('omits related records and the section tab when none of the routes is available', () => {
    renderAt(
      '/erp/settings/finance',
      '/erp/settings/finance',
      <ErpConfigurationContext.Provider
        value={{ apps: [], appPath: () => undefined, canOpen: () => false }}
      >
        <FinanceSettingsPage />
      </ErpConfigurationContext.Provider>,
    );
    expect(screen.queryByRole('link', { name: 'Related records' })).toBeNull();
    expect(screen.queryByRole('list', { name: 'Configuration records' })).toBeNull();
  });

  it('shows the default accounts and the fiscal defaults', () => {
    renderAt('/erp/settings/finance', '/erp/settings/finance', <FinanceSettingsPage />);
    expect(screen.getByLabelText('Finance summary').textContent).toContain('1 / 2');
    expect(screen.getByRole('combobox', { name: 'Account for Sales revenue' })).toBeTruthy();
    const form = screen.getByRole('form', { name: 'Fiscal defaults' });
    expect(within(form).getByLabelText('Fiscal year starts in')).toHaveProperty('value', '7');
  });

  it('keeps the account choices when only a refresh of the account list failed', () => {
    stale.add('settings:accounts');
    renderAt('/erp/settings/finance', '/erp/settings/finance', <FinanceSettingsPage />);
    expect(screen.getByRole('combobox', { name: 'Account for Sales revenue' })).toHaveProperty(
      'disabled',
      true,
    );
    expect(
      screen
        .getAllByRole('status')
        .some((el) => el.textContent?.includes('Could not load the latest account list.')),
    ).toBe(true);
    expect(screen.queryByText(/choices are hidden/)).toBeNull();
  });

  it('marks an out-of-range value on its field, focuses it, and guards the draft', () => {
    renderAt('/erp/settings/finance', '/erp/settings/finance', <FinanceSettingsPage />);
    const form = screen.getByRole('form', { name: 'Fiscal defaults' });
    const fx = within(form).getByLabelText('Exchange rates stay valid for (days)');
    expect(leaving()).toBe(false);
    fireEvent.change(fx, { target: { value: '0' } });
    expect(leaving()).toBe(true);
    fireEvent.submit(form);
    expect(screen.getByText('Enter 1 to 366 days.')).toBeTruthy();
    expect(fx.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(fx);
  });

  it('treats a blank grace period as missing rather than zero days', () => {
    BOOTSTRAP.data.enabledModules.add('subscriptions');
    vi.mocked(getEntity).mockClear();
    try {
      renderAt('/erp/settings/finance', '/erp/settings/finance', <FinanceSettingsPage />);
      const form = screen.getByRole('form', { name: 'Fiscal defaults' });
      const grace = within(form).getByLabelText('Subscription grace period (days)');
      fireEvent.change(grace, { target: { value: '' } });
      fireEvent.submit(form);
      expect(screen.getByText('Enter 0 to 3650 days.')).toBeTruthy();
      expect(document.activeElement).toBe(grace);
      expect(getEntity).not.toHaveBeenCalled();
    } finally {
      BOOTSTRAP.data.enabledModules.delete('subscriptions');
    }
  });

  it('moves focus to the next account still to set once one is chosen', async () => {
    const posting = ANSWERS['settings:posting'];
    ANSWERS['settings:posting'] = [
      { symbol: 'AR', label: 'Receivables', accountType: 'asset', accountId: 'a1' },
      { symbol: 'REV', label: 'Sales revenue', accountType: 'revenue', accountId: '' },
      { symbol: 'COGS', label: 'Cost of sales', accountType: 'expense', accountId: '' },
    ];
    try {
      renderAt('/erp/settings/finance', '/erp/settings/finance', <FinanceSettingsPage />);
      fireEvent.click(screen.getByRole('switch', { name: 'Only not set' }));
      expect(screen.queryByRole('combobox', { name: 'Account for Receivables' })).toBeNull();
      const revenue = screen.getByRole('combobox', { name: 'Account for Sales revenue' });
      revenue.focus();
      await act(async () => {
        fireEvent.change(revenue, { target: { value: 'a2' } });
      });
      expect(callErpFunction).toHaveBeenCalledWith('setPostingAccount', {
        symbol: 'REV',
        account_id: 'a2',
      });
      expect(document.activeElement).toBe(
        screen.getByRole('combobox', { name: 'Account for Cost of sales' }),
      );
    } finally {
      ANSWERS['settings:posting'] = posting;
    }
  });

  it('keeps focus in the form when the changes are discarded', () => {
    renderAt('/erp/settings/finance', '/erp/settings/finance', <FinanceSettingsPage />);
    const form = screen.getByRole('form', { name: 'Fiscal defaults' });
    fireEvent.change(within(form).getByLabelText('Exchange rates stay valid for (days)'), {
      target: { value: '30' },
    });
    const discard = screen.getByRole('button', { name: 'Discard changes' });
    discard.focus();
    fireEvent.click(discard);
    expect(screen.queryByRole('button', { name: 'Discard changes' })).toBeNull();
    expect(document.activeElement).toBe(form);
    expect(leaving()).toBe(false);
  });
});

describe('InventorySettingsPage', () => {
  it('shows the saved stock policy while hiding counts the role cannot read', () => {
    permissions = new Set(['settings:view']);
    renderAt('/erp/settings/inventory', '/erp/settings/inventory', <InventorySettingsPage />);
    const summary = screen.getByLabelText('Inventory summary');
    expect(summary.textContent).toContain('Default reorder levelOff');
    expect(summary.textContent).toContain('Adjustment approvalBy role');
    expect(summary.textContent).toContain('Weighed items start with 2');
    expect(summary.textContent).not.toContain('Warehouses');
    expect(summary.textContent).not.toContain('Low stock');
  });

  it('blocks stock and receiving edits when the saved values are stale', () => {
    stale.add('settings:rules:');
    renderAt('/erp/settings/inventory', '/erp/settings/inventory', <InventorySettingsPage />);
    expect(screen.getByLabelText('Till cart holds stock for (minutes)')).toHaveProperty(
      'disabled',
      true,
    );
    expect(
      screen.getByRole('switch', { name: 'Draft a supplier bill on every receipt' }),
    ).toHaveProperty('disabled', true);
    expect(screen.queryByLabelText('Saved purchasing policy')).toBeNull();
  });

  it('shows the stock rules, the live figures and when they were read', () => {
    renderAt('/erp/settings/inventory', '/erp/settings/inventory', <InventorySettingsPage />);
    expect(screen.getByRole('form', { name: 'Stock rules' })).toBeTruthy();
    expect(screen.getByLabelText('Inventory summary').textContent).toContain('Low stock4');
    expect(screen.getByText(/Updated/)).toBeTruthy();
  });

  it('puts a rule the backend would refuse on its own field', () => {
    renderAt('/erp/settings/inventory', '/erp/settings/inventory', <InventorySettingsPage />);
    const form = screen.getByRole('form', { name: 'Stock rules' });
    const minutes = within(form).getByLabelText('Till cart holds stock for (minutes)');
    fireEvent.change(minutes, { target: { value: '0' } });
    fireEvent.submit(form);
    expect(within(form).getByText('Till cart holds stock for (minutes): at least 1.')).toBeTruthy();
    expect(document.activeElement).toBe(minutes);
    fireEvent.change(minutes, { target: { value: '20' } });
    expect(within(form).queryByText('Till cart holds stock for (minutes): at least 1.')).toBeNull();
  });
});

describe('InventorySettingsPage when the rules cannot be read', () => {
  it('offers one retry per failed read', () => {
    const rules = ANSWERS['settings:rules:'];
    ANSWERS['settings:rules:'] = undefined;
    stale.add('settings:rules:');
    try {
      renderAt('/erp/settings/inventory', '/erp/settings/inventory', <InventorySettingsPage />);
      const receiving = screen.getByRole('region', { name: 'Receiving' });
      expect(within(receiving).getByRole('alert').textContent).toContain(
        'Could not load the purchasing rules',
      );
      const quiet = within(receiving).getByRole('status');
      expect(quiet.textContent).toContain('Could not load the Receiving settings');
      expect(within(quiet).queryByRole('button')).toBeNull();
      expect(within(receiving).getAllByRole('button', { name: 'Try again' })).toHaveLength(1);
    } finally {
      ANSWERS['settings:rules:'] = rules;
    }
  });
});

describe('InventorySettingsPage focus across a save', () => {
  const stockForm = () => {
    renderAt('/erp/settings/inventory', '/erp/settings/inventory', <InventorySettingsPage />);
    const form = screen.getByRole('form', { name: 'Stock rules' });
    const minutes = within(form).getByLabelText('Till cart holds stock for (minutes)');
    fireEvent.change(minutes, { target: { value: '20' } });
    return { form, minutes };
  };

  it('puts focus back on the field a save was sent from once it is enabled again', async () => {
    const { form, minutes } = stockForm();
    act(() => minutes.focus());
    await act(async () => {
      fireEvent.submit(form);
    });
    expect(callErpFunction).toHaveBeenLastCalledWith('saveModuleSettings', {
      category: 'inventory',
      values: [{ key: 'reservation_minutes', value: '20', data_type: 'number' }],
    });
    expect(minutes).toHaveProperty('disabled', false);
    expect(document.activeElement).toBe(minutes);
  });

  it('moves focus to the form, ringed, when the save leaves its button disabled', async () => {
    const { form } = stockForm();
    const save = within(form).getByRole('button', { name: 'Save stock rules' });
    act(() => save.focus());
    await act(async () => {
      fireEvent.submit(form);
    });
    expect(save).toHaveProperty('disabled', true);
    expect(document.activeElement).toBe(form);
    expect(form.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('moves focus to the form when a save finds nothing to send and leaves its button disabled', async () => {
    renderAt('/erp/settings/inventory', '/erp/settings/inventory', <InventorySettingsPage />);
    const form = screen.getByRole('form', { name: 'Stock rules' });
    fireEvent.change(within(form).getByLabelText('Till cart holds stock for (minutes)'), {
      target: { value: '15.0' },
    });
    const save = within(form).getByRole('button', { name: 'Save stock rules' });
    act(() => save.focus());
    vi.mocked(callErpFunction).mockClear();
    await act(async () => {
      fireEvent.submit(form);
    });
    expect(callErpFunction).not.toHaveBeenCalled();
    expect(save).toHaveProperty('disabled', true);
    expect(document.activeElement).toBe(form);
    expect(form.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('moves focus to the form when a discard takes its button away', () => {
    const { form } = stockForm();
    const discard = within(form).getByRole('button', { name: 'Discard changes' });
    act(() => discard.focus());
    fireEvent.click(discard);
    expect(discard.isConnected).toBe(false);
    expect(document.activeElement).toBe(form);
    expect(form.hasAttribute('data-erp-landing')).toBe(true);
  });
});

describe('InventorySettingsPage after a reload', () => {
  it('drops a field error once a reload replaces the values it was about', () => {
    const rules = ANSWERS['settings:rules:'];
    const page = () => (
      <MemoryRouter initialEntries={['/erp/settings/inventory']}>
        <InventorySettingsPage />
      </MemoryRouter>
    );
    const refused = 'Till cart holds stock for (minutes): at least 1.';
    try {
      const view = render(page());
      const form = screen.getByRole('form', { name: 'Stock rules' });
      const minutes = within(form).getByLabelText('Till cart holds stock for (minutes)');
      fireEvent.change(minutes, { target: { value: '0' } });
      fireEvent.submit(form);
      expect(within(form).getByText(refused)).toBeTruthy();
      ANSWERS['settings:rules:'] = {
        rows: [{ setting_key: 'reservation_minutes', setting_value: 30 }],
        can_write: true,
      };
      view.rerender(page());
      expect(minutes).toHaveProperty('value', '30');
      expect(within(form).queryByText(refused)).toBeNull();
      expect(minutes.getAttribute('aria-invalid')).toBeNull();
    } finally {
      ANSWERS['settings:rules:'] = rules;
    }
  });
});

describe('PosSettingsPage', () => {
  it('compares two registers, filters payment methods and keeps the selected register', () => {
    ANSWERS['settings:terminal:r2'] = readTerminalConfig({
      config: { config_name: 'Back', idle_timeout_minutes: 5 },
    });
    try {
      renderAt('/erp/settings/pos', '/erp/settings/pos', <PosSettingsPage />);
      expect(screen.getByRole('button', { name: 'Copy register link' })).toBeTruthy();
      fireEvent.click(screen.getByRole('switch', { name: 'Enabled methods only' }));
      expect(screen.queryByText('Check off')).toBeNull();
      fireEvent.change(screen.getByRole('combobox', { name: 'Compare register' }), {
        target: { value: 'r2' },
      });
      expect(screen.getByRole('table', { name: 'Register differences' }).textContent).toContain(
        'Locks after idle (minutes)Default5',
      );
      expect(screen.getByRole('combobox', { name: 'Register' })).toHaveProperty('value', 'r1');
    } finally {
      delete ANSWERS['settings:terminal:r2'];
    }
  });

  it('withholds stale feature switches and register configuration after a failed refresh', () => {
    stale.add('settings:pos-features');
    stale.add('settings:terminal:');
    renderAt('/erp/settings/pos', '/erp/settings/pos', <PosSettingsPage />);
    expect(screen.queryByRole('switch', { name: 'Gift cards' })).toBeNull();
    expect(screen.getByText('Could not load this register’s settings')).toBeTruthy();
    expect(screen.queryByText('Check off')).toBeNull();
  });

  it('loads a deep-linked register outside the first page and offers search on large workspaces', () => {
    const previous = ANSWERS['settings:registers'];
    try {
      ANSWERS['settings:registers'] = {
        total: 101,
        items: [{ id: 'r1', name: 'Front', code: 'F1' }],
      };
      ANSWERS['settings:register:r101'] = { id: 'r101', name: 'Warehouse', code: 'W1' };
      renderAt('/erp/settings/pos?register=r101', '/erp/settings/pos', <PosSettingsPage />);
      expect([...terminalSettingsReads]).toEqual(['settings:terminal:r101']);
      expect(screen.getByRole('combobox', { name: 'Register' }).tagName).toBe('INPUT');
      expect(screen.getByTestId('where').textContent).toBe('/erp/settings/pos?register=r101');
    } finally {
      ANSWERS['settings:registers'] = previous;
      delete ANSWERS['settings:register:r101'];
    }
  });

  it('keeps an unavailable company register link without fetching a different register', () => {
    renderAt(
      '/erp/settings/pos?register=another-company',
      '/erp/settings/pos',
      <PosSettingsPage />,
    );
    expect(screen.getByText('Register unavailable')).toBeTruthy();
    expect(terminalSettingsReads.size).toBe(0);
    expect(screen.getByTestId('where').textContent).toBe(
      '/erp/settings/pos?register=another-company',
    );
  });

  it('shows the till features and keeps the register shown in the URL', () => {
    renderAt('/erp/settings/pos', '/erp/settings/pos', <PosSettingsPage />);
    expect(screen.getByRole('switch', { name: 'Gift cards' }).getAttribute('aria-checked')).toBe(
      'true',
    );
    expect(screen.getByRole('form', { name: 'Till rules' })).toBeTruthy();
    const register = screen.getByRole('combobox', { name: 'Register' });
    expect(register).toHaveProperty('value', 'r1');
    fireEvent.change(register, { target: { value: 'r2' } });
    expect(screen.getByTestId('where').textContent).toBe('/erp/settings/pos?register=r2');
  });
});

describe('PurchasingSettingsPage', () => {
  it('shows the saved receipt limit and drafting rules with an order shortcut', () => {
    const rules = ANSWERS['settings:rules:'];
    ANSWERS['settings:rules:'] = {
      rows: [
        { setting_key: 'over_receipt_pct', setting_value: '8' },
        { setting_key: 'auto_bill_on_receipt', setting_value: 'false' },
        { setting_key: 'auto_draft_purchase_orders', setting_value: 'true' },
      ],
    };
    BOOTSTRAP.data.enabledModules.add('receiving');
    try {
      renderAt('/erp/settings/purchasing', '/erp/settings/purchasing', <PurchasingSettingsPage />);
      const summary = screen.getByLabelText('Saved purchasing policy');
      expect(summary.textContent).toContain('Up to 108 units per 100 ordered');
      expect(summary.textContent).toContain('Supplier billsManual');
      expect(summary.textContent).toContain('ReorderingDaily drafts');
      expect(screen.getByRole('link', { name: /Receive an order/ }).getAttribute('href')).toContain(
        '/inventory/receive',
      );
    } finally {
      ANSWERS['settings:rules:'] = rules;
      BOOTSTRAP.data.enabledModules.delete('receiving');
    }
  });

  it('opens the receiving controls from Purchasing and saves the shared policy', async () => {
    renderAt('/erp/settings/purchasing', '/erp/settings/purchasing', <PurchasingSettingsPage />);
    const nav = screen.getByRole('navigation', { name: 'On this page' });
    const warehouse = within(nav).getByRole('link', { name: 'Receiving warehouse' });
    const warehouseSection = document.querySelector(warehouse.getAttribute('href') ?? 'invalid');
    expect(
      warehouseSection?.contains(screen.getByRole('form', { name: 'Receiving settings' })),
    ).toBe(true);
    const form = screen.getByRole('form', { name: 'Purchasing rules' });
    fireEvent.click(
      within(form).getByRole('switch', { name: 'Draft a supplier bill on every receipt' }),
    );
    await act(async () => fireEvent.submit(form));
    expect(callErpFunction).toHaveBeenCalledWith('saveModuleSettings', {
      category: 'purchasing',
      values: [{ key: 'auto_bill_on_receipt', value: 'false', data_type: 'boolean' }],
    });
  });
});

describe('ModuleConfigPage', () => {
  const at = '/erp/settings/configure/sales';
  const pattern = '/erp/settings/configure/:moduleCode';

  it('shows the app’s settings as a typed form', () => {
    renderAt(at, pattern, <ModuleConfigPage />);
    expect(screen.getByRole('form', { name: 'Sales & CRM settings' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Tax', pressed: false })).toBeTruthy();
    const contents = screen.getByRole('navigation', { name: 'On this page' });
    const credit = within(contents).getByRole('link', { name: 'Credit control' });
    const section = screen.getByRole('region', { name: 'Credit control' });
    expect(credit.getAttribute('href')).toBe(`#${section.id}`);
  });

  it('lets the viewer select a module before reading its settings', () => {
    renderAt('/erp/settings/configure', '/erp/settings/configure', <ModuleConfigPage />);
    expect(screen.getByRole('link', { name: /^Sales & CRM/ }).getAttribute('href')).toBe(at);
    expect(moduleSettingsReads.size).toBe(0);
  });

  it('finds a single setting before loading a module', () => {
    renderAt(
      '/erp/settings/configure?q=credit+an+invoice',
      '/erp/settings/configure',
      <ModuleConfigPage />,
    );
    const links = within(screen.getByRole('listbox')).getAllByRole('link');
    expect(links[0]?.getAttribute('href')).toBe(`${at}?find=Credit%20an%20invoice%20up%20to`);
    expect(moduleSettingsReads.size).toBe(0);
  });

  it('shows defaults and undoes one field without discarding other edits', () => {
    renderAt(at, pattern, <ModuleConfigPage />);
    const credit = screen.getByLabelText('Credit an invoice up to (days old)');
    const footer = screen.getByLabelText('Invoice footer');
    fireEvent.click(screen.getByRole('switch', { name: 'Show defaults' }));
    expect(screen.getByText('Default 0 days old')).toBeTruthy();
    fireEvent.change(credit, { target: { value: '40' } });
    fireEvent.change(footer, { target: { value: 'Thanks' } });
    fireEvent.click(screen.getByRole('button', { name: 'Undo Credit an invoice up to' }));
    expect(credit).toHaveProperty('value', '0');
    expect(footer).toHaveProperty('value', 'Thanks');
    expect(leaving()).toBe(true);
  });

  it('blocks duplicate submissions and switching or refreshing during a save', async () => {
    let finish!: () => void;
    const pending = new Promise<void>((resolve) => {
      finish = resolve;
    });
    const save = vi.mocked(callErpFunction);
    save.mockClear();
    save.mockImplementationOnce(() => pending);
    renderAt(at, pattern, <ModuleConfigPage />);
    fireEvent.change(screen.getByLabelText('Credit an invoice up to (days old)'), {
      target: { value: '40' },
    });
    const form = screen.getByRole('form', { name: 'Sales & CRM settings' });
    act(() => {
      fireEvent.submit(form);
      fireEvent.submit(form);
    });
    expect(save).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('button', { name: 'Refresh' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Tax' })).toBeNull();
    await act(async () => finish());
    expect(screen.getByRole('button', { name: 'Refresh' })).toBeTruthy();
    expect(leaving()).toBe(false);
  });

  it.each([
    ['reports', 'Reports is disabled'],
    ['unrecognized', 'Module settings not found'],
  ])('keeps the %s deep link without reading another module', (category, message) => {
    const requested = `/erp/settings/configure/${category}`;
    renderAt(requested, pattern, <ModuleConfigPage />);
    expect(screen.getByText(message)).toBeTruthy();
    expect(screen.getByTestId('where').textContent).toBe(requested);
    expect(screen.queryByRole('form')).toBeNull();
    expect(moduleSettingsReads.size).toBe(0);
  });

  it('only offers categories the role can read and avoids forbidden reads', () => {
    permissions = new Set(['customers:view']);
    renderAt('/erp/settings/configure/tax', pattern, <ModuleConfigPage />);
    expect(screen.getByText("You don't have access to these settings")).toBeTruthy();
    expect(moduleSettingsReads.size).toBe(0);
    cleanup();

    renderAt(at, pattern, <ModuleConfigPage />);
    expect(screen.getByRole('form', { name: 'Sales & CRM settings' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Tax' })).toBeNull();
    expect([...moduleSettingsReads]).toEqual(['settings:rules:sales']);
  });

  it('requires a company scope before reading a configuration', () => {
    activeCompanyId = undefined;
    renderAt(at, pattern, <ModuleConfigPage />);
    expect(screen.getByText('Choose a company')).toBeTruthy();
    expect(moduleSettingsReads.size).toBe(0);
  });

  it('clears the first company’s draft when the active company changes', () => {
    const view = () => (
      <MemoryRouter initialEntries={[at]}>
        <Routes>
          <Route path={pattern} element={<ModuleConfigPage />} />
        </Routes>
      </MemoryRouter>
    );
    const { rerender } = render(view());
    const label = 'Credit an invoice up to (days old)';
    const previous = (screen.getByLabelText(label) as HTMLInputElement).value;
    fireEvent.change(screen.getByLabelText(label), { target: { value: '5000' } });
    expect(leaving()).toBe(true);

    activeCompanyId = 'c2';
    rerender(view());
    expect(screen.getByLabelText(label)).toHaveProperty('value', previous);
    expect(leaving()).toBe(false);
  });

  it('offers a retry when the selected configuration could not load', () => {
    const rules = ANSWERS['settings:rules:'];
    try {
      ANSWERS['settings:rules:'] = undefined;
      stale.add('settings:rules:');
      renderAt(at, pattern, <ModuleConfigPage />);
      expect(screen.getByText('Could not load the Sales & CRM settings')).toBeTruthy();
      fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
      expect(reloadResource).toHaveBeenCalledTimes(1);
    } finally {
      ANSWERS['settings:rules:'] = rules;
    }
  });

  it('refreshes a configuration only after confirming a dirty draft and clears it even if saved data matches', () => {
    renderAt(at, pattern, <ModuleConfigPage />);
    const label = 'Credit an invoice up to (days old)';
    const initial = (screen.getByLabelText(label) as HTMLInputElement).value;
    fireEvent.change(screen.getByLabelText(label), { target: { value: '5000' } });
    const refresh = () => fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    refresh();
    const confirmation = () =>
      within(screen.getByRole('alertdialog', { name: 'Discard changes?' }));
    fireEvent.click(confirmation().getByRole('button', { name: 'Cancel' }));
    expect(screen.getByLabelText(label)).toHaveProperty('value', '5000');
    expect(reloadResource).not.toHaveBeenCalled();

    refresh();
    fireEvent.click(confirmation().getByRole('button', { name: 'Discard changes' }));
    expect(screen.getByLabelText(label)).toHaveProperty('value', initial);
    expect(reloadResource).toHaveBeenCalledTimes(1);
  });

  it('marks a refused value on its field and asks before switching away from edits', () => {
    renderAt(at, pattern, <ModuleConfigPage />);
    const form = screen.getByRole('form', { name: 'Sales & CRM settings' });
    const credit = within(form).getByLabelText('Credit an invoice up to (days old)');
    fireEvent.change(credit, { target: { value: '5000' } });
    fireEvent.submit(form);
    expect(within(form).getByText('Credit an invoice up to: enter 0 to 3650.')).toBeTruthy();
    expect(document.activeElement).toBe(credit);

    fireEvent.click(screen.getByRole('button', { name: 'Tax' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Cancel' }));
    expect(screen.getByTestId('where').textContent).toBe(at);

    fireEvent.click(screen.getByRole('button', { name: 'Tax' }));
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Discard changes' }),
    );
    expect(screen.getByTestId('where').textContent).toBe('/erp/settings/configure/tax');
    expect(screen.getByRole('form', { name: 'Tax settings' })).toBeTruthy();
  });
});
