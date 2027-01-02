import { useState } from 'react';
import { CheckCircle2Icon } from 'lucide-react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { SearchField } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import type { ProductImportResult, ProductImportRowOutcome } from '../lib/productImport';

const ROW_ACTIONS: Readonly<Record<ProductImportRowOutcome['action'], string>> = {
  create: 'New',
  update: 'Update',
  skip: 'Skipped',
  error: 'Error',
};

type Action = ProductImportRowOutcome['action'] | '';

export function ProductImportResults({
  result,
  remaining,
}: {
  readonly result: ProductImportResult;
  readonly remaining: number;
}) {
  const [action, setAction] = useState<Action>('');
  const [query, setQuery] = useState('');
  const needle = query.trim().toLowerCase();
  const matches = result.rows.filter((row) =>
    [row.name, row.sku, String(row.row)].some((value) => value?.toLowerCase().includes(needle)),
  );
  const options: { value: Action; label: string; count: number }[] = [
    { value: '', label: 'All', count: matches.length },
  ];
  for (const value of ['error', 'skip', 'update', 'create'] as const) {
    const count = matches.filter((row) =>
      value === 'error'
        ? row.action === 'error' || Boolean(row.error)
        : row.action === value && !row.error,
    ).length;
    if (count || action === value)
      options.push({ value, label: `${ROW_ACTIONS[value]} rows`, count });
  }
  const visible = action
    ? matches.filter((row) =>
        action === 'error'
          ? row.action === 'error' || Boolean(row.error)
          : row.action === action && !row.error,
      )
    : matches;
  const details = (row: ProductImportRowOutcome) => {
    if (row.error) return row.error;
    const parts: string[] = [];
    if (row.category_created) parts.push(`New category: ${row.category_created}`);
    if (row.stock_seeded) parts.push(`Opening stock: +${row.stock_seeded}`);
    if (row.note) parts.push(row.note);
    return parts.join(' · ') || (result.dry_run ? 'Ready' : 'Saved');
  };
  const outcomeColumns: DataTableColumn<ProductImportRowOutcome>[] = [
    { key: 'row', header: '#', render: (r) => <span className="erp-num">{r.row}</span> },
    { key: 'name', header: 'Product', render: (r) => r.name || '—' },
    { key: 'sku', header: 'SKU', render: (r) => <span className="font-mono">{r.sku || '—'}</span> },
    {
      key: 'action',
      header: 'Status',
      render: (r) => (
        <Chip
          tone={
            r.action === 'error'
              ? 'bad'
              : r.action === 'skip'
                ? 'default'
                : r.action === 'update'
                  ? 'warn'
                  : 'good'
          }
          icon={null}
        >
          {ROW_ACTIONS[r.action]}
        </Chip>
      ),
    },
    {
      key: 'details',
      header: 'Details',
      render: (r) => {
        if (r.error) return <span className="text-bad">{r.error}</span>;
        return details(r);
      },
    },
  ];

  return (
    <ErpSection
      title={result.dry_run ? 'Preview' : 'Import complete'}
      icon={CheckCircle2Icon}
      count={result.total}
      description={
        result.dry_run
          ? 'No changes have been saved yet. Check the rows below, then import.'
          : 'Your catalog and opening stock have been updated.'
      }
    >
      <div className="flex flex-wrap gap-2 px-4 py-3 text-xs">
        {!result.dry_run && remaining > 0 && (
          <p className={cn(chromeText.sm, 'w-full text-ink2')}>
            {`${countOf(remaining, 'row')} not imported ${remaining === 1 ? 'is' : 'are'} left above. Fix what is wrong and import again.`}
          </p>
        )}
        <Chip tone="good" icon={null}>
          {result.dry_run ? `Will create: ${result.created}` : `Created: ${result.created}`}
        </Chip>
        <Chip tone="warn" icon={null}>
          {result.dry_run ? `Will update: ${result.updated}` : `Updated: ${result.updated}`}
        </Chip>
        {result.skipped > 0 && (
          <Chip tone="default" icon={null}>{`Skipped: ${result.skipped}`}</Chip>
        )}
        {result.failed > 0 && <Chip tone="bad" icon={null}>{`Errors: ${result.failed}`}</Chip>}
        {result.categories_created && result.categories_created.length > 0 && (
          <Chip tone="default" icon={null}>
            {`New categories: ${result.categories_created.join(', ')}`}
          </Chip>
        )}
        {(result.stock_lines_posted ?? 0) > 0 && (
          <Chip tone="good" icon={null}>
            {`Stock entries: ${result.stock_lines_posted}`}
          </Chip>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-2 px-4 pb-3">
        <SearchField
          label="Find a product or SKU"
          value={query}
          onChange={setQuery}
          onClear={() => setQuery('')}
          clearLabel="Clear result search"
        />
        <Segments label="Import status" value={action} onChange={setAction} options={options} />
        <ReportCsvButton
          title="Product import results"
          label="Download results"
          disabled={visible.length === 0}
          header={['Row', 'Product', 'SKU', 'Status', 'Details']}
          rows={() =>
            visible.map((row) => [
              row.row,
              row.name,
              row.sku,
              ROW_ACTIONS[row.action],
              details(row),
            ])
          }
        />
      </div>
      <DataTable
        label="Product import results"
        empty={{ title: 'No matching rows' }}
        columns={outcomeColumns}
        rows={visible}
        rowKey={(r) => String(r.row)}
      />
    </ErpSection>
  );
}
