/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { EmptyValue, JsonFormatter, NullValue } from './JsonFormatter';

afterEach(cleanup);

describe('JsonFormatter', () => {
  it('renders collapsible JSON tree with syntax tokens, null/empty indicators, and collapse toggle', () => {
    render(
      <JsonFormatter
        value={{
          customer: 'Acme',
          emptyNote: '',
          deletedAt: null,
          total: 42,
          active: true,
          tags: ['vip', 'cairo'],
        }}
      />,
    );

    expect(screen.getByTestId('json-formatter')).toBeTruthy();
    expect(screen.getByText('"Acme"')).toBeTruthy();
    expect(screen.getByLabelText('Null value')).toBeTruthy();
    expect(screen.getByLabelText('Empty string')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Copy JSON' })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Collapse' }));
    expect(screen.getByText('[… 2]')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Expand' }));
    expect(screen.getByText('"vip"')).toBeTruthy();
  });

  it('renders standalone NullValue and EmptyValue helpers', () => {
    render(
      <div>
        <NullValue />
        <EmptyValue />
      </div>,
    );
    expect(screen.getByText('null')).toBeTruthy();
    expect(screen.getByText('""')).toBeTruthy();
  });

  it('opens every level with one Expand', () => {
    render(<JsonFormatter value={{ a: { b: { c: { d: { e: 'deep' } } } } }} />);
    expect(screen.queryByText('"deep"')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Expand' }));
    expect(screen.getByText('"deep"')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Collapse' }));
    expect(screen.queryByText('"deep"')).toBeNull();
  });
});
