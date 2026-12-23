/**
 * @vitest-environment happy-dom
 */
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { useRef, useState } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { InboxIcon } from 'lucide-react';
import { Btn, cn, DataTable, Field, Hint, TextInput } from '@linearbits/sdk/ui';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { KpiStripSkeleton, LoadFailed as CommerceLoadFailed, SeeAll } from './CommerceBlocks';
import { ErpFormError } from './ErpFormError';
import { NoMatches, noMatchesEmpty, SearchField } from './HubParts';
import { NewButton } from './NewButton';
import { PanelBoundary } from './PanelBoundary';
import { RefreshButton, UpdatedAt } from './RefreshButton';
import { ReportCsvButton } from './ReportCsvButton';
import { CHIP_TONE } from './tones';
import { TONE_RULE } from './ToneDot';
import { useUnsavedChanges } from './UnsavedChanges';

vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: vi.fn() }));

beforeEach(() => {
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
});

const press = (key: string) =>
  act(() => {
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }));
  });
const focus = (element: HTMLElement) => act(() => element.focus());
const hideKpis = () => act(() => updateErpPrefs((p) => ({ ...p, showKpis: false })));

describe('quiet load failures', () => {
  it('lets a compact failure report as a status without taking focus', () => {
    render(
      <>
        <input aria-label="Code" />
        <CommerceLoadFailed quiet what="the counts" error="Timed out" onRetry={vi.fn()} />
      </>,
    );
    const code = screen.getByLabelText('Code');
    focus(code);
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByRole('status').textContent).toContain('Could not load the counts.');
    expect(document.activeElement).toBe(code);
  });

  it('keeps a quiet form error out of focus when its message changes', () => {
    const view = render(<ErpFormError quiet>First</ErpFormError>);
    expect(document.activeElement).toBe(document.body);
    view.rerender(<ErpFormError quiet>Second</ErpFormError>);
    expect(document.activeElement).toBe(document.body);
    view.rerender(<ErpFormError>Third</ErpFormError>);
    expect(document.activeElement).toBe(screen.getByRole('alert'));
  });
});

describe('KpiStripSkeleton', () => {
  it('hides with the summary tiles unless essential', () => {
    hideKpis();
    const view = render(<KpiStripSkeleton />);
    expect(screen.queryByRole('status', { name: 'Loading figures' })).toBeNull();
    view.rerender(<KpiStripSkeleton essential count={2} />);
    expect(screen.getByRole('status', { name: 'Loading figures' }).children).toHaveLength(2);
  });
});

describe('NoMatches overrides', () => {
  it('takes a title, hint, icon, and a second action', () => {
    render(
      <NoMatches
        query="acme"
        title="No section matches"
        hint="Try the SKU or barcode, or scan the item."
        icon={<InboxIcon data-testid="inbox" />}
        action={<a href="/ask">Ask a question</a>}
        onClear={vi.fn()}
      />,
    );
    expect(screen.getByText('No section matches')).toBeTruthy();
    expect(screen.getByText('Try the SKU or barcode, or scan the item.')).toBeTruthy();
    expect(screen.getByTestId('inbox')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Ask a question' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Clear filters' })).toBeTruthy();
  });

  it('keeps the default wording for a DataTable empty state', () => {
    const empty = noMatchesEmpty({ query: ' q ', onClear: vi.fn() });
    expect(empty.title).toBe('No matches for “q”');
    expect(empty.hint).toBe('Try fewer filters or a different search.');
  });
});

describe('focus after Clear', () => {
  function Customers({ focusAfterClear }: { readonly focusAfterClear?: string }) {
    const [query, setQuery] = useState('zz');
    const rows = ['Acme', 'Bolt'].filter((name) => name.toLowerCase().includes(query));
    return (
      <section>
        <h2>
          <button tabIndex={0} type="button">
            Customers
          </button>
        </h2>
        <SearchField label="Search customers" value={query} onChange={setQuery} />
        <DataTable
          label="Customers"
          columns={[{ key: 'name', header: 'Name', render: (row: string) => row }]}
          rows={rows}
          rowKey={(row) => row}
          empty={noMatchesEmpty({
            query,
            onClear: () => setQuery(''),
            ...(focusAfterClear ? { focusAfterClear } : {}),
          })}
        />
      </section>
    );
  }

  it('moves to the nearest search box once the block has gone', () => {
    render(<Customers />);
    const clear = screen.getByRole('button', { name: 'Clear filters' });
    focus(clear);
    fireEvent.click(clear);
    expect(screen.getByText('Bolt')).toBeTruthy();
    expect(document.activeElement).toBe(
      screen.getByRole('searchbox', { name: 'Search customers' }),
    );
  });

  it('takes a selector, and falls back to the section heading without a search box', () => {
    function Board() {
      const [hidden, setHidden] = useState(true);
      return (
        <section>
          <h2>
            <button tabIndex={0} type="button">
              Deals
            </button>
          </h2>
          {hidden ? <NoMatches onClear={() => setHidden(false)} /> : <p>Deal rows</p>}
        </section>
      );
    }
    const view = render(<Board />);
    let clear = screen.getByRole('button', { name: 'Clear filters' });
    focus(clear);
    fireEvent.click(clear);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Deals' }));
    view.unmount();

    render(<Customers focusAfterClear="h2 button" />);
    clear = screen.getByRole('button', { name: 'Clear filters' });
    focus(clear);
    fireEvent.click(clear);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Customers' }));
  });

  it('takes a ref', () => {
    function Page() {
      const [hidden, setHidden] = useState(true);
      const target = useRef<HTMLButtonElement>(null);
      return (
        <>
          <button tabIndex={0} ref={target} type="button">
            Filters
          </button>
          {hidden && <NoMatches onClear={() => setHidden(false)} focusAfterClear={target} />}
        </>
      );
    }
    render(<Page />);
    const clear = screen.getByRole('button', { name: 'Clear filters' });
    focus(clear);
    fireEvent.click(clear);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Filters' }));
  });

  it('leaves focus the clear handler placed itself', () => {
    function Page() {
      const [hidden, setHidden] = useState(true);
      const name = useRef<HTMLInputElement>(null);
      return (
        <section>
          <input type="search" aria-label="Search" />
          <input ref={name} aria-label="Name" />
          {hidden && (
            <NoMatches
              onClear={() => {
                name.current?.focus();
                setHidden(false);
              }}
            />
          )}
        </section>
      );
    }
    render(<Page />);
    const clear = screen.getByRole('button', { name: 'Clear filters' });
    focus(clear);
    fireEvent.click(clear);
    expect(document.activeElement).toBe(screen.getByLabelText('Name'));
  });
});

describe('NewButton label and loading', () => {
  it('keeps the shortcut with its own wording, and pauses it while loading', () => {
    const issue = vi.fn();
    const view = render(<NewButton label="Issue gift card" onClick={issue} />, {
      wrapper: MemoryRouter,
    });
    const button = screen.getByRole('button', { name: 'Issue gift card' });
    expect(button.getAttribute('aria-keyshortcuts')).toBe('n');
    expect(button.className).toContain('shared-btn--primary');
    press('n');
    expect(issue).toHaveBeenCalledTimes(1);
    view.rerender(<NewButton noun="workflow" onClick={issue} loading />);
    const busy = screen.getByRole('button', { name: 'New workflow' });
    expect(busy.getAttribute('aria-busy')).toBe('true');
    expect(busy.hasAttribute('aria-keyshortcuts')).toBe(false);
    press('n');
    fireEvent.click(busy);
    expect(issue).toHaveBeenCalledTimes(1);
  });
});

describe('PanelBoundary round 5', () => {
  let broken = true;
  function Flaky({ label = 'Chart' }: { readonly label?: string }) {
    const [crash, setCrash] = useState(false);
    if (crash && broken) throw new Error('exploded');
    return (
      <button tabIndex={0} type="button" onClick={() => setCrash(true)}>
        {label}
      </button>
    );
  }
  beforeEach(() => {
    broken = true;
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
  });

  it('localises the default card and classes its wrapper', () => {
    function Boom(): never {
      throw new Error('boom');
    }
    render(
      <PanelBoundary
        title="تعذّر عرض اللعبة."
        hint="بقية الصفحة تعمل."
        retryLabel="أعد المحاولة"
        fallbackClassName="col-span-2"
      >
        <Boom />
      </PanelBoundary>,
    );
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('تعذّر عرض اللعبة.');
    expect(alert.textContent).toContain('بقية الصفحة تعمل.');
    expect(within(alert).getByRole('button', { name: 'أعد المحاولة' })).toBeTruthy();
    expect(alert.parentElement?.className).toContain('col-span-2');
  });

  it('gives a custom fallback the same focus handling, in a contents wrapper', () => {
    render(
      <PanelBoundary
        fallback={(retry) => (
          <div className="col-span-2">
            <button tabIndex={0} type="button" onClick={retry}>
              Reload widget
            </button>
          </div>
        )}
      >
        <Flaky />
      </PanelBoundary>,
    );
    const chart = screen.getByRole('button', { name: 'Chart' });
    focus(chart);
    fireEvent.click(chart);
    const reload = screen.getByRole('button', { name: 'Reload widget' });
    expect(document.activeElement).toBe(reload);
    expect(reload.parentElement?.parentElement?.className).toContain('contents');
    broken = false;
    fireEvent.click(reload);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Chart' }));
  });

  it('puts focus back into its own panel after a retry, not a sibling panel', () => {
    render(
      <div>
        <PanelBoundary what="the first">
          <button tabIndex={0} type="button">
            First panel
          </button>
        </PanelBoundary>
        <PanelBoundary what="the second">
          <Flaky label="Second panel" />
        </PanelBoundary>
      </div>,
    );
    const second = screen.getByRole('button', { name: 'Second panel' });
    focus(second);
    fireEvent.click(second);
    const retry = screen.getByRole('button', { name: 'Try again' });
    expect(document.activeElement).toBe(retry);
    broken = false;
    fireEvent.click(retry);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Second panel' }));
  });
});

describe('freshness labels and several reads', () => {
  it('shows the oldest of several reads, nothing until all have landed, in any language', () => {
    vi.useFakeTimers({ now: new Date('2026-12-01T12:00:00Z') });
    try {
      const old = Date.parse('2026-12-01T11:50:00Z');
      const fresh = Date.parse('2026-12-01T11:59:00Z');
      const view = render(<UpdatedAt at={[fresh, null]} />);
      expect(view.container.textContent).toBe('');
      view.rerender(<UpdatedAt at={[fresh, old]} label="Refreshed" />);
      const time = view.container.querySelector('time');
      expect(view.container.textContent).toMatch(/^Refreshed /);
      expect(time?.getAttribute('dateTime')).toBe(new Date(old).toISOString());
      view.rerender(
        <RefreshButton
          loading={false}
          onClick={vi.fn()}
          updatedAt={[old, fresh]}
          label="تحديث"
          updatedLabel="حُدّث"
        />,
      );
      expect(screen.getByRole('button', { name: 'تحديث' })).toBeTruthy();
      expect(view.container.textContent).toMatch(/^حُدّث /);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('useUnsavedChanges labels', () => {
  it('words the prompt for another action or language', () => {
    const submit = vi.fn();
    function Grid() {
      const { guard, prompt } = useUnsavedChanges(true, {
        title: 'Submit with gaps?',
        body: 'Two days have no hours.',
        confirmLabel: 'Submit anyway',
        cancelLabel: 'Keep editing',
        dir: 'rtl',
      });
      return (
        <>
          <button tabIndex={0} type="button" onClick={() => guard(submit)}>
            Submit
          </button>
          {prompt}
        </>
      );
    }
    render(<Grid />);
    fireEvent.click(screen.getByRole('button', { name: 'Submit' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Submit with gaps?' });
    expect(dialog.closest('[dir="rtl"]')).toBeTruthy();
    expect(within(dialog).getByRole('button', { name: 'Keep editing' })).toBeTruthy();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Submit anyway' }));
    expect(submit).toHaveBeenCalledTimes(1);
  });
});

describe('small pass-throughs', () => {
  it('takes possibly-undefined form-control props', () => {
    const flag = (on: boolean): boolean | undefined => (on ? true : undefined);
    const text = (value: string): string | undefined => value || undefined;
    render(
      <>
        <Field label={text('Amount')} hint={text('')} dense={flag(false)} required={flag(false)}>
          <TextInput />
        </Field>
        <Hint id={text('')} className={text('')}>
          Plain hint
        </Hint>
        <Btn loading={flag(false)}>Save</Btn>
      </>,
    );
    expect(screen.getByRole('textbox', { name: 'Amount' }).hasAttribute('aria-required')).toBe(
      false,
    );
    expect(screen.getByRole('button', { name: 'Save' }).hasAttribute('aria-busy')).toBe(false);
  });

  it('keeps a search box, its icon, and its key cap off paper', () => {
    render(<SearchField label="Search accounts" value="" onChange={() => undefined} slashFocus />);
    const box = screen.getByRole('searchbox', { name: 'Search accounts' });
    const wrapper = box.parentElement;
    expect(wrapper?.getAttribute('data-print')).toBe('hide');
    expect(wrapper?.querySelector('kbd')).not.toBeNull();
  });

  it('gives the CSV button a tooltip and other button attributes', () => {
    render(
      <ReportCsvButton
        title="Cost of goods"
        header={['Item']}
        rows={() => []}
        disabled
        tooltip="Pick a period first"
        data-print="hide"
      />,
    );
    const button = screen.getByRole('button', { name: 'Download Cost of goods as CSV' });
    expect(button.getAttribute('title')).toBe('Pick a period first');
    expect(button.getAttribute('data-print')).toBe('hide');
  });

  it('names a See all link', () => {
    render(
      <MemoryRouter>
        <SeeAll to="/erp/support/queue" accessibleLabel="See all urgent tickets">
          See all
        </SeeAll>
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: 'See all urgent tickets' })).toBeTruthy();
  });

  it('maps ERP tones to chip tones', () => {
    expect(CHIP_TONE).toEqual({
      neutral: 'default',
      accent: 'accent',
      good: 'good',
      warn: 'warn',
      bad: 'bad',
    });
  });
});

describe('TONE_RULE', () => {
  it('colours the inline-start side and survives a later border colour', () => {
    const merged = cn(TONE_RULE.good, 'border border-s-[3px] border-edge bg-panel');
    expect(merged).toContain('!border-s-good');
    expect(Object.values(TONE_RULE).every((rule) => rule.startsWith('!border-s-'))).toBe(true);
  });

  it('is never paired with a physical border-l width in a module', () => {
    const modules = join(dirname(fileURLToPath(import.meta.url)), '../../../modules');
    const offenders: string[] = [];
    for (const file of readdirSync(modules, { recursive: true, encoding: 'utf8' })) {
      if (!file.endsWith('.tsx')) continue;
      const source = readFileSync(join(modules, file), 'utf8');
      for (
        let at = source.indexOf('TONE_RULE[');
        at >= 0;
        at = source.indexOf('TONE_RULE[', at + 1)
      ) {
        const start = source.lastIndexOf('cn(', at);
        let depth = 0;
        let end = start;
        for (; end < source.length; end += 1) {
          if (source[end] === '(') depth += 1;
          else if (source[end] === ')' && --depth === 0) break;
        }
        if (start >= 0 && source.slice(start, end).includes('border-l-')) offenders.push(file);
      }
    }
    expect(offenders).toEqual([]);
  });
});
