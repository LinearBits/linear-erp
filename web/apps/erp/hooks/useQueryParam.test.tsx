/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigationType } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { useQueryParam } from './useQueryParam';

afterEach(cleanup);

type Setter<T> = (next: T | null, how?: { readonly push?: boolean | undefined }) => void;
let setTab: Setter<'open' | 'paid'> = () => undefined;
let setQ: Setter<string> = () => undefined;

function Probe() {
  const [tab, set] = useQueryParam('tab', 'open', { allowed: ['open', 'paid'] });
  setTab = set;
  setQ = useQueryParam<string>('q', '')[1];
  const location = useLocation();
  return (
    <p>
      <span data-testid="tab">{tab}</span>
      <span data-testid="search">{location.search}</span>
      <span data-testid="nav">{useNavigationType()}</span>
    </p>
  );
}

const text = (id: string) => screen.getByTestId(id).textContent;

describe('useQueryParam', () => {
  it('reads the param, falls back for unknown values, and keeps other params', () => {
    render(
      <MemoryRouter initialEntries={['/erp/invoices?tab=lost&q=acme']}>
        <Probe />
      </MemoryRouter>,
    );
    expect(text('tab')).toBe('open');
    act(() => setTab('paid'));
    expect(text('tab')).toBe('paid');
    expect(text('search')).toBe('?tab=paid&q=acme');
    expect(text('nav')).toBe('REPLACE');
  });

  it('drops the fallback from the URL and pushes only when asked', () => {
    render(
      <MemoryRouter initialEntries={['/erp/invoices?tab=paid']}>
        <Probe />
      </MemoryRouter>,
    );
    act(() => setTab('open', { push: true }));
    expect(text('search')).toBe('');
    expect(text('nav')).toBe('PUSH');
    act(() => setTab('paid'));
    act(() => setTab(null));
    expect(text('tab')).toBe('open');
    expect(text('search')).toBe('');
  });

  it('builds a late setter on the URL as it is now, not as it was when captured', () => {
    render(
      <MemoryRouter initialEntries={['/erp/invoices']}>
        <Probe />
      </MemoryRouter>,
    );
    const debouncedSetQ = setQ;
    act(() => setTab('paid'));
    act(() => debouncedSetQ('acme'));
    expect(text('search')).toBe('?tab=paid&q=acme');
    expect(text('tab')).toBe('paid');
  });

  it('keeps every param when several setters run in one event', () => {
    render(
      <MemoryRouter initialEntries={['/erp/invoices?view=board']}>
        <Probe />
      </MemoryRouter>,
    );
    act(() => {
      setTab('paid');
      setQ('acme');
    });
    expect(text('search')).toBe('?view=board&tab=paid&q=acme');
    act(() => {
      setQ(null);
      setTab('open');
    });
    expect(text('search')).toBe('?view=board');
  });
});
