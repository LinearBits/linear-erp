/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { GridFooter } from './GridFooter';

afterEach(cleanup);

describe('GridFooter', () => {
  it('shows range count, selection count, reset filters, and page-size selector', () => {
    const onResetFilters = vi.fn();
    const onPageSizeChange = vi.fn();
    render(
      <GridFooter
        shownCount={25}
        total={60}
        selectedCount={3}
        isFiltered
        onResetFilters={onResetFilters}
        page={0}
        pageSize={25}
        pageSizes={[25, 50, 100]}
        pageCount={3}
        label="Orders"
        onPageSizeChange={onPageSizeChange}
        onPageChange={() => undefined}
      />,
    );

    expect(screen.getByTestId('grid-footer').textContent).toContain('Showing 1–25 of 60 rows');
    expect(screen.getByText('3 selected')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Reset filters' }));
    expect(onResetFilters).toHaveBeenCalledOnce();

    fireEvent.change(screen.getByRole('combobox', { name: 'Rows per page' }), {
      target: { value: '50' },
    });
    expect(onPageSizeChange).toHaveBeenCalledWith(50);
  });
});
