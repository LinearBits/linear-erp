/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ListPager } from './ListPager';

afterEach(cleanup);

describe('ListPager', () => {
  it('stays hidden while everything fits on the first page', () => {
    render(<ListPager page={1} total={25} size={25} label="Pages" onPageChange={vi.fn()} />);
    expect(screen.queryByRole('navigation', { name: 'Pages' })).toBeNull();
  });

  it('keeps a way back from a page past the end of the list', () => {
    const onPageChange = vi.fn();
    render(<ListPager page={2} total={25} size={25} label="Pages" onPageChange={onPageChange} />);
    const pager = screen.getByRole('navigation', { name: 'Pages' });
    expect(pager.getAttribute('data-print')).toBe('hide');
    fireEvent.click(screen.getByRole('button', { name: 'Previous page' }));
    expect(onPageChange).toHaveBeenCalledWith(1);
  });
});
