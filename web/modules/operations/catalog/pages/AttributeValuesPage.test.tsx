/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  updateEntity: vi.fn(),
  canEdit: true,
  version: '2026-12-01T00:00:00Z',
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: {
      items: [
        {
          id: 'a1',
          attribute_name: 'Color',
          attribute_code: 'color',
          updated_at: mocks.version,
          values: [
            { value: 'Red', color: '#ff0000', display_order: 1 },
            { value: 'Blue', display_order: 0 },
          ],
        },
      ],
      total: 1,
      truncated: false,
    },
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: Date.now(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(),
  updateEntity: mocks.updateEntity,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => permission !== 'productattribute:edit' || mocks.canEdit,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import AttributeValuesPage, { valuesToAdd } from './AttributeValuesPage';

function renderPage() {
  return render(
    <MemoryRouter>
      <AttributeValuesPage />
    </MemoryRouter>,
  );
}

const valueList = () => screen.getByRole('list', { name: 'Color values' });

afterEach(() => {
  cleanup();
  mocks.updateEntity.mockReset();
  mocks.canEdit = true;
  mocks.version = '2026-12-01T00:00:00Z';
});

describe('AttributeValuesPage', () => {
  it('reorders values, edits a color, and keeps the new version for the next save', async () => {
    mocks.updateEntity.mockResolvedValue({ updated_at: '2026-12-02T00:00:00Z' });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Reorder and set colors' }));
    fireEvent.click(screen.getByRole('button', { name: 'Move Red earlier' }));
    fireEvent.change(screen.getByLabelText('Swatch for Blue'), { target: { value: '#345678' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save Color values' }));
    await waitFor(() =>
      expect(screen.queryByRole('button', { name: 'Save Color values' })).toBeNull(),
    );
    expect(mocks.updateEntity).toHaveBeenCalledWith(
      'ProductAttribute',
      'a1',
      {
        values: [
          { value: 'Red', color: '#ff0000' },
          { value: 'Blue', color: '#345678' },
        ],
      },
      mocks.version,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Remove Red' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save Color values' }));
    await waitFor(() =>
      expect(mocks.updateEntity).toHaveBeenLastCalledWith(
        'ProductAttribute',
        'a1',
        { values: [{ value: 'Blue', color: '#345678' }] },
        '2026-12-02T00:00:00Z',
      ),
    );
  });

  it('keeps unsaved changes while filtering and restores the last removal', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Remove Blue' }));
    fireEvent.change(screen.getByLabelText('Find an attribute or value'), {
      target: { value: 'shoe' },
    });
    expect(screen.queryByRole('list', { name: 'Color values' })).toBeNull();
    fireEvent.change(screen.getByLabelText('Find an attribute or value'), {
      target: { value: 'red' },
    });
    expect(valueList().textContent).toBe('Red');
    fireEvent.click(screen.getByRole('button', { name: 'Undo change' }));
    expect(valueList().textContent).toBe('BlueRed');
  });

  it('keeps the draft visible and blocks saving against a newer server revision', () => {
    const { rerender } = renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Remove Blue' }));
    mocks.version = '2026-12-02T00:00:00Z';
    rerender(
      <MemoryRouter>
        <AttributeValuesPage />
      </MemoryRouter>,
    );
    expect(valueList().textContent).toBe('Red');
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Save Color values' }).disabled,
    ).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Discard' }));
    expect(valueList().textContent).toBe('BlueRed');
  });
  it('splits typed values into new ones and repeats', () => {
    expect(valuesToAdd([{ value: 'Red' }], 'Green, red,\nGreen')).toEqual({
      added: [{ value: 'Green' }],
      repeated: ['red'],
    });
  });

  it('removes and adds values, then saves them as objects keeping their colors', async () => {
    mocks.updateEntity.mockResolvedValue({});
    renderPage();
    expect(
      within(valueList())
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual(['Blue', 'Red']);
    fireEvent.click(screen.getByRole('button', { name: 'Remove Blue' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'New Color values' }), {
      target: { value: 'Green, red' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(screen.getByText('Already listed: red.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Save Color values' }));
    await waitFor(() =>
      expect(mocks.updateEntity).toHaveBeenCalledWith(
        'ProductAttribute',
        'a1',
        { values: [{ value: 'Red', color: '#ff0000' }, { value: 'Green' }] },
        '2026-12-01T00:00:00Z',
      ),
    );
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:ProductAttribute:');
  });

  it('only shows the values to someone who may not edit attributes', () => {
    mocks.canEdit = false;
    renderPage();
    expect(valueList().textContent).toContain('Red');
    expect(screen.queryByRole('button', { name: 'Remove Red' })).toBeNull();
    expect(screen.queryByRole('textbox', { name: 'New Color values' })).toBeNull();
  });
});
