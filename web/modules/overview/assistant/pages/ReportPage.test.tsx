// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import type { ReportAccess, ReportAnswer, ReportResult, ReportSpec } from '../lib/report';

interface AskOptions {
  readonly method?: string;
  readonly body?: { readonly question: string; readonly current?: ReportSpec };
  readonly signal?: AbortSignal;
}
type Ask = (path: string, options: AskOptions) => Promise<unknown>;
type Call = (name: string, payload: unknown) => Promise<unknown>;

const state = vi.hoisted(() => ({
  access: null as ReportAccess | null,
  error: null as string | null,
  loading: false,
  ask: null as unknown as Mock<Ask>,
  call: null as unknown as Mock<Call>,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({
    data: state.access,
    loading: state.loading,
    error: state.error,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  erpRequest: (path: string, options: AskOptions) => state.ask(path, options),
  callErpFunction: (name: string, payload: unknown) => state.call(name, payload),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'USD',
  useErpSession: () => ({ status: 'idle', epoch: 0 }),
}));
vi.mock('@erp/components/charts/TrendChart', () => ({
  TrendChart: ({
    title,
    points,
  }: {
    readonly title: string;
    readonly points: readonly unknown[];
  }) => <figure aria-label={`Trend: ${title}`}>{points.length} periods</figure>,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
  ErpPanel: ({ title, children }: { readonly title?: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import ReportPage from './ReportPage';

const access: ReportAccess = {
  datasets: [
    {
      key: 'sales',
      title: 'Sales',
      fields: [
        { name: 'sale_date', title: 'Sale date' },
        { name: 'cashier_name', title: 'Cashier' },
      ],
    },
    { key: 'expenses', title: 'Expenses', fields: [] },
  ],
};

const byMonth: ReportResult = {
  dataset: 'sales',
  title: 'Sales',
  columns: [
    { key: 'sale_date', title: 'Sale date', kind: 'date', role: 'column', bucket: 'month' },
    { key: 'sum_total', title: 'Total', kind: 'money', role: 'measure' },
  ],
  rows: [
    { sale_date: '2026-10-01', sum_total: 120.5 },
    { sale_date: '2026-11-01', sum_total: 80 },
  ],
  totals: { sum_total: 200.5 },
  truncated: false,
  notes: ['Completed sales only: voided and fully refunded sales are left out.'],
  time_zone: 'Africa/Cairo',
  spec: {
    dataset: 'sales',
    columns: [{ field: 'sale_date', bucket: 'month' }],
    measures: [{ agg: 'sum', field: 'total' }],
    filters: [{ field: 'cashier_name', op: 'eq', value: 'Mona Adel' }],
    limit: 100,
  },
};

const byCashier: ReportResult = {
  ...byMonth,
  columns: [
    { key: 'cashier_name', title: 'Cashier', kind: 'text', role: 'column' },
    { key: 'sum_total', title: 'Total', kind: 'money', role: 'measure' },
  ],
  rows: [
    { cashier_name: 'Mona', sum_total: 150 },
    { cashier_name: null, sum_total: 50.5 },
  ],
  truncated: true,
  notes: [],
  spec: { dataset: 'sales', columns: [{ field: 'cashier_name' }], limit: 2 },
};

const made = (report: ReportResult | null, over: Partial<ReportAnswer> = {}): ReportAnswer => ({
  title: "Mona's sales by month",
  summary: 'Completed sales rung up by Mona, month by month.',
  report,
  model: 'claude-opus-5-5',
  ...over,
});

const box = () =>
  (screen.queryByLabelText('Describe the report') ??
    screen.getByLabelText('Change this report, or describe another')) as HTMLTextAreaElement;
const describeReport = (text: string) => fireEvent.change(box(), { target: { value: text } });
const button = (name: string) => screen.getByText(name).closest('button') as HTMLButtonElement;
const sentBody = (call: number) => state.ask.mock.calls[call]?.[1].body;

async function makeReport(question = 'sales by month for Mona') {
  describeReport(question);
  fireEvent.click(button('Make report'));
  await waitFor(() => expect(screen.getByLabelText("Mona's sales by month")).toBeTruthy());
}

beforeEach(() => {
  state.access = access;
  state.error = null;
  state.loading = false;
  state.ask = vi.fn<Ask>().mockResolvedValue(made(byMonth));
  state.call = vi.fn<Call>().mockResolvedValue(byMonth);
});

afterEach(cleanup);

describe('ReportPage', () => {
  it('offers first reports on what this person can read', () => {
    render(<ReportPage />);
    expect(screen.getByText('Sales by month this year')).toBeTruthy();
    expect(screen.getByText('Expenses by category this year')).toBeTruthy();
    expect(screen.queryByText('Stock on hand by warehouse')).toBeNull();
    expect(screen.getByText('You can report on: Sales, Expenses.')).toBeTruthy();
    expect(button('Make report').disabled).toBe(true);
  });

  it('makes a report and shows what it covers, its notes, chart, rows and totals', async () => {
    render(<ReportPage />);
    describeReport('  sales by month for Mona  ');
    fireEvent.click(button('Make report'));
    expect(screen.getByText('Making the report for “sales by month for Mona”…')).toBeTruthy();
    await waitFor(() => expect(screen.getByLabelText("Mona's sales by month")).toBeTruthy());

    expect(state.ask.mock.calls[0]?.[0]).toBe('/api/v1/ai/report');
    expect(sentBody(0)).toEqual({ question: 'sales by month for Mona' });

    const report = within(screen.getByLabelText("Mona's sales by month"));
    expect(report.getByText('Completed sales rung up by Mona, month by month.')).toBeTruthy();
    const covers = within(report.getByLabelText('What this report covers'));
    expect(covers.getByText('Sales')).toBeTruthy();
    expect(covers.getByText('Cashier is Mona Adel')).toBeTruthy();
    expect(report.getByText(/Completed sales only/)).toBeTruthy();
    expect(report.getByLabelText("Trend: Mona's sales by month").textContent).toBe('2 periods');
    expect(report.getByText(/Oct.*2026/)).toBeTruthy();
    expect(report.getByText('$120.50')).toBeTruthy();
    expect(report.getByText('Over every matching record: Total $200.50')).toBeTruthy();
    expect(report.getByText(/company calendar \(Africa\/Cairo\)/)).toBeTruthy();
    expect(screen.queryByText('Sales by month this year')).toBeNull();
    expect(box().value).toBe('');
  });

  it('shows groups as bars and says when the list is cut', async () => {
    state.ask.mockResolvedValue(made(byCashier, { title: 'Sales by cashier' }));
    render(<ReportPage />);
    describeReport('sales by cashier');
    fireEvent.click(button('Make report'));
    await waitFor(() => expect(screen.getByLabelText('Sales by cashier')).toBeTruthy());

    const bars = within(screen.getByLabelText('Total, largest first'));
    expect(bars.getByText('Mona')).toBeTruthy();
    expect(bars.getByText('None')).toBeTruthy();
    expect(bars.getByText('$50.50')).toBeTruthy();
    expect(screen.queryByLabelText(/^Trend:/)).toBeNull();
    expect(
      screen.getByText(/Showing the first 2 rows; more match\. The line above counts them all\./),
    ).toBeTruthy();
  });

  it('sends the report on screen with a change, and not with a new report', async () => {
    render(<ReportPage />);
    await makeReport();

    describeReport('by quarter instead');
    fireEvent.keyDown(box(), { key: 'Enter' });
    await waitFor(() => expect(state.ask).toHaveBeenCalledTimes(2));
    expect(sentBody(1)).toEqual({ question: 'by quarter instead', current: byMonth.spec });

    await waitFor(() => expect(button('Change report')).toBeTruthy());
    describeReport('expenses by category');
    fireEvent.click(button('New report'));
    await waitFor(() => expect(state.ask).toHaveBeenCalledTimes(3));
    expect(sentBody(2)).toEqual({ question: 'expenses by category' });
  });

  it('does not send on Shift+Enter', () => {
    render(<ReportPage />);
    describeReport('sales by month');
    fireEvent.keyDown(box(), { key: 'Enter', shiftKey: true });
    expect(state.ask).not.toHaveBeenCalled();
  });

  it('says why when no report fits', async () => {
    state.ask.mockResolvedValue(
      made(null, {
        title: undefined,
        summary: 'Payroll is not something a report is made from here.',
      }),
    );
    render(<ReportPage />);
    describeReport('salaries by department');
    fireEvent.click(button('Make report'));
    await waitFor(() => expect(screen.getByLabelText('No report for that')).toBeTruthy());
    expect(screen.getByText('Payroll is not something a report is made from here.')).toBeTruthy();
    expect(button('Make report')).toBeTruthy();
  });

  it('keeps the report on screen when a change gives none', async () => {
    render(<ReportPage />);
    await makeReport();
    state.ask.mockResolvedValue(
      made(null, { title: undefined, summary: 'Sales have no margin to group by.' }),
    );
    describeReport('by margin');
    fireEvent.click(button('Change report'));
    await waitFor(() => expect(screen.getByText('Sales have no margin to group by.')).toBeTruthy());
    expect(
      within(screen.getByLabelText("Mona's sales by month")).getByText('$120.50'),
    ).toBeTruthy();
    expect(screen.queryByLabelText('No report for that')).toBeNull();
  });

  it('refreshes the figures through the ERP, without the model', async () => {
    render(<ReportPage />);
    await makeReport();
    state.call.mockResolvedValue({
      ...byMonth,
      rows: [{ sale_date: '2026-10-01', sum_total: 999 }],
    });
    fireEvent.click(button('Refresh figures'));
    await waitFor(() => expect(screen.getByText('$999.00')).toBeTruthy());
    expect(state.call).toHaveBeenCalledWith('runReport', byMonth.spec);
    expect(state.ask).toHaveBeenCalledTimes(1);
    expect(screen.getByText('Completed sales rung up by Mona, month by month.')).toBeTruthy();
  });

  it('drops fresh figures of a report that a new one replaced meanwhile', async () => {
    render(<ReportPage />);
    await makeReport();
    let finishRefresh: (result: ReportResult) => void = () => undefined;
    state.call.mockReturnValue(
      new Promise((resolve) => {
        finishRefresh = resolve;
      }),
    );
    fireEvent.click(button('Refresh figures'));
    state.ask.mockResolvedValue(made(byCashier, { title: 'Sales by cashier' }));
    describeReport('by cashier instead');
    fireEvent.click(button('Change report'));
    await waitFor(() => expect(screen.getByLabelText('Sales by cashier')).toBeTruthy());
    await act(async () => {
      finishRefresh({ ...byMonth, rows: [{ sale_date: '2026-10-01', sum_total: 999 }] });
      await Promise.resolve();
    });
    const shown = screen.getByLabelText('Sales by cashier');
    expect(within(shown).getAllByText('Mona').length).toBeGreaterThan(0);
    expect(screen.queryByText('$999.00')).toBeNull();
  });

  it('says so when the figures could not be refreshed, and keeps the report', async () => {
    render(<ReportPage />);
    await makeReport();
    state.call.mockRejectedValue(new ErpApiError('field total is not readable', 403));
    fireEvent.click(button('Refresh figures'));
    await waitFor(() =>
      expect(screen.getByRole('alert').textContent).toBe('field total is not readable'),
    );
    expect(screen.getByText('$120.50')).toBeTruthy();
  });

  it('downloads the rows as CSV', async () => {
    const createObjectURL = vi.fn((blob: Blob) => `blob:${blob.size}`);
    vi.stubGlobal('URL', { ...URL, createObjectURL, revokeObjectURL: vi.fn() });
    const clicked: string[] = [];
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      clicked.push(this.download);
    });
    try {
      render(<ReportPage />);
      await makeReport();
      fireEvent.click(button('Download CSV'));
      expect(createObjectURL).toHaveBeenCalledTimes(1);
      expect(clicked[0]).toMatch(/^mona-s-sales-by-month-\d{4}-\d{2}-\d{2}\.csv$/);
    } finally {
      click.mockRestore();
      vi.unstubAllGlobals();
    }
  });

  it('sorts and searches returned rows without changing the report total', async () => {
    render(<ReportPage />);
    await makeReport();
    const table = screen.getByRole('table');
    fireEvent.click(within(table).getByRole('button', { name: 'Total' }));
    expect(within(table).getAllByRole('row')[1]?.textContent).toContain('$80.00');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search report rows' }), {
      target: { value: 'Oct' },
    });
    expect(within(table).getAllByRole('row')).toHaveLength(2);
    expect(screen.getByText('Over every matching record: Total $200.50')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Copy rows for spreadsheet' })).toBeTruthy();
    expect(state.ask).toHaveBeenCalledTimes(1);
  });

  it('ignores a late answer even if the stopped transport resolves successfully', async () => {
    let finish!: (answer: ReportAnswer) => void;
    state.ask.mockImplementationOnce(
      () =>
        new Promise<ReportAnswer>((resolve) => {
          finish = resolve;
        }),
    );
    render(<ReportPage />);
    describeReport('sales by month');
    fireEvent.click(button('Make report'));
    fireEvent.click(button('Stop'));
    await act(async () => finish(made(byMonth)));
    expect(box().value).toBe('sales by month');
    expect(screen.queryByLabelText("Mona's sales by month")).toBeNull();
  });

  it('explains a failure and lets the person ask again', async () => {
    state.ask.mockRejectedValue(new ErpApiError('raw', 400, undefined, { reason: 'refused' }));
    render(<ReportPage />);
    describeReport('sales by month');
    fireEvent.click(button('Make report'));
    await waitFor(() => expect(screen.getByRole('alert').textContent).toMatch(/declined/));
    expect(button('Make report')).toBeTruthy();
    expect(screen.queryByText(/Making the report/)).toBeNull();
  });

  it('puts the question back when the person stops it', async () => {
    let abort: (() => void) | undefined;
    state.ask.mockImplementation(
      (_path, options) =>
        new Promise((_resolve, reject) => {
          abort = () => reject(new DOMException('aborted', 'AbortError'));
          options.signal?.addEventListener('abort', () => abort?.());
        }),
    );
    render(<ReportPage />);
    describeReport('sales by month');
    fireEvent.click(button('Make report'));
    await act(async () => {
      fireEvent.click(button('Stop'));
      await Promise.resolve();
    });
    await waitFor(() => expect(box().value).toBe('sales by month'));
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.queryByText(/Making the report/)).toBeNull();
  });

  it('refuses a description that is too long', () => {
    render(<ReportPage />);
    describeReport('a'.repeat(2001));
    expect(button('Make report').disabled).toBe(true);
    expect(screen.getByText('That is too long. Shorten it to send it.')).toBeTruthy();
  });

  it('says why it is not available', () => {
    state.access = { reason: 'not_configured', datasets: [] };
    const { unmount } = render(<ReportPage />);
    expect(screen.getByText('Reports in words are not set up')).toBeTruthy();
    expect(screen.queryByLabelText('Describe the report')).toBeNull();
    unmount();

    state.access = { reason: 'no_access', datasets: [] };
    render(<ReportPage />);
    expect(screen.getByText('Nothing you can report on')).toBeTruthy();
  });

  it('shows a load failure and a loading line', () => {
    state.access = null;
    state.error = 'offline';
    const { unmount } = render(<ReportPage />);
    expect(screen.getByText('Could not check what you can report on')).toBeTruthy();
    unmount();

    state.error = null;
    state.loading = true;
    render(<ReportPage />);
    expect(screen.getByRole('status').textContent).toBe('Checking what you can report on…');
  });
});
