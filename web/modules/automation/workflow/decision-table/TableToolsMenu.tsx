import {
  CopyIcon,
  DownloadIcon,
  MoreHorizontalIcon,
  PlusIcon,
  SortAscIcon,
  Trash2Icon,
  UploadIcon,
} from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpMenu } from '@erp/components/ErpMenu';
import { countOf } from '@erp/kit/format';

/** Overflow menu for table utilities: fallback row, specificity order, Markdown, CSV export/import. */
export function TableToolsMenu({
  onAddCatchAll,
  onTightenOrder,
  onCopyMarkdown,
  onExportCsv,
  onImportCsv,
}: {
  readonly onAddCatchAll: () => void;
  readonly onTightenOrder: () => void;
  readonly onCopyMarkdown: () => void;
  readonly onExportCsv: () => void;
  readonly onImportCsv: () => void;
}) {
  return (
    <ErpMenu
      label="Table tools"
      align="end"
      icon={<MoreHorizontalIcon className="size-3.5" aria-hidden="true" />}
    >
      {(close) => (
        <div className="flex min-w-48 flex-col">
          <Btn
            size="sm"
            variant="quiet"
            className="justify-start"
            icon={<PlusIcon className="size-3.5" aria-hidden="true" />}
            onClick={() => {
              close();
              onAddCatchAll();
            }}
          >
            Add fallback row
          </Btn>
          <Btn
            size="sm"
            variant="quiet"
            className="justify-start"
            icon={<SortAscIcon className="size-3.5" aria-hidden="true" />}
            onClick={() => {
              close();
              onTightenOrder();
            }}
          >
            Tighten row order
          </Btn>
          <Btn
            size="sm"
            variant="quiet"
            className="justify-start"
            icon={<CopyIcon className="size-3.5" aria-hidden="true" />}
            onClick={() => {
              close();
              onCopyMarkdown();
            }}
          >
            Copy as Markdown
          </Btn>
          <Btn
            size="sm"
            variant="quiet"
            className="justify-start"
            icon={<DownloadIcon className="size-3.5" aria-hidden="true" />}
            onClick={() => {
              close();
              onExportCsv();
            }}
          >
            Export CSV
          </Btn>
          <Btn
            size="sm"
            variant="quiet"
            className="justify-start"
            icon={<UploadIcon className="size-3.5" aria-hidden="true" />}
            onClick={() => {
              close();
              onImportCsv();
            }}
          >
            Import CSV…
          </Btn>
        </div>
      )}
    </ErpMenu>
  );
}

/** Compact selection action bar for duplicating or deleting multiple decision rows. */
export function TableBulkBar({
  count,
  onDuplicate,
  onDelete,
  onClear,
}: {
  readonly count: number;
  readonly onDuplicate: () => void;
  readonly onDelete: () => void;
  readonly onClear: () => void;
}) {
  if (count === 0) return null;
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-accent/35 bg-accentbg/40 px-2.5 py-1.5">
      <span className={cn(chromeText.xs, 'font-medium text-ink')}>
        {countOf(count, 'row')} selected
      </span>
      <div className="flex items-center gap-1.5">
        <Btn
          size="xs"
          variant="ghost"
          icon={<CopyIcon className="size-3" aria-hidden="true" />}
          onClick={onDuplicate}
        >
          Duplicate
        </Btn>
        <Btn
          size="xs"
          variant="danger"
          icon={<Trash2Icon className="size-3" aria-hidden="true" />}
          onClick={onDelete}
        >
          Delete
        </Btn>
        <Btn size="xs" variant="quiet" onClick={onClear}>
          Clear
        </Btn>
      </div>
    </div>
  );
}
