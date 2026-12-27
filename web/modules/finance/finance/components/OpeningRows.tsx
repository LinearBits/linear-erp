import { useMemo, useRef, useState, type ChangeEvent, type ReactNode } from 'react';
import { FileUpIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { readCsvFile } from '@erp/kit/csvBytes';
import { formatCount } from '@erp/kit/format';

const PAGE = 50;

/**
 * The rows of a long list a page at a time, the ones with a problem on their
 * own when asked, so a file of two thousand documents stays quick to edit.
 */
export function useOpeningRows<T extends { readonly key: string }>(
  rows: readonly T[],
  problems: ReadonlyMap<string, string>,
) {
  const [page, setPage] = useState(0);
  const [onlyProblems, setOnlyProblems] = useState(false);
  const withProblems = useMemo(() => rows.filter((r) => problems.has(r.key)), [rows, problems]);
  const filtering = onlyProblems && withProblems.length > 0;
  const shown = filtering ? withProblems : rows;
  const pages = Math.max(1, Math.ceil(shown.length / PAGE));
  const current = Math.min(page, pages - 1);
  const first = current * PAGE;
  return {
    visible: shown.slice(first, first + PAGE),
    first,
    pages,
    current,
    total: shown.length,
    problemCount: withProblems.length,
    filtering,
    setPage,
    setOnlyProblems,
    showLast: () => {
      setOnlyProblems(false);
      setPage(Math.ceil((rows.length + 1) / PAGE) - 1);
    },
  };
}

/** Where in a long list the page is, and the way to its other rows. */
export function OpeningPager({
  view,
  noun,
}: {
  readonly view: ReturnType<typeof useOpeningRows>;
  readonly noun: string;
}) {
  if (view.pages === 1 && view.problemCount === 0) return null;
  return (
    <div
      className={cn(
        chromeText.xs,
        'flex flex-wrap items-center gap-2 border-t border-edge px-3 py-1.5 text-ink3',
      )}
    >
      {view.pages > 1 && (
        <>
          <span className="tabular-nums">
            {`${formatCount(view.first + 1)} to ${formatCount(view.first + view.visible.length)} of ${formatCount(view.total)} ${noun}`}
          </span>
          <Btn
            size="xs"
            variant="quiet"
            disabled={view.current === 0}
            onClick={() => view.setPage(view.current - 1)}
          >
            Previous
          </Btn>
          <Btn
            size="xs"
            variant="quiet"
            disabled={view.current >= view.pages - 1}
            onClick={() => view.setPage(view.current + 1)}
          >
            Next
          </Btn>
        </>
      )}
      {view.problemCount > 0 && (
        <Btn
          size="xs"
          variant="quiet"
          aria-pressed={view.filtering}
          onClick={() => {
            view.setOnlyProblems(!view.filtering);
            view.setPage(0);
          }}
        >
          {view.filtering
            ? 'Show every row'
            : `Show only the ${formatCount(view.problemCount)} to correct`}
        </Btn>
      )}
    </div>
  );
}

/** Picks a CSV and hands its text over. */
export function CsvUpload({
  label,
  disabled,
  onText,
}: {
  readonly label: string;
  readonly disabled: boolean;
  readonly onText: (text: string, fileName: string) => void;
}) {
  const toast = useToast();
  const ref = useRef<HTMLInputElement>(null);
  const pick = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    try {
      onText(await readCsvFile(file), file.name);
    } catch {
      toast.push(`Could not read ${file.name}. Check the file and choose it again.`, 'error');
    }
  };
  return (
    <>
      <input
        ref={ref}
        type="file"
        accept=".csv,text/csv"
        className="sr-only"
        tabIndex={-1}
        aria-label={label}
        onChange={(e) => void pick(e)}
      />
      <Btn
        size="xs"
        variant="ghost"
        icon={<FileUpIcon className="size-3.5" />}
        disabled={disabled}
        aria-label={label}
        onClick={() => ref.current?.click()}
      >
        Read a CSV
      </Btn>
    </>
  );
}

export function RemoveRowButton({
  label,
  onClick,
}: {
  readonly label: string;
  readonly onClick: () => void;
}) {
  return (
    <button
      type="button"
      tabIndex={0}
      title="Remove"
      aria-label={label}
      onClick={onClick}
      className={cn(
        focusRing,
        'grid size-7 place-items-center rounded text-ink3 hover:bg-badbg hover:text-bad',
      )}
    >
      <Trash2Icon aria-hidden="true" className="size-3.5" />
    </button>
  );
}

/** What is wrong with a row, below its first field. */
export function RowProblem({
  id,
  children,
}: {
  readonly id: string;
  readonly children: ReactNode;
}) {
  return (
    <p id={id} className={cn(chromeText.xs, 'm-0 mt-1 max-w-96 text-bad')}>
      {children}
    </p>
  );
}
