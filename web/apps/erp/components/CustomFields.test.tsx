// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ErpCustomField } from '@erp-platform/api/customFields';
import { updateEntity } from '@erp-platform/api/client';
import { useCustomFieldDraft } from '@erp/hooks/useCustomFieldDraft';
import { CustomFieldInputs, CustomFieldsSection } from './CustomFields';

const field = (over: Partial<ErpCustomField>): ErpCustomField => ({
  id: over.key ?? 'f',
  company_id: 'c1',
  entity: 'Customer',
  key: 'area',
  label: 'Delivery area',
  type: 'text',
  options: [],
  help: '',
  required: false,
  in_list: false,
  position: 1,
  retired: false,
  ...over,
});

const session = vi.hoisted(() => ({
  data: {} as Record<string, unknown>,
  may: true,
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpBootstrap: () => ({ data: session.data }),
  useErpCompany: () => ({ id: 'c1', currency: 'EGP' }),
  useErpCan: () => () => session.may,
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  updateEntity: vi.fn(async () => ({})),
}));

beforeEach(() => {
  session.may = true;
  session.data = {
    customFields: [
      field({ required: true }),
      field({ key: 'floor', label: 'Floor', type: 'number' }),
      field({ key: 'wholesale', label: 'Wholesale', type: 'yes_no' }),
    ],
  };
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const RECORD = { id: 'r1', 'custom_fields.area': 'Maadi', 'custom_fields.wholesale': false };
const section = () =>
  render(
    <MemoryRouter>
      <CustomFieldsSection entity="Customer" record={RECORD} permission="customers:edit" />
    </MemoryRouter>,
  );

describe('CustomFieldsSection', () => {
  it('shows what the record holds and saves only what changed', async () => {
    section();
    expect(screen.getByRole('heading', { name: 'Your own fields' })).toBeTruthy();
    expect(screen.getByText('Maadi')).toBeTruthy();
    expect(screen.getByText('No')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    const dialog = within(screen.getByRole('dialog'));
    fireEvent.change(dialog.getByRole('spinbutton', { name: 'Floor' }), {
      target: { value: '3' },
    });
    fireEvent.click(dialog.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(updateEntity).toHaveBeenCalledWith('Customer', 'r1', { 'custom_fields.floor': 3 });
  });

  it('keeps the form open with the reason when the save is refused', async () => {
    vi.mocked(updateEntity).mockRejectedValueOnce(new Error('Floor needs a number'));
    section();
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    const dialog = within(screen.getByRole('dialog'));
    fireEvent.change(dialog.getByRole('spinbutton', { name: 'Floor' }), {
      target: { value: '3' },
    });
    fireEvent.click(dialog.getByRole('button', { name: 'Save' }));
    expect((await dialog.findByRole('alert')).textContent).toContain('Floor needs a number');
  });

  it('offers no change to a viewer who may not make one, or when every field is locked', () => {
    session.may = false;
    section();
    expect(screen.queryByRole('button', { name: 'Edit' })).toBeNull();
    cleanup();
    session.may = true;
    session.data['readOnlyFields'] = { customer: ['custom_fields'] };
    section();
    expect(screen.getByText('Maadi')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Edit' })).toBeNull();
  });

  it('is absent when the company has no such fields or the role hides them', () => {
    session.data['hiddenFields'] = { customer: ['custom_fields'] };
    section();
    expect(screen.queryByText('Your own fields')).toBeNull();
    session.data = { customFields: [] };
    cleanup();
    section();
    expect(screen.queryByText('Your own fields')).toBeNull();
  });
});

describe('CustomFieldInputs', () => {
  function Form({ entity, change }: { readonly entity: string; readonly change?: boolean }) {
    const custom = useCustomFieldDraft(entity, { change: change ?? false });
    return (
      <>
        <CustomFieldInputs custom={custom} />
        <output>
          {JSON.stringify({
            dirty: custom.dirty,
            values: custom.values(),
            problems: custom.problems(),
          })}
        </output>
      </>
    );
  }
  const state = () => JSON.parse(screen.getByRole('status').textContent ?? '{}') as unknown;

  it('gathers what a new record is saved with and says what is missing', () => {
    const { rerender } = render(<Form entity="Customer" />);
    expect(state()).toEqual({
      dirty: false,
      values: { custom_fields: {} },
      problems: ['Fill in Delivery area.'],
    });
    fireEvent.change(screen.getByRole('textbox', { name: /Delivery area/ }), {
      target: { value: 'Dokki' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Wholesale' }), {
      target: { value: 'false' },
    });
    expect(state()).toEqual({
      dirty: true,
      values: { custom_fields: { area: 'Dokki', wholesale: 'false' } },
      problems: [],
    });
    rerender(<Form entity="Product" />);
    expect(state()).toEqual({ dirty: false, values: {}, problems: [] });
  });

  it('asks for nothing when it changes many records at once', () => {
    render(<Form entity="Customer" change />);
    expect(state()).toEqual({ dirty: false, values: {}, problems: [] });
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Floor' }), {
      target: { value: '2' },
    });
    expect(state()).toEqual({ dirty: true, values: { custom_fields: { floor: 2 } }, problems: [] });
  });
});
