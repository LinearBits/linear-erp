/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { LayoutGridIcon, ListIcon } from 'lucide-react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ModuleScreenScope } from '@linearbits/sdk/ui';
import { connectErpWorkspace, resetErpSession } from '@erp-platform/api/session';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { updateErpPrefs, DEFAULT_ERP_PREFS } from '@erp/hooks/useErpPrefs';
import { ScreenLayoutKeyProvider, useViewMode } from '@erp/hooks/useScreenPref';
import { ErpPage, ErpPanel } from './ErpPage';
import { KpiRow, LoadFailed, SearchField } from './HubParts';
import {
  ErpColumns,
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  SplitView,
  useExpandSection,
  ViewToggle,
} from './PageKit';
import { PeriodStepper } from './PeriodStepper';
import { ReportCsvButton } from './ReportCsvButton';
import { Segments } from './Segments';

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
  resetErpSession();
  vi.restoreAllMocks();
  resetPrefs();
  resetAccountCloudStorageForTests();
  resetAccountSessionForTests();
});

describe('ErpSection', () => {
  it('folds its body and remembers the choice across remounts', () => {
    const view = render(
      <ErpSection title="Open invoices">
        <p>Invoice rows</p>
      </ErpSection>,
    );
    const toggle = screen.getByRole('button', { name: 'Open invoices' });
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    fireEvent.click(toggle);
    expect(screen.queryByText('Invoice rows')).toBeNull();
    view.unmount();

    render(
      <ErpSection title="Open invoices">
        <p>Invoice rows</p>
      </ErpSection>,
    );
    expect(
      screen.getByRole('button', { name: 'Open invoices' }).getAttribute('aria-expanded'),
    ).toBe('false');
  });

  it('is a region named by its heading, with an optional anchor id', () => {
    render(
      <ErpSection title="Open invoices" domId="invoices" landmark>
        <p>Rows</p>
      </ErpSection>,
    );
    const region = screen.getByRole('region', { name: 'Open invoices' });
    expect(region.id).toBe('invoices');
  });

  it('is not a landmark unless asked', () => {
    render(
      <ErpSection title="Totals">
        <p>Rows</p>
      </ErpSection>,
    );
    expect(screen.queryByRole('region')).toBeNull();
  });

  it('opens when the URL hash targets its anchor', () => {
    window.location.hash = '#moves';
    render(
      <ErpSection title="Moves" domId="moves" defaultCollapsed>
        <p>Moves body</p>
      </ErpSection>,
    );
    expect(screen.getByText('Moves body')).toBeTruthy();
    window.location.hash = '';
  });

  it('stays open with a plain heading when folding is off', () => {
    render(
      <ErpSection title="Totals" collapsible={false} count={3}>
        <p>Body</p>
      </ErpSection>,
    );
    expect(screen.queryByRole('button')).toBeNull();
    expect(screen.getByRole('heading', { name: /Totals/ }).textContent).toBe('Totals(3)');
  });
});

describe('ErpPage view options', () => {
  const renderPage = () =>
    render(
      <MemoryRouter>
        <ErpPage title="Ledger" description="Every posting this period">
          <ErpPanel title="Journal">
            <p>Journal body</p>
          </ErpPanel>
          <ErpPanel title="Balances">
            <p>Balances body</p>
          </ErpPanel>
          <ErpPanel title="Accounts" defaultCollapsed>
            <p>Accounts body</p>
          </ErpPanel>
          <ErpSection id="supplier-1" title="Nile Supplies" remember={false}>
            <p>Supplier body</p>
          </ErpSection>
        </ErpPage>
      </MemoryRouter>,
    );

  it('collapses and expands every section, and hides the description', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'View options' }));
    const menu = screen.getByRole('group', { name: 'View options' });

    fireEvent.click(within(menu).getByRole('button', { name: 'Collapse all' }));
    expect(screen.queryByText('Journal body')).toBeNull();
    expect(screen.queryByText('Balances body')).toBeNull();
    expect(screen.queryByText('Supplier body')).toBeNull();

    fireEvent.click(within(menu).getByRole('button', { name: 'Expand all' }));
    expect(screen.getByText('Journal body')).toBeTruthy();
    expect(screen.getByText('Accounts body')).toBeTruthy();

    expect(screen.getByText('Every posting this period')).toBeTruthy();
    fireEvent.click(within(menu).getByRole('switch', { name: 'Page descriptions' }));
    expect(screen.queryByText('Every posting this period')).toBeNull();
  });

  it('applies the chosen width to the page', () => {
    const { container } = renderPage();
    expect(container.querySelector('.erp-page')?.getAttribute('data-size')).toBe('default');
    fireEvent.click(screen.getByRole('button', { name: 'View options' }));
    fireEvent.click(screen.getByRole('button', { name: 'Centered' }));
    expect(container.querySelector('.erp-page')?.getAttribute('data-width')).toBe('contained');
    expect(
      container
        .querySelector('.erp-page__body [data-slot="page-container"]')
        ?.getAttribute('data-size'),
    ).toBe('default');
  });

  it('jumps to a section and scopes the screen link to the open company', () => {
    connectErpWorkspace({ tenantId: 'shop', companyId: 'north' }, 'user');
    render(
      <MemoryRouter initialEntries={['/erp/catalog?new=1']}>
        <ModuleScreenScope
          screen={{
            moduleId: 'catalog',
            moduleTitle: 'Catalog',
            category: 'Operations',
            icon: ListIcon,
            hue: 'sky',
            path: '/erp/catalog',
            modulePath: '/erp/catalog',
          }}
        >
          <ErpPage title="Catalog">
            <ErpPanel title="Products">Items</ErpPanel>
            <h2 hidden>Hidden heading</h2>
          </ErpPage>
        </ModuleScreenScope>
      </MemoryRouter>,
    );
    const heading = screen.getByRole('button', { name: 'Products' });
    fireEvent.click(screen.getByRole('button', { name: 'View options' }));
    const menu = screen.getByRole('group', { name: 'View options' });
    expect(within(menu).getByRole('link', { name: 'Open in new tab' }).getAttribute('href')).toBe(
      '/erp/catalog?tenant=shop&company=north',
    );
    expect(within(menu).queryByText('Hidden heading')).toBeNull();
    fireEvent.click(within(menu).getByRole('button', { name: 'Products' }));
    expect(document.activeElement).toBe(heading);
    expect(screen.queryByRole('group', { name: 'View options' })).toBeNull();
  });
});

describe('KpiRow', () => {
  it('leaves a way back when summary tiles are hidden', () => {
    act(() => updateErpPrefs((p) => ({ ...p, showKpis: false })));
    render(
      <KpiRow label="Payroll summary">
        <div>Tile</div>
      </KpiRow>,
    );
    expect(screen.queryByText('Tile')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show payroll summary' }));
    expect(screen.getByText('Tile')).toBeTruthy();
    expect(document.activeElement?.getAttribute('aria-label')).toBe('Payroll summary');
  });
});

describe('toggles', () => {
  function ModeHarness() {
    const [mode, setMode] = useViewMode(['list', 'grid'] as const, 'list');
    return (
      <>
        <ViewToggle
          label="Layout"
          value={mode}
          onChange={setMode}
          options={[
            { value: 'list', label: 'List', icon: ListIcon },
            { value: 'grid', label: 'Grid', icon: LayoutGridIcon },
          ]}
        />
        <p>Mode: {mode}</p>
      </>
    );
  }

  it('remembers the view mode', () => {
    const view = render(<ModeHarness />);
    fireEvent.click(screen.getByRole('button', { name: 'Grid' }));
    expect(screen.getByText('Mode: grid')).toBeTruthy();
    view.unmount();
    render(<ModeHarness />);
    expect(screen.getByRole('button', { name: 'Grid' }).getAttribute('aria-pressed')).toBe('true');
  });

  it('flips a switch', () => {
    let value = false;
    render(<ErpSwitch label="Auto-post" checked={value} onChange={(v) => (value = v)} />);
    fireEvent.click(screen.getByRole('switch', { name: 'Auto-post' }));
    expect(value).toBe(true);
  });

  it('hides and restores the split view inspector', () => {
    render(
      <SplitView inspectorTitle="Details" inspector={<p>Inspector body</p>}>
        <p>Main body</p>
      </SplitView>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Hide Details' }));
    expect(screen.queryByText('Inspector body')).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Show Details' }));
    fireEvent.click(screen.getByRole('button', { name: 'Show Details' }));
    expect(screen.getByText('Inspector body')).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Hide Details' }));
  });
});

describe('ErpGrid', () => {
  it('keeps list semantics, passes attributes through, and marks fit/align', () => {
    render(
      <ErpGrid as="ul" fit align="start" label="Cards" aria-busy="true">
        <li>One</li>
      </ErpGrid>,
    );
    const list = screen.getByRole('list', { name: 'Cards' });
    expect(list.getAttribute('aria-busy')).toBe('true');
    expect(list.hasAttribute('data-fit')).toBe(true);
    expect(list.getAttribute('data-align')).toBe('start');
  });
});

describe('pattern routes', () => {
  function Harness({ patternKey }: { readonly patternKey: string }) {
    return (
      <ScreenLayoutKeyProvider value={patternKey}>
        <ErpSection title="Moves">
          <p>Moves body</p>
        </ErpSection>
      </ScreenLayoutKeyProvider>
    );
  }

  it('remembers a fold once for the route, not per record', () => {
    const view = render(<Harness patternKey="/erp/inventory/items/:id" />);
    fireEvent.click(screen.getByRole('button', { name: 'Moves' }));
    view.unmount();
    render(<Harness patternKey="/erp/inventory/items/:id" />);
    expect(screen.queryByText('Moves body')).toBeNull();
  });
});

describe('ReportCsvButton', () => {
  it('keeps the visible label in its accessible name', () => {
    render(<ReportCsvButton title="Sales ledger" header={['a']} rows={() => []} label="Export" />);
    expect(screen.getByRole('button', { name: 'Export Sales ledger as CSV' })).toBeTruthy();
  });
});

describe('kit options', () => {
  it('folds a section for this visit only without touching the synced prefs', () => {
    const before = window.localStorage.length;
    const view = render(
      <ErpSection id="supplier-9" title="Delta Traders" remember={false}>
        <p>Delta body</p>
      </ErpSection>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Delta Traders' }));
    expect(screen.queryByText('Delta body')).toBeNull();
    expect(JSON.stringify(window.localStorage)).not.toContain('supplier-9');
    expect(window.localStorage.length).toBe(before);
    view.unmount();
    render(
      <ErpSection id="supplier-9" title="Delta Traders" remember={false}>
        <p>Delta body</p>
      </ErpSection>,
    );
    expect(screen.getByText('Delta body')).toBeTruthy();
  });

  it('keeps a summary under a folded title when asked', () => {
    render(
      <ErpSection
        title="Records"
        description="Create and read records"
        defaultCollapsed
        keepDescription
      >
        <p>Endpoints</p>
      </ErpSection>,
    );
    expect(screen.queryByText('Endpoints')).toBeNull();
    expect(screen.getByText('Create and read records')).toBeTruthy();
  });

  it('draws a flush section without its own frame', () => {
    const { container } = render(
      <ErpSection title="Notes" flush>
        <p>Inside</p>
      </ErpSection>,
    );
    const section = container.querySelector('section');
    expect(section?.getAttribute('data-flush')).toBe('true');
    expect(section?.className).not.toContain('erp-panel');
  });

  it('toggles a switch from its label, names it, and waits while busy', () => {
    let checked = false;
    const view = render(
      <ErpSwitch
        checked={checked}
        onChange={(next) => {
          checked = next;
        }}
        label="Show archived"
      />,
    );
    fireEvent.click(screen.getByText('Show archived'));
    expect(checked).toBe(true);
    view.rerender(
      <ErpSwitch
        checked
        onChange={() => undefined}
        label="Reports (Beta)"
        accessibleLabel="Reports"
        busy
      />,
    );
    const toggle = screen.getByRole('switch', { name: 'Reports' });
    expect(toggle.getAttribute('aria-busy')).toBe('true');
    expect(toggle.getAttribute('aria-disabled')).toBe('true');
    expect((toggle as HTMLButtonElement).disabled).toBe(false);
    toggle.focus();
    fireEvent.click(toggle);
    expect(document.activeElement).toBe(toggle);
  });

  it('offers a quiet, frameless failure with its own retry words and a second action', () => {
    let retried = 0;
    const { container } = render(
      <LoadFailed
        title="Stage counts could not load"
        hint="Your pipeline is safe."
        onRetry={() => {
          retried += 1;
        }}
        retryLabel="Reload"
        action={<a href="/erp">Back</a>}
        bare
        quiet
      />,
    );
    const status = screen.getByRole('status');
    expect(status.className).not.toContain('border-dashed');
    expect(screen.getByText('Your pipeline is safe.')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Back' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Reload' }));
    expect(retried).toBe(1);
    expect(container.querySelector('[role="alert"]')).toBeNull();
  });

  it('passes input attributes through the search field and clears it', () => {
    let value = 'nile';
    render(
      <SearchField
        value={value}
        onChange={(next) => {
          value = next;
        }}
        onClear={() => {
          value = '';
        }}
        label="Search customers"
        id="customer-search"
        data-pos-scan="true"
      />,
    );
    const input = screen.getByRole('searchbox', { name: 'Search customers' });
    expect(input.id).toBe('customer-search');
    expect(input.getAttribute('data-pos-scan')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(value).toBe('');
  });

  it('keeps essential figures on screen when summary tiles are hidden', () => {
    act(() => updateErpPrefs((p) => ({ ...p, showKpis: false })));
    render(
      <KpiRow label="Takings" essential>
        <div>Cash 120</div>
      </KpiRow>,
    );
    expect(screen.getByText('Cash 120')).toBeTruthy();
  });

  it('marks a bottom-sticky toolbar and passes attributes through stacks and columns', () => {
    render(
      <>
        <ErpToolbar
          label="Save bar"
          sticky="bottom"
          end={
            <button tabIndex={0} type="button">
              Save
            </button>
          }
        />
        <ErpStack as="section" aria-label="Rules">
          <p>Rule</p>
        </ErpStack>
        <ErpColumns role="status" aria-label="Loading" from="md">
          <p>One</p>
          <p>Two</p>
        </ErpColumns>
      </>,
    );
    const bar = screen.getByRole('group', { name: 'Save bar' });
    expect(bar.getAttribute('data-sticky')).toBe('bottom');
    expect(bar.className).toContain('erp-toolbar--sticky');
    expect(screen.getByRole('region', { name: 'Rules' }).className).toContain('erp-stack');
    expect(screen.getByRole('status', { name: 'Loading' }).getAttribute('data-from')).toBe('md');
  });
});

describe('kit options, edge cases', () => {
  it('folds every local section that shares an id, and forgets unmounted ones', () => {
    function Page({ second }: { readonly second: boolean }) {
      return (
        <MemoryRouter>
          <ErpPage title="Reorder">
            <ErpSection id="group" title="First group" remember={false}>
              <p>First body</p>
            </ErpSection>
            {second && (
              <ErpSection id="group" title="Second group" remember={false}>
                <p>Second body</p>
              </ErpSection>
            )}
          </ErpPage>
        </MemoryRouter>
      );
    }
    const view = render(<Page second />);
    fireEvent.click(screen.getByRole('button', { name: 'View options' }));
    fireEvent.click(screen.getByRole('button', { name: 'Collapse all' }));
    expect(screen.queryByText('First body')).toBeNull();
    expect(screen.queryByText('Second body')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Expand all' }));
    view.rerender(<Page second={false} />);
    fireEvent.click(screen.getByRole('button', { name: 'Collapse all' }));
    expect(screen.queryByText('First body')).toBeNull();
  });

  it('opens a local section and scrolls it into view', () => {
    const scrolled: string[] = [];
    const frames: FrameRequestCallback[] = [];
    const raf = window.requestAnimationFrame;
    window.requestAnimationFrame = (cb) => {
      frames.push(cb);
      return frames.length;
    };
    const proto = HTMLElement.prototype as unknown as { scrollIntoView: () => void };
    const original = proto.scrollIntoView;
    proto.scrollIntoView = function (this: HTMLElement) {
      scrolled.push(this.id);
    };
    function Jump() {
      const expand = useExpandSection();
      return (
        <button tabIndex={0} type="button" onClick={() => expand('quotes', 'quotes-anchor')}>
          Log a quote
        </button>
      );
    }
    try {
      render(
        <MemoryRouter>
          <ErpPage title="Compare">
            <Jump />
            <ErpSection
              id="quotes"
              domId="quotes-anchor"
              title="Quotes"
              remember={false}
              defaultCollapsed
            >
              <p>Quote rows</p>
            </ErpSection>
          </ErpPage>
        </MemoryRouter>,
      );
      expect(screen.queryByText('Quote rows')).toBeNull();
      fireEvent.click(screen.getByRole('button', { name: 'Log a quote' }));
      expect(screen.getByText('Quote rows')).toBeTruthy();
      frames.forEach((cb) => cb(0));
      expect(scrolled).toEqual(['quotes-anchor']);
    } finally {
      window.requestAnimationFrame = raf;
      proto.scrollIntoView = original;
    }
  });

  it('keeps focus on a stepper button at the last period and ignores the step', () => {
    const steps: number[] = [];
    render(
      <PeriodStepper
        label="2026"
        unit="year"
        onStep={(step) => steps.push(step)}
        onToday={() => undefined}
        canStepForward={false}
      />,
    );
    const next = screen.getByRole('button', { name: 'Next year' });
    expect(next.getAttribute('aria-disabled')).toBe('true');
    next.focus();
    fireEvent.click(next);
    fireEvent.click(screen.getByRole('button', { name: 'Previous year' }));
    expect(steps).toEqual([-1]);
    expect(document.activeElement).not.toBe(document.body);
  });

  it('lets read-only viewers see but not change segments', () => {
    const picked: string[] = [];
    render(
      <Segments
        label="Scope"
        value="all"
        options={[
          { value: 'all', label: 'All' },
          { value: 'some', label: 'Some' },
        ]}
        onChange={(value) => picked.push(value)}
        disabled
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Some' }));
    expect(picked).toEqual([]);
  });
});
