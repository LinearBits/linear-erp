/**
 * @vitest-environment happy-dom
 */
import type { FormEvent } from 'react';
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
      expect(createEntity).toHaveBeenCalledWith(
        'Customer',
        { name: 'Oasis Bakery' },
        expect.any(String),
      ),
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
      expect(createEntity).toHaveBeenCalledWith(
        'Customer',
        {
          name: 'Oasis Bakery',
          email: 'orders@example.com',
          terms: 'Net 30',
        },
        expect.any(String),
      ),
    );
  });

  it('sends a template’s hidden end time as the same local time as its start', async () => {
    const surface: ErpEntitySurface = {
      id: 'events',
      entity: 'Event',
      title: 'Events',
      noun: 'Event',
      resource: 'events',
      titleField: 'name',
      allowCreate: true,
      presets: [
        {
          id: 'evening',
          label: 'Evening',
          values: { starts_at: '2027-01-09T17:00', ends_at: '2027-01-09T20:00', places: '40' },
        },
      ],
      fields: [
        { key: 'name', label: 'Name', type: 'text', required: true },
        { key: 'starts_at', label: 'Starts', type: 'datetime', required: true },
        { key: 'room', label: 'Room', type: 'text' },
        { key: 'ends_at', label: 'Ends', type: 'datetime' },
        { key: 'places', label: 'Places', type: 'integer' },
      ],
    };
    render(
      <InlineCreateSheet
        open
        surface={surface}
        initialQuery="Tasting"
        onClose={vi.fn()}
        onCreated={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Evening' }));
    fireEvent.click(screen.getByRole('button', { name: 'Create event' }));
    await waitFor(() =>
      expect(createEntity).toHaveBeenCalledWith(
        'Event',
        {
          name: 'Tasting',
          starts_at: new Date('2027-01-09T17:00').toISOString(),
          ends_at: new Date('2027-01-09T20:00').toISOString(),
          places: 40,
        },
        expect.any(String),
      ),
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

  it('does not submit the form its picker sits in', async () => {
    const outerSubmit = vi.fn((event: FormEvent) => event.preventDefault());
    render(
      <form onSubmit={outerSubmit}>
        <InlineCreateSheet
          open
          surface={CUSTOMER_SURFACE}
          initialQuery="Oasis Bakery"
          onClose={vi.fn()}
          onCreated={vi.fn()}
        />
      </form>,
    );
    fireEvent.submit(screen.getByLabelText(/Name/i).closest('form')!);
    await waitFor(() => expect(createEntity).toHaveBeenCalledTimes(1));
    expect(outerSubmit).not.toHaveBeenCalled();
  });

  it('shows every required field and takes decimals', () => {
    const fields = Array.from({ length: 8 }, (_, i) => ({
      key: `price_${i}`,
      label: `Price ${i}`,
      type: 'money' as const,
      required: true,
    }));
    const surface = { ...CUSTOMER_SURFACE, fields };
    expect(selectInlineCreateFields(surface)).toHaveLength(8);
    render(<InlineCreateSheet open surface={surface} onClose={vi.fn()} onCreated={vi.fn()} />);
    expect(screen.getByLabelText(/Price 7/).getAttribute('step')).toBe('any');
  });
});
