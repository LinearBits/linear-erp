import { Link } from 'react-router-dom';
import { BadgeCheckIcon, FilePlus2Icon, SendIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import { ButtonLink } from '@erp/components/ButtonLink';
import type { DataTableColumn } from '@erp/components/DataTable';
import { recordPath } from '../lib/links';
import { rangeTitle } from '../lib/periods';
import { num } from '../lib/statements';
import { TAX_DUE_LABELS, TAX_DUE_TONES, taxDue } from '../lib/taxDue';
import { FILING_STATE_LABELS, type FilingRow, type FilingState } from '../lib/taxFiling';

const STATE_TONE: Readonly<Record<FilingState, 'default' | 'good' | 'warn' | 'bad' | 'accent'>> = {
  open: 'default',
  'to-generate': 'bad',
  draft: 'warn',
  submitted: 'accent',
  approved: 'good',
};

/** When a filing period closes or closed, against today. */
function timing(row: FilingRow): string {
  if (row.state === 'open') return `Closes in ${countOf(row.days, 'day')}`;
  if (row.state === 'to-generate' || row.state === 'draft') {
    return `Ended ${countOf(row.days, 'day')} ago`;
  }
  return `Ended ${dayMediumLabel(row.end)}`;
}

/**
 * The filing calendar's columns: each period, the state of its return, its
 * net tax, whether it is paid, and the next step (generate, file, record it
 * accepted).
 */
export function filingColumns({
  money,
  today,
  canGenerate,
  canFile,
  busy,
  generatePath,
  onMove,
}: {
  readonly money: (value: number) => string;
  readonly today: string;
  readonly canGenerate: boolean;
  readonly canFile: boolean;
  /** The return being saved, if one is; every step waits for it. */
  readonly busy: string | null;
  readonly generatePath: (row: FilingRow) => string;
  readonly onMove: (row: FilingRow, fn: 'submitTaxReport' | 'approveTaxReport') => void;
}): DataTableColumn<FilingRow>[] {
  return [
    {
      key: 'period',
      header: 'Period',
      render: (row) => (
        <span className="flex flex-col leading-tight">
          <span className="font-medium text-ink">{row.label}</span>
          <span className={cn(chromeText.tight, 'text-ink3')}>
            {rangeTitle(row.start, row.end)}
          </span>
        </span>
      ),
    },
    {
      key: 'state',
      header: 'Return',
      render: (row) => (
        <span className="flex flex-col items-start gap-0.5 leading-tight">
          <Chip tone={STATE_TONE[row.state]} icon={null}>
            {FILING_STATE_LABELS[row.state]}
          </Chip>
          <span
            className={cn(chromeText.tight, row.state === 'to-generate' ? 'text-bad' : 'text-ink3')}
          >
            {timing(row)}
          </span>
        </span>
      ),
    },
    {
      key: 'net',
      header: 'Net tax',
      align: 'right',
      render: (row) =>
        row.taxReturn ? money(num(row.taxReturn.net_tax)) : <span className="text-ink3">—</span>,
    },
    {
      key: 'payment',
      header: 'Payment',
      render: (row) => {
        const due = row.taxReturn ? taxDue(row.taxReturn, today) : null;
        if (!due) return <span className="text-ink3">—</span>;
        return (
          <Chip tone={TAX_DUE_TONES[due.state]} icon={null}>
            {TAX_DUE_LABELS[due.state]}
          </Chip>
        );
      },
    },
    {
      key: 'actions',
      header: 'Next step',
      headerHidden: true,
      align: 'right',
      render: (row) => {
        const id = row.taxReturn?.id;
        return (
          <span className="inline-flex flex-wrap items-center justify-end gap-1">
            {row.state === 'to-generate' && canGenerate && (
              <ButtonLink
                size="xs"
                variant="primary"
                to={generatePath(row)}
                icon={<FilePlus2Icon className="size-3" />}
              >
                Generate
              </ButtonLink>
            )}
            {row.state === 'draft' && canGenerate && (
              <ButtonLink size="xs" variant="quiet" to={generatePath(row)}>
                Regenerate
              </ButtonLink>
            )}
            {row.state === 'draft' && canFile && (
              <Btn
                size="xs"
                variant="primary"
                icon={<SendIcon className="size-3" />}
                disabled={busy !== null && busy !== id}
                loading={busy === id}
                onClick={() => onMove(row, 'submitTaxReport')}
              >
                {busy === id ? 'Saving…' : 'Mark filed'}
              </Btn>
            )}
            {row.state === 'submitted' && canFile && (
              <Btn
                size="xs"
                variant="primary"
                icon={<BadgeCheckIcon className="size-3" />}
                disabled={busy !== null && busy !== id}
                loading={busy === id}
                onClick={() => onMove(row, 'approveTaxReport')}
              >
                {busy === id ? 'Saving…' : 'Mark accepted'}
              </Btn>
            )}
            {id && (
              <Link
                to={recordPath('finance', 'tax-returns', id)}
                className={cn(
                  chromeText.xs,
                  focusRing,
                  'rounded px-1 text-[var(--eh-ink,var(--accent))] hover:underline',
                )}
                aria-label={`Open the return for ${row.label}`}
              >
                Open
              </Link>
            )}
          </span>
        );
      },
    },
  ];
}
