/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DownloadResultsButton } from './DownloadResultsButton';

afterEach(cleanup);

describe('DownloadResultsButton', () => {
  it('exports CSV on primary click and offers JSON and TSV in the format menu', () => {
    const onExport = vi.fn();
    render(<DownloadResultsButton title="Orders" onExport={onExport} />);

    fireEvent.click(screen.getByRole('button', { name: 'Export orders as CSV' }));
    expect(onExport).toHaveBeenLastCalledWith('csv');

    fireEvent.click(screen.getByRole('button', { name: 'More export formats for orders' }));
    fireEvent.click(screen.getByRole('menuitem', { name: /Excel/i }));
    expect(onExport).toHaveBeenLastCalledWith('xlsx');

    fireEvent.click(screen.getByRole('button', { name: 'More export formats for orders' }));
    fireEvent.click(screen.getByRole('menuitem', { name: /JSON/i }));
    expect(onExport).toHaveBeenLastCalledWith('json');

    fireEvent.click(screen.getByRole('button', { name: 'More export formats for orders' }));
    fireEvent.click(screen.getByRole('menuitem', { name: /TSV/i }));
    expect(onExport).toHaveBeenLastCalledWith('tsv');

    const trigger = screen.getByRole('button', { name: 'More export formats for orders' });
    fireEvent.click(trigger);
    const menu = screen.getByRole('menu', { name: 'Export format' });
    expect(document.activeElement?.textContent).toContain('CSV');
    fireEvent.keyDown(menu, { key: 'ArrowDown' });
    expect(document.activeElement?.textContent).toContain('Excel');
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(screen.queryByRole('menu')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });
});
