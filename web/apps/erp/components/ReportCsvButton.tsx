import type { ButtonHTMLAttributes } from 'react';
import { DownloadIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { csvFileName, toCsv } from '@erp/kit/csv';

type Cell = string | number | null | undefined;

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
}) {
  const download = () => {
    const csv = toCsv(header, rows());
    // The BOM tells Excel the file is UTF-8, so accented and Arabic names open intact.
    const url = URL.createObjectURL(new Blob(['\uFEFF', csv], { type: 'text/csv;charset=utf-8' }));
    const link = document.createElement('a');
    link.href = url;
    link.download = fileName ?? csvFileName(title);
    document.body.append(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1500);
  };
  return (
    <Btn
      {...buttonProps}
      variant="quiet"
      icon={<DownloadIcon className="size-3.5" />}
      disabled={disabled}
      title={tooltip}
      onClick={download}
      aria-label={
        accessibleLabel ??
        (label === 'CSV' ? `Download ${title} as CSV` : `${label} ${title} as CSV`)
      }
    >
      {label}
    </Btn>
  );
}
