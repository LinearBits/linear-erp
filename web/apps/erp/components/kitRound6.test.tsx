import { resolve } from 'node:path';
/**
 * @vitest-environment happy-dom
 */
import { readFileSync } from 'node:fs';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { useRef, useState, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Field } from '@linearbits/sdk/ui';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { ErpApiError } from '@erp-platform/api/http';
import { resetErpResourcesForTests, useErpResource } from '@erp-platform/api/useErpResource';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { readTimeOf } from '@erp/kit/format';
import { ErpShortcutsSheet } from '../shell/ErpShortcutsSheet';
import { SeeAll } from './CommerceBlocks';
import { ErpBoard } from './ErpBoard';
import { focusFirstInvalid } from './ErpFormError';
import { focusLanding, rescueFocus, useFocusRescue } from './focusRescue';
import { KpiRow, SearchField } from './HubParts';
import { NewButton } from './NewButton';
import { useListCursor } from './pageKeys';
import { ErpSection, ErpToolbar, focusSectionHeading, SplitView } from './PageKit';
import { PanelBoundary } from './PanelBoundary';
import { PeriodStepper } from './PeriodStepper';
import { RefPicker } from './RefPicker';
import { RefreshButton, UpdatedAt } from './RefreshButton';
import { Timestamp } from './Timestamp';

vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(async () => ({ items: [] })),
  fetchEntitiesById: vi.fn(async () => [{ id: 'e-1', name: 'Mona Adel' }]),
  fetchErpBootstrap: vi.fn(async () => null),
}));

beforeEach(() => {
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  resetErpResourcesForTests();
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
const active = () => document.activeElement;

function readCssBundle(filePath: string): string {
  return readFileSync(filePath, 'utf8').replace(
    /@import\s+['"](\.[^'"]+)['"]\s*;/g,
    (_, rel: string) => readCssBundle(resolve(filePath, '..', rel)),
  );
}

const erpCss = readCssBundle(resolve(__dirname, '../styles/erp.css'));
const printCss = erpCss
  .replace(/\/\*[\s\S]*?\*\//g, '')
  .split('@media print')
  .slice(1)
  .join('');

/** The selectors of every print rule that takes an element off paper. */
function printHidingSelectors(): string[] {
  const selectors: string[] = [];
  for (const match of printCss.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    if (/display:\s*none/.test(match[2]!)) selectors.push(match[1]!.trim().replace(/\s+/g, ' '));
  }
  return selectors;
}

function hiddenOnPaper(element: Element): boolean {
  return printHidingSelectors().some((selector) => element.matches(selector));
}

function pageShortcuts(): readonly string[] {
  const heading = screen.queryByRole('heading', { name: 'On this page' });
  if (!heading) return [];
  const group = heading.closest('section') as HTMLElement;
  return within(group)
    .getAllByRole('definition')
    .map((row) => `${row.previousElementSibling?.textContent ?? ''} ${row.textContent ?? ''}`);
}

describe('Timestamp on the server', () => {
  it('renders to static markup in every mode, live ones included', () => {
    for (const show of ['short', 'day', 'relative', 'age'] as const) {
      const html = renderToStaticMarkup(<Timestamp value="2026-11-30T10:00:00Z" show={show} />);
      expect(html).toMatch(/^<time dateTime="2026-11-30/);
    }
    expect(renderToStaticMarkup(<UpdatedAt at={Date.now() - 60_000} />)).toContain('<time');
  });
});

describe('relative time in a surface’s language', () => {
  it('words "Updated …" in the given locale, the viewer’s by default', () => {
    const at = Date.now() - 3 * 60_000;
    const view = render(<UpdatedAt at={at} />);
    expect(screen.getByText(/ago/)).toBeTruthy();
    view.rerender(<UpdatedAt at={at} label="آخر تحديث" locale="ar" />);
    const time = view.container.querySelector('time');
    expect(time?.textContent).not.toMatch(/ago/);
    expect(time?.textContent).toMatch(/[؀-ۿ]/);
    view.rerender(
      <RefreshButton loading={false} onClick={vi.fn()} updatedAt={at} locale="ar" label="تحديث" />,
    );
    expect(view.container.querySelector('time')?.textContent).toMatch(/[؀-ۿ]/);
    view.rerender(<Timestamp value={new Date(at).toISOString()} show="relative" locale="ar" />);
    expect(view.container.querySelector('time')?.textContent).toMatch(/[؀-ۿ]/);
  });
});

describe('focusFirstInvalid ariaOnly', () => {
  it('skips natively invalid controls for a form that checks itself', () => {
    render(
      <form noValidate aria-label="Contact">
        <input aria-label="Email" type="email" defaultValue="not-an-address" />
        <input aria-label="Name" aria-invalid="true" />
      </form>,
    );
    const form = screen.getByRole('form', { name: 'Contact' });
    const email = screen.getByLabelText('Email');
    const query = form.querySelector.bind(form);
    vi.spyOn(form, 'querySelector').mockImplementation((selector: string) =>
      selector.includes(':invalid') ? email : query(selector),
    );
    expect(focusFirstInvalid(form)).toBe(true);
    expect(active()).toBe(email);
    expect(focusFirstInvalid(form, { ariaOnly: true })).toBe(true);
    expect(active()).toBe(screen.getByLabelText('Name'));
  });
});

describe('small options', () => {
  it('passes data attributes to a See all link', () => {
    render(
      <MemoryRouter>
        <SeeAll to="/erp/payroll/runs" data-print="hide">
          See all
        </SeeAll>
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: 'See all' }).getAttribute('data-print')).toBe('hide');
  });

  it('rings the KPI row when focus lands on it', () => {
    render(
      <KpiRow label="Payroll figures">
        <div />
      </KpiRow>,
    );
    const row = screen.getByLabelText('Payroll figures');
    focusLanding(row);
    expect(active()).toBe(row);
    expect(row.className).toContain('focus-visible:ring-2');
    expect(row.className).toContain('outline-hidden');
  });

  it('gives a board column its own empty content', () => {
    render(
      <ErpBoard
        label="Leave requests"
        columns={[
          {
            id: 'waiting',
            title: 'Waiting',
            empty: (
              <button tabIndex={0} type="button">
                Clear filter
              </button>
            ),
          },
          { id: 'approved', title: 'Approved' },
          { id: 'rejected', title: 'Rejected', empty: 'None turned down' },
        ]}
        items={[]}
        itemKey={() => ''}
        columnOf={() => ''}
        renderCard={() => null}
      />,
    );
    const column = (name: RegExp) => screen.getByRole('listitem', { name });
    expect(within(column(/^Waiting/)).getByRole('button', { name: 'Clear filter' })).toBeTruthy();
    expect(within(column(/^Waiting/)).queryByText('Nothing here')).toBeNull();
    expect(within(column(/^Approved/)).getByText('Nothing here')).toBeTruthy();
    expect(within(column(/^Rejected/)).getByText('None turned down')).toBeTruthy();
  });
});

describe('print parameters', () => {
  it('names a search with text for paper, and keeps an empty one off it', () => {
    const view = render(
      <SearchField label="Find an employee" value="" onChange={vi.fn()} printLabel="Search" />,
    );
    const wrapper = () => screen.getByRole('searchbox').parentElement as HTMLElement;
    expect(wrapper().getAttribute('data-print')).toBe('hide');
    expect(wrapper().hasAttribute('data-print-text')).toBe(false);
    view.rerender(
      <SearchField label="Find an employee" value=" bo " onChange={vi.fn()} printLabel="Search" />,
    );
    expect(wrapper().hasAttribute('data-print')).toBe(false);
    expect(wrapper().getAttribute('data-print-text')).toBe('Search: “bo”');
    expect(wrapper().classList.contains('erp-search')).toBe(true);
    view.rerender(<SearchField label="Find an employee" value="bo" onChange={vi.fn()} />);
    expect(wrapper().getAttribute('data-print-text')).toBe('Find an employee: “bo”');
  });

  it('prints a search inside a search landmark, keeping its controls off paper', () => {
    render(
      <ErpToolbar
        label="Audit filters"
        print="params"
        start={
          <form role="search" aria-label="Audit search">
            <SearchField label="Search the audit log" value="bo" onChange={vi.fn()} />
            <button tabIndex={0} type="submit">
              Search
            </button>
          </form>
        }
      />,
    );
    const form = screen.getByRole('search', { name: 'Audit search' });
    const wrapper = screen.getByRole('searchbox').parentElement as HTMLElement;
    expect(printHidingSelectors().length).toBeGreaterThan(5);
    expect(hiddenOnPaper(form)).toBe(false);
    expect(wrapper.getAttribute('data-print-text')).toBe('Search the audit log: “bo”');
    expect(hiddenOnPaper(screen.getByRole('searchbox'))).toBe(true);
    expect(hiddenOnPaper(screen.getByRole('button', { name: 'Search' }))).toBe(true);
  });

  it('still keeps a search landmark without a SearchField off paper', () => {
    render(
      <ErpToolbar
        label="Filters"
        print="params"
        start={
          <form role="search" aria-label="Raw search">
            <input type="search" aria-label="Find" />
          </form>
        }
      />,
    );
    expect(hiddenOnPaper(screen.getByRole('search', { name: 'Raw search' }))).toBe(true);
  });

  it('names a period stepper for paper', () => {
    const view = render(
      <ErpToolbar
        label="Year"
        print="params"
        start={<PeriodStepper label="2026" unit="year" onStep={vi.fn()} onToday={vi.fn()} />}
      />,
    );
    const stepper = () => screen.getByRole('group', { name: 'Choose the year' });
    expect(stepper().getAttribute('data-print-label')).toBe('Year');
    view.rerender(
      <PeriodStepper
        label="Nov 1 – 15"
        unit="pay period"
        printLabel="Period"
        onStep={vi.fn()}
        onToday={vi.fn()}
      />,
    );
    expect(
      screen.getByRole('group', { name: 'Choose the pay period' }).getAttribute('data-print-label'),
    ).toBe('Period');
  });
});

describe('labelled list keys in the ? sheet', () => {
  it('lists the New action under its own wording while it can run', () => {
    const view = render(
      <MemoryRouter>
        <NewButton label="Issue gift card" onClick={vi.fn()} />
        <ErpShortcutsSheet open onClose={vi.fn()} />
      </MemoryRouter>,
    );
    expect(pageShortcuts()).toEqual(['n Issue gift card']);
    view.rerender(
      <MemoryRouter>
        <NewButton noun="invoice" to="/erp/invoices/new" />
        <ErpShortcutsSheet open onClose={vi.fn()} />
      </MemoryRouter>,
    );
    expect(pageShortcuts()).toEqual(['n New invoice']);
    view.rerender(
      <MemoryRouter>
        <NewButton noun="invoice" onClick={vi.fn()} disabled />
        <ErpShortcutsSheet open onClose={vi.fn()} />
      </MemoryRouter>,
    );
    expect(pageShortcuts()).toEqual([]);
  });

  it('lists the row cursor’s keys, and Enter opens only a row under the cursor', () => {
    const open = vi.fn();
    function Cursor({ onOpen }: { readonly onOpen?: (row: string) => void }) {
      const { rowProps } = useListCursor(['a', 'b'], (row) => row, { onOpen });
      return (
        <ul>
          {['a', 'b'].map((row) => (
            <li key={row} {...rowProps(row)}>
              {row}
            </li>
          ))}
        </ul>
      );
    }
    const view = render(
      <>
        <Cursor onOpen={open} />
        <ErpShortcutsSheet open onClose={vi.fn()} />
      </>,
    );
    expect(pageShortcuts()).toEqual(['j Next row', 'k Previous row', 'Enter Open row']);
    view.rerender(
      <>
        <Cursor />
        <ErpShortcutsSheet open onClose={vi.fn()} />
      </>,
    );
    expect(pageShortcuts()).toEqual(['j Next row', 'k Previous row']);
    view.rerender(<Cursor onOpen={open} />);
    press('Enter');
    expect(open).not.toHaveBeenCalled();
    press('j');
    press('j');
    press('Enter');
    expect(open).toHaveBeenCalledWith('b');
  });
});

describe('focusSectionHeading preventScroll', () => {
  it('focuses without scrolling when asked, and rings a heading that does not fold', async () => {
    const focusSpy = vi.spyOn(HTMLElement.prototype, 'focus');
    render(
      <>
        <ErpSection title="Guide" domId="guide">
          <p>Text</p>
        </ErpSection>
        <ErpSection title="Index" domId="index" collapsible={false}>
          <p>Text</p>
        </ErpSection>
      </>,
      { wrapper: MemoryRouter },
    );
    expect(focusSectionHeading('guide', { preventScroll: true })).toBe(true);
    expect(active()).toBe(screen.getByRole('button', { name: 'Guide' }));
    expect(focusSpy).toHaveBeenLastCalledWith({ preventScroll: true });
    expect(focusSectionHeading('index')).toBe(true);
    expect(focusSpy).toHaveBeenLastCalledWith({ preventScroll: false });
    const heading = screen.getByRole('heading', { name: 'Index' });
    expect(active()).toBe(heading);
    expect(heading.hasAttribute('data-erp-landing')).toBe(true);
    act(() => heading.blur());
    await act(async () => {});
    expect(heading.hasAttribute('data-erp-landing')).toBe(false);
  });
});

describe('SplitView inspector', () => {
  function Broken(): ReactNode {
    throw new Error('preview exploded');
  }

  beforeEach(() => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
  });

  it('words its failure card for any title, or with inspectorWhat', () => {
    const view = render(
      <SplitView inspectorTitle="How it reads" inspector={<Broken />}>
        <p>Rules</p>
      </SplitView>,
      { wrapper: MemoryRouter },
    );
    const card = () => screen.getByRole('alert').textContent ?? '';
    expect(card()).toContain('How it reads could not be shown.');
    expect(card()).not.toContain('Could not show How');
    view.unmount();
    render(
      <SplitView inspectorTitle="How it reads" inspectorWhat="the preview" inspector={<Broken />}>
        <p>Rules</p>
      </SplitView>,
      { wrapper: MemoryRouter },
    );
    expect(card()).toContain('Could not show the preview.');
  });

  it('puts a flush first section straight after the header, where erp.css drops its rule', () => {
    render(
      <SplitView
        inspectorTitle="Account"
        inspector={
          <>
            {null}
            <ErpSection title="Open bills" level={3} flush>
              <p>Bills</p>
            </ErpSection>
            <ErpSection title="Contracts" level={3} flush>
              <p>Contracts</p>
            </ErpSection>
          </>
        }
      >
        <p>Supplier</p>
      </SplitView>,
      { wrapper: MemoryRouter },
    );
    const aside = screen.getByRole('complementary', { name: 'Account' });
    const ruleless = aside.querySelectorAll(':scope > header + .erp-section--flush');
    expect(ruleless).toHaveLength(1);
    expect(within(ruleless[0] as HTMLElement).getByText('Bills')).toBeTruthy();
  });
});

describe('PanelBoundary focusOnCrash', () => {
  let broken = true;
  function Game() {
    if (broken) throw new Error('game exploded');
    return (
      <button tabIndex={0} type="button">
        Play
      </button>
    );
  }

  beforeEach(() => {
    broken = true;
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
  });

  it('leaves focus alone on a first-render crash by default', () => {
    render(
      <PanelBoundary title="Could not show the game." retryLabel="Again">
        <Game />
      </PanelBoundary>,
    );
    expect(screen.getByRole('alert')).toBeTruthy();
    expect(active()).toBe(document.body);
  });

  it('moves lost focus to the retry on a first-render crash', () => {
    render(
      <PanelBoundary title="Could not show the game." retryLabel="Again" focusOnCrash>
        <Game />
      </PanelBoundary>,
    );
    expect(active()).toBe(screen.getByRole('button', { name: 'Again' }));
  });

  it('moves focus that had already fallen to the page, into a custom fallback', () => {
    function Board({ round }: { readonly round: number }) {
      if (round > 1) throw new Error('round broke');
      return <p>{`Round ${round}`}</p>;
    }
    const at = (round: number) => (
      <PanelBoundary
        resetKeys={[round]}
        focusOnCrash
        fallback={(retry) => (
          <p>
            Lost the round.{' '}
            <button tabIndex={0} type="button" onClick={retry}>
              Deal again
            </button>
          </p>
        )}
      >
        <Board round={round} />
      </PanelBoundary>
    );
    const view = render(at(1));
    expect(active()).toBe(document.body);
    view.rerender(at(2));
    expect(active()).toBe(screen.getByRole('button', { name: 'Deal again' }));
  });

  it('never takes focus a control elsewhere holds', () => {
    const at = (crash: boolean) => (
      <>
        <input aria-label="Chat" />
        <PanelBoundary focusOnCrash resetKeys={[crash]}>
          {crash ? <Game /> : <p>Lobby</p>}
        </PanelBoundary>
      </>
    );
    const view = render(at(false));
    const chat = screen.getByLabelText('Chat');
    focus(chat);
    view.rerender(at(true));
    expect(screen.getByRole('alert')).toBeTruthy();
    expect(active()).toBe(chat);
  });
});

describe('useFocusRescue and a disabled control', () => {
  function Remit({ owed }: { readonly owed: boolean }) {
    const section = useRef<HTMLElement>(null);
    const list = useRef<HTMLUListElement>(null);
    const arm = useFocusRescue(section);
    return (
      <section ref={section}>
        <ul ref={list} tabIndex={-1} aria-label="Owed" className="outline-none" />
        <button tabIndex={!owed ? -1 : 0} type="button" disabled={!owed} onClick={() => arm(list)}>
          Remit
        </button>
      </section>
    );
  }

  it('lands on the armed target while focus stays on the disabled control (Firefox)', () => {
    const view = render(<Remit owed />);
    const remit = screen.getByRole('button', { name: 'Remit' });
    focus(remit);
    fireEvent.click(remit);
    view.rerender(<Remit owed={false} />);
    const list = screen.getByRole('list', { name: 'Owed' });
    expect(active()).toBe(list);
    expect(list.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('leaves an unarmed control that turned disabled alone', () => {
    const view = render(<Remit owed />);
    const remit = screen.getByRole('button', { name: 'Remit' });
    focus(remit);
    view.rerender(<Remit owed={false} />);
    expect(active()).toBe(remit);
  });

  it('catches a control a child disabled, through the container’s observer', async () => {
    function Child({ owed }: { readonly owed: boolean }) {
      return (
        <button tabIndex={!owed ? -1 : 0} type="button" disabled={!owed}>
          Remit
        </button>
      );
    }
    let setOwed: (owed: boolean) => void = () => undefined;
    function Outer() {
      const section = useRef<HTMLElement>(null);
      const heading = useRef<HTMLHeadingElement>(null);
      const arm = useFocusRescue(section);
      return (
        <section ref={section}>
          <h2 ref={heading} tabIndex={-1}>
            Owed
          </h2>
          <Holder arm={() => arm(heading)} />
        </section>
      );
    }
    function Holder({ arm }: { readonly arm: () => void }) {
      const [owed, set] = useState(true);
      setOwed = set;
      return (
        <div onClick={arm}>
          <Child owed={owed} />
        </div>
      );
    }
    render(<Outer />);
    const remit = screen.getByRole('button', { name: 'Remit' });
    focus(remit);
    fireEvent.click(remit);
    act(() => setOwed(false));
    await act(async () => undefined);
    expect(active()).toBe(screen.getByRole('heading', { name: 'Owed' }));
  });
});

describe('rescueFocus options and landings', () => {
  it('passes focus options through and rings a landing until it blurs', async () => {
    render(
      <div tabIndex={-1} aria-label="Rail" className="outline-none">
        <button tabIndex={0} type="button">
          Seat
        </button>
      </div>,
    );
    const rail = screen.getByLabelText('Rail');
    const focusSpy = vi.spyOn(rail, 'focus');
    expect(rescueFocus(rail, { preventScroll: true })).toBe(true);
    expect(focusSpy).toHaveBeenCalledWith({ preventScroll: true });
    expect(rail.hasAttribute('data-erp-landing')).toBe(true);
    focus(screen.getByRole('button', { name: 'Seat' }));
    await act(async () => {});
    expect(rail.hasAttribute('data-erp-landing')).toBe(false);
  });

  it('never marks a real control', () => {
    render(
      <button tabIndex={0} type="button">
        Save
      </button>,
    );
    const save = screen.getByRole('button', { name: 'Save' });
    focusLanding(save);
    expect(active()).toBe(save);
    expect(save.hasAttribute('data-erp-landing')).toBe(false);
  });
});

describe('a landing that draws its own ring', () => {
  it('marks the KPI row it lands on, and erp.css leaves its ring alone', () => {
    render(
      <KpiRow label="Owed figures">
        <div />
      </KpiRow>,
    );
    const row = screen.getByLabelText('Owed figures');
    focusLanding(row);
    expect(active()).toBe(row);
    expect(row.hasAttribute('data-erp-landing')).toBe(true);
    const outline = erpCss.match(/(\[data-erp-landing\]:focus-visible[^{]*)\{/)?.[1];
    expect(outline).toBeDefined();
    const ringless = outline!.replace(':focus-visible', '').trim();
    expect(row.matches(ringless)).toBe(false);
    const list = document.createElement('ul');
    list.tabIndex = -1;
    list.className = 'outline-none';
    document.body.append(list);
    focusLanding(list);
    expect(list.matches(ringless)).toBe(true);
    list.remove();
  });
});

describe('“Updated …” beside a refused read', () => {
  it('skips a false read time, and shows nothing when none applies', () => {
    const at = Date.now() - 60_000;
    const view = render(<UpdatedAt at={[at, false]} />);
    expect(view.container.querySelector('time')).not.toBeNull();
    view.rerender(<UpdatedAt at={[false, false]} />);
    expect(view.container.querySelector('time')).toBeNull();
    view.rerender(<UpdatedAt at={[at, null, false]} />);
    expect(view.container.querySelector('time')).toBeNull();
    view.rerender(
      <RefreshButton loading={false} onClick={vi.fn()} updatedAt={[at, false]} label="Refresh" />,
    );
    expect(view.container.querySelector('time')).not.toBeNull();
  });

  it('keeps showing while the refused read reloads', async () => {
    let refuse: (error: unknown) => void = () => undefined;
    let calls = 0;
    const loadTasks = () => {
      calls += 1;
      return calls === 1
        ? Promise.reject(new ErpApiError('forbidden', 403, 'forbidden'))
        : new Promise<string>((_, reject) => {
            refuse = reject;
          });
    };
    const times: (number | null | false)[] = [];
    function Freshness() {
      const figures = useErpResource('round6:figures', () => Promise.resolve('ok'));
      const tasks = useErpResource('round6:tasks', loadTasks);
      times.push(readTimeOf(tasks));
      return (
        <>
          <UpdatedAt at={[figures.updatedAt, readTimeOf(tasks)]} />
          <button tabIndex={0} type="button" onClick={tasks.reload}>
            Reload tasks
          </button>
        </>
      );
    }
    const view = render(<Freshness />);
    await waitFor(() => expect(view.container.querySelector('time')).not.toBeNull());
    const settled = times.length;
    fireEvent.click(screen.getByRole('button', { name: 'Reload tasks' }));
    expect(calls).toBe(2);
    expect(view.container.querySelector('time')).not.toBeNull();
    await act(async () => {
      refuse(new ErpApiError('forbidden', 403, 'forbidden'));
      await Promise.resolve();
    });
    expect(view.container.querySelector('time')).not.toBeNull();
    expect(times.slice(settled - 1).every((time) => time === false)).toBe(true);
  });
});

describe('RefPicker aria-required', () => {
  it('tells assistive tech the field is required and keeps the clear button', async () => {
    render(
      <Field label="Employee" required>
        <RefPicker entity="Employee" name="employee_id" value="e-1" onChange={vi.fn()} />
      </Field>,
    );
    const box = screen.getByRole('combobox');
    expect(box.getAttribute('aria-required')).toBe('true');
    expect((box as HTMLInputElement).required).toBe(false);
    expect(await screen.findByRole('button', { name: 'Clear employee' })).toBeTruthy();
  });

  it('still drops the clear button for a natively required picker', () => {
    render(
      <RefPicker entity="Employee" name="employee_id" value="e-1" onChange={vi.fn()} required />,
    );
    expect(screen.getByRole('combobox').getAttribute('aria-required')).toBe('true');
    expect(screen.queryByRole('button', { name: /^Clear/ })).toBeNull();
  });
});
