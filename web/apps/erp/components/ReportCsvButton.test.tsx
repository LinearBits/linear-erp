/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ReportCsvButton } from './ReportCsvButton';

const saveBlob = vi.hoisted(() => vi.fn<(blob: Blob, fileName: string) => void>());
const push = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/attachments', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  saveBlob,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  useToast: () => ({ push }),
}));

const header = ['Name', 'Total', 'Total'];
const data = [
  ['=SUM(1,2)', -9, null],
  ['عمر', 0, 3],
];
const rows = vi.fn(() => data);
const report = { title: 'Sales', header, rows, fileName: 'sales.csv' };
const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }));
const more = () => click('More formats for Sales');

beforeEach(() => vi.clearAllMocks());
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('Report exports', () => {
  it('reads the rows on click and retains the CSV name and UTF-8 BOM', async () => {
    render(<ReportCsvButton {...report} />);
    expect(rows).not.toHaveBeenCalled();
    click('Download Sales as CSV');
    expect(rows).toHaveBeenCalledTimes(1);
    const [file, name] = saveBlob.mock.calls[0]!;
    expect(name).toBe('sales.csv');
    expect(file.type).toBe('text/csv;charset=utf-8');
    expect(new Uint8Array(await file.arrayBuffer()).slice(0, 3)).toEqual(
      new Uint8Array([239, 187, 191]),
    );
  });

  it('downloads formula-safe tab-separated cells and restores focus', async () => {
    render(<ReportCsvButton {...report} />);
    more();
    expect(rows).not.toHaveBeenCalled();
    click('Download TSV');
    expect(document.activeElement).toBe(
      screen.getByRole('button', { name: 'More formats for Sales' }),
    );
    const [file, name] = saveBlob.mock.calls[0]!;
    expect(name).toBe('sales.tsv');
    expect(await file.text()).toContain("Name\tTotal\tTotal\r\n'=SUM(1,2)\t-9\t\r\nعمر\t0\t3");
  });

  it('keeps duplicate headings and numeric values in JSON', async () => {
    render(<ReportCsvButton {...report} />);
    more();
    click('Download JSON');
    const [file, name] = saveBlob.mock.calls[0]!;
    expect(name).toBe('sales.json');
    expect(JSON.parse(await file.text())).toEqual({ header, rows: data });
  });

  it('copies a spreadsheet-ready table without creating a file', async () => {
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    render(<ReportCsvButton {...report} />);
    more();
    click('Copy for spreadsheet');
    expect(write).toHaveBeenCalledWith("Name\tTotal\tTotal\r\n'=SUM(1,2)\t-9\t\r\nعمر\t0\t3");
    await waitFor(() =>
      expect(push).toHaveBeenCalledWith('Copied report for spreadsheet.', 'success'),
    );
    expect(saveBlob).not.toHaveBeenCalled();
  });

  it('shows an error when the browser rejects a download', () => {
    saveBlob.mockImplementationOnce(() => {
      throw new Error('Download unavailable');
    });
    render(<ReportCsvButton {...report} />);
    click('Download Sales as CSV');
    expect(push).toHaveBeenCalledWith('Could not download the report.', 'error');
  });

  it('keeps fixed-format files and disabled exports CSV-only', () => {
    const { rerender } = render(<ReportCsvButton {...report} csvOnly />);
    expect(screen.getAllByRole('button')).toHaveLength(1);
    rerender(<ReportCsvButton {...report} disabled />);
    expect(screen.getAllByRole('button')).toHaveLength(1);
    expect(screen.getByRole('button').hasAttribute('disabled')).toBe(true);
  });
});
