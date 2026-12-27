/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { createEntity } from '@erp-platform/api/client';
import { InlineCreateSheet, selectInlineCreateFields } from './InlineCreateSheet';

vi.mock('@erp-platform/api/client', () => ({
  fetchErpBootstrap: vi.fn(async () => null),
  createEntity: vi.fn(async (_entity: string, payload: Record<string, unknown>) => ({
    id: 'cust-new-1',
    ...payload,
  })),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const CUSTOMER_SURFACE: ErpEntitySurface = {
  id: 'customers',
  entity: 'Customer',
  title: 'Customers',
  noun: 'Customer',
  resource: 'customers',
  allowCreate: true,
  fields: [
    { key: 'name', label: 'Name', type: 'text', required: true, column: true },
    { key: 'email', label: 'Email', type: 'email', column: true },
    { key: 'group_id', label: 'Group', type: 'ref', refEntity: 'CustomerGroup' },
  ],
};

describe('InlineCreateSheet', () => {
  it('excludes ref/json fields and pre-fills initial search query into title field', async () => {
    expect(selectInlineCreateFields(CUSTOMER_SURFACE).map((f) => f.key)).toEqual(['name', 'email']);

    const onCreated = vi.fn();
    const onClose = vi.fn();
    render(
      <InlineCreateSheet
        open
        surface={CUSTOMER_SURFACE}
        initialQuery="Oasis Bakery"
        onClose={onClose}
        onCreated={onCreated}
      />,
    );

    const nameInput = screen.getByLabelText(/Name/i) as HTMLInputElement;
    expect(nameInput.value).toBe('Oasis Bakery');

    fireEvent.click(screen.getByRole('button', { name: 'Create customer' }));
    await waitFor(() =>
      expect(createEntity).toHaveBeenCalledWith('Customer', { name: 'Oasis Bakery' }),
    );
    expect(onCreated).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'cust-new-1', name: 'Oasis Bakery' }),
    );
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('applies a template, says what else it sets and keeps the name searched for', async () => {
    const surface: ErpEntitySurface = {
      ...CUSTOMER_SURFACE,
      presets: [
        {
          id: 'trade',
          label: 'Trade customer',
          values: { name: 'Trade', email: 'orders@example.com', terms: 'Net 30', secret: 'x' },
        },
      ],
      fields: [
        ...CUSTOMER_SURFACE.fields,
        { key: 'phone', label: 'Phone', type: 'phone' },
        { key: 'terms', label: 'Terms', type: 'text' },
      ],
    };
    render(
      <InlineCreateSheet
        open
        surface={surface}
        initialQuery="Oasis Bakery"
        onClose={vi.fn()}
        onCreated={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Trade customer' }));
    expect(screen.getByText('Also sets Terms: Net 30.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Create customer' }));
    await waitFor(() =>
      expect(createEntity).toHaveBeenCalledWith('Customer', {
        name: 'Oasis Bakery',
        email: 'orders@example.com',
        terms: 'Net 30',
      }),
    );
  });

  it('asks before typed details are lost, but not for the prefilled name', () => {
    const onClose = vi.fn();
    render(
      <InlineCreateSheet
        open
        surface={CUSTOMER_SURFACE}
        initialQuery="Oasis Bakery"
        onClose={onClose}
        onCreated={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.change(screen.getByLabelText(/Email/i), { target: { value: 'a@example.com' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});
