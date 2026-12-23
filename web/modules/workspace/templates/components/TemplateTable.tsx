import { useMemo, useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { FileTextIcon, StarIcon } from 'lucide-react';
import { Chip } from '@linearbits/sdk/ui';
import { formatDate } from '@erp/kit/format';
import { DataTable, type DataTableColumn, type SortValue } from '@erp/components/DataTable';
import { Timestamp } from '@erp/components/Timestamp';
import { useListCursor } from '@erp/components/pageKeys';
import { sortRowsBy } from '@erp/kit/sort';
import { isDocumentKind, kindLabel, TEMPLATE_SORT, type TemplateRow } from '../lib/catalog';
import { templateRecordPath } from '../lib/requests';
import type { PreviewTarget } from './PreviewSheet';

const COLUMNS: readonly DataTableColumn<TemplateRow>[] = [
  {
    key: 'name',
    header: 'Template',
    sortable: true,
    render: (t) => (
      <span className="flex min-w-0 flex-col">
        <span className="truncate font-medium text-ink">{t.name}</span>
        {t.description && <span className="truncate text-ink3">{t.description}</span>}
      </span>
    ),
  },
  {
    key: 'category',
    header: 'Document',
    sortable: true,
    render: (t) => kindLabel(t.category) || '—',
  },
  {
    key: 'state',
    header: 'Prints',
    render: (t) =>
      !t.isActive ? (
        <Chip tone="muted">Inactive</Chip>
      ) : t.isDefault ? (
        <Chip tone="good" icon={<StarIcon className="size-3" />}>
          Default
        </Chip>
      ) : (
        <span className="text-ink3">—</span>
      ),
  },
  {
    key: 'updated',
    header: 'Updated',
    align: 'right',
    sortable: true,
    render: (t) =>
      formatDate(t.updatedAt) ? (
        <Timestamp value={t.updatedAt} show="date" className="erp-num" />
      ) : (
        <span className="erp-num">—</span>
      ),
  },
];

/**
 * Every template in one table; a row opens its rendered preview, or its
 * record when it names no document type the preview can render. Columns
 * sort; `j`/`k` move a row cursor and Enter opens the row.
 */
export function TemplateTable({
  rows,
  loading,
  empty,
  onPreview,
}: {
  readonly rows: readonly TemplateRow[];
  readonly loading: boolean;
  readonly empty: {
    readonly icon?: ReactNode;
    readonly title: string;
    readonly hint?: string;
    readonly action?: ReactNode;
  };
  readonly onPreview: (target: PreviewTarget) => void;
}) {
  const navigate = useNavigate();
  const [sort, setSort] = useState<SortValue>(undefined);
  const sorted = useMemo(() => sortRowsBy(rows, sort, TEMPLATE_SORT), [rows, sort]);
  const open = (t: TemplateRow) => {
    if (isDocumentKind(t.category)) {
      onPreview({ kind: t.category, templateId: t.id, title: t.name });
    } else {
      void navigate(templateRecordPath(t.id));
    }
  };
  const { activeKey, setActiveKey } = useListCursor(sorted, (t) => t.id, {
    onOpen: open,
    enabled: !loading,
  });
  return (
    <DataTable
      label="Templates"
      columns={COLUMNS}
      rows={sorted}
      rowKey={(t) => t.id}
      loading={loading}
      sort={sort}
      onSort={setSort}
      activeKey={activeKey}
      onRowActivate={(t) => {
        setActiveKey(t.id);
        open(t);
      }}
      empty={{ icon: <FileTextIcon />, ...empty }}
    />
  );
}
