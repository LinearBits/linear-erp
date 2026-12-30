import { useState } from 'react';
import { Btn } from '@linearbits/sdk/ui';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { SearchField } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { formatCount } from '@erp/kit/format';
import type { CsvRow } from '../lib/variantImport';

const PAGE_SIZE = 12;

interface PreviewRow {
  readonly index: number;
  readonly parent: string;
  readonly name: string;
  readonly sku: string;
  readonly barcode: string;
  readonly price: string;
}

const columns: DataTableColumn<PreviewRow>[] = [
  { key: 'index', header: 'Row', render: (row) => row.index },
  { key: 'parent', header: 'Parent', render: (row) => row.parent },
  { key: 'name', header: 'Variant', render: (row) => row.name },
  { key: 'sku', header: 'SKU', render: (row) => row.sku || 'Automatic' },
  { key: 'barcode', header: 'Barcode', render: (row) => row.barcode || '—' },
  { key: 'price', header: 'Price', render: (row) => row.price || 'From parent' },
];

export function VariantImportPreview({
  rows,
  productId,
}: {
  readonly rows: readonly CsvRow[];
  readonly productId: string;
}) {
  const [query, setQuery] = useState('');
  const [limit, setLimit] = useState(PAGE_SIZE);
  const changeQuery = (value: string) => {
    setQuery(value);
    setLimit(PAGE_SIZE);
  };
  const needle = query.trim().toLowerCase();
  const matching = rows
    .map((row, index) => ({
      index: index + 2,
      parent:
        row['product_id'] || row['product_name'] || (productId ? 'Selected product' : 'Required'),
      name: row['name'] || row['sku'] || '',
      sku: row['sku'] ?? '',
      barcode: row['barcode'] ?? '',
      price: Number(row['price']) > 0 ? (row['price'] ?? '') : '',
    }))
    .filter((row) =>
      [row.parent, row.name, row.sku, row.barcode].some((value) =>
        value.toLowerCase().includes(needle),
      ),
    );
  return (
    <ErpSection title="Variant preview" count={matching.length} padded>
      <SearchField
        label="Find a variant, SKU or barcode"
        value={query}
        onChange={changeQuery}
        onClear={() => changeQuery('')}
        clearLabel="Clear preview search"
      />
      <DataTable
        label="Variant preview"
        columns={columns}
        rows={matching.slice(0, limit)}
        rowKey={(row) => String(row.index)}
        empty={{ title: 'No matching variants' }}
      />
      {matching.length > limit && (
        <Btn variant="quiet" onClick={() => setLimit((count) => count + PAGE_SIZE)}>
          Show more ({formatCount(matching.length - limit)} remaining)
        </Btn>
      )}
    </ErpSection>
  );
}
