// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { formatDate, formatDateTime } from '@erp/kit/format';
import { callErpFunction, erpRequest } from '@erp-platform/api/client';
import {
  fetchTenantBillingOverview,
  fetchTenantIpAllowlist,
  openBillingPortal,
  startBillingCheckout,
  updateTenantIpAllowlist,
} from '@erp-platform/api/platformApi';

const ANSWERS: Record<string, unknown> = {
  // GET /auth/me: the account with its role in the session (getUser names
  // only id, email, full_name, avatar_url and status).
  'settings:me': {
    full_name: 'Ana Silva',
    email: 'ana@example.com',
    app_settings: { linearbits_erp: { locale: 'en-GB', dateStyle: 'medium' } },
    role_type: 'store_manager',
    status: 'active',
    last_login_at: '2026-11-30T10:00:00Z',
    created_at: '2025-01-15T09:00:00Z',
    mobile: '+20 111 222 3333',
    department_name: 'Retail',
    hire_date: '0001-01-01T00:00:00Z',
  },
  'settings:my-employee': {
    id: 'e1',
    fullName: 'Ana Silva',
    email: 'ana@example.com',
    phone: '+20 100 000 0000',
    badgeId: 'B-7',
    employeeNumber: 'EMP-1',
    jobTitle: 'Store manager',
    emergencyContactName: '',
    emergencyContactPhone: '',
    photoUrl: '',
  },
  'settings:ip-allowlist:': {
    data: { allowed_cidrs: ['10.0.0.0/8'], enforce_on_web: true, enforce_on_api: false },
  },
  'settings:billing': {
    subscription: { plan_name: 'Pro', status: 'active' },
    plans: [{ code: 'team', name: 'Team', description: 'For growing shops' }],
  },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const name = Object.keys(ANSWERS).find((prefix) => key?.startsWith(prefix));
    return {
      data: name ? ANSWERS[name] : undefined,
      error: null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: name ? Date.now() - 60_000 : null,
    };
  },
}));

const BOOTSTRAP = {
  data: {
    enabledModules: new Set(['accounting', 'hr']),
    role: 'tenant_admin' as string,
    roles: [
      { role: 'accountant', name: '', warehouseIds: [] },
      { role: 'cashier', name: 'Night till', warehouseIds: [] },
    ],
  },
  error: null,
  errorStatus: null,
  loading: false,
  reload: () => undefined,
};
const COMPANY = { id: 'c1', name: 'Acme', currency: 'EGP', timezone: 'Africa/Cairo' };
const SESSION = { status: 'ready', selection: { tenantId: 't1' } };
const allow = () => true;

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpSession: () => SESSION,
  useErpBootstrap: () => BOOTSTRAP,
  useErpRole: () => BOOTSTRAP.data.role,
  useErpCan: () => allow,
  useErpCompany: () => COMPANY,
  useErpCurrency: () => 'EGP',
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
  erpRequest: vi.fn(async () => ({})),
}));
vi.mock('@erp-platform/api/platformApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/platformApi')>()),
  fetchTenantIpAllowlist: vi.fn(async () => ({
    allowed_cidrs: ['10.0.0.0/8'],
    enforce_on_web: true,
    enforce_on_api: false,
  })),
  fetchTenantBillingOverview: vi.fn(async () => ({ subscription: null, plans: [] })),
  updateTenantIpAllowlist: vi.fn(async () => ({})),
  openBillingPortal: vi.fn(),
  startBillingCheckout: vi.fn(),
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
    <section aria-label={title} className="erp-page__body">
      {actions}
      {children}
    </section>
  ),
}));

import MyProfilePage from './MyProfilePage';
import PreferencesPage from './PreferencesPage';
import SecurityBillingPage from './SecurityBillingPage';
import { loadBillingOverview } from '../lib/data';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderPage(page: ReactNode) {
  render(<MemoryRouter>{page}</MemoryRouter>);
}

function Where() {
  return <output data-testid="where">{useLocation().search}</output>;
}

function leaving(): boolean {
  const event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
}

describe('PreferencesPage', () => {
  it('previews a custom negative amount without marking preferences dirty', () => {
    renderPage(<PreferencesPage />);
    const preview = screen.getByLabelText('Format preview');
    const sample = screen.getByLabelText('Preview amount');
    fireEvent.change(sample, { target: { value: '-123.5' } });
    expect(preview.textContent).toContain('-123.5');
    expect(leaving()).toBe(false);
    fireEvent.change(sample, { target: { value: '' } });
    expect(within(preview).getAllByText('—')).toHaveLength(2);
  });

  it('resets only the screen choices and restores them on undo', () => {
    renderPage(<PreferencesPage />);
    const kpis = screen.getByRole('switch', { name: /Summary tiles/ });
    fireEvent.click(kpis);
    expect(kpis.getAttribute('aria-checked')).toBe('false');
    fireEvent.click(screen.getByRole('button', { name: 'Reset screens' }));
    expect(kpis.getAttribute('aria-checked')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: 'Undo screen reset' }));
    expect(kpis.getAttribute('aria-checked')).toBe('false');
    expect(erpRequest).not.toHaveBeenCalled();
  });

  it('stages format defaults and preserves other account preferences on save', async () => {
    const previous = ANSWERS['settings:me'];
    ANSWERS['settings:me'] = {
      ...(previous as object),
      app_settings: { linearbits_erp: { locale: 'en-GB', extra: 'keep' } },
    };
    try {
      renderPage(<PreferencesPage />);
      fireEvent.click(screen.getByRole('button', { name: 'Use default formats' }));
      expect(leaving()).toBe(true);
      const form = screen.getByRole('form', { name: 'Language and formats' });
      await act(async () => {
        fireEvent.submit(form);
        fireEvent.submit(form);
      });
      expect(erpRequest).toHaveBeenCalledTimes(1);
      expect(erpRequest).toHaveBeenCalledWith('/api/v1/auth/me', {
        method: 'PATCH',
        body: {
          app_settings: {
            linearbits_erp: {
              locale: '',
              extra: 'keep',
              dateStyle: 'medium',
              currencyDisplay: 'symbol',
            },
          },
        },
      });
    } finally {
      ANSWERS['settings:me'] = previous;
    }
  });

  it('blocks an unsaved format change from overwriting a newer account snapshot', () => {
    const previous = ANSWERS['settings:me'];
    const page = () => (
      <MemoryRouter>
        <PreferencesPage />
      </MemoryRouter>
    );
    try {
      const view = render(page());
      fireEvent.click(screen.getByRole('button', { name: 'Long' }));
      ANSWERS['settings:me'] = {
        ...(previous as object),
        app_settings: { linearbits_erp: { dateStyle: 'short' } },
      };
      view.rerender(page());
      expect(screen.getByRole('button', { name: 'Long', pressed: true })).toBeTruthy();
      fireEvent.submit(screen.getByRole('form', { name: 'Language and formats' }));
      expect(erpRequest).not.toHaveBeenCalled();
      fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
      expect(screen.getByRole('button', { name: 'Short', pressed: true })).toBeTruthy();
    } finally {
      ANSWERS['settings:me'] = previous;
    }
  });

  it('previews the saved formats and lays out the screen choices', () => {
    renderPage(<PreferencesPage />);
    expect(screen.getByLabelText('Format preview')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Medium', pressed: true })).toBeTruthy();
    expect(screen.getByRole('switch', { name: /Summary tiles/ })).toBeTruthy();
    expect(screen.getByRole('form', { name: 'Language and formats' })).toBeTruthy();
    expect(screen.queryByRole('region', { name: 'Language and formats' })).toBeNull();
  });

  it('opens a ?find= link on its control and drops the parameter', () => {
    vi.useFakeTimers();
    try {
      render(
        <MemoryRouter initialEntries={['/erp/settings/preferences?find=Density']}>
          <PreferencesPage />
          <Where />
        </MemoryRouter>,
      );
      act(() => {
        vi.advanceTimersByTime(200);
      });
      expect(screen.getByTestId('where').textContent).toBe('');
      const density = screen.getByRole('group', { name: 'Density' });
      expect(density.contains(document.activeElement)).toBe(true);
    } finally {
      vi.useRealTimers();
    }
  });

  it('drops a failed save’s message once a reload replaces the saved formats', async () => {
    const me = ANSWERS['settings:me'];
    vi.mocked(erpRequest).mockRejectedValueOnce(new Error('Offline'));
    const page = () => (
      <MemoryRouter>
        <PreferencesPage />
      </MemoryRouter>
    );
    try {
      const view = render(page());
      fireEvent.click(screen.getByRole('button', { name: 'Long' }));
      await act(async () => {
        fireEvent.submit(screen.getByRole('form', { name: 'Language and formats' }));
      });
      expect(screen.getByText('Offline')).toBeTruthy();
      view.rerender(page());
      expect(screen.getByText('Offline')).toBeTruthy();
      ANSWERS['settings:me'] = {
        full_name: 'Ana Silva',
        email: 'ana@example.com',
        app_settings: { linearbits_erp: { locale: 'en-GB', dateStyle: 'short' } },
      };
      view.rerender(page());
      expect(screen.queryByText('Offline')).toBeNull();
      expect(screen.getByRole('button', { name: 'Short', pressed: true })).toBeTruthy();
    } finally {
      ANSWERS['settings:me'] = me;
    }
  });

  it('guards an unsaved choice and is clean again once saved', async () => {
    renderPage(<PreferencesPage />);
    const save = screen.getByRole('button', { name: 'Save preferences' });
    expect(save).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('button', { name: 'Long' }));
    expect(save).toHaveProperty('disabled', false);
    expect(leaving()).toBe(true);
    await act(async () => {
      fireEvent.submit(screen.getByRole('form', { name: 'Language and formats' }));
    });
    expect(erpRequest).toHaveBeenCalledWith('/api/v1/auth/me', {
      method: 'PATCH',
      body: {
        app_settings: {
          linearbits_erp: expect.objectContaining({ locale: 'en-GB', dateStyle: 'long' }),
        },
      },
    });
    expect(leaving()).toBe(false);
    expect(screen.getByRole('button', { name: 'Save preferences' })).toHaveProperty(
      'disabled',
      true,
    );
  });
});

describe('MyProfilePage', () => {
  it('copies the email and stages clearing an emergency contact without changing other fields', async () => {
    const previous = ANSWERS['settings:my-employee'];
    ANSWERS['settings:my-employee'] = {
      ...(previous as object),
      emergencyContactName: 'Mona',
      emergencyContactPhone: '123456',
    };
    const copy = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    try {
      renderPage(<MyProfilePage />);
      await act(async () =>
        fireEvent.click(screen.getByRole('button', { name: 'Copy account email' })),
      );
      expect(copy).toHaveBeenCalledWith('ana@example.com');
      fireEvent.click(screen.getByRole('button', { name: 'Clear emergency contact' }));
      expect(screen.getByText('No emergency contact entered.')).toBeTruthy();
      const form = screen.getByRole('form', { name: 'Your contact details' });
      await act(async () => {
        fireEvent.submit(form);
        fireEvent.submit(form);
      });
      expect(callErpFunction).toHaveBeenCalledTimes(1);
      expect(callErpFunction).toHaveBeenCalledWith('updateMyEmployeeProfile', {
        emergency_contact_name: '',
        emergency_contact_phone: '',
      });
    } finally {
      copy.mockRestore();
      ANSWERS['settings:my-employee'] = previous;
    }
  });

  it('keeps an edited phone when HR refreshes the record and blocks a stale save', () => {
    const previous = ANSWERS['settings:my-employee'];
    const page = () => (
      <MemoryRouter>
        <MyProfilePage />
      </MemoryRouter>
    );
    try {
      const view = render(page());
      const phone = screen.getByLabelText('Phone');
      fireEvent.change(phone, { target: { value: '123456' } });
      ANSWERS['settings:my-employee'] = { ...(previous as object), phone: '999999' };
      view.rerender(page());
      expect(phone).toHaveProperty('value', '123456');
      expect(screen.getByText(/Your saved contact details changed/)).toBeTruthy();
      fireEvent.submit(screen.getByRole('form', { name: 'Your contact details' }));
      expect(callErpFunction).not.toHaveBeenCalled();
      fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
      expect(phone).toHaveProperty('value', '999999');
      expect(leaving()).toBe(false);
    } finally {
      ANSWERS['settings:my-employee'] = previous;
    }
  });

  it('allows an uploaded photo path and refuses a protocol-relative URL', () => {
    renderPage(<MyProfilePage />);
    const photo = screen.getByLabelText('Photo URL');
    fireEvent.change(photo, { target: { value: '/uploads/avatar.png' } });
    expect(photo.getAttribute('aria-invalid')).not.toBe('true');
    fireEvent.change(photo, { target: { value: '//other.example/image.png' } });
    expect(photo.getAttribute('aria-invalid')).toBe('true');
    fireEvent.submit(screen.getByRole('form', { name: 'Your contact details' }));
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('shows the account with kit-formatted dates and the contact form', () => {
    renderPage(<MyProfilePage />);
    const summary = screen.getByLabelText('Account summary');
    expect(summary.textContent).toContain(formatDateTime('2026-11-30T10:00:00Z'));
    expect(summary.textContent).toContain(formatDate('2025-01-15T09:00:00Z'));
    expect(summary.textContent).toContain('RolesAccountant, Night till');
    const times = summary.querySelectorAll('time');
    expect(times).toHaveLength(2);
    for (const time of times) expect(time.getAttribute('title')).toBeTruthy();
    expect(screen.getByText('+20 111 222 3333')).toBeTruthy();
    expect(screen.getByText('Retail')).toBeTruthy();
    expect(screen.getByRole('form', { name: 'Your contact details' })).toBeTruthy();
  });

  it('focuses the first field the server would refuse', () => {
    renderPage(<MyProfilePage />);
    const form = screen.getByRole('form', { name: 'Your contact details' });
    const phone = within(form).getByLabelText('Phone');
    fireEvent.change(phone, { target: { value: 'call me' } });
    expect(leaving()).toBe(true);
    fireEvent.submit(form);
    expect(document.activeElement).toBe(phone);
    expect(phone.getAttribute('aria-invalid')).toBe('true');
  });
});

describe('SecurityBillingPage', () => {
  it('validates address ranges, normalizes individual hosts and removes repeated ranges', async () => {
    renderPage(<SecurityBillingPage />);
    const cidrs = screen.getByLabelText('Allowed CIDRs (one per line)');
    fireEvent.change(cidrs, { target: { value: '10.0.0.1/33' } });
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Save allowlist' }).disabled).toBe(
      true,
    );
    fireEvent.change(cidrs, { target: { value: '192.0.2.3, 192.0.2.3/32\n2001:db8::1' } });
    expect(screen.getByText(/1 duplicate ignored/)).toBeTruthy();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save allowlist' })));
    expect(updateTenantIpAllowlist).toHaveBeenCalledWith('t1', {
      allowed_cidrs: ['192.0.2.3/32', '2001:db8::1/128'],
      enforce_on_web: true,
      enforce_on_api: false,
    });
  });

  it('preserves edits and blocks a stale write when the latest rules changed', async () => {
    vi.mocked(fetchTenantIpAllowlist).mockResolvedValueOnce({
      allowed_cidrs: ['192.0.2.9/32'],
      enforce_on_web: true,
      enforce_on_api: false,
    });
    renderPage(<SecurityBillingPage />);
    const cidrs = screen.getByLabelText('Allowed CIDRs (one per line)');
    fireEvent.change(cidrs, { target: { value: '10.0.0.0/8\n192.0.2.1/32' } });
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save allowlist' })));
    expect(updateTenantIpAllowlist).not.toHaveBeenCalled();
    expect(cidrs).toHaveProperty('value', '10.0.0.0/8\n192.0.2.1/32');
    expect(screen.getByText(/The allowlist changed/)).toBeTruthy();
  });

  it('closes an old billing tab and ignores the response on a workspace switch', async () => {
    let resolvePortal: (result: { url: string }) => void = () => {};
    vi.mocked(openBillingPortal).mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolvePortal = resolve;
        }),
    );
    const replace = vi.fn();
    const close = vi.fn();
    const opened = vi
      .spyOn(window, 'open')
      .mockReturnValue({ location: { replace }, close } as unknown as Window);
    const page = () => (
      <MemoryRouter>
        <SecurityBillingPage />
      </MemoryRouter>
    );
    try {
      const { rerender } = render(page());
      fireEvent.click(screen.getByRole('button', { name: 'Billing portal' }));
      SESSION.selection.tenantId = 't2';
      rerender(page());
      await act(async () => resolvePortal({ url: 'https://billing.example/portal' }));
      expect(replace).not.toHaveBeenCalled();
      expect(close).toHaveBeenCalledOnce();
    } finally {
      SESSION.selection.tenantId = 't1';
      opened.mockRestore();
    }
  });

  it('shows yearly savings, included modules and prevents a second checkout for the active plan', () => {
    const saved = ANSWERS['settings:billing'];
    ANSWERS['settings:billing'] = {
      subscription: { plan_code: 'team', status: 'active' },
      plans: [
        {
          code: 'team',
          name: 'Team',
          price_monthly_cents: 2900,
          price_yearly_cents: 29000,
          included_modules: ['sales', 'inventory'],
        },
      ],
    };
    try {
      renderPage(<SecurityBillingPage />);
      fireEvent.click(screen.getByRole('button', { name: 'Yearly' }));
      expect(screen.getByText(/Save \$58.00 per year/)).toBeTruthy();
      expect(screen.getByText('2 included modules')).toBeTruthy();
      expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Select Team' }).disabled).toBe(
        true,
      );
    } finally {
      ANSWERS['settings:billing'] = saved;
    }
  });
  it('loads the allowlist into the form and lists the plans', () => {
    renderPage(<SecurityBillingPage />);
    expect(screen.getByLabelText('Allowed CIDRs (one per line)')).toHaveProperty(
      'value',
      '10.0.0.0/8',
    );
    expect(
      screen
        .getByRole('switch', { name: 'Enforce IP allowlist on web sessions' })
        .getAttribute('aria-checked'),
    ).toBe('true');
    expect(screen.getByRole('button', { name: 'Select Team' })).toBeTruthy();
  });

  it('guards an edited allowlist and saves it', async () => {
    renderPage(<SecurityBillingPage />);
    fireEvent.change(screen.getByLabelText('Allowed CIDRs (one per line)'), {
      target: { value: '10.0.0.0/8\n192.168.1.0/24' },
    });
    expect(leaving()).toBe(true);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save allowlist' }));
    });
    expect(updateTenantIpAllowlist).toHaveBeenCalledWith('t1', {
      allowed_cidrs: ['10.0.0.0/8', '192.168.1.0/24'],
      enforce_on_web: true,
      enforce_on_api: false,
    });
    expect(leaving()).toBe(false);
  });

  it('shows the allowlist read-only to anyone but the workspace owner', () => {
    BOOTSTRAP.data.role = 'company_admin';
    try {
      renderPage(<SecurityBillingPage />);
      expect(screen.getByText('Only the workspace owner changes the allowlist.')).toBeTruthy();
      expect(screen.getByLabelText('Allowed CIDRs (one per line)')).toHaveProperty(
        'disabled',
        true,
      );
      expect(screen.getByRole('button', { name: 'Save allowlist' })).toHaveProperty(
        'disabled',
        true,
      );
    } finally {
      BOOTSTRAP.data.role = 'tenant_admin';
    }
  });

  it('opens the portal link the server wraps in its envelope', async () => {
    vi.mocked(openBillingPortal).mockResolvedValue({
      data: { url: 'https://billing.example/portal' },
    } as never);
    const replace = vi.fn();
    const close = vi.fn();
    const tab = { opener: window, location: { replace }, close } as unknown as Window;
    const opened = vi.spyOn(window, 'open').mockReturnValue(tab);
    renderPage(<SecurityBillingPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Billing portal' }));
    // Opened with the click: a browser blocks a tab opened after the answer.
    expect(opened).toHaveBeenCalledWith('', '_blank');
    expect(tab.opener).toBeNull();
    await act(async () => {});
    expect(replace).toHaveBeenCalledWith('https://billing.example/portal');
    expect(close).not.toHaveBeenCalled();

    vi.mocked(openBillingPortal).mockResolvedValueOnce({ data: {} } as never);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Billing portal' }));
    });
    expect(replace).toHaveBeenCalledTimes(1);
    expect(close).toHaveBeenCalledOnce();
    opened.mockRestore();
  });

  it('buys a plan sold only yearly on the yearly cycle', async () => {
    const saved = ANSWERS['settings:billing'];
    ANSWERS['settings:billing'] = {
      subscription: null,
      plans: [
        { code: 'team', name: 'Team', price_monthly_cents: 2900, price_yearly_cents: 29000 },
        { code: 'annual', name: 'Annual', price_monthly_cents: 0, price_yearly_cents: 99000 },
      ],
    };
    vi.mocked(startBillingCheckout).mockResolvedValue({ data: { url: '' } } as never);
    const opened = vi.spyOn(window, 'open').mockReturnValue(null);
    try {
      renderPage(<SecurityBillingPage />);
      expect(screen.getByText('Billed yearly')).toBeTruthy();
      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: 'Select Annual' }));
      });
      expect(startBillingCheckout).toHaveBeenLastCalledWith(
        expect.objectContaining({ plan_code: 'annual', cycle: 'yearly' }),
      );
      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: 'Select Team' }));
      });
      expect(startBillingCheckout).toHaveBeenLastCalledWith(
        expect.objectContaining({ plan_code: 'team', cycle: 'monthly' }),
      );
    } finally {
      opened.mockRestore();
      ANSWERS['settings:billing'] = saved;
    }
  });

  it('reads an account with an empty subscription as having none', async () => {
    vi.mocked(fetchTenantBillingOverview).mockResolvedValueOnce({
      subscription: {},
      plans: [{ code: 'team', name: 'Team' }],
    });
    expect(await loadBillingOverview()).toEqual({
      subscription: null,
      plans: [{ code: 'team', name: 'Team' }],
    });
  });
});
