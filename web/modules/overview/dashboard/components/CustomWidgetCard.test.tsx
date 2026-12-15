/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { WidgetInstanceRecord } from '../lib/dashboardDesigner';
import { CustomWidgetCard } from './CustomWidgetCard';

afterEach(cleanup);

const WIDGET: WidgetInstanceRecord = {
  id: 'w-1',
  dashboard_key: 'main',
  widget_type_key: 'kpi-metric',
  title: 'Open invoices',
  config: { entity: 'Invoice', agg: 'count' },
  sort_order: 0,
  is_visible_default: true,
  source: 'custom',
};

function renderCard(props: { readonly quietError?: boolean; readonly resultError?: string }) {
  render(
    <CustomWidgetCard
      widget={WIDGET}
      result={props.resultError ? { error: props.resultError } : undefined}
      loading={false}
      error="Batch query failed"
      {...(props.quietError === undefined ? {} : { quietError: props.quietError })}
      onRetry={vi.fn()}
      period="30d"
      currency="USD"
    />,
  );
}

describe('CustomWidgetCard failures', () => {
  it('raises the batch failure as an alert by default', () => {
    renderCard({});
    expect(screen.getByRole('alert').textContent).toContain('Batch query failed');
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('shows a repeated batch failure as a polite status', () => {
    renderCard({ quietError: true });
    expect(screen.getByRole('status').textContent).toContain('Batch query failed');
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('still alerts for its own failed read', () => {
    renderCard({ quietError: true, resultError: 'Unknown field' });
    expect(screen.getByRole('alert').textContent).toContain('Unknown field');
  });
});

describe('CustomWidgetCard financial summary', () => {
  it('shows revenue first and the margins as percentages', () => {
    render(
      <CustomWidgetCard
        widget={{
          ...WIDGET,
          widget_type_key: 'financial-summary',
          title: 'Profit and loss',
          config: { report_type: 'profit_loss' },
        }}
        result={{
          data: {
            date_from: '2026-11-01',
            date_to: '2026-11-30',
            gross_margin: 40,
            gross_profit: 400,
            net_margin: 10,
            net_profit: 100,
            total_cogs: 600,
            total_expenses: 300,
            total_revenue: 1000,
          },
        }}
        loading={false}
        error={null}
        onRetry={vi.fn()}
        period="30d"
        currency="USD"
      />,
    );
    const terms = screen.getAllByRole('term').map((t) => t.textContent);
    expect(terms[0]).toBe('Revenue');
    expect(terms).not.toContain('Date from');
    const margin = screen.getByText('Gross margin').nextElementSibling;
    expect(margin?.textContent).toContain('%');
    expect(margin?.textContent).not.toContain('$');
  });
});
