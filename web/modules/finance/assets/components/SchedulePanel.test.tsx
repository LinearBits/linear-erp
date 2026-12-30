/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { monthLabel } from '@erp/kit/format';
import type { EntityPage } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { projectSchedule } from '../lib/depreciation';
import { SchedulePanel } from './SchedulePanel';

const saveBlob = vi.hoisted(() => vi.fn<(file: Blob, name: string) => void>());
vi.mock('@erp-platform/api/attachments', () => ({ saveBlob }));

function resetPrefs() {
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
}

beforeEach(() => {
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  resetPrefs();
});

afterEach(() => {
  cleanup();
  resetPrefs();
  resetAccountCloudStorageForTests();
  resetAccountSessionForTests();
});

const schedule = {
  id: 's1',
  name: 'Van schedule',
  asset_id: 'a1',
  method: 'straight_line',
  useful_life_months: 3,
  salvage_value: 0,
  start_date: '2026-01-01',
  status: 'active',
};
const schedules: ErpResource<EntityPage> = {
  data: { items: [schedule], total: 1, page: 1, size: 200, hasMore: false },
  error: null,
  errorStatus: null,
  loading: false,
  reload: vi.fn(),
};
const projection = projectSchedule({
  method: 'straight_line',
  cost: 300,
  salvage: 0,
  lifeMonths: 3,
  startDate: '2026-01-01',
  entries: [{ month: '2026-01', amount: 100 }],
});

describe('SchedulePanel', () => {
  it('links the posted entry and downloads only the selected year', async () => {
    const current = { ...schedule, start_date: '2025-12-01' };
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={current}
          asset={{ id: 'a1', name: 'Van', purchase_cost: 300 }}
          projection={projectSchedule({
            method: 'straight_line',
            cost: 300,
            salvage: 0,
            lifeMonths: 3,
            startDate: current.start_date,
            entries: [{ month: '2025-12', amount: 100 }],
          })}
          postedMonths={{
            ...schedules,
            data: { items: [{ id: 'entry/1', schedule_id: 's1', period_label: '2025-12' }] },
          }}
          assetsLoading={false}
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency="KWD"
        />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Month by month' }));
    const table = within(screen.getByRole('region', { name: 'Schedule month by month' }));
    expect(table.getByRole('link', { name: monthLabel('2025-12') }).getAttribute('href')).toBe(
      '/erp/assets/depreciation?record=entry%2F1',
    );
    fireEvent.change(screen.getByRole('combobox', { name: 'Schedule year' }), {
      target: { value: '2026' },
    });
    expect(table.getAllByText('Projected')).toHaveLength(2);
    expect(table.queryByText('Posted')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Download Van schedule.*CSV/ }));
    const csv = await saveBlob.mock.calls[0]?.[0].text();
    expect(csv).toContain('2026-01,KWD,100.000,100.000,Projected');
    expect(csv).not.toContain('2025-12');
  });

  it('shows a single charge as a table when the schedule lasts one month', () => {
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={{ ...schedule, useful_life_months: 1 }}
          asset={{ id: 'a1', name: 'Van', purchase_cost: 300 }}
          projection={projectSchedule({
            method: 'straight_line',
            cost: 300,
            salvage: 0,
            lifeMonths: 1,
            startDate: '2026-01-01',
            entries: [],
          })}
          assetsLoading={false}
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency="USD"
        />
      </MemoryRouter>,
    );
    const table = within(screen.getByRole('region', { name: 'Schedule month by month' }));
    expect(table.getByText('300.00')).toBeTruthy();
    expect(table.getByText('Projected')).toBeTruthy();
    expect(screen.queryByText(/Nothing to project/)).toBeNull();
  });

  it('switches the projection to a month table', () => {
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={schedule}
          asset={{ id: 'a1', asset_code: 'V-1', name: 'Van', purchase_cost: 300 }}
          projection={projection}
          assetsLoading={false}
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency={undefined}
        />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('region', { name: 'Schedule month by month' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Month by month' }));

    const table = screen.getByRole('region', { name: 'Schedule month by month' });
    const rows = within(table).getAllByRole('row');
    expect(rows).toHaveLength(4);
    expect(within(table).getAllByText('Posted')).toHaveLength(1);
    expect(within(table).getAllByText('Projected')).toHaveLength(2);
  });

  it('labels the chart’s months with their year, since a projection spans years', () => {
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={schedule}
          asset={{ id: 'a1', asset_code: 'V-1', name: 'Van', purchase_cost: 300 }}
          projection={projection}
          assetsLoading={false}
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency={undefined}
        />
      </MemoryRouter>,
    );
    const first = monthLabel('2026-01', 'axisYear');
    expect(first).toMatch(/26/);
    expect(first).not.toBe(monthLabel('2026-01', 'axis'));
    expect(screen.getByText(first)).toBeTruthy();
    expect(screen.getByText(monthLabel('2026-03', 'axisYear'))).toBeTruthy();
  });

  it('prints the schedule picked as the projection’s parameter', () => {
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={schedule}
          asset={{ id: 'a1', asset_code: 'V-1', name: 'Van', purchase_cost: 300 }}
          projection={projection}
          assetsLoading={false}
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency={undefined}
        />
      </MemoryRouter>,
    );
    const toolbar = screen.getByRole('group', { name: 'Projection' });
    expect(toolbar.getAttribute('data-print')).toBe('params');
    expect(
      (within(toolbar).getByRole('combobox', { name: 'Schedule to project' }) as HTMLSelectElement)
        .value,
    ).toBe('s1');
    expect(screen.getAllByText('Van schedule')).toHaveLength(1);
  });

  it('hides the months already posted from the month table when the viewer turns them off', () => {
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={schedule}
          asset={{ id: 'a1', asset_code: 'V-1', name: 'Van', purchase_cost: 300 }}
          projection={projection}
          assetsLoading={false}
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency={undefined}
        />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('switch', { name: 'Posted months' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Month by month' }));

    fireEvent.click(screen.getByRole('switch', { name: 'Posted months' }));

    const table = screen.getByRole('region', { name: 'Schedule month by month' });
    expect(within(table).queryAllByText('Posted')).toHaveLength(0);
    expect(within(table).getAllByText('Projected')).toHaveLength(2);
    expect(screen.getByText(/1 month posted/)).toBeTruthy();
  });

  it('still lists a fully posted schedule when posted months are turned off', () => {
    const panel = (months: typeof projection) => (
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={schedule}
          asset={{ id: 'a1', asset_code: 'V-1', name: 'Van', purchase_cost: 300 }}
          projection={months}
          assetsLoading={false}
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency={undefined}
        />
      </MemoryRouter>
    );
    const { rerender } = render(panel(projection));
    fireEvent.click(screen.getByRole('button', { name: 'Month by month' }));
    fireEvent.click(screen.getByRole('switch', { name: 'Posted months' }));

    rerender(
      panel(
        projectSchedule({
          method: 'straight_line',
          cost: 300,
          salvage: 0,
          lifeMonths: 3,
          startDate: '2026-01-01',
          entries: [
            { month: '2026-01', amount: 100 },
            { month: '2026-02', amount: 100 },
            { month: '2026-03', amount: 100 },
          ],
        }),
      ),
    );

    expect(screen.queryByRole('switch', { name: 'Posted months' })).toBeNull();
    const table = screen.getByRole('region', { name: 'Schedule month by month' });
    expect(within(table).getAllByText('Posted')).toHaveLength(3);
  });

  it('reports posted months that failed to load instead of projecting none as posted', () => {
    const reload = vi.fn();
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={schedule}
          asset={{ id: 'a1', asset_code: 'V-1', name: 'Van', purchase_cost: 300 }}
          projection={null}
          assetsLoading={false}
          postedMonths={{ ...schedules, data: undefined, error: 'Network down', reload }}
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency={undefined}
        />
      </MemoryRouter>,
    );
    const alert = screen.getByRole('alert');
    expect(within(alert).getByText('Could not load the posted months')).toBeTruthy();
    expect(screen.queryByText(/\d+ months? posted/)).toBeNull();
    expect(screen.queryByText(/not in the register/)).toBeNull();

    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('waits for the posted months before projecting a schedule', () => {
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={schedule}
          asset={{ id: 'a1', asset_code: 'V-1', name: 'Van', purchase_cost: 300 }}
          projection={null}
          assetsLoading={false}
          postedMonths={{ ...schedules, data: undefined, loading: true }}
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency={undefined}
        />
      </MemoryRouter>,
    );
    expect(screen.getByRole('status', { name: 'Loading the posted months' })).toBeTruthy();
    expect(screen.queryByText(/not in the register/)).toBeNull();
  });

  it('shows loading rows, not the empty state, while the schedules are read', () => {
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={{ ...schedules, data: undefined, loading: true }}
          schedule={undefined}
          asset={undefined}
          projection={null}
          assetsLoading
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency={undefined}
        />
      </MemoryRouter>,
    );
    expect(screen.getByRole('status', { name: 'Loading the schedules' })).toBeTruthy();
    expect(screen.queryByText('No depreciation schedules')).toBeNull();
  });

  it('shows the plan, without claiming what was posted, to a viewer who cannot read the entries', () => {
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={schedule}
          asset={{ id: 'a1', asset_code: 'V-1', name: 'Van', purchase_cost: 300 }}
          projection={projectSchedule({
            method: 'straight_line',
            cost: 300,
            salvage: 0,
            lifeMonths: 3,
            startDate: '2026-01-01',
            entries: [],
          })}
          assetsLoading={false}
          postedHidden
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency={undefined}
        />
      </MemoryRouter>,
    );
    const figures = screen.getByLabelText('Schedule figures');
    expect(within(figures).getByText('Depreciable')).toBeTruthy();
    expect(within(figures).queryByText('Posted')).toBeNull();
    expect(within(figures).queryByText('Next month')).toBeNull();
    expect(screen.queryByText(/\d+ months? posted/)).toBeNull();
    expect(screen.getByText(/need access to depreciation entries/)).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Its posted months' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Month by month' }));
    const table = screen.getByRole('region', { name: 'Schedule month by month' });
    expect(within(table).getAllByText('Planned')).toHaveLength(3);
    expect(within(table).queryByText('Projected')).toBeNull();
  });

  it('does not wait forever for posted months nobody is reading', () => {
    render(
      <MemoryRouter>
        <SchedulePanel
          schedules={schedules}
          schedule={schedule}
          asset={{ id: 'a1', asset_code: 'V-1', name: 'Van', purchase_cost: 300 }}
          projection={null}
          assetsLoading={false}
          onPick={vi.fn()}
          money={(value) => value.toFixed(2)}
          currency={undefined}
        />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('status', { name: 'Loading the posted months' })).toBeNull();
    expect(screen.getByText(/Nothing to project/)).toBeTruthy();
  });
});
