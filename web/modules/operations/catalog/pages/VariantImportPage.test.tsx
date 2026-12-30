/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => ({ call: vi.fn() }));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: {
      items: [{ id: 'v1', name: 'Tee - S', sku: 'TEE-S', barcode: '88001001' }],
      total: 1,
    },
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: Date.now(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call, listEntities: vi.fn() }));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import VariantImportPage from './VariantImportPage';

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderImport() {
  render(
    <MemoryRouter initialEntries={['/erp/catalog/variant-import']}>
      <VariantImportPage />
      <Where />
    </MemoryRouter>,
  );
}

const location = () => screen.getByRole('status', { name: 'Location' }).textContent;
const csv = () => screen.getByRole('textbox', { name: 'Variants CSV' });

afterEach(() => {
  cleanup();
  mocks.call.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('VariantImportPage', () => {
  it('loads a CSV file and filters its preview without changing the rows to import', async () => {
    renderImport();
    const file = new File(
      ['name,product_name,barcode\nSmall,Cup,001\nLarge,Tee,002'],
      'variants.csv',
    );
    fireEvent.change(screen.getByLabelText('Upload variant CSV'), { target: { files: [file] } });
    expect(await screen.findByText('Cup')).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a variant, SKU or barcode' }), {
      target: { value: '002' },
    });
    expect(screen.queryByText('Cup')).toBeNull();
    expect(screen.getByText('Tee')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Import 2 variants' })).toHaveProperty(
      'disabled',
      false,
    );
    expect(screen.getByRole('button', { name: /Download template/ })).toBeTruthy();
  });

  it('shows the latest variants and waits for a parent product before importing', () => {
    renderImport();
    expect(screen.getByRole('list', { name: 'Latest variants' }).textContent).toContain('Tee - S');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect((csv() as HTMLTextAreaElement).value).toBe('');
    expect(
      (screen.getByRole('button', { name: 'Import 0 variants' }) as HTMLButtonElement).disabled,
    ).toBe(true);
    fireEvent.change(csv(), { target: { value: 'name,product_name\nSmall,Shirt\nMedium,' } });
    expect(screen.getByText('Select a parent product first')).toBeTruthy();
    const importButton = screen.getByRole('button', { name: 'Import 2 variants' });
    expect((importButton as HTMLButtonElement).disabled).toBe(true);
  });

  it('shows the invalid row and checks new barcodes against the selected parent too', async () => {
    mocks.call.mockResolvedValue({
      valid: false,
      duplicates: [{ code: '001', entity_type: 'product', product_name: 'Linen shirt' }],
    });
    renderImport();
    fireEvent.change(screen.getByRole('textbox', { name: 'Parent product' }), {
      target: { value: 'p1' },
    });
    fireEvent.change(csv(), { target: { value: 'name,price\nLarge,bad' } });
    expect(screen.getByText(/Row 2 needs a valid nonnegative price/)).toBeTruthy();
    expect(
      (screen.getByRole('button', { name: 'Import 0 variants' }) as HTMLButtonElement).disabled,
    ).toBe(true);
    fireEvent.change(csv(), { target: { value: 'name,barcode\nLarge,001' } });
    fireEvent.click(screen.getByRole('button', { name: 'Validate barcodes' }));
    await screen.findByText('Duplicate barcodes: 001 (Linen shirt)');
    expect(screen.getByRole('button', { name: 'Import 1 variant' })).toHaveProperty(
      'disabled',
      true,
    );
    expect(mocks.call).toHaveBeenCalledWith('validateBarcodesUnique', { codes: ['001'] });
  });

  it('says which columns become attributes and sends them with the variants', async () => {
    mocks.call.mockResolvedValue({ created: 1, skipped: 0 });
    renderImport();
    fireEvent.change(screen.getByRole('textbox', { name: 'Parent product' }), {
      target: { value: 'p9' },
    });
    fireEvent.change(csv(), { target: { value: 'name,Size,Color,price\nTee S,S,Red,' } });
    expect(screen.getByText('Saved as attributes of each variant: Size and Color')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Import 1 variant' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith(
        'importVariantsFromCsv',
        {
          variants: [
            {
              product_id: 'p9',
              name: 'Tee S',
              sku: undefined,
              barcode: undefined,
              attributes: { Size: 'S', Color: 'Red' },
            },
          ],
        },
        undefined,
        { timeoutMs: 65_000 },
      ),
    );
  });

  it('asks before leaving an edited CSV', () => {
    renderImport();
    fireEvent.change(csv(), { target: { value: 'name,sku\nLarge,TEE-L' } });
    fireEvent.click(screen.getByRole('link', { name: 'Print labels' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(location()).toBe('/erp/catalog/labels');
  });

  it('keeps only failed rows editable after a partial import', async () => {
    mocks.call.mockResolvedValue({
      created: 1,
      skipped: 1,
      skipped_rows: [2],
      not_found_products: ['Missing'],
    });
    renderImport();
    fireEvent.change(csv(), {
      target: { value: 'name,product_name\nSmall,Tee\n"Large, red",Missing' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Import 2 variants' }));
    await screen.findByText('1 skipped');
    expect((csv() as HTMLTextAreaElement).value).toContain('"Large, red",Missing');
    expect((csv() as HTMLTextAreaElement).value).not.toContain('Small');
    fireEvent.click(screen.getByRole('link', { name: 'Print labels' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
  });

  it('leaves without asking once the CSV is imported', async () => {
    mocks.call.mockResolvedValue({ created: 1, skipped: 0 });
    renderImport();
    fireEvent.change(screen.getByRole('textbox', { name: 'Parent product' }), {
      target: { value: 'p1' },
    });
    fireEvent.change(csv(), { target: { value: 'name,sku\nLarge,TEE-L' } });
    fireEvent.click(screen.getByRole('button', { name: 'Import 1 variant' }));
    await waitFor(() => expect(screen.getByText('1 created')).toBeTruthy());
    expect(mocks.call).toHaveBeenCalledWith(
      'importVariantsFromCsv',
      expect.anything(),
      undefined,
      expect.anything(),
    );
    expect(
      (screen.getByRole('button', { name: 'Import 1 variant' }) as HTMLButtonElement).disabled,
    ).toBe(true);
    fireEvent.click(screen.getByRole('link', { name: 'Print labels' }));
    expect(location()).toBe('/erp/catalog/labels?ids=p1');
  });
});
