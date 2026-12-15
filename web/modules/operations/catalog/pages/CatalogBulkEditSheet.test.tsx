/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ call: vi.fn() }));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));

import { CatalogBulkEditSheet } from './CatalogBulkEditSheet';

const PRODUCTS = [
  { id: 'p1', name: 'Linen shirt' },
  { id: 'p2', name: 'Wool scarf' },
];

function openSheet(onClose = vi.fn()) {
  render(
    <CatalogBulkEditSheet
      products={PRODUCTS}
      categories={[{ id: 'c1', name: 'Shirts' }]}
      onClose={onClose}
      onUpdated={vi.fn()}
    />,
  );
  return onClose;
}

const tax = () => screen.getByRole('spinbutton', { name: 'Tax rate (%)' });

afterEach(() => {
  cleanup();
  mocks.call.mockReset();
});

describe('CatalogBulkEditSheet', () => {
  it('puts an impossible tax rate on its field and focuses it instead of saving', () => {
    openSheet();
    fireEvent.change(tax(), { target: { value: '150' } });
    fireEvent.click(screen.getByRole('button', { name: 'Update 2 products' }));
    expect(tax().getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(tax());
    expect(screen.getByText('Enter a rate from 0 to 100, or leave it blank.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('asks before dropping changes, and closes at once when nothing changed', () => {
    const onClose = openSheet();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('checkbox', { name: 'Wool scarf' }));
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});
