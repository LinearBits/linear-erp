import { DownloadIcon, PowerIcon, PowerOffIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';

/** Compact selection bar for batch enable/disable/export/delete of workflows. */
export function WorkflowBulkBar({
  count,
  busy,
  mayEdit,
  mayDelete,
  onEnable,
  onDisable,
  onExport,
  onDelete,
  onClear,
}: {
  readonly count: number;
  readonly busy: boolean;
  readonly mayEdit: boolean;
  readonly mayDelete: boolean;
  readonly onEnable: () => void;
  readonly onDisable: () => void;
  readonly onExport: () => void;
  readonly onDelete: () => void;
  readonly onClear: () => void;
}) {
  if (count === 0) return null;
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-accent/35 bg-accentbg/40 px-3 py-1.5">
      <span className={cn(chromeText.xs, 'font-medium text-ink')}>
        {countOf(count, 'workflow')} selected
      </span>
      <div className="flex flex-wrap items-center gap-1.5">
        {mayEdit && (
          <>
            <Btn
              size="xs"
              variant="ghost"
              disabled={busy}
              icon={<PowerIcon className="size-3" aria-hidden="true" />}
              onClick={onEnable}
            >
              Turn on
            </Btn>
            <Btn
              size="xs"
              variant="ghost"
              disabled={busy}
              icon={<PowerOffIcon className="size-3" aria-hidden="true" />}
              onClick={onDisable}
            >
              Turn off
            </Btn>
          </>
        )}
        <Btn
          size="xs"
          variant="ghost"
          disabled={busy}
          icon={<DownloadIcon className="size-3" aria-hidden="true" />}
          onClick={onExport}
        >
          Export JSON
        </Btn>
        {mayDelete && (
          <Btn
            size="xs"
            variant="danger"
            disabled={busy}
            icon={<Trash2Icon className="size-3" aria-hidden="true" />}
            onClick={onDelete}
          >
            Delete
          </Btn>
        )}
        <Btn size="xs" variant="quiet" onClick={onClear}>
          Clear
        </Btn>
      </div>
    </div>
  );
}
