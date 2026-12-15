/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  updateEntity: vi.fn(),
  canEdit: true,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: {
      items: [
        {
          id: 'a1',
          attribute_name: 'Colour',
          attribute_code: 'color',
          updated_at: '2026-12-01T00:00:00Z',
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
  render(
    <MemoryRouter>
      <AttributeValuesPage />
    </MemoryRouter>,
  );
}

const valueList = () => screen.getByRole('list', { name: 'Colour values' });

afterEach(() => {
  cleanup();
  mocks.updateEntity.mockReset();
  mocks.canEdit = true;
});

describe('AttributeValuesPage', () => {
  it('splits typed values into new ones and repeats', () => {
    expect(valuesToAdd([{ value: 'Red' }], 'Green, red,\nGreen')).toEqual({
      added: [{ value: 'Green' }],
      repeated: ['red'],
    });
  });

  it('removes and adds values, then saves them as objects keeping their colours', async () => {
    mocks.updateEntity.mockResolvedValue({});
    renderPage();
    expect(
      within(valueList())
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual(['Blue', 'Red']);
    fireEvent.click(screen.getByRole('button', { name: 'Remove Blue' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'New Colour values' }), {
      target: { value: 'Green, red' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(screen.getByText('Already listed: red.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Save Colour values' }));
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
    expect(screen.queryByRole('textbox', { name: 'New Colour values' })).toBeNull();
  });
});
