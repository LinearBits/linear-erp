/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { createRef, useEffect, useState } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FileTextIcon } from 'lucide-react';
import { ModuleScreenScope, Sheet } from '@linearbits/sdk/ui';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { StatTile } from './charts/StatParts';
import { ErpBoard } from './ErpBoard';
import { ErpMenu } from './ErpMenu';
import {
  ErpColumns,
  ErpEmpty,
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  focusSectionHeading,
  sectionIdFrom,
  SplitView,
} from './PageKit';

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
  vi.unstubAllGlobals();
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
});

describe('layout elements', () => {
  it('renders a stack as a form or an article and hands over its element', () => {
    const formRef = createRef<HTMLElement>();
    const articleRef = createRef<HTMLElement>();
    const onSubmit = vi.fn((event: { preventDefault: () => void }) => event.preventDefault());
    render(
      <>
        <ErpStack as="form" ref={formRef} tight noValidate aria-label="Convert" onSubmit={onSubmit}>
          <button tabIndex={0} type="submit">
            Convert
          </button>
        </ErpStack>
        <ErpStack as="article" ref={articleRef} aria-label="Payslip">
          <p>Net pay</p>
        </ErpStack>
      </>,
    );
    const form = screen.getByRole('form', { name: 'Convert' });
    expect(formRef.current).toBe(form);
    expect(form.className).toContain('erp-stack--tight');
    expect(form.hasAttribute('novalidate')).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Convert' }));
    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(articleRef.current?.tagName).toBe('ARTICLE');
    expect(articleRef.current?.className).toContain('erp-stack');
  });

  it('hands over a grid element', () => {
    const ref = createRef<HTMLElement>();
    render(
      <ErpGrid as="ul" ref={ref} label="Cards">
        <li>One</li>
      </ErpGrid>,
    );
    expect(ref.current).toBe(screen.getByRole('list', { name: 'Cards' }));
  });

  it('starts columns at sm or xl and keeps list semantics', () => {
    render(
      <>
        <ErpColumns as="ol" from="sm" aria-label="Steps">
          <li>One</li>
          <li>Two</li>
        </ErpColumns>
        <ErpColumns from="xl" aria-label="Editor">
          <p>Markup</p>
        </ErpColumns>
        <ErpColumns aria-label="Default">
          <p>Body</p>
        </ErpColumns>
      </>,
    );
    const steps = screen.getByRole('list', { name: 'Steps' });
    expect(steps.tagName).toBe('OL');
    expect(steps.getAttribute('data-from')).toBe('sm');
    expect(steps.className).toContain('list-none');
    expect(screen.getByLabelText('Editor').getAttribute('data-from')).toBe('xl');
    expect(screen.getByLabelText('Default').hasAttribute('data-from')).toBe(false);
  });

  it('frames an empty state in a dashed panel', () => {
    render(<ErpEmpty title="No products yet" hint="Add one to start." className="mt-2" />);
    const frame = screen.getByText('No products yet').closest('.mt-2');
    expect(frame?.classList.contains('border-dashed')).toBe(true);
    expect(frame?.contains(screen.getByText('Add one to start.'))).toBe(true);
  });
});

describe('attribute passthrough', () => {
  it('passes data attributes through toolbars, sections, and switches', () => {
    render(
      <MemoryRouter>
        <ErpToolbar label="Find a customer" data-print="hide" id="finder" />
        <ErpSection title="Payment form" data-print="hide" data-testid="form-section">
          <p>Body</p>
        </ErpSection>
        <ErpSwitch
          label="Show archived"
          checked={false}
          onChange={() => undefined}
          data-print="hide"
        />
      </MemoryRouter>,
    );
    const bar = screen.getByRole('group', { name: 'Find a customer' });
    expect(bar.getAttribute('data-print')).toBe('hide');
    expect(bar.id).toBe('finder');
    expect(screen.getByTestId('form-section').getAttribute('data-print')).toBe('hide');
    const row = screen.getByRole('switch', { name: 'Show archived' }).closest('.erp-switch-row');
    expect(row?.getAttribute('data-print')).toBe('hide');
  });

  it('marks a report parameter toolbar for print', () => {
    render(<ErpToolbar label="Report window" print="params" />);
    expect(screen.getByRole('group', { name: 'Report window' }).getAttribute('data-print')).toBe(
      'params',
    );
  });

  it('gives the switch button an id and a ref', () => {
    const ref = createRef<HTMLButtonElement>();
    render(
      <ErpSwitch
        id="finished"
        ref={ref}
        label="Show finished"
        checked
        onChange={() => undefined}
      />,
    );
    const button = screen.getByRole('switch', { name: 'Show finished' });
    expect(button.id).toBe('finished');
    expect(ref.current).toBe(button);
    expect(screen.getByText('Show finished').getAttribute('for')).toBe('finished');
  });
});

describe('sticky toolbars', () => {
  function stubLayout(wide: { matches: boolean }) {
    const listeners = new Set<() => void>();
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(private readonly callback: () => void) {}
        observe() {
          this.callback();
        }
        disconnect() {}
      },
    );
    vi.spyOn(window, 'matchMedia').mockImplementation(
      (query: string) =>
        ({
          media: query,
          get matches() {
            return wide.matches;
          },
          addEventListener: (_: string, listener: () => void) => listeners.add(listener),
          removeEventListener: (_: string, listener: () => void) => listeners.delete(listener),
        }) as unknown as MediaQueryList,
    );
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({
      height: 40,
    } as DOMRect);
    return () => {
      for (const listener of listeners) listener();
    };
  }

  const body = () => document.querySelector<HTMLElement>('.erp-page__body')!;

  it('publishes the sticky offset only while a stickyFrom bar actually sticks', () => {
    const wide = { matches: false };
    const change = stubLayout(wide);
    render(
      <div className="erp-page__body" style={{ overflowY: 'auto' }}>
        <ErpToolbar label="Profile view" sticky stickyFrom="lg" />
      </div>,
    );
    expect(body().style.getPropertyValue('--erp-sticky-offset')).toBe('');
    wide.matches = true;
    act(change);
    expect(body().style.getPropertyValue('--erp-sticky-offset')).toContain('40px');
    wide.matches = false;
    act(change);
    expect(body().style.getPropertyValue('--erp-sticky-offset')).toBe('');
  });

  it('is known to what scrolls into view as the page opens', () => {
    stubLayout({ matches: true });
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe() {}
        disconnect() {}
      },
    );
    let known = '';
    function Row() {
      useEffect(() => {
        known = body().style.getPropertyValue('--erp-sticky-offset');
      }, []);
      return null;
    }
    render(
      <div className="erp-page__body" style={{ overflowY: 'auto' }}>
        <ErpToolbar label="Find connections" sticky />
        <Row />
      </div>,
    );
    expect(known).toContain('40px');
  });

  it('stacks a nested bar below the page bar without adding to the offset', () => {
    stubLayout({ matches: true });
    render(
      <div className="erp-page__body" style={{ overflowY: 'auto' }}>
        <ErpToolbar label="Activity filters" sticky="below" />
      </div>,
    );
    const bar = screen.getByRole('group', { name: 'Activity filters' });
    expect(bar.getAttribute('data-sticky')).toBe('below');
    expect(bar.className).toContain('erp-toolbar--sticky');
    expect(body().style.getPropertyValue('--erp-sticky-offset')).toBe('');
  });
});

interface Card {
  readonly id: string;
  readonly column: string;
}

const COLUMNS = [
  { id: 'todo', title: 'To do' },
  { id: 'done', title: 'Done' },
];

function Board({
  initial,
  drop = false,
}: {
  readonly initial: readonly Card[];
  readonly drop?: boolean;
}) {
  const [cards, setCards] = useState(initial);
  const move = (card: Card, to: string) =>
    setCards((current) =>
      drop
        ? current.filter((c) => c.id !== card.id)
        : current.map((c) => (c.id === card.id ? { ...c, column: to } : c)),
    );
  return (
    <>
      <input aria-label="Outside" />
      <button tabIndex={0} type="button" onClick={() => move(cards[0]!, 'done')}>
        Move first from outside
      </button>
      <ErpBoard
        label="Tasks"
        columns={COLUMNS}
        items={cards}
        itemKey={(card) => card.id}
        columnOf={(card) => card.column}
        onMove={move}
        renderCard={(card) => (
          <>
            <a href={`#${card.id}`}>{`Open ${card.id}`}</a>
            {card.column === 'todo' && (
              <button tabIndex={0} type="button" onClick={() => move(card, 'done')}>
                {`Finish ${card.id}`}
              </button>
            )}
          </>
        )}
      />
    </>
  );
}

describe('ErpBoard focus', () => {
  const cards: readonly Card[] = [
    { id: 'a', column: 'todo' },
    { id: 'b', column: 'todo' },
  ];

  it('follows a card moved with its Move-to menu to its new column', () => {
    render(<Board initial={cards} />);
    const card = screen.getByRole('link', { name: 'Open a' }).closest('li')!;
    const select = within(card).getByRole('combobox', { name: 'Move to another stage' });
    fireEvent.change(select, { target: { value: 'done' } });
    const commit = within(card).getByRole('button', { name: 'Move' });
    commit.focus();
    fireEvent.click(commit);
    const done = screen.getByRole('listitem', { name: 'Done: 1' });
    expect(document.activeElement).toBe(within(done).getByRole('link', { name: 'Open a' }));
  });

  it('moves a card only once Move commits the stage the menu picked', () => {
    render(<Board initial={cards} />);
    const card = screen.getByRole('link', { name: 'Open a' }).closest('li')!;
    const commit = within(card).getByRole('button', { name: 'Move' });
    expect(commit.hasAttribute('disabled')).toBe(true);
    fireEvent.change(within(card).getByRole('combobox', { name: 'Move to another stage' }), {
      target: { value: 'done' },
    });
    expect(screen.getByRole('listitem', { name: 'Done: 0' })).toBeTruthy();
    expect(commit.hasAttribute('disabled')).toBe(false);
    fireEvent.click(commit);
    expect(screen.getByRole('listitem', { name: 'Done: 1' })).toBeTruthy();
  });

  it('leaves focus on the page after a click outside the board (Safari: no focus on click)', () => {
    render(<Board initial={cards} />);
    const link = screen.getByRole('link', { name: 'Open a' });
    link.focus();
    const outside = screen.getByRole('button', { name: 'Move first from outside' });
    fireEvent.pointerDown(outside);
    link.blur();
    fireEvent.click(outside);
    expect(screen.getByRole('listitem', { name: 'Done: 1' })).toBeTruthy();
    expect(document.activeElement).toBe(document.body);
  });

  it('still follows a card after a pointer press inside it', () => {
    render(<Board initial={cards} />);
    const finish = screen.getByRole('button', { name: 'Finish b' });
    finish.focus();
    fireEvent.pointerDown(finish);
    fireEvent.click(finish);
    expect(document.activeElement).toBe(screen.getByRole('link', { name: 'Open b' }));
  });

  it('follows a card its own button moved', () => {
    render(<Board initial={cards} />);
    const finish = screen.getByRole('button', { name: 'Finish b' });
    finish.focus();
    fireEvent.click(finish);
    const link = screen.getByRole('link', { name: 'Open b' });
    expect(document.activeElement).toBe(link);
    expect(link.closest('[data-card-column]')?.getAttribute('data-card-column')).toBe('done');
  });

  it('moves to the next card of the old column when the card leaves the board', () => {
    render(<Board initial={cards} drop />);
    const finish = screen.getByRole('button', { name: 'Finish a' });
    finish.focus();
    fireEvent.click(finish);
    expect(screen.queryByRole('link', { name: 'Open a' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('link', { name: 'Open b' }));
  });

  it('lands on the old column when its last card leaves the board', () => {
    render(<Board initial={[{ id: 'a', column: 'todo' }]} drop />);
    const finish = screen.getByRole('button', { name: 'Finish a' });
    finish.focus();
    fireEvent.click(finish);
    expect(document.activeElement).toBe(screen.getByRole('listitem', { name: 'To do: 0' }));
  });

  it('leaves focus alone when it is elsewhere', () => {
    render(<Board initial={cards} />);
    screen.getByRole('button', { name: 'Finish a' }).focus();
    const outside = screen.getByRole('button', { name: 'Move first from outside' });
    outside.focus();
    fireEvent.click(outside);
    expect(screen.getByRole('listitem', { name: 'Done: 1' })).toBeTruthy();
    expect(document.activeElement).toBe(outside);
  });

  it('keeps the Move-to menu off paper', () => {
    render(<Board initial={cards} />);
    const select = screen.getAllByRole('combobox', { name: 'Move to another stage' })[0]!;
    expect(select.closest('[data-print]')?.getAttribute('data-print')).toBe('hide');
    expect(select.closest('[data-print]')?.querySelector('button')?.textContent).toBe('Move');
  });
});

describe('ErpMenu', () => {
  it('returns focus to its trigger when an action closes it', () => {
    render(
      <ErpMenu label="Download" icon={null} text="Download">
        {(close) => (
          <button tabIndex={0} type="button" onClick={close}>
            PDF
          </button>
        )}
      </ErpMenu>,
    );
    const trigger = screen.getByRole('button', { name: 'Download' });
    fireEvent.click(trigger);
    const pdf = screen.getByRole('button', { name: 'PDF' });
    pdf.focus();
    fireEvent.click(pdf);
    expect(screen.queryByRole('button', { name: 'PDF' })).toBeNull();
    expect(document.activeElement).toBe(trigger);
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
  });

  it('leaves focus an action moved elsewhere', () => {
    render(
      <>
        <input aria-label="Name" />
        <ErpMenu label="Rename" icon={null} text="Rename">
          {(close) => (
            <button
              tabIndex={0}
              type="button"
              onClick={() => {
                screen.getByRole('textbox', { name: 'Name' }).focus();
                close();
              }}
            >
              Edit name
            </button>
          )}
        </ErpMenu>
      </>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Rename' }));
    fireEvent.click(screen.getByRole('button', { name: 'Edit name' }));
    expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Name' }));
  });
});

describe('ErpSection options', () => {
  it('stacks its body', () => {
    render(
      <MemoryRouter>
        <ErpSection title="Deductions" stack="tight">
          <p>Tax</p>
        </ErpSection>
        <ErpSection title="Earnings" stack>
          <p>Salary</p>
        </ErpSection>
      </MemoryRouter>,
    );
    const tight = screen.getByText('Tax').closest('.erp-section__body')!;
    expect(tight.className).toContain('erp-stack erp-stack--tight');
    const loose = screen.getByText('Salary').closest('.erp-section__body')!;
    expect(loose.className).toContain('erp-stack');
    expect(loose.className).not.toContain('erp-stack--tight');
  });

  it('focuses a section heading by its anchor', () => {
    render(
      <MemoryRouter>
        <ErpSection title="Pending commissions" domId="pending">
          <p>Body</p>
        </ErpSection>
        <ErpSection title="History" domId="history" collapsible={false}>
          <p>Body</p>
        </ErpSection>
      </MemoryRouter>,
    );
    expect(focusSectionHeading('pending')).toBe(true);
    expect(document.activeElement).toBe(
      screen.getByRole('button', { name: 'Pending commissions' }),
    );
    expect(focusSectionHeading('history')).toBe(true);
    expect(document.activeElement).toBe(screen.getByRole('heading', { name: 'History' }));
    expect(focusSectionHeading('missing')).toBe(false);
  });

  it('names a section the way it remembers its fold', () => {
    expect(sectionIdFrom('  Open invoices ')).toBe('open-invoices');
    expect(sectionIdFrom('Tax & duties')).toBe('tax-duties');
    expect(sectionIdFrom('!!')).toBe('section');
  });
});

describe('SplitView print', () => {
  it('keeps a screen-only inspector off paper when asked', () => {
    render(
      <MemoryRouter>
        <SplitView inspectorTitle="Check a balance" inspector={<p>Lookup</p>} inspectorPrint="hide">
          <p>Cards</p>
        </SplitView>
      </MemoryRouter>,
    );
    expect(
      screen.getByRole('complementary', { name: 'Check a balance' }).getAttribute('data-print'),
    ).toBe('hide');
  });

  it('prints the inspector by default', () => {
    render(
      <MemoryRouter>
        <SplitView inspectorTitle="Details" inspector={<p>Facts</p>}>
          <p>Main</p>
        </SplitView>
      </MemoryRouter>,
    );
    expect(screen.getByRole('complementary', { name: 'Details' }).hasAttribute('data-print')).toBe(
      false,
    );
  });
});

describe('StatTile', () => {
  it('takes an element as its value and hint, and still names its link', () => {
    render(
      <MemoryRouter>
        <dl>
          <StatTile
            label="Last active"
            value={<time dateTime="2026-11-18">Nov 18, 2026</time>}
            hint={<span>from the web app</span>}
            to="/erp/access/members/1"
          />
          <StatTile label="Members" value="12" to="/erp/access/members" />
        </dl>
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: 'Last active Nov 18, 2026' })).toBeTruthy();
    expect(screen.getByText('from the web app')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Members: 12' })).toBeTruthy();
  });
});

describe('StatTile change', () => {
  it('shows the hint, not a change chip, when the change is not a number', () => {
    render(
      <MemoryRouter>
        <dl>
          <StatTile label="Revenue" value="12" change={Number.NaN} hint="No earlier period" />
          <StatTile label="Orders" value="3" change={-4} hint="hidden by the chip" />
        </dl>
      </MemoryRouter>,
    );
    expect(screen.getByText('No earlier period')).toBeTruthy();
    expect(screen.getAllByText('Down')).toHaveLength(1);
    expect(screen.queryByText('hidden by the chip')).toBeNull();
  });
});

describe('sheet hue', () => {
  it('sets the screen hue on a portalled sheet, so var(--eh) resolves inside it', () => {
    render(
      <MemoryRouter>
        <ModuleScreenScope
          screen={{
            moduleId: 'catalog',
            moduleTitle: 'Catalog',
            category: 'Operations',
            icon: FileTextIcon,
            hue: 'sky',
            path: '/erp/catalog',
            modulePath: '/erp/catalog',
          }}
        >
          <Sheet open title="Bulk edit" onClose={() => undefined}>
            <p>Fields</p>
          </Sheet>
        </ModuleScreenScope>
      </MemoryRouter>,
    );
    const dialog = screen.getByRole('dialog', { name: 'Bulk edit' });
    expect(dialog.closest('[data-erp-hue]')?.getAttribute('data-erp-hue')).toBe('sky');
  });
});

describe('ErpBoard stage distribution and collapsible columns', () => {
  afterEach(() => {
    localStorage.removeItem('lb:board-fold:deals-pipeline');
  });

  it('renders stage distribution SVG and persists folded columns', () => {
    const columns = [
      { id: 'lead', title: 'Lead', tone: 'accent' as const },
      { id: 'won', title: 'Won', tone: 'good' as const },
    ];
    const items = [
      { id: '1', stage: 'lead', name: 'Acme' },
      { id: '2', stage: 'won', name: 'Beta' },
    ];
    const board = (
      <ErpBoard
        label="Deals pipeline"
        columns={columns}
        items={items}
        itemKey={(item) => item.id}
        columnOf={(item) => item.stage}
        renderCard={(item) => <span>{item.name}</span>}
      />
    );
    const first = render(board);
    expect(screen.getByTitle('Deals pipeline stage distribution')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Collapse Lead column' }));
    expect(screen.queryByText('Acme')).toBeNull();
    expect(
      screen.getByRole('button', { name: 'Expand Lead column' }).getAttribute('aria-expanded'),
    ).toBe('false');
    expect(localStorage.getItem('lb:board-fold:deals-pipeline')).toBe('["lead"]');

    first.unmount();
    render(board);
    expect(screen.queryByText('Acme')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Expand Lead column' }));
    expect(screen.getByText('Acme')).toBeTruthy();
  });
});
