/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { buildSheetPagination, EditPaginationBar } from './EditPaginationBar';

afterEach(cleanup);

describe('EditPaginationBar', () => {
  it('steps via buttons and Alt+Arrow keys while respecting list bounds', () => {
    const onPrev = vi.fn();
    const onNext = vi.fn();
    render(<EditPaginationBar currentIndex={1} total={3} onPrev={onPrev} onNext={onNext} />);
    expect(screen.getByText('2 / 3')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Previous record' }));
    fireEvent.click(screen.getByRole('button', { name: 'Next record' }));
    expect(onPrev).toHaveBeenCalledTimes(1);
    expect(onNext).toHaveBeenCalledTimes(1);

    fireEvent.keyDown(window, { key: 'ArrowLeft', altKey: true });
    fireEvent.keyDown(window, { key: 'ArrowRight', altKey: true });
    expect(onPrev).toHaveBeenCalledTimes(2);
    expect(onNext).toHaveBeenCalledTimes(2);
  });

  it('derives sheet pagination from loaded list rows', () => {
    const onStep = vi.fn();
    const rows = [{ id: 'a' }, { id: 'b' }, { id: 'c' }];
    const pag = buildSheetPagination(rows, { id: 'b' }, onStep);
    expect(pag?.currentIndex).toBe(1);
    expect(pag?.total).toBe(3);
    pag?.onNext();
    expect(onStep).toHaveBeenCalledWith({ id: 'c' });
  });
});
