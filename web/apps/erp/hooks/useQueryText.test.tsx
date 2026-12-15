/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate, useNavigationType } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, expectTypeOf, it, vi } from 'vitest';
import { useQueryParam, useQueryText } from './useQueryParam';

afterEach(cleanup);

const text = (id: string) => screen.getByTestId(id).textContent;

let go: ReturnType<typeof useNavigate> = () => undefined;

function Where() {
  const location = useLocation();
  go = useNavigate();
  return (
    <p>
      <span data-testid="search">{location.search}</span>
      <span data-testid="nav">{useNavigationType()}</span>
    </p>
  );
}

describe('useQueryParam options', () => {
  it('reads a "" fallback as any string, without a type argument', () => {
    let setQ: (next: string | null) => void = () => undefined;
    function Probe() {
      const [q, set] = useQueryParam('q', '');
      expectTypeOf(q).toEqualTypeOf<string>();
      setQ = set;
      return <span data-testid="q">{q}</span>;
    }
    render(
      <MemoryRouter initialEntries={['/erp/items']}>
        <Probe />
        <Where />
      </MemoryRouter>,
    );
    act(() => setQ('acme'));
    expect(text('q')).toBe('acme');
    expect(text('search')).toBe('?q=acme');
  });

  it('keeps an intentionally empty value apart from the fallback', () => {
    let setFrom: (next: string | null) => void = () => undefined;
    function Probe() {
      const [from, set] = useQueryParam<string>('from', '2026-01-01', { keepEmpty: true });
      setFrom = set;
      return <span data-testid="from">{JSON.stringify(from)}</span>;
    }
    render(
      <MemoryRouter initialEntries={['/erp/trial-balance?from=']}>
        <Probe />
        <Where />
      </MemoryRouter>,
    );
    expect(text('from')).toBe('""');
    act(() => setFrom(null));
    expect(text('from')).toBe('"2026-01-01"');
    expect(text('search')).toBe('');
    act(() => setFrom(''));
    expect(text('from')).toBe('""');
    expect(text('search')).toBe('?from=');
    act(() => setFrom('2026-01-01'));
    expect(text('search')).toBe('');
  });

  it('still reads an empty value as the fallback by default', () => {
    function Probe() {
      const [tab] = useQueryParam('tab', 'open');
      return <span data-testid="tab">{tab}</span>;
    }
    render(
      <MemoryRouter initialEntries={['/erp/invoices?tab=']}>
        <Probe />
      </MemoryRouter>,
    );
    expect(text('tab')).toBe('open');
  });

  it('writes a pinned value even when it equals the fallback', () => {
    let setTo: (next: string | null) => void = () => undefined;
    function Probe() {
      const [to, set] = useQueryParam<string>('to', '2026-12-02', { pin: true });
      setTo = set;
      return <span data-testid="to">{to}</span>;
    }
    render(
      <MemoryRouter initialEntries={['/erp/trial-balance?to=2026-11-30']}>
        <Probe />
        <Where />
      </MemoryRouter>,
    );
    act(() => setTo('2026-12-02'));
    expect(text('to')).toBe('2026-12-02');
    expect(text('search')).toBe('?to=2026-12-02');
    act(() => setTo(null));
    expect(text('search')).toBe('');
    expect(text('to')).toBe('2026-12-02');
  });

  it('drops the params a write resets, in the same write', () => {
    let setTab: (next: string | null, how?: { readonly resets?: readonly string[] }) => void = () =>
      undefined;
    function Probe() {
      setTab = useQueryParam<string>('tab', 'open')[1];
      return null;
    }
    render(
      <MemoryRouter initialEntries={['/erp/invoices?tab=open&page=3&q=acme&sort=-total']}>
        <Probe />
        <Where />
      </MemoryRouter>,
    );
    act(() => setTab('paid', { resets: ['page', 'sort', 'tab'] }));
    expect(text('search')).toBe('?tab=paid&q=acme');
    expect(text('nav')).toBe('REPLACE');
  });

  it('adds one history entry when several setters push in one event', () => {
    let setWeek: (next: string | null, how?: { readonly push?: boolean }) => void = () => undefined;
    let setQ: (next: string | null, how?: { readonly push?: boolean }) => void = () => undefined;
    function Probe() {
      setWeek = useQueryParam<string>('week', 'all', { keepEmpty: true })[1];
      setQ = useQueryParam('q', '')[1];
      return null;
    }
    render(
      <MemoryRouter initialEntries={['/erp/approvals?week=2026-W48&q=ana']}>
        <Probe />
        <Where />
      </MemoryRouter>,
    );
    act(() => {
      setWeek('', { push: true });
      setQ(null, { push: true });
    });
    expect(text('search')).toBe('?week=');
    expect(text('nav')).toBe('REPLACE');
    act(() => {
      void go(-1);
    });
    expect(text('search')).toBe('?week=2026-W48&q=ana');
  });
});

/** Types the way a browser does: each key edits the box's current DOM value. */
function typeInto(input: HTMLInputElement, keys: string) {
  const setValue = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set;
  for (const key of keys) {
    setValue?.call(input, input.value + key);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  }
}

let setText: (next: string) => void = () => undefined;

let textResets: readonly string[] | undefined;

function SearchBox() {
  const [value, set, applied] = useQueryText('q', { resets: textResets });
  setText = set;
  return (
    <>
      <input aria-label="Search" value={value} onChange={(event) => set(event.target.value)} />
      <span data-testid="applied">{applied}</span>
    </>
  );
}

function renderBox(entry: string) {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <SearchBox />
      <Where />
    </MemoryRouter>,
  );
  return screen.getByLabelText<HTMLInputElement>('Search');
}

describe('useQueryText', () => {
  beforeEach(() => {
    textResets = undefined;
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('drops the params it resets once the text lands, not on the first key', () => {
    textResets = ['page'];
    const input = renderBox('/erp/items?page=3&view=board');
    act(() => typeInto(input, 'acme'));
    expect(text('search')).toBe('?page=3&view=board');
    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(text('search')).toBe('?view=board&q=acme');
    expect(text('nav')).toBe('REPLACE');
  });

  it('drops the params it resets when cleared at once', () => {
    textResets = ['page'];
    renderBox('/erp/items?q=acme&page=2');
    act(() => setText(''));
    expect(text('search')).toBe('');
  });

  it('leaves other params alone without resets', () => {
    const input = renderBox('/erp/items?page=3');
    act(() => typeInto(input, 'acme'));
    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(text('search')).toBe('?page=3&q=acme');
  });

  it('keeps every keystroke and writes the URL once typing rests', () => {
    const input = renderBox('/erp/items?view=board');
    act(() => typeInto(input, 'acme'));
    expect(input.value).toBe('acme');
    expect(text('search')).toBe('?view=board');
    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(text('search')).toBe('?view=board&q=acme');
    expect(text('nav')).toBe('REPLACE');
    expect(text('applied')).toBe('acme');
    expect(input.value).toBe('acme');
  });

  it('keeps typing that continues while its own write lands', () => {
    const input = renderBox('/erp/items');
    act(() => typeInto(input, 'ac'));
    act(() => {
      vi.advanceTimersByTime(300);
      typeInto(input, 'me');
    });
    expect(text('applied')).toBe('ac');
    expect(input.value).toBe('acme');
    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(text('search')).toBe('?q=acme');
    expect(input.value).toBe('acme');
  });

  it('clears at once and drops a write still waiting', () => {
    const input = renderBox('/erp/items?q=acme');
    expect(input.value).toBe('acme');
    act(() => typeInto(input, 'x'));
    act(() => setText(''));
    expect(input.value).toBe('');
    expect(text('search')).toBe('');
    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(text('search')).toBe('');
  });

  it('takes a URL change from elsewhere and drops its own pending write', () => {
    const input = renderBox('/erp/items');
    act(() => typeInto(input, 'acm'));
    act(() => {
      void go('/erp/items?q=globex');
    });
    expect(input.value).toBe('globex');
    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(text('search')).toBe('?q=globex');
    act(() => {
      void go(-1);
    });
    expect(input.value).toBe('');
  });

  it('abandons a draft on Back even when both entries have the same search text', () => {
    textResets = ['page'];
    const input = renderBox('/erp/items?q=acme&page=2');
    act(() => {
      void go('/erp/items?q=acme&page=3');
    });
    act(() => typeInto(input, 'x'));
    expect(input.value).toBe('acmex');

    act(() => {
      void go(-1);
    });
    expect(input.value).toBe('acme');
    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(text('search')).toBe('?q=acme&page=2');
  });
});
