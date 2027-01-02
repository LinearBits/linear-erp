// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { renderToStaticMarkup } from 'react-dom/server';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { StatTile } from './StatParts';

afterEach(cleanup);

describe('StatTile', () => {
  it('caps fitted amounts at the same size as formatted figures', () => {
    const amount = renderToStaticMarkup(
      <StatTile label="Sales" value="$12,345,678.90" hue="blue" />,
    );
    expect(amount).toMatch(
      /font-size:clamp\(0\.9375rem, calc\(100cqi \/ [\d.]+\), var\(--erp-widget-value-size\)\)/,
    );
    const formatted = renderToStaticMarkup(<StatTile label="Orders" value={<span>40</span>} />);
    expect(formatted).toContain('erp-widget-value');
  });

  it('keeps each drilldown in its own definition with the full amount in its accessible name', () => {
    render(
      <MemoryRouter>
        <dl>
          <StatTile label="Outstanding" value="$12,345,678.90" to="/receivables" />
          <StatTile label="Past due" value={<span>$45</span>} to="/aging" />
        </dl>
      </MemoryRouter>,
    );
    const link = screen.getByRole('link', { name: 'Outstanding: $12,345,678.90' });
    expect(link.getAttribute('href')).toBe('/receivables');
    expect(link.closest('dd')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Past due $45' }).getAttribute('href')).toBe('/aging');
  });

  it('announces a flat value as unchanged', () => {
    render(
      <dl>
        <StatTile label="Count" value="8" change={0} />
      </dl>,
    );
    expect(screen.getByText('Unchanged')).toBeTruthy();
    expect(screen.queryByText('Up')).toBeNull();
  });
});
