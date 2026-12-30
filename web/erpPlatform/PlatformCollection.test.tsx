// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PlatformCollection } from './PlatformCollection';

afterEach(cleanup);

const rows = Array.from({ length: 120 }, (_, index) => ({
  name: `Café ${index + 1}`,
  city: index % 2 ? 'North' : 'South',
}));

function collection(count: number) {
  return (
    <PlatformCollection
      title="Tenants"
      label="tenants"
      empty="No tenants"
      read={{
        data: rows.slice(0, count),
        loading: false,
        error: null,
        errorStatus: null,
        reload: vi.fn(),
      }}
      terms={(row) => [row.name, row.city]}
    >
      {(visible) => visible.map((row) => <p key={row.name}>{row.name}</p>)}
    </PlatformCollection>
  );
}

describe('PlatformCollection', () => {
  it('matches every word across fields without requiring accents', () => {
    render(collection(3));
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'north cafe' } });
    expect(screen.getByText('Café 2')).toBeTruthy();
    expect(screen.queryByText('Café 1')).toBeNull();
  });

  it('keeps the visible results on resize and forgets a page lost during refresh', () => {
    const view = render(collection(120));
    fireEvent.change(screen.getByRole('combobox', { name: 'Go to page of tenants' }), {
      target: { value: '3' },
    });
    expect(screen.getByText('Café 76')).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Rows per page for tenants' }), {
      target: { value: '50' },
    });
    expect(screen.getByText('Café 51')).toBeTruthy();
    expect(screen.getByText('Café 76')).toBeTruthy();
    view.rerender(collection(10));
    view.rerender(collection(120));
    expect(screen.getByText('Café 1')).toBeTruthy();
  });
});
