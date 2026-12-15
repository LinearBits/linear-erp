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

afterEach(cleanup);

describe('ApiReferencePage', () => {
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
