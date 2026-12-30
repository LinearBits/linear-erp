// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import ApiReferencePage from './ApiReferencePage';

vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => false }));

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{location.search}</output>;
}

function renderAt(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/erp/knowledge/api${search}`]}>
      <ApiReferencePage />
      <Where />
    </MemoryRouter>,
  );
}

const where = () => screen.getByRole('status', { name: 'Location' }).textContent;

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('ApiReferencePage', () => {
  it('copies a documented endpoint and a list example for the selected entity', async () => {
    const copy = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    renderAt('?entity=invoice');
    fireEvent.click(screen.getByRole('button', { name: 'Copy GET /api/v1/entities/invoice/' }));
    await waitFor(() => expect(copy).toHaveBeenCalledWith('/api/v1/entities/invoice/'));
    fireEvent.click(screen.getByRole('button', { name: 'Copy cURL example' }));
    expect(copy).toHaveBeenLastCalledWith(
      expect.stringContaining('/api/v1/entities/invoice/filter'),
    );
    expect(screen.queryByRole('link', { name: 'Manage API keys' })).toBeNull();
  });

  it('hides writes for read-only entities and recovers from an incompatible HTTP verb', () => {
    renderAt('?entity=auditlog&method=DELETE');
    expect(screen.getByText('No DELETE routes for auditlog')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all methods' }));
    expect(screen.getByText('/api/v1/entities/auditlog/filter')).toBeTruthy();
    expect(screen.queryByText('/api/v1/entities/auditlog/bulk-create')).toBeNull();
    expect(where()).toBe('?entity=auditlog');
  });

  it('supports pasted function paths and read-only filtering', () => {
    renderAt('?tab=functions&q=POST%20%2Fapi%2Fv1%2Ffunctions%2FgetReturnMetrics');
    expect(screen.getByText('getReturnMetrics')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: /Read-only functions/ }));
    expect(where()).toContain('access=read');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a function' }), {
      target: { value: 'confirmBooking' },
    });
    expect(screen.getByText('No function matches “confirmBooking”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('?tab=functions');
  });

  it('combines endpoint search with the HTTP method and clears stale filters when switching tabs', () => {
    renderAt('?tab=all&q=entities%20schema&method=GET');
    expect(screen.getByText('/api/v1/entities/{entityName}/schema')).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'HTTP method' }), {
      target: { value: 'POST' },
    });
    expect(screen.getByText('No endpoint matches “entities schema”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Functions' }));
    expect(screen.getByRole('list', { name: 'Business functions' })).toBeTruthy();
    expect(where()).toBe('?tab=functions');
  });

  it('shows the record routes for the entity in the URL', () => {
    renderAt();
    expect(screen.getByRole('list', { name: 'Routes for customer' })).toBeTruthy();

    fireEvent.change(screen.getByRole('combobox', { name: 'Entity' }), {
      target: { value: 'invoice' },
    });
    expect(screen.getByRole('list', { name: 'Routes for invoice' })).toBeTruthy();
    expect(where()).toBe('?entity=invoice');
  });

  it('keeps the tab and search in the URL, and clears a search that matches nothing', () => {
    renderAt('?tab=functions&q=nothing-like-this');
    expect(screen.getByText('No function matches “nothing-like-this”')).toBeTruthy();
    expect(screen.getByText('Try part of the name, like invoice or stock.')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }));
    expect(screen.getByRole('list', { name: 'Business functions' })).toBeTruthy();
    expect(where()).toBe('?tab=functions');
  });

  it('names the endpoint search that matches nothing', () => {
    renderAt('?tab=all&q=nothing-like-this');
    expect(screen.getByText('No endpoint matches “nothing-like-this”')).toBeTruthy();
    expect(screen.getByText('Try a path segment, like bulk or invoices.')).toBeTruthy();
  });

  it('filters the functions as you type and keeps the search in the URL', async () => {
    renderAt('?tab=functions');
    const search = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Find a function' });
    fireEvent.change(search, { target: { value: 'nothing-like-this' } });
    expect(search.value).toBe('nothing-like-this');
    expect(await screen.findByText('No function matches “nothing-like-this”')).toBeTruthy();
    await waitFor(() => expect(where()).toBe('?tab=functions&q=nothing-like-this'));
  });
});
