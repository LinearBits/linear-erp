// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { useRef } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import { RuntimeProvider } from '@/lib/runtime/RuntimeContext';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import * as apiClient from '@erp-platform/api/client';
import { InlineEditSheet } from './InlineEditSheet';
import { RefPicker } from './RefPicker';
import { canInlineEditField, SpreadsheetCell } from './SpreadsheetCell';
import { UnitValuePicker } from './UnitValuePicker';
import { useColumnWidths } from './useColumnWidths';

const toastPush = vi.hoisted(() => vi.fn());
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toastPush }),
}));
vi.mock('@erp/hooks/useErpUndo', () => ({
  useErpUndoActions: () => ({ pushUndo: vi.fn(), versions: { track: vi.fn() } }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({
    status: 'ready',
    selection: { tenantId: 't1', companyId: 'c1' },
    epoch: 0,
  }),
  useErpCurrency: () => 'USD',
  useErpRole: () => 'tenant_admin',
}));
vi.mock('@erp/hooks/useRoleView', () => ({
  useRoleSurface: (surface: ErpEntitySurface) => surface,
}));

const { setRawPref } = vi.hoisted(() => ({ setRawPref: vi.fn() }));
vi.mock('@erp/hooks/useScreenPref', () => ({
  useScreenPref: () => ['', setRawPref],
}));

vi.mock('@erp-platform/api/client', async (original) => ({
  ...(await original<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(async () => ({ items: [{ id: 'c-1', name: 'Nile Coffee' }] })),
  fetchEntitiesById: vi.fn(async () => []),
  getEntity: vi.fn(async () => ({
    id: 'c-1',
    name: 'Nile Coffee',
    status: 'legacy',
    updated_at: 'v1',
  })),
  updateEntity: vi.fn(async () => ({ id: 'c-1', updated_at: 'v2' })),
  fetchErpBootstrap: vi.fn(async () => null),
}));

beforeEach(() => {
  toastPush.mockClear();
  setRawPref.mockClear();
});

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  vi.clearAllMocks();
});

describe('Batch 5A apps/erp component fixes', () => {
  it('supports enum fields in SpreadsheetCell canInlineEditField and <select> editor', async () => {
    const surface: ErpEntitySurface = {
      entity: 'Customer',
      noun: 'Customer',
      plural: 'Customers',
      endpoint: '/Customer',
      titleField: 'name',
      fields: [
        {
          key: 'tier',
          label: 'Tier',
          type: 'enum',
          options: [
            { value: 'gold', label: 'Gold' },
            { value: 'silver', label: 'Silver' },
          ],
        },
      ],
    };
    const field = surface.fields[0]!;
    const record = { id: 'c-1', tier: 'gold', updated_at: 'v1' };
    expect(canInlineEditField(surface, field, record, true, false)).toBe(true);

    render(
      <SpreadsheetCell
        surface={surface}
        field={field}
        record={record}
        mayEdit
        rowsHeld={false}
        onSaved={vi.fn()}
      >
        <span>Gold</span>
      </SpreadsheetCell>,
    );
    fireEvent.doubleClick(screen.getByText('Gold').closest('[data-inline-editable="tier"]')!);
    const select = await screen.findByLabelText('Edit Tier');
    expect(select.tagName).toBe('SELECT');
    expect(screen.getByRole('option', { name: 'Silver' })).toBeTruthy();
  });

  it('resets InlineEditSheet draft/seededKey when reopened after close and keeps non-selectable current option', async () => {
    const surface: ErpEntitySurface = {
      entity: 'Customer',
      noun: 'Customer',
      plural: 'Customers',
      endpoint: '/Customer',
      titleField: 'name',
      fields: [
        { key: 'name', label: 'Name', type: 'text' },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          options: [
            { value: 'active', label: 'Active' },
            { value: 'legacy', label: 'Legacy', selectable: false },
          ],
        },
      ],
    };
    const { rerender } = render(
      <InlineEditSheet open surface={surface} recordId="c-1" onClose={vi.fn()} />,
    );
    const nameInput = (await screen.findByDisplayValue('Nile Coffee')) as HTMLInputElement;
    expect((screen.getByRole('option', { name: 'Legacy' }) as HTMLOptionElement).value).toBe(
      'legacy',
    );

    fireEvent.change(nameInput, { target: { value: 'Unsaved Name' } });
    expect(nameInput.value).toBe('Unsaved Name');

    rerender(<InlineEditSheet open={false} surface={surface} recordId="c-1" onClose={vi.fn()} />);
    rerender(<InlineEditSheet open surface={surface} recordId="c-1" onClose={vi.fn()} />);
    expect(((await screen.findByDisplayValue('Nile Coffee')) as HTMLInputElement).value).toBe(
      'Nile Coffee',
    );
  });

  it('keeps RefPicker dropdown open when focus moves into the panel via Tab', async () => {
    const runtime = createAppRuntime();
    render(
      <RuntimeProvider runtime={runtime}>
        <RefPicker entity="Customer" name="customer_id" value="" allowCreate onChange={vi.fn()} />
      </RuntimeProvider>,
    );
    const combobox = screen.getByRole('combobox');
    fireEvent.focus(combobox);
    const option = await screen.findByRole('option', { name: 'Nile Coffee' });
    fireEvent.blur(combobox, { relatedTarget: option });
    await new Promise((resolve) => setTimeout(resolve, 160));
    expect(screen.queryByRole('listbox')).toBeTruthy();
  });

  it('renders disabled placeholder option for required compact UnitValuePicker when empty', () => {
    render(<UnitValuePicker compact required value="" onChange={vi.fn()} />);
    const select = screen.getByRole('combobox', { name: 'Unit' }) as HTMLSelectElement;
    const placeholder = select.querySelector('option[value=""]') as HTMLOptionElement | null;
    expect(placeholder).toBeTruthy();
    expect(placeholder?.disabled).toBe(true);
    expect(placeholder?.hidden).toBe(true);
    expect(select.value).toBe('');
  });

  it('cancels active column resize cleanly on pointercancel and respects RTL direction', () => {
    function TableHarness({ rtl = false }: { readonly rtl?: boolean }) {
      const ref = useRef<HTMLDivElement>(null);
      useColumnWidths(ref, ['name'], 'sig-1', false);
      return (
        <div ref={ref} style={rtl ? { direction: 'rtl' } : undefined}>
          <table>
            <thead>
              <tr>
                <th style={rtl ? { direction: 'rtl' } : undefined}>Name</th>
              </tr>
            </thead>
          </table>
        </div>
      );
    }

    const { rerender, unmount } = render(<TableHarness rtl />);
    const handle = screen.getByRole('separator', { name: 'Resize name column' });
    expect(handle.className).toContain('end-0');

    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({
      width: 120,
      height: 32,
      top: 0,
      left: 0,
      right: 120,
      bottom: 32,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });

    fireEvent.keyDown(handle, { key: 'ArrowLeft' });
    expect(setRawPref).toHaveBeenLastCalledWith(JSON.stringify({ name: 136 }));
    setRawPref.mockClear();

    fireEvent.pointerDown(handle, { clientX: 100 });
    window.dispatchEvent(new Event('pointercancel'));
    window.dispatchEvent(new MouseEvent('pointerup', { clientX: 40 }));
    expect(setRawPref).not.toHaveBeenCalled();
    rerender(<TableHarness rtl />);
    unmount();
  });
});

// Keep apiClient referenced so vitest ESM mock typing stays clean.
void apiClient;
