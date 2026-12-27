// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { resolveDynamicDefault } from '@erp/kit/formDefaults';
import { createEntity } from '@erp-platform/api/client';
import { EntityStarterGrid } from './EntityStarterGallery';
import { SelectOrCustomInput } from './SelectOrCustomInput';
import { pickAutoDefaultRecord } from './useRefAutoDefault';

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  createEntity: vi.fn(async (_entity: string, payload: Record<string, unknown>) => ({
    id: `new-${String(payload['name'])}`,
    ...payload,
  })),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const LEAVE_SURFACE: ErpEntitySurface = {
  id: 'leave-types',
  entity: 'LeaveType',
  title: 'Leave types',
  noun: 'Leave type',
  resource: 'leave_types',
  titleField: 'name',
  fields: [{ key: 'name', label: 'Name', type: 'text', required: true }],
  starterTemplates: [
    {
      id: 'annual',
      label: 'Annual Leave (21 days)',
      description: 'Paid vacation accrued monthly.',
      payload: { name: 'Annual Leave', days_per_year: 21, is_paid: true },
    },
    {
      id: 'sick',
      label: 'Sick Leave (14 days)',
      description: 'Paid medical leave.',
      payload: { name: 'Sick Leave', days_per_year: 14, is_paid: true },
    },
    {
      id: 'unpaid',
      label: 'Unpaid Leave',
      description: 'Unpaid personal time off.',
      payload: { name: 'Unpaid Leave', days_per_year: 0, is_paid: false },
    },
  ],
};

describe('EntityStarterGrid & form default helpers', () => {
  it('marks existing starter rows as Added and installs missing ones individually or in bulk', async () => {
    const onInstalled = vi.fn();
    render(
      <EntityStarterGrid
        surface={LEAVE_SURFACE}
        existingRows={[{ id: 'lt-1', name: 'annual leave' }]}
        onInstalled={onInstalled}
      />,
    );

    expect(screen.getByText('Added')).toBeTruthy();
    expect(screen.getByText(/1 of 3 added/)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Add all 2' }));
    await waitFor(() => expect(createEntity).toHaveBeenCalledTimes(2));
    expect(createEntity).toHaveBeenCalledWith('LeaveType', {
      name: 'Sick Leave',
      days_per_year: 14,
      is_paid: true,
    });
    expect(createEntity).toHaveBeenCalledWith('LeaveType', {
      name: 'Unpaid Leave',
      days_per_year: 0,
      is_paid: false,
    });
    expect(onInstalled).toHaveBeenCalledTimes(1);
  });

  it('filters many starters by category and word, and adds only the ones shown', async () => {
    const starterTemplates = Array.from({ length: 9 }, (_, i) => ({
      id: `t${i}`,
      label: i < 2 ? `Family leave ${i}` : `Rest ${i}`,
      category: i < 2 ? 'Family' : 'Rest',
      payload: { name: `Type ${i}`, days_per_year: i },
    }));
    render(
      <EntityStarterGrid surface={{ ...LEAVE_SURFACE, starterTemplates }} existingRows={[]} />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Family' }));
    expect(screen.getAllByRole('button', { name: /^Add (Family|Rest)/ })).toHaveLength(2);
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'leave 1' } });
    expect(screen.getAllByRole('button', { name: /^Add (Family|Rest)/ })).toHaveLength(1);
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: '' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add all 2' }));
    await waitFor(() => expect(createEntity).toHaveBeenCalledTimes(2));
  });

  it('works out a starter’s moving dates when it is added', async () => {
    render(
      <EntityStarterGrid
        surface={{
          ...LEAVE_SURFACE,
          starterTemplates: [
            {
              id: 'p',
              label: 'This year',
              payload: { name: 'FY {{@year}}', starts: '@yearStart' },
            },
          ],
        }}
        existingRows={[]}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Add This year' }));
    const year = new Date().getFullYear();
    await waitFor(() =>
      expect(createEntity).toHaveBeenCalledWith('LeaveType', {
        name: `FY ${year}`,
        starts: `${year}-01-01`,
      }),
    );
  });

  it('switches SelectOrCustomInput between dropdown options and custom text input', () => {
    const onChange = vi.fn();
    render(
      <SelectOrCustomInput
        name="currency"
        value="USD"
        suggestions={[
          { value: 'USD', label: 'USD — US Dollar' },
          { value: 'EGP', label: 'EGP — Egyptian Pound' },
        ]}
        onChange={onChange}
      />,
    );
    const select = screen.getByRole<HTMLSelectElement>('combobox');
    fireEvent.change(select, { target: { value: '__erp_custom__' } });
    const textInput = screen.getByPlaceholderText('Enter custom value…');
    fireEvent.change(textInput, { target: { value: 'KZT' } });
    expect(onChange).toHaveBeenLastCalledWith('KZT');
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    expect(screen.getByRole('combobox')).toBeTruthy();
  });

  it('resolves dynamic defaults and auto-default ref candidates accurately', () => {
    expect(resolveDynamicDefault('companyCurrency', { currency: 'egp', today: '2026-12-15' })).toBe(
      'EGP',
    );
    expect(resolveDynamicDefault('monthStart', { today: '2026-12-15' })).toBe('2026-12-01');
    expect(resolveDynamicDefault('yearEnd', { today: '2026-12-15' })).toBe('2026-12-31');
    expect(resolveDynamicDefault('currentYear', { today: '2026-12-15' })).toBe('2026');

    expect(
      pickAutoDefaultRecord(
        [
          { id: 'tz-1', status: 'active', is_default: false },
          { id: 'tz-2', status: 'active', is_default: true },
        ],
        'default',
      )?.id,
    ).toBe('tz-2');

    expect(
      pickAutoDefaultRecord(
        [
          { id: 'w-arch', is_active: true, archived: true },
          { id: 'w-sole', is_active: true },
        ],
        'sole',
      )?.id,
    ).toBe('w-sole');

    expect(
      pickAutoDefaultRecord(
        [
          { id: 'w-1', is_active: true },
          { id: 'w-2', is_active: true },
        ],
        'sole',
      ),
    ).toBeUndefined();
  });
});
