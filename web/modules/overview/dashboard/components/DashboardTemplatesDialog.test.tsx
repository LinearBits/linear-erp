/**
 * @vitest-environment happy-dom
 */
import { useState } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ToastContext, type ToastAction } from '@linearbits/shared/ui/toast';
import { resetTemplateLibrariesForTests } from '@/lib/templates';
import type { DashboardPeriod } from '../lib/dashboardData';
import { DEFAULT_DASHBOARD_LAYOUT, visibleWidgets } from '../lib/dashboardLayout';
import type { WidgetViewer } from '../lib/widgetAccess';
import { DashboardTemplatesDialog } from './DashboardTemplatesDialog';

const push = vi.fn<(message: string, tone?: string, action?: ToastAction) => void>();
const EVERYTHING: WidgetViewer = { can: () => true, on: () => true, hasChecks: true };
const MINE = { ...DEFAULT_DASHBOARD_LAYOUT, hidden: ['tenders', 'shortcuts'] as const };

function Harness({
  viewer = EVERYTHING,
  canConfigure = false,
}: {
  readonly viewer?: WidgetViewer;
  readonly canConfigure?: boolean;
}) {
  const [layout, setLayout] = useState<typeof DEFAULT_DASHBOARD_LAYOUT>(MINE);
  const [period, setPeriod] = useState<DashboardPeriod>('90d');
  const [charts, setCharts] = useState(true);
  const [comparisons, setComparisons] = useState(false);
  const [open, setOpen] = useState(true);
  return (
    <MemoryRouter>
      <ToastContext.Provider value={{ push }}>
        <output data-testid="board">
          {[...visibleWidgets(layout), period, charts, comparisons].join(' ')}
        </output>
        <button tabIndex={0} type="button" onClick={() => setOpen(true)}>
          Open
        </button>
        <DashboardTemplatesDialog
          open={open}
          onClose={() => setOpen(false)}
          board={{
            layout,
            updateLayout: (change) => setLayout(change),
            period,
            setPeriod,
            display: { charts, setCharts, comparisons, setComparisons },
          }}
          viewer={viewer}
          canConfigure={canConfigure}
        />
      </ToastContext.Provider>
    </MemoryRouter>
  );
}

const board = () => screen.getByTestId('board').textContent;
const before = `${visibleWidgets(MINE).join(' ')} 90d true false`;
const dialog = (name: string) => within(screen.getByRole('dialog', { name }));

beforeEach(() => {
  window.localStorage.clear();
  resetTemplateLibrariesForTests();
});
afterEach(() => {
  cleanup();
  push.mockReset();
});

describe('DashboardTemplatesDialog', () => {
  it('shows what a template holds first, changes the board only when asked, and can undo it', () => {
    render(<Harness />);
    fireEvent.click(dialog('Dashboard templates').getByRole('button', { name: 'Till supervisor' }));
    const detail = dialog('Till supervisor');
    expect(detail.getByText(/takings per payment method/)).toBeTruthy();
    expect(detail.queryByText(/Not shown to you/)).toBeNull();
    expect(board()).toBe(before);

    fireEvent.click(detail.getByRole('button', { name: 'Use this dashboard' }));
    expect(board()).toBe('kpis latest-sales tenders best-sellers shortcuts today false true');
    expect(screen.queryByRole('dialog')).toBeNull();

    const undo = push.mock.calls[0]?.[2];
    expect(undo?.label).toBe('Undo');
    act(() => undo?.onClick());
    expect(board()).toBe(before);
  });

  it('draws each widget at its real width', () => {
    render(<Harness />);
    fireEvent.click(screen.getByRole('button', { name: 'Purchasing' }));
    const picture = document.querySelector('[role="dialog"] [data-layout-picture]');
    expect(
      [...(picture?.querySelectorAll('[data-span]') ?? [])].map((el) =>
        el.getAttribute('data-span'),
      ),
    ).toEqual(['wide', 'narrow', 'wide', 'narrow']);
  });

  it('says which widgets the viewer cannot see, and why', () => {
    render(
      <Harness
        viewer={{ ...EVERYTHING, can: (p) => p !== 'sales:view', on: (m) => m[0] !== 'accounting' }}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Owner' }));
    const detail = dialog('Owner');
    expect(detail.getByRole('note').textContent).toMatch(/^3 widgets of 6/);
    expect(detail.getAllByText('Not shown to you. Your role cannot see sales.')).toHaveLength(2);
    expect(detail.getByText('Not shown to you. Accounting is off.')).toBeTruthy();
  });

  it('offers company widgets only to people who may set them up', () => {
    render(<Harness />);
    fireEvent.click(screen.getByRole('button', { name: 'Finance' }));
    expect(screen.queryByText('Goes well with')).toBeNull();
    cleanup();
    render(<Harness canConfigure />);
    fireEvent.click(screen.getByRole('button', { name: 'Finance' }));
    expect(
      screen.getByRole('link', { name: 'Set up Supplier bills to pay' }).getAttribute('href'),
    ).toBe('/erp/dashboard/widget-builder?dashboard=main&preset=bills-to-pay');
  });

  it('keeps your own dashboard as a template, renames it, and deletes it with an undo', () => {
    render(<Harness />);
    fireEvent.click(screen.getByRole('button', { name: 'Save mine as a template' }));
    const save = dialog('Save as template');
    fireEvent.change(save.getByRole('textbox', { name: /Name/ }), { target: { value: 'Friday' } });
    fireEvent.click(save.getByLabelText(/Period/));
    fireEvent.click(save.getByRole('button', { name: /^Save/ }));
    expect(push).toHaveBeenLastCalledWith('Saved “Friday” to your templates', 'success');

    fireEvent.click(screen.getByRole('button', { name: 'Edit Friday' }));
    const edit = dialog('Save as template');
    fireEvent.change(edit.getByRole('textbox', { name: /Name/ }), { target: { value: 'Weekend' } });
    fireEvent.click(edit.getByRole('button', { name: /^Save/ }));
    expect(screen.queryByRole('button', { name: 'Friday' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Weekend' }));
    expect(dialog('Weekend').queryByText('Period')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'All templates' }));

    fireEvent.click(screen.getByRole('button', { name: 'Delete Weekend' }));
    expect(screen.queryByRole('button', { name: 'Weekend' })).toBeNull();
    act(() => push.mock.lastCall?.[2]?.onClick());
    expect(screen.getByRole('button', { name: 'Weekend' })).toBeTruthy();
  });

  it('will not keep a template without its widgets', () => {
    render(<Harness />);
    fireEvent.click(screen.getByRole('button', { name: 'Save mine as a template' }));
    const save = dialog('Save as template');
    fireEvent.change(save.getByRole('textbox', { name: /Name/ }), { target: { value: 'Empty' } });
    fireEvent.click(save.getByLabelText(/Widgets/));
    fireEvent.click(save.getByRole('button', { name: /^Save/ }));
    expect(save.getByText(/Keep the widgets/)).toBeTruthy();
    expect(push).not.toHaveBeenCalled();
  });
});
