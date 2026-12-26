import { ShieldAlertIcon } from 'lucide-react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord, ErpTone } from '@erp/kit/entity';
import { formatDateTime } from '@erp/kit/format';
import { Monogram } from '@erp/components/CommerceBlocks';
import type { DataTableColumn } from '@erp/components/DataTable';
import {
  actionLabel,
  actionTone,
  actorName,
  auditText,
  recordTypeLabel,
  resultLabel,
  timeAgo,
} from '../lib/auditLog';

type ChipTone = 'default' | 'accent' | 'good' | 'warn' | 'bad' | 'muted';

const CHIP_TONE: Readonly<Record<ErpTone, ChipTone>> = {
  neutral: 'muted',
  accent: 'accent',
  good: 'good',
  warn: 'warn',
  bad: 'bad',
};

const STATUS_TONE: Readonly<Record<string, ChipTone>> = {
  success: 'good',
  warning: 'warn',
  failed: 'bad',
};

const SEVERITY_TONE: Readonly<Record<string, ChipTone>> = {
  low: 'muted',
  medium: 'accent',
  high: 'warn',
  critical: 'bad',
};

export function ActionChip({ action }: { readonly action: unknown }) {
  return <Chip tone={CHIP_TONE[actionTone(action)]}>{actionLabel(action)}</Chip>;
}

/** How the action turned out; nothing when the entry does not say. */
export function ResultChip({ status }: { readonly status: unknown }) {
  const value = auditText(status);
  if (!value) return null;
  return <Chip tone={STATUS_TONE[value] ?? 'muted'}>{resultLabel(value)}</Chip>;
}

/** The entry's severity when it is above low. */
function SeverityChip({ severity }: { readonly severity: unknown }) {
  const value = auditText(severity);
  if (!value || value === 'low') return null;
  return <Chip tone={SEVERITY_TONE[value] ?? 'muted'}>{actionLabel(value)}</Chip>;
}

/** The log's columns: when (relative, or exact with `exactTimes`), who, action, record, result. */
export function auditColumns(exactTimes: boolean, now: Date): DataTableColumn<ErpRecord>[] {
  return [
    {
      key: 'created_at',
      header: 'When',
      render: (row) => {
        const at = Date.parse(auditText(row['created_at']));
        if (Number.isNaN(at)) return <span className="text-ink3">—</span>;
        const exact = formatDateTime(row['created_at'], { seconds: true });
        const ago = timeAgo(row['created_at'], now);
        return (
          <time
            dateTime={new Date(at).toISOString()}
            title={exactTimes ? ago : exact}
            className="whitespace-nowrap text-ink2 tabular-nums"
          >
            {exactTimes ? exact : ago}
          </time>
        );
      },
    },
    {
      key: 'actor',
      header: 'Who',
      render: (row) => {
        const name = actorName(row);
        return (
          <span className="flex min-w-0 items-center gap-2">
            <Monogram name={name} size="sm" />
            <span className="min-w-0">
              <span className="block max-w-[14rem] truncate text-ink">{name}</span>
              {auditText(row['role_type']) && (
                <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                  {auditText(row['role_type'])}
                </span>
              )}
            </span>
            {auditText(row['impersonator_id']) && (
              <ShieldAlertIcon
                role="img"
                aria-label="Impersonated"
                className="size-3.5 shrink-0 text-warn"
              />
            )}
          </span>
        );
      },
    },
    {
      key: 'action',
      header: 'Action',
      render: (row) => <ActionChip action={row['action']} />,
    },
    {
      key: 'record',
      header: 'Record',
      render: (row) => (
        <span className="min-w-0">
          <span className="block max-w-[18rem] truncate text-ink">
            {auditText(row['entity_name']) || auditText(row['entity_id']).slice(0, 8) || '—'}
          </span>
          <span className={cn(chromeText.xs, 'block text-ink3')}>
            {recordTypeLabel(row['entity_type'])}
          </span>
        </span>
      ),
    },
    {
      key: 'status',
      header: 'Result',
      render: (row) => (
        <span className="flex flex-wrap gap-1">
          <ResultChip status={row['status']} />
          <SeverityChip severity={row['severity']} />
        </span>
      ),
    },
  ];
}
