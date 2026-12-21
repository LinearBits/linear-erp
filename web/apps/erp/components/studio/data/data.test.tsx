/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { FileTextIcon } from 'lucide-react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CollapsibleDetailSection, DetailSectionHeader } from './CollapsibleDetailSection';
import { FilterPopover } from './FilterPopover';
import { LiveButton } from './LiveButton';
import { ResourceItem, ResourceList } from './ResourceList';
import { resolveColumnsForWidth, RowCarousel } from './RowCarousel';
import { SelectionListState } from './SelectionListState';
import { SortDropdown } from './SortDropdown';
import { TableRowNoResults } from './TableRowNoResults';

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe('studio/data components', () => {
  it('LiveButton toggles live mode and polls onRefresh while active', async () => {
    vi.useFakeTimers();
    const onToggle = vi.fn();
    const onRefresh = vi.fn().mockResolvedValue(undefined);
    const { rerender } = render(
      <LiveButton live={false} onToggle={onToggle} onRefresh={onRefresh} />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Live' }));
    expect(onToggle).toHaveBeenCalledWith(true);
    expect(onRefresh).not.toHaveBeenCalled();

    rerender(<LiveButton live onToggle={onToggle} onRefresh={onRefresh} intervalMs={2000} />);
    expect(onRefresh).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(2100);
    expect(onRefresh).toHaveBeenCalledTimes(2);
  });

  it('FilterPopover supports search, Only isolate, Clear, and Save', () => {
    const onSave = vi.fn();
    const options = [
      { id: 'paid', label: 'Paid' },
      { id: 'open', label: 'Open' },
      { id: 'void', label: 'Void' },
    ];
    render(
      <FilterPopover
        name="Status"
        options={options}
        activeOptions={['paid']}
        valueKey="id"
        labelKey="label"
        searchable
        onSaveFilters={onSave}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: /Status/i }));
    fireEvent.change(screen.getByPlaceholderText('Search options…'), { target: { value: 'open' } });
    fireEvent.click(screen.getByRole('button', { name: 'Only' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(onSave).toHaveBeenCalledWith(['open']);

    fireEvent.click(screen.getByRole('button', { name: /Status/i }));
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
    expect(onSave).toHaveBeenLastCalledWith([]);
  });

  it('SortDropdown selects column and direction', () => {
    const onChange = vi.fn();
    render(
      <SortDropdown
        options={[
          { value: 'total', label: 'Total' },
          { value: 'created_at', label: 'Created' },
        ]}
        value="created_at_desc"
        onChange={onChange}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: /Sorted by Created/i }));
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Ascending' }));
    expect(onChange).toHaveBeenCalledWith('created_at_asc');

    fireEvent.click(screen.getByRole('button', { name: /Sorted by Created/i }));
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Total' }));
    expect(onChange).toHaveBeenLastCalledWith('total_desc');
  });

  it('CollapsibleDetailSection toggles content and renders summary', () => {
    render(
      <CollapsibleDetailSection
        title="Audit metadata"
        icon={FileTextIcon}
        summary="4 keys"
        defaultOpen={false}
      >
        <p>Section details</p>
      </CollapsibleDetailSection>,
    );
    expect(screen.queryByText('Section details')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Audit metadata/i }));
    expect(screen.getByText('Section details')).toBeTruthy();

    render(<DetailSectionHeader title="Standalone" summary="OK" />);
    expect(screen.getByText('Standalone')).toBeTruthy();
  });

  it('TableRowNoResults renders search message and calls onReset', () => {
    const onReset = vi.fn();
    render(
      <table>
        <tbody>
          <TableRowNoResults colSpan={4} search="INV-999" onReset={onReset} />
        </tbody>
      </table>,
    );
    expect(screen.getByText(/INV-999/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Reset filters' }));
    expect(onReset).toHaveBeenCalledOnce();
  });

  it('ResourceList and ResourceItem open a row and its overflow menu', () => {
    const onOpen = vi.fn();
    const onArchive = vi.fn();
    render(
      <ResourceList>
        <ResourceItem
          onClick={onOpen}
          meta={<span>Active</span>}
          actions={[{ label: 'Archive', onClick: onArchive, destructive: true }]}
        >
          Warehouse A
        </ResourceItem>
      </ResourceList>,
    );

    fireEvent.click(screen.getByRole('button', { name: /Warehouse A/i }));
    expect(onOpen).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByRole('button', { name: 'More actions' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'Archive' }));
    expect(onArchive).toHaveBeenCalledOnce();
  });

  it('SelectionListState announces loading, error, and empty states', () => {
    const { rerender } = render(<SelectionListState isLoading skeletonVariant="multi-select" />);
    expect(screen.getByRole('status').textContent).toBe('Loading options');

    rerender(<SelectionListState isError errorLabel="Failed fetch" />);
    expect(screen.getByRole('alert').textContent).toBe('Failed fetch');

    rerender(<SelectionListState isEmpty emptyLabel="Nothing here" />);
    expect(screen.getByRole('status').textContent).toBe('Nothing here');
  });

  it('RowCarousel resolves responsive column counts and renders region', () => {
    expect(resolveColumnsForWidth({ width: 900, maxColumns: 4, minWidth: 250, gap: 16 })).toBe(3);
    expect(resolveColumnsForWidth({ width: 200, maxColumns: 4, minWidth: 250, gap: 16 })).toBe(1);
    render(
      <RowCarousel maxColumns={3} minWidth={200} ariaLabel="KPI deck">
        <div>Card 1</div>
        <div>Card 2</div>
      </RowCarousel>,
    );
    expect(screen.getByRole('region', { name: 'KPI deck' })).toBeTruthy();
  });
});
