// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigationType } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { localIsoDay, setCompanyTimeZone } from '@erp/kit/days';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const failing = new Set<string>();
const stale = new Set<string>();
const reloads = { 'entity:Shift:rota': vi.fn(), 'entity:Schedule:rota': vi.fn() };
const EMPTY: Record<string, unknown> = {
  'entity:Shift:rota': { items: [], total: 0, truncated: false },
  'entity:Schedule:rota': { items: [], total: 0 },
};
const answers: Record<string, unknown> = { ...EMPTY };
const readAt: { value: number | null } = { value: null };
const shiftKeys: string[] = [];

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (rawKey: string | null) => {
    // The shifts key carries the shown week.
    if (rawKey?.startsWith('entity:Shift:rota:')) shiftKeys.push(rawKey);
    const key = rawKey?.startsWith('entity:Shift:rota:') ? 'entity:Shift:rota' : rawKey;
    const failed = key !== null && failing.has(key);
    return {
      data: key && !failed ? answers[key] : undefined,
      error: failed || (key !== null && stale.has(key)) ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: readAt.value,
      reload: (key && reloads[key as keyof typeof reloads]) ?? vi.fn(),
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({
  useErpViewer: () => ({}),
  useActionAvailable: () => () => true,
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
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

import RotaPage from './RotaPage';

afterEach(() => {
  cleanup();
  failing.clear();
  stale.clear();
  Object.assign(answers, EMPTY);
  readAt.value = null;
  shiftKeys.length = 0;
  setCompanyTimeZone(undefined);
  reloads['entity:Shift:rota'].mockClear();
  reloads['entity:Schedule:rota'].mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Where() {
  const location = useLocation();
  const navigation = useNavigationType();
  return (
    <output aria-label="Location" data-key={location.key} data-navigation={navigation}>
      {location.search}
    </output>
  );
}

function renderRota(url = '/erp/scheduling/rota') {
  render(
    <MemoryRouter initialEntries={[url]}>
      <RotaPage />
      <Where />
    </MemoryRouter>,
  );
}

const at = (day: number, hour: number) => new Date(2026, 10, day, hour).toISOString();

function loadWeek() {
  answers['entity:Shift:rota'] = {
    items: [
      {
        id: 's1',
        employee_id: 'e1',
        schedule_id: 'w48',
        shift_start: at(23, 9),
        shift_end: at(23, 17),
        role: 'Cashier',
        status: 'published',
      },
      {
        id: 's2',
        employee_id: 'e2',
        schedule_id: 'w48',
        shift_start: at(24, 12),
        shift_end: at(24, 20),
        status: 'published',
      },
    ],
    total: 2,
    truncated: false,
  };
  answers['entity:Schedule:rota'] = {
    items: [
      {
        id: 'w48',
        name: 'Week 48',
        start_date: '2026-11-22',
        end_date: '2026-11-28',
        status: 'published',
      },
    ],
    total: 1,
  };
}

const currentSearch = () => screen.getByRole('status', { name: 'Location' }).textContent;

describe('RotaPage', () => {
  it('jumps to a chosen week and filters the grid without changing weekly totals', () => {
    loadWeek();
    renderRota('/erp/scheduling/rota?week=2026-11-25&q=cashier');
    expect(screen.getByText('Cashier')).toBeTruthy();
    expect(screen.getByText('1 of 2 shifts shown')).toBeTruthy();
    expect(screen.getByText('16 h')).toBeTruthy();
    fireEvent.click(screen.getByText('Overlaps only'));
    expect(screen.getByText('No shifts match these filters.')).toBeTruthy();
    fireEvent.click(screen.getByText('Clear shift filters'));
    expect(screen.getByText('Cashier')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Jump to week'), { target: { value: '2026-12-01' } });
    expect(currentSearch()).toBe('?week=2026-12-01');
  });

  it("reads the shifts starting on the company's days of the week it lays out", () => {
    // Tokyo is UTC+9 and keeps no daylight saving time.
    setCompanyTimeZone('Asia/Tokyo');
    renderRota('/erp/scheduling/rota?week=2026-11-22');
    expect(shiftKeys.at(-1)).toBe('entity:Shift:rota:2026-11-21T15:00:00.000Z');
  });

  it('replaces the rota with the failure card when the shifts cannot be read', () => {
    failing.add('entity:Shift:rota');
    renderRota();
    const alerts = screen.getAllByRole('alert');
    expect(alerts).toHaveLength(1);
    expect(alerts[0]?.textContent).toContain('Could not load the rota');
    expect(screen.queryByText('No shifts this week')).toBeNull();

    const region = document.querySelector('[data-announcer="polite"]');
    if (region) region.textContent = 'quiet';
    fireEvent.click(screen.getByRole('button', { name: 'Drafts' }));
    expect(document.querySelector('[data-announcer="polite"]')?.textContent ?? 'quiet').toBe(
      'quiet',
    );
  });

  it('keeps the rota and shows the compact line when only the schedules fail', () => {
    failing.add('entity:Schedule:rota');
    renderRota();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the rota. Offline');
    expect(screen.getByText('No shifts this week')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads['entity:Shift:rota']).toHaveBeenCalledTimes(1);
    expect(reloads['entity:Schedule:rota']).toHaveBeenCalledTimes(1);
  });

  it('keeps the week and says so quietly when a refresh fails', () => {
    loadWeek();
    stale.add('entity:Shift:rota');
    stale.add('entity:Schedule:rota');
    renderRota('/erp/scheduling/rota?week=2026-11-25');
    expect(screen.queryAllByRole('alert')).toHaveLength(0);
    const line = screen.getByText('Could not load the rota. Offline');
    expect(line.closest('[role="status"]')).not.toBeNull();
    expect(screen.getByRole('table', { name: 'Shifts per employee per day' })).toBeTruthy();
  });

  it('lays out the week from the URL, with the create shortcut and when it was read', () => {
    loadWeek();
    readAt.value = Date.now() - 2 * 60_000;
    renderRota('/erp/scheduling/rota?week=2026-11-25');
    const rota = screen.getByRole('table', { name: 'Shifts per employee per day' });
    expect(within(rota).getAllByRole('row')).toHaveLength(4);
    const card = within(rota).getByRole('button', { name: /Cashier/ });
    expect(card.className).toContain('border-s-[3px]');
    expect(card.className).toContain('!border-s-good');
    expect(card.className).not.toMatch(/border-l-/);
    expect(screen.getByRole('link', { name: 'New shift' }).getAttribute('aria-keyshortcuts')).toBe(
      'n',
    );
    expect(screen.getByText(/^Updated/)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Next week' }));
    expect(currentSearch()).toBe('?week=2026-11-29');
    fireEvent.click(screen.getByRole('button', { name: 'This week' }));
    expect(currentSearch()).toBe('');
  });

  it('steps the week with the page keys and prints the toolbar as parameters', () => {
    renderRota('/erp/scheduling/rota?week=2026-11-25');
    expect(
      screen.getByRole('button', { name: 'Next week' }).getAttribute('aria-keyshortcuts'),
    ).toBe('.');
    fireEvent.keyDown(document.body, { key: '.' });
    expect(currentSearch()).toBe('?week=2026-11-29');
    fireEvent.keyDown(document.body, { key: ',' });
    fireEvent.keyDown(document.body, { key: ',' });
    expect(currentSearch()).toBe('?week=2026-11-15');
    fireEvent.keyDown(document.body, { key: 't' });
    expect(currentSearch()).toBe('');
    expect(screen.getByRole('group', { name: 'Rota week and filters' }).dataset['print']).toBe(
      'params',
    );
  });

  it('adds no history entry for This week when the rota already shows it', () => {
    renderRota();
    const where = screen.getByRole('status', { name: 'Location' });
    const key = where.dataset['key'];
    fireEvent.click(screen.getByRole('button', { name: 'This week' }));
    fireEvent.keyDown(document.body, { key: 't' });
    expect(where.textContent).toBe('');
    expect(where.dataset['key']).toBe(key);
  });

  it('drops a ?week= naming this week without a history entry', () => {
    renderRota(`/erp/scheduling/rota?week=${localIsoDay()}`);
    fireEvent.keyDown(document.body, { key: 't' });
    const where = screen.getByRole('status', { name: 'Location' });
    expect(where.textContent).toBe('');
    expect(where.dataset['navigation']).toBe('REPLACE');
  });

  it('keeps the schedule in the URL and says how many shifts it leaves', async () => {
    loadWeek();
    renderRota('/erp/scheduling/rota?week=2026-11-25');
    fireEvent.change(screen.getByRole('combobox', { name: 'Schedule' }), {
      target: { value: 'w48' },
    });
    expect(currentSearch()).toBe('?week=2026-11-25&schedule=w48');
    await waitFor(() =>
      expect(document.querySelector('[data-announcer="polite"]')?.textContent).toBe(
        '2 shifts this week',
      ),
    );
  });

  it('shows no matches when the status filter hides the week, and clears it', async () => {
    loadWeek();
    renderRota('/erp/scheduling/rota?week=2026-11-25');
    fireEvent.click(screen.getByRole('button', { name: 'Drafts' }));
    expect(screen.getByText('No matches')).toBeTruthy();
    expect(screen.getByText('The week’s shifts are hidden by “Shifts to show”.')).toBeTruthy();
    expect(screen.queryByText('No shifts this week')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show every status' }));
    expect(screen.getByRole('table', { name: 'Shifts per employee per day' })).toBeTruthy();
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'All' })),
    );
  });
});
