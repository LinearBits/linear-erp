/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import type { AdvisorFinding } from '../lib/advisors';
import { AdvisorCard, AdvisorRows } from './AdvisorCards';

const finding: AdvisorFinding = {
  id: 'overdue-invoices',
  severity: 'critical',
  area: 'Sales',
  title: 'Invoices past due',
  description: 'Customers owe on invoices past their due date.',
  count: 12,
  countLabel: '12',
  link: { label: 'Open invoices', to: '/erp/sales/invoices' },
  samples: [],
};

afterEach(cleanup);

describe('AdvisorRows', () => {
  it('keeps the dashboard rows to the severity and title', () => {
    render(
      <MemoryRouter>
        <AdvisorRows findings={[finding]} />
      </MemoryRouter>,
    );
    const link = screen.getByRole('link');
    expect(link.textContent).toBe('Critical:Invoices past due');
    expect(link.getAttribute('href')).toBe('/erp/sales/invoices');
  });

  it('adds the area and the count in the detailed list', () => {
    render(
      <MemoryRouter>
        <AdvisorRows findings={[finding]} detailed />
      </MemoryRouter>,
    );
    const list = screen.getByRole('list', { name: 'Findings' });
    const link = within(list).getByRole('link');
    expect(link.textContent).toContain('Sales');
    expect(link.textContent).toContain('12 affected');
  });
});

describe('AdvisorCard', () => {
  const withSamples: AdvisorFinding = {
    ...finding,
    samples: [{ id: 'inv-1', label: 'INV-1 · Acme', detail: '$40 · 3 days late', to: '/x' }],
  };

  it('lists the example records unless they are switched off', () => {
    const { rerender } = render(
      <MemoryRouter>
        <AdvisorCard finding={withSamples} />
      </MemoryRouter>,
    );
    const card = screen.getByRole('article', { name: 'Critical: Invoices past due' });
    expect(within(card).getByRole('list', { name: 'Examples' })).toBeTruthy();
    expect(within(card).getByText('12').textContent).toBe('12 affected');

    rerender(
      <MemoryRouter>
        <AdvisorCard finding={withSamples} examples={false} />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('list', { name: 'Examples' })).toBeNull();
  });
});
