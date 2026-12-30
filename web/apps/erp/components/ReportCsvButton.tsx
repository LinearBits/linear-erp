import type { ButtonHTMLAttributes } from 'react';
import { ChevronDownIcon, DownloadIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { csvFileName, toCsv, toTsv } from '@erp/kit/csv';
import { saveBlob } from '@erp-platform/api/attachments';
import { writeTextToClipboard } from './CopyButton';
import { ErpMenu } from './ErpMenu';

type Cell = string | number | null | undefined;
const OPTIONS = [
  ['tsv', 'Download TSV'],
  ['json', 'Download JSON'],
  ['copy', 'Copy for spreadsheet'],
] as const;
type Format = 'csv' | (typeof OPTIONS)[number][0];

type ButtonAttributes = Omit<
  ButtonHTMLAttributes<HTMLButtonElement>,
  'title' | 'onClick' | 'children' | 'type' | 'disabled' | 'aria-label' | 'dangerouslySetInnerHTML'
>;

/**
 * Downloads a report as CSV. `rows` is read on click, so a large report is
 * only serialised when someone asks for it. Other button attributes pass
 * through (`className`, `data-*`, `aria-describedby`); `tooltip` is the
 * button's `title` (a reason it is disabled), since `title` names the file.
 */
export function ReportCsvButton({
  title,
  header,
  rows,
  disabled = false,
  label = 'CSV',
  accessibleLabel,
  fileName,
  tooltip,
  csvOnly = false,
  ...buttonProps
}: ButtonAttributes & {
  /** Names the file: `Profit and loss` → `profit-and-loss-2026-11-28.csv`. */
  readonly title: string;
  readonly header: readonly string[];
  readonly rows: () => readonly (readonly Cell[])[];
  readonly disabled?: boolean | undefined;
  readonly label?: string | undefined;
  /** The button's accessible name when the visible label already says it ("Export CSV"). */
  readonly accessibleLabel?: string | undefined;
  /** A fixed file name (`stock-valuation.csv`) instead of the dated one from `title`. */
  readonly fileName?: string | undefined;
  /** The button's tooltip (its HTML `title`). */
  readonly tooltip?: string | undefined;
  /** Fixed-format files for import and bank submission only offer CSV. */
  readonly csvOnly?: boolean | undefined;
}) {
  const toast = useToast();
  const exportReport = async (format: Format) => {
    const failure =
      format === 'copy' ? 'Could not copy the report.' : 'Could not download the report.';
    try {
      const data = rows();
      if (format === 'copy') {
        const copied = await writeTextToClipboard(toTsv(header, data));
        toast.push(
          copied ? 'Copied report for spreadsheet.' : failure,
          copied ? 'success' : 'error',
        );
        return;
      }
      const name = fileName ?? csvFileName(title);
      if (format === 'json') {
        const json = JSON.stringify({ header, rows: data });
        saveBlob(
          new Blob([json], { type: 'application/json' }),
          name.replace(/\.csv$/i, '') + '.json',
        );
        return;
      }
      // The BOM tells Excel the file is UTF-8, so accented and Arabic names open intact.
      const csv = format === 'csv';
      const content = csv ? toCsv(header, data) : toTsv(header, data);
      const type = csv ? 'text/csv;charset=utf-8' : 'text/tab-separated-values;charset=utf-8';
      const target = csv ? name : name.replace(/\.csv$/i, '') + '.tsv';
      saveBlob(new Blob(['\uFEFF', content], { type }), target);
    } catch {
      toast.push(failure, 'error');
    }
  };
  const button = (
    <Btn
      {...buttonProps}
      variant="quiet"
      icon={<DownloadIcon className="size-3.5" />}
      disabled={disabled}
      title={tooltip}
      onClick={() => void exportReport('csv')}
      aria-label={
        accessibleLabel ??
        (label === 'CSV' ? `Download ${title} as CSV` : `${label} ${title} as CSV`)
      }
    >
      {label}
    </Btn>
  );
  if (csvOnly || disabled) return button;
  return (
    <div className="inline-flex items-center">
      {button}
      <ErpMenu
        label={`More formats for ${title}`}
        icon={<ChevronDownIcon aria-hidden="true" className="size-3.5" />}
      >
        {(close) => (
          <div className="flex w-48 flex-col">
            {OPTIONS.map(([format, text]) => (
              <button
                key={format}
                tabIndex={0}
                type="button"
                onClick={() => {
                  void exportReport(format);
                  close();
                }}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'rounded px-2 py-1.5 text-start text-ink2 hover:bg-surface-200 hover:text-ink',
                )}
              >
                {text}
              </button>
            ))}
          </div>
        )}
      </ErpMenu>
    </div>
  );
}
