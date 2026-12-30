/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AwardIcon } from 'lucide-react';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ErpRegistryContext } from '@erp/components/registryContext';

const answers: Record<string, unknown> = {
  'entity:Customer:record:': {
    id: 'c1',
    full_name: 'Ana Silva',
    email: 'ana@example.com',
    status: 'active',
    created_at: '2025-03-01',
    account_balance: 0,
  },
  'entity:SalesOrder:customer360-count:': 1,
  'entity:Invoice:customer360-count:': 0,
  'customers:lifetime:': {
    net: 120,
    purchases: 1,
    average: 120,
    refunds: 0,
    unconverted: [],
    last: '2026-11-20',
  },
  'customers:statement:': null,
  'customers:activity:': {
    events: [
      {
        key: 'order:o1',
        kind: 'order',
        at: '2026-11-20',
        title: 'Order SO-1',
        detail: 'Confirmed',
        amount: 120,
        points: null,
        status: null,
        to: '/erp/sales/order?id=o1',
      },
    ],
    failed: [],
  },
  'customers:interactions:': { items: [], total: 0 },
  'entity:SalesOrder:customer360:': {
    items: [{ id: 'o1', order_number: 'SO-1', order_date: '2026-11-20', total: 120 }],
    total: 1,
  },
};
const originalActivity = answers['customers:activity:'];
const asked = new Set<string>();
let returnsOn = false;
let recordFailed = false;

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key) asked.add(key);
    if (recordFailed && key?.startsWith('entity:Customer:record:'))
      return {
        data: undefined,
        error: 'Offline',
        errorStatus: 503,
        loading: false,
        reload: vi.fn(),
      };
    const name = Object.keys(answers).find((prefix) => key?.startsWith(prefix));
    return {
      data: name ? answers[name] : undefined,
      error: null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: name ? Date.now() : null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(),
  getEntity: vi.fn(),
  callErpFunction: vi.fn(),
}));
vi.mock('../lib/customerApi', () => ({
  countRecords: vi.fn(),
  fetchLifetimeValue: vi.fn(),
  fetchLoyaltyBalance: vi.fn(),
  activitySources: () => [{ kind: 'order' }],
  fetchActivity: vi.fn(),
  fetchInteractions: vi.fn(),
  logInteraction: vi.fn(),
  fetchStatement: vi.fn(),
  emailStatement: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
vi.mock('@erp/components/ErpRegistry', () => ({
  useBackendModuleOn: () => (module: string) => module === 'returns' && returnsOn,
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    onChange,
  }: {
    readonly label: string;
    readonly onChange: (value: string) => void;
  }) => <input aria-label={label} onChange={(event) => onChange(event.target.value)} />,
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
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import CustomerProfilePage from './CustomerProfilePage';

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderProfile(search: string) {
  render(
    <MemoryRouter initialEntries={[`/erp/customers/profile${search}`]}>
      <CustomerProfilePage />
      <Where />
    </MemoryRouter>,
  );
}

const added = (slot: 'panel' | 'tab' | 'action', title: string) => ({
  id: slot,
  slot,
  entity: 'Customer',
  title,
  load: async () => ({ default: () => <p>{`${title} body`}</p> }),
});
const WARRANTY = {
  id: 'warranty',
  title: 'Warranty',
  description: 'Warranties.',
  icon: AwardIcon,
  category: 'Customers',
  recordExtensions: [
    added('panel', 'Warranties'),
    added('tab', 'Claims'),
    added('action', 'New claim'),
  ],
} as const;

const where = () => screen.getByRole('status', { name: 'Location' }).textContent;
const startLogging = () => {
  const [opener] = screen.getAllByRole('button', { name: 'Log interaction' });
  if (opener) fireEvent.click(opener);
};
const segment = (name: string) => screen.getByRole('button', { name: new RegExp(`^${name}`) });

afterEach(() => {
  cleanup();
  asked.clear();
  returnsOn = false;
  recordFailed = false;
  answers['customers:activity:'] = originalActivity;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('CustomerProfilePage', () => {
  it('keeps the tab when switching customers and drops the previous activity filter', () => {
    renderProfile('?id=c1&tab=activity&show=service');
    fireEvent.change(screen.getByRole('textbox', { name: 'Switch customer' }), {
      target: { value: 'c2' },
    });
    expect(where()).toBe('/erp/customers/profile?id=c2&tab=activity');
    expect(asked.has('entity:Customer:record:c2')).toBe(true);
  });

  it('protects an unsaved interaction when switching customers', () => {
    renderProfile('?id=c1&tab=interactions');
    startLogging();
    fireEvent.change(screen.getByRole('textbox', { name: 'Subject' }), {
      target: { value: 'Renewal call' },
    });
    fireEvent.change(screen.getByRole('textbox', { name: 'Switch customer' }), {
      target: { value: 'c2' },
    });
    expect(screen.getByText('Discard this interaction?')).toBeTruthy();
    expect(where()).toContain('id=c1');
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(where()).toContain('id=c2&tab=interactions');
  });

  it('searches all loaded activity and shows additional rows on request', () => {
    const event = (originalActivity as { events: Record<string, unknown>[] }).events[0];
    answers['customers:activity:'] = {
      events: Array.from({ length: 61 }, (_, index) => ({
        ...event,
        key: `order:${index}`,
        title: `Order SO-${index}`,
      })),
      failed: [],
    };
    renderProfile('?id=c1&tab=activity');
    expect(screen.queryByText('Order SO-60')).toBeNull();
    const search = screen.getByRole('searchbox', { name: 'Search activity' });
    fireEvent.change(search, { target: { value: 'SO-60 confirmed' } });
    expect(screen.getByText('Order SO-60')).toBeTruthy();
    fireEvent.change(search, { target: { value: '' } });
    fireEvent.click(screen.getByRole('button', { name: 'Show more activity' }));
    expect(screen.getByText('Order SO-60')).toBeTruthy();
    expect(screen.queryByText('Show more activity')).toBeNull();
  });

  it('hides edit and balance actions for a failed profile read', () => {
    recordFailed = true;
    renderProfile('?id=c1');
    expect(screen.queryByRole('link', { name: 'Edit details' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Their page' })).toBeNull();
  });

  it('keys lifetime value by returns access', () => {
    returnsOn = true;
    renderProfile('?id=c1');
    expect(asked.has('customers:lifetime:c1:ir:USD')).toBe(true);
  });

  it('asks for a customer when the address names none', () => {
    renderProfile('');
    expect(screen.getByRole('region', { name: 'Customer profile' })).toBeTruthy();
    expect(screen.getByText('Open a customer')).toBeTruthy();
    expect(screen.queryByText(/^Updated/)).toBeNull();
  });

  it('shows the customer, their standing, and when the record was read', () => {
    renderProfile('?id=c1');
    expect(screen.getByRole('region', { name: 'Ana Silva' })).toBeTruthy();
    const band = screen.getByRole('region', { name: 'Customer' });
    expect(band.textContent).toContain('Customer since');
    expect(band.textContent).toMatch(/last bought .*Nov/);
    expect(band.querySelector('time')?.getAttribute('dateTime')).toBe('2025-03-01');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('keeps the open tab in the address and opens rows from the keyboard', () => {
    renderProfile('?id=c1');
    fireEvent.click(segment('Orders'));
    expect(where()).toBe('/erp/customers/profile?id=c1&tab=orders');
    expect(screen.getByRole('table', { name: 'Sales orders' }).textContent).toContain('SO-1');
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(where()).toBe('/erp/sales/order?id=o1');
  });

  it('gives another module its panel, its tab in the address, and its action', async () => {
    const registry = { modules: [WARRANTY], enabledModules: undefined, can: () => true };
    render(
      <MemoryRouter initialEntries={['/erp/customers/profile?id=c1']}>
        <ErpRegistryContext.Provider value={registry}>
          <CustomerProfilePage />
          <Where />
        </ErpRegistryContext.Provider>
      </MemoryRouter>,
    );
    expect(await screen.findByText('Warranties body')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'New claim' }));
    expect(await screen.findByText('New claim body')).toBeTruthy();
    fireEvent.click(segment('Claims'));
    expect(where()).toBe('/erp/customers/profile?id=c1&tab=warranty-tab');
    expect(await screen.findByText('Claims body')).toBeTruthy();
    expect(screen.queryByText('Warranties body')).toBeNull();
  });

  it('offers a way back when an activity filter hides everything', () => {
    renderProfile('?id=c1&tab=activity&show=service');
    expect(screen.getByText('Nothing of this kind')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all activity' }));
    expect(where()).toBe('/erp/customers/profile?id=c1&tab=activity');
    expect(screen.getByRole('list', { name: 'Customer activity' }).textContent).toContain(
      'Order SO-1',
    );
  });

  it('drops the activity filter when another tab opens', () => {
    renderProfile('?id=c1&tab=activity&show=service');
    fireEvent.click(segment('Overview'));
    expect(where()).toBe('/erp/customers/profile?id=c1');
    fireEvent.click(segment('Activity'));
    expect(where()).toBe('/erp/customers/profile?id=c1&tab=activity');
  });

  it('rules off the account panel once, straight under its header', () => {
    answers['customers:statement:'] = { balance: 0, currency: 'USD', buckets: [] };
    try {
      renderProfile('?id=c1');
      const account = screen.getByRole('complementary', { name: 'Account' });
      const first = account.querySelector(':scope > header + *');
      expect(first?.getAttribute('data-flush')).toBe('true');
      expect(first?.textContent).toContain('Receivables');
    } finally {
      answers['customers:statement:'] = null;
    }
  });

  it('groups the activity under month headings', () => {
    renderProfile('?id=c1&tab=activity');
    fireEvent.click(screen.getByRole('switch', { name: 'Group by month' }));
    expect(screen.getByRole('heading', { name: 'November 2026' })).toBeTruthy();
    expect(screen.getByRole('list', { name: 'November 2026' }).textContent).toContain('Order SO-1');
  });

  it('puts a missing subject on its field and focuses it', () => {
    renderProfile('?id=c1&tab=interactions');
    startLogging();
    fireEvent.click(screen.getByRole('button', { name: 'Log interaction' }));
    const subject = screen.getByRole('textbox', { name: 'Subject' });
    expect(subject.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(subject);
    expect(screen.getByText('Give the interaction a subject.')).toBeTruthy();
  });

  it('moves focus into the form and back to its opener on cancel', () => {
    renderProfile('?id=c1&tab=interactions');
    startLogging();
    expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Channel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('form', { name: 'Log an interaction' })).toBeNull();
    const [opener] = screen.getAllByRole('button', { name: 'Log interaction' });
    expect(document.activeElement).toBe(opener);
  });

  it('opens the form in a folded interactions section and keeps it open while logging', () => {
    renderProfile('?id=c1&tab=interactions');
    const fold = () =>
      screen
        .queryAllByRole('button', { name: /^Interactions/ })
        .find((button) => button.hasAttribute('aria-expanded'));
    const toggle = fold();
    if (toggle) fireEvent.click(toggle);
    expect(fold()?.getAttribute('aria-expanded')).toBe('false');
    startLogging();
    expect(screen.getByRole('form', { name: 'Log an interaction' })).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Channel' }));
    expect(fold()).toBeUndefined();
  });

  it('asks before a tab switch drops an unsaved interaction', () => {
    renderProfile('?id=c1&tab=interactions');
    startLogging();
    fireEvent.change(screen.getByRole('textbox', { name: 'Subject' }), {
      target: { value: 'Renewal call' },
    });
    fireEvent.click(segment('Overview'));
    expect(screen.getByText('Discard this interaction?')).toBeTruthy();
    expect(where()).toBe('/erp/customers/profile?id=c1&tab=interactions');
    fireEvent.click(screen.getByRole('button', { name: 'Keep editing' }));
    expect(screen.queryByText('Discard this interaction?')).toBeNull();
    expect(screen.getByRole('textbox', { name: 'Subject' })).toBeTruthy();
    fireEvent.click(segment('Overview'));
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(where()).toBe('/erp/customers/profile?id=c1');
  });
});
