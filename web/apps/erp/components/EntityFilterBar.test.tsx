/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { useRef, useState } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntityField } from '@erp/kit/entity';
import type { ErpFilters, ErpFilterValue } from '@erp/kit/entityViews';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { listEntities } from '@erp-platform/api/client';
import { EntityFilterChips, EntityFilterMenu } from './EntityFilterBar';

vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(async () => ({ items: [{ id: 'role-custom', name: 'Approver' }] })),
  fetchEntitiesById: vi.fn(async () => []),
  fetchErpBootstrap: vi.fn(async () => null),
}));

beforeEach(() => {
  resetErpResourcesForTests();
  vi.mocked(listEntities).mockClear();
});

afterEach(cleanup);

const FIELDS: readonly ErpEntityField[] = [
  {
    key: 'status',
    label: 'Status',
    type: 'enum',
    options: [
      { value: 'open', label: 'Open' },
      { value: 'paid', label: 'Paid' },
    ],
  },
  { key: 'urgent', label: 'Urgent', type: 'boolean' },
  { key: 'custom_fields.area', label: 'Delivery area', type: 'text' },
  { key: 'custom_fields.floor', label: 'Floor', type: 'number' },
  {
    key: 'role_id',
    label: 'Custom role',
    type: 'ref',
    refEntity: 'Role',
    refFilter: { is_system_role: false },
  },
];

function Filters({ initial }: { readonly initial: ErpFilters }) {
  const [filters, setFilters] = useState<ErpFilters>(initial);
  const trigger = useRef<HTMLButtonElement>(null);
  const onChange = (key: string, value: ErpFilterValue | null) =>
    setFilters((current) => {
      const next: Record<string, ErpFilterValue> = { ...current };
      if (value === null) delete next[key];
      else next[key] = value;
      return next;
    });
  return (
    <>
      <button tabIndex={0} ref={trigger} type="button">
        Fallback
      </button>
      <EntityFilterMenu fields={FIELDS} filters={filters} onChange={onChange} />
      <EntityFilterChips
        fields={FIELDS}
        filters={filters}
        onChange={onChange}
        onClear={() => setFilters({})}
        fallback={trigger}
      />
    </>
  );
}

const focus = (element: HTMLElement) => act(() => element.focus());

describe('EntityFilterMenu focus', () => {
  it('opens into the searchable field list from the keyboard and shows the applied value', () => {
    render(<Filters initial={{ status: 'open', urgent: false }} />);
    const trigger = screen.getByTitle('Filter the list');
    focus(trigger);
    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    const search = screen.getByRole('searchbox', { name: 'Find a filter field' });
    expect(document.activeElement).toBe(search);
    fireEvent.change(search, { target: { value: 'urg' } });
    expect(screen.queryByRole('button', { name: /Status Selected value/ })).toBeNull();
    expect(screen.getByRole('button', { name: /Urgent Selected value No/ })).toBeTruthy();
    fireEvent.change(search, { target: { value: 'missing' } });
    expect(screen.getByRole('status').textContent).toContain('No filter fields match');
    fireEvent.keyDown(search, { key: 'Escape' });
    expect(document.activeElement).toBe(trigger);
  });

  it('focuses the back button after choosing a field, and the field again after going back', () => {
    render(<Filters initial={{}} />);
    fireEvent.click(screen.getByTitle('Filter the list'));
    const status = screen.getByRole('button', { name: 'Status' });
    focus(status);
    fireEvent.click(status);
    const back = screen.getByRole('button', { name: 'Status' });
    expect(back.getAttribute('data-filter-focus')).toBe('back');
    expect(document.activeElement).toBe(back);
    fireEvent.click(back);
    const field = screen.getByRole('button', { name: 'Status' });
    expect(field.getAttribute('data-filter-focus')).toBe('status');
    expect(document.activeElement).toBe(field);
  });

  it('passes refFilter through to the reference filter picker', async () => {
    render(<Filters initial={{}} />);
    fireEvent.click(screen.getByTitle('Filter the list'));
    fireEvent.click(screen.getByRole('button', { name: 'Custom role' }));
    const combobox = screen.getByRole('combobox', { name: 'Custom role' });
    fireEvent.focus(combobox);
    const option = await screen.findByRole('option', { name: 'Approver' });
    expect(listEntities).toHaveBeenCalledWith(
      'Role',
      expect.objectContaining({
        filter: { is_system_role: false },
      }),
    );
    fireEvent.click(option);
    expect(screen.getByRole('button', { name: 'Remove the custom role filter' })).toBeTruthy();
  });
});

describe('EntityFilterChips focus', () => {
  it('moves focus to the next chip, then to the fallback once none is left', () => {
    render(<Filters initial={{ status: 'open', urgent: true }} />);
    const first = screen.getByRole('button', { name: 'Remove the status filter' });
    focus(first);
    fireEvent.click(first);
    const second = screen.getByRole('button', { name: 'Remove the urgent filter' });
    expect(document.activeElement).toBe(second);
    fireEvent.click(second);
    expect(screen.queryByRole('list', { name: 'Active filters' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Fallback' }));
  });

  it('moves focus to the fallback after Clear filters', () => {
    render(<Filters initial={{ status: 'open', urgent: true }} />);
    const clear = screen.getByRole('button', { name: 'Clear filters' });
    focus(clear);
    fireEvent.click(clear);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Fallback' }));
  });
});

describe('filters on the company’s own fields', () => {
  const pick = (name: RegExp) => {
    fireEvent.click(screen.getByTitle('Filter the list'));
    fireEvent.click(screen.getByRole('button', { name }));
  };

  it('looks for a text and takes a range of numbers', () => {
    render(<Filters initial={{}} />);
    pick(/Delivery area/);
    const text = screen.getByRole('textbox', { name: /Delivery area/ });
    fireEvent.change(text, { target: { value: 'North' } });
    fireEvent.submit(text.closest('form')!);
    const chips = screen.getByRole('list', { name: 'Active filters' });
    expect(chips.textContent).toContain('Delivery areacontainsNorth');

    pick(/Floor/);
    fireEvent.change(screen.getByRole('spinbutton', { name: /From/ }), { target: { value: '2' } });
    const to = screen.getByRole('spinbutton', { name: /To/ });
    fireEvent.change(to, { target: { value: '5' } });
    fireEvent.submit(to.closest('form')!);
    expect(chips.textContent).toContain('2 to 5');
  });
});
